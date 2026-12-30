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
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/matrix"
	"github.com/JairJosafath/thopus/internal/adapters/matrix/matrixtest"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// ada is one of the Chat's people in these tests; both homeservers name
// their accounts @name:example.org, so the same ID is there on each.
var ada = factoryv1beta1.ChatPerson{MatrixID: "@ada:example.org", User: "ada@example.com", Groups: []string{"shop"}}

// edit writes the Chat as change leaves it.
func (w *world) edit(change func(chat *factoryv1beta1.Chat)) {
	w.t.Helper()
	if err := w.kube.Get(context.Background(), client.ObjectKeyFromObject(w.chat), w.chat); err != nil {
		w.t.Fatal(err)
	}
	change(w.chat)
	if err := w.kube.Update(context.Background(), w.chat); err != nil {
		w.t.Fatal(err)
	}
}

// secondServer is another homeserver with the Chat's bot and rooms on it,
// and the bot's token there in Secret second-bot.
func (w *world) secondServer() (*matrixtest.Server, []factoryv1beta1.ChatRoomStatus) {
	w.t.Helper()
	hs := matrixtest.New(w.t)
	bot, token := hs.NewUser("bot")
	made := make([]factoryv1beta1.ChatRoomStatus, 0, len(model.ChatPurposes))
	for _, p := range model.ChatPurposes {
		made = append(made, factoryv1beta1.ChatRoomStatus{Purpose: factoryv1beta1.ChatPurpose(p),
			ID: hs.CreateRoomAs(bot, "thopus-shop-"+string(p))})
	}
	w.create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "second-bot"},
		Data: map[string][]byte{model.ChatTokenKey: []byte(token)}})
	return hs, made
}

// moveTo has the Chat on hs, as the operator reports it once it read the
// new spec.
func (w *world) moveTo(hs *matrixtest.Server, made []factoryv1beta1.ChatRoomStatus) {
	w.t.Helper()
	w.edit(func(chat *factoryv1beta1.Chat) {
		chat.Generation++
		chat.Spec.Homeserver, chat.Spec.CredentialsSecretRef.Name = hs.URL(), "second-bot"
		chat.Status.Homeserver, chat.Status.Rooms = hs.URL(), made
		chat.Status.Conditions[0].ObservedGeneration = chat.Generation
	})
	w.hs = hs
	for _, r := range made {
		w.rooms[model.ChatPurpose(r.Purpose)] = r.ID
	}
}

// mustPass runs a pass of a fresh thopus-chat, which knows only what its
// ConfigMap holds.
func (w *world) mustPass() {
	w.t.Helper()
	if err := w.pass(w.thopusChat()); err != nil {
		w.t.Fatal(err)
	}
}

// help has ada say help in general and returns the bot's one answer.
func (w *world) help() string {
	w.t.Helper()
	before := len(w.posts(model.ChatGeneral))
	w.hs.Post(w.rooms[model.ChatGeneral], ada.MatrixID, "help", "")
	w.mustPass()
	got := w.posts(model.ChatGeneral)[before:]
	if len(got) != 1 {
		w.t.Fatalf("answers to help = %q, want one", got)
	}
	return got[0]
}

const (
	helped     = "What general takes"
	otherPlace = "was made for another server"
)

// thopus-chat waits until the operator has read the Chat's new settings, and
// then uses the address and the Secret that belong together.
func TestWaitsForTheOperatorToReadTheSettings(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	second, made := w.secondServer()
	var asked []string
	bot := w.thopusChat()
	bot.ChatHosts[model.ChatMatrix] = func(cfg ports.ChatConfig) (ports.ChatHost, error) {
		asked = append(asked, cfg.Address)
		return matrix.Hosts(nil)(cfg)
	}
	w.edit(func(chat *factoryv1beta1.Chat) {
		chat.Generation = 2
		chat.Status.Conditions[0].ObservedGeneration = 1
		chat.Spec.Homeserver, chat.Spec.CredentialsSecretRef.Name = second.URL(), "second-bot"
	})
	if err := w.pass(bot); err != nil {
		t.Fatalf("a pass before the operator read the new settings: %v", err)
	}
	if len(asked) != 0 {
		t.Fatalf("connected to %q before the operator read the new settings", asked)
	}
	w.moveTo(second, made)
	if err := w.pass(bot); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != second.URL() {
		t.Fatalf("connected to %q, want the new server %s alone", asked, second.URL())
	}
}

// An entry of a Chat's people is for the server it was added on: on another,
// thopus-chat takes no command from it until the person adds themselves
// again. What the bot kept of the first server's rooms starts over too.
func TestPeopleBelongToTheirServer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	first, firstRooms := w.hs, w.chat.Status.Rooms
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Spec.People = []factoryv1beta1.ChatPerson{ada} })
	w.mustPass()
	if got := w.help(); !strings.HasPrefix(got, helped) {
		t.Fatalf("on the first server: %q", got)
	}

	second, secondRooms := w.secondServer()
	for range 20 {
		second.Post(secondRooms[1].ID, ada.MatrixID, "help", "")
	}
	w.moveTo(second, secondRooms)
	w.mustPass()
	if got := w.posts(model.ChatGeneral); len(got) != 0 {
		t.Fatalf("answered what was said before it read the new server's rooms: %q", got)
	}
	if got := w.help(); !strings.Contains(got, otherPlace) {
		t.Fatalf("an entry of the first server, on the second: %q", got)
	}

	// Taken off while the operator still reads the Chat, and added again.
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Generation++; chat.Spec.People = nil })
	w.mustPass()
	w.edit(func(chat *factoryv1beta1.Chat) {
		chat.Generation++
		chat.Spec.People = []factoryv1beta1.ChatPerson{ada}
		chat.Status.Conditions[0].ObservedGeneration = chat.Generation
	})
	w.mustPass()
	if got := w.help(); !strings.HasPrefix(got, helped) {
		t.Fatalf("added again on the second server: %q", got)
	}

	// Back on the first server, the entry is the second's.
	w.moveTo(first, firstRooms)
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Spec.CredentialsSecretRef.Name = "matrix-bot" })
	w.mustPass()
	if got := w.help(); !strings.Contains(got, otherPlace) {
		t.Fatalf("an entry of the second server, on the first: %q", got)
	}
}

// A state kept before entries were recorded, and one of the same server, is
// read on: nothing starts over, and its people are taken as they are.
func TestStateWithoutAServerIsKept(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Spec.People = []factoryv1beta1.ChatPerson{ada} })
	w.mustPass()
	var cm corev1.ConfigMap
	name := types.NamespacedName{Namespace: ns, Name: StateConfigMap}
	if err := w.kube.Get(context.Background(), name, &cm); err != nil {
		t.Fatal(err)
	}
	delete(cm.Data, "server")
	delete(cm.Data, "people")
	if err := w.kube.Update(context.Background(), &cm); err != nil {
		t.Fatal(err)
	}
	if got := w.help(); !strings.HasPrefix(got, helped) {
		t.Fatalf("after an upgrade: %q", got)
	}
}
