/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package chatbot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// StateConfigMap is the ConfigMap in a Chat's namespace where thopus-chat
// keeps what it posted and where it read the rooms up to. Its RBAC names it
// (config/chat/rbac.yaml), so thopus-chat writes no other ConfigMap.
const StateConfigMap = "thopus-chat"

// The keys of the state ConfigMap: the sync token, when the last digest
// went out, whether the Chat had its first pass, the server all of it is of,
// the server each of the Chat's people was added on, and one key per news
// item posted, itemPrefix and the news's key.
const (
	keySince    = "since"
	keyDigestAt = "digestAt"
	keySeeded   = "seeded"
	keyServer   = "server"
	keyPeople   = "people"
	itemPrefix  = "item."
)

// state is a Chat's state as read from its ConfigMap and changed by a pass.
type state struct {
	cm       *corev1.ConfigMap
	since    string
	digestAt time.Time
	seeded   bool
	posted   map[string]*model.ChatPosted
	// server is the server since and posted are of (model.ChatServer).
	server string
	// people is the server each of the Chat's people was added on, by
	// model.ChatPerson.Entry: the one the Chat was on when thopus-chat first
	// saw the entry.
	people map[string]string
	dirty  bool
}

// forget drops what s holds of entries that are no longer among people, so
// that one added again counts as made then.
func (s *state) forget(people []model.ChatPerson) {
	listed := map[string]bool{}
	for _, p := range people {
		listed[p.Entry()] = true
	}
	for key := range s.people {
		if !listed[key] {
			delete(s.people, key)
			s.dirty = true
		}
	}
}

// at has s be of the Chat on the server at address, in workspace. On another
// one than before it starts over, as a new Chat does: where the rooms were read
// up to and what was posted are the other server's. Each of people not seen before is taken as
// added here; the others stay the people of the server they were added on.
func (s *state) at(address, workspace string, people []model.ChatPerson) {
	server := model.ChatServer(address, workspace)
	// What a release that didn't know the workspace kept is read on.
	if kept := model.ChatServerKept(s.server, address, workspace); kept != s.server {
		s.server, s.dirty = kept, true
	}
	for key, on := range s.people {
		if kept := model.ChatServerKept(on, address, workspace); kept != on {
			s.people[key], s.dirty = kept, true
		}
	}
	if s.server != server {
		// A state without a server is from before it was kept, or new.
		if s.server != "" {
			s.since, s.digestAt, s.seeded = "", time.Time{}, false
			s.posted = map[string]*model.ChatPosted{}
		}
		s.server, s.dirty = server, true
	}
	for _, p := range people {
		if key := p.Entry(); s.people[key] == "" {
			s.people[key], s.dirty = server, true
		}
	}
}

// here reports whether p's entry was made for the server the Chat is on.
func (s *state) here(p model.ChatPerson) bool {
	return s.server != "" && s.people[p.Entry()] == s.server
}

func (s *state) set(key string, p *model.ChatPosted) {
	s.posted[key], s.dirty = p, true
}

func (s *state) remove(key string) {
	delete(s.posted, key)
	s.dirty = true
}

// thread is the item of the thread rooted at event in room purpose, false
// when thopus-chat started no such thread.
func (s *state) thread(purpose model.ChatPurpose, event string) (model.ChatItem, bool) {
	if event == "" {
		return model.ChatItem{}, false
	}
	for _, p := range s.posted {
		if p.Event == event && p.Room == purpose && p.Item.Event != "" {
			return p.Item, true
		}
	}
	return model.ChatItem{}, false
}

// ownedBy reports whether cm belongs to chat: a ConfigMap of a Chat deleted
// and made again under the same name starts over.
func ownedBy(cm *corev1.ConfigMap, chat *factoryv1beta1.Chat) bool {
	for _, ref := range cm.OwnerReferences {
		if ref.UID == chat.UID {
			return true
		}
	}
	return false
}

