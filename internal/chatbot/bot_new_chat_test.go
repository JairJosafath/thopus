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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// waiting is an Implement Task whose change waits for a person.
func waiting(name string, pr int32) *factoryv1beta1.Task {
	t := merged(name, pr)
	t.Status.Phase, t.Status.Commit = factoryv1beta1.TaskAwaitingApproval, "0123456789abcdef"
	return t
}

// A Chat disconnected and another connected in its place (#983) asks in its
// own rooms what still waits for a person, and only that: not what was
// decided meanwhile, and no history. The rooms of the first hear no more.
func TestNewChatAsksOnlyWhatStillWaits(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newWorld(t, merged("old", 1), waiting("open", 2), waiting("decided", 3))
	if err := w.pass(w.thopusChat()); err != nil {
		t.Fatal(err)
	}
	if got := w.posts(model.ChatReviews); len(got) != 2 {
		t.Fatalf("the first Chat asks both: %q", got)
	}

	if err := w.kube.Delete(ctx, w.chat); err != nil {
		t.Fatal(err)
	}
	var decided factoryv1beta1.Task
	if err := w.kube.Get(ctx, types.NamespacedName{Namespace: ns, Name: "decided"}, &decided); err != nil {
		t.Fatal(err)
	}
	decided.Status.Phase = factoryv1beta1.TaskMerged
	if err := w.kube.Update(ctx, &decided); err != nil {
		t.Fatal(err)
	}
	if err := w.pass(w.thopusChat()); err != nil {
		t.Fatalf("a pass without a Chat: %v", err)
	}

	// Another one under the same name. The first one's ConfigMap is still
	// there, as until the garbage collector comes by.
	before := map[model.ChatPurpose]int{}
	first := w.rooms
	for _, p := range model.ChatPurposes {
		before[p] = len(w.posts(p))
	}
	w.rooms = map[model.ChatPurpose]string{}
	second := &factoryv1beta1.Chat{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "chat", UID: "second-uid"},
		Spec: w.chat.Spec, Status: *w.chat.Status.DeepCopy()}
	second.Status.Rooms = nil
	for _, p := range model.ChatPurposes {
		w.rooms[p] = w.hs.CreateRoomAs(w.bot, "thopus-second-"+string(p))
		second.Status.Rooms = append(second.Status.Rooms, factoryv1beta1.ChatRoomStatus{
			Purpose: factoryv1beta1.ChatPurpose(p), ID: w.rooms[p]})
	}
	w.create(second)
	for range 2 {
		if err := w.pass(w.thopusChat()); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range model.ChatPurposes {
		got := w.posts(p)
		if p == model.ChatReviews {
			if len(got) != 1 || !strings.Contains(got[0], "open") {
				t.Errorf("the new Chat's reviews = %q, want the one change that still waits", got)
			}
			continue
		}
		if len(got) != 0 {
			t.Errorf("the new Chat told history in %s: %q", p, got)
		}
	}
	w.rooms = first
	for _, p := range model.ChatPurposes {
		if got := w.posts(p); len(got) != before[p] {
			t.Errorf("the first Chat's %s heard more: %q", p, got[before[p]:])
		}
	}
}