// loadState reads chat's state from its ConfigMap, live; none, or one of an
// earlier Chat, is a fresh start.
func (b *Bot) loadState(ctx context.Context, chat *factoryv1beta1.Chat) (*state, error) {
	st := &state{posted: map[string]*model.ChatPosted{}, people: map[string]string{}}
	var cm corev1.ConfigMap
	err := b.APIReader.Get(ctx, client.ObjectKey{Namespace: chat.Namespace, Name: StateConfigMap}, &cm)
	switch {
	case apierrors.IsNotFound(err):
		return st, nil
	case err != nil:
		return nil, fmt.Errorf("reading ConfigMap %s: %w", StateConfigMap, err)
	}
	st.cm = &cm
	if !ownedBy(&cm, chat) {
		st.dirty = true
		return st, nil
	}
	st.since, st.seeded, st.server = cm.Data[keySince], cm.Data[keySeeded] == "true", cm.Data[keyServer]
	// Unreadable, it isn't guessed at: every entry would count as new.
	if v := cm.Data[keyPeople]; v != "" {
		if err := json.Unmarshal([]byte(v), &st.people); err != nil {
			return nil, fmt.Errorf("reading %s of ConfigMap %s: %w", keyPeople, StateConfigMap, err)
		}
		if st.people == nil {
			st.people = map[string]string{}
		}
	}
	if at := cm.Data[keyDigestAt]; at != "" {
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			st.digestAt = t
		}
	}
	for k, v := range cm.Data {
		key, ok := strings.CutPrefix(k, itemPrefix)
		if !ok {
			continue
		}
		var p model.ChatPosted
		if err := json.Unmarshal([]byte(v), &p); err == nil {
			st.posted[key] = &p
		}
	}
	return st, nil
}

// saveKept writes st when chat has a ConfigMap already, and makes none: a
// Chat that isn't Ready, or a second one in the namespace, keeps no state.
func (b *Bot) saveKept(ctx context.Context, chat *factoryv1beta1.Chat, st *state) error {
	if st.cm == nil || !ownedBy(st.cm, chat) {
		return nil
	}
	return b.saveState(ctx, chat, st)
}

// saveState writes st to chat's ConfigMap when it changed, making it, owned
// by the Chat, the first time.
func (b *Bot) saveState(ctx context.Context, chat *factoryv1beta1.Chat, st *state) error {
	if !st.dirty {
		return nil
	}
	people, err := json.Marshal(st.people)
	if err != nil {
		return err
	}
	data := map[string]string{keySince: st.since, keyServer: st.server, keyPeople: string(people)}
	if st.seeded {
		data[keySeeded] = "true"
	}
	if !st.digestAt.IsZero() {
		data[keyDigestAt] = st.digestAt.UTC().Format(time.RFC3339)
	}
	for key, p := range st.posted {
		v, err := json.Marshal(p)
		if err != nil {
			return err
		}
		data[itemPrefix+key] = string(v)
	}
	owner := metav1.OwnerReference{APIVersion: factoryv1beta1.GroupVersion.String(), Kind: "Chat", Name: chat.Name,
		UID: chat.UID}
	if st.cm == nil {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: chat.Namespace, Name: StateConfigMap,
			Labels:          map[string]string{"app.kubernetes.io/name": "thopus-chat"},
			OwnerReferences: []metav1.OwnerReference{owner}}, Data: data}
		if err := b.Client.Create(ctx, cm); err != nil {
			return fmt.Errorf("making ConfigMap %s: %w", StateConfigMap, err)
		}
		st.cm, st.dirty = cm, false
		return nil
	}
	st.cm.Data, st.cm.OwnerReferences = data, []metav1.OwnerReference{owner}
	if err := b.Client.Update(ctx, st.cm); err != nil {
		return fmt.Errorf("writing ConfigMap %s: %w", StateConfigMap, err)
	}
	st.dirty = false
	return nil
}
