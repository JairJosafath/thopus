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
	"crypto/rand"
	"maps"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/matrix"
	"github.com/JairJosafath/thopus/internal/adapters/slack"
	"github.com/JairJosafath/thopus/internal/adapters/slack/slacktest"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// secretData writes data into the Secret name.
func (w *world) secretData(name string, data map[string]string) {
	w.t.Helper()
	var secret corev1.Secret
	if err := w.kube.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: name}, &secret); err != nil {
		w.t.Fatal(err)
	}
	if secret.Data == nil {
		secret.Data = map[string][]byte{}
	}
	for k, v := range data {
		secret.Data[k] = []byte(v)
	}
	if err := w.kube.Update(context.Background(), &secret); err != nil {
		w.t.Fatal(err)
	}
}

// A Secret that says it is for another address than the operator reached is
// sent nowhere, and thopus-chat goes on once the two are the same.
func TestWaitsWhileTheSecretIsForAnotherServer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	first := w.hs.URL()
	var built []ports.ChatConfig
	bot := w.thopusChat()
	bot.ChatHosts[model.ChatMatrix] = func(cfg ports.ChatConfig) (ports.ChatHost, error) {
		built = append(built, cfg)
		return matrix.Hosts(nil)(cfg)
	}
	if err := w.pass(bot); err != nil {
		t.Fatal(err)
	}
	built = nil
	var kept corev1.Secret
	if err := w.kube.Get(context.Background(), types.NamespacedName{Namespace: ns, Name: "matrix-bot"}, &kept); err != nil {
		t.Fatal(err)
	}
	w.secretData("matrix-bot", map[string]string{model.ChatTokenKey: rand.Text(),
		model.ChatAddressKey: "https://second.example"})
	if err := w.pass(bot); err != nil {
		t.Fatalf("a pass while the Secret is for another server: %v", err)
	}
	if len(built) != 0 || len(bot.uses) != 0 {
		t.Fatalf("built %d hosts and holds %d, want none", len(built), len(bot.uses))
	}
	w.secretData("matrix-bot", map[string]string{model.ChatTokenKey: string(kept.Data[model.ChatTokenKey]),
		model.ChatAddressKey: first})
	if err := w.pass(bot); err != nil {
		t.Fatal(err)
	}
	if len(built) != 1 || built[0].Address != first {
		t.Fatalf("built %d hosts, want the Chat's alone", len(built))
	}
}

// slackWorld is newWorld's Chat on a fake Slack workspace, with ada its one
// person.
func slackWorld(t *testing.T) (*world, *slacktest.Server) {
	t.Helper()
	w := newWorld(t)
	ws := slacktest.New(t)
	ws.SetTeam("T" + rand.Text())
	bot, botToken, appToken := ws.NewApp("thopus")
	id := ws.NewUser("ada")
	host, err := slack.Hosts(nil)(ports.ChatConfig{Address: ws.URL(), Token: botToken, AppToken: appToken})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	made := make([]factoryv1beta1.ChatRoomStatus, 0, len(model.ChatPurposes))
	for _, p := range model.ChatPurposes {
		room, err := host.EnsureRoom(t.Context(), ports.ChatRoomSpec{Alias: "thopus-shop-" + string(p),
			Topic: model.ChatTopic(p)})
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, factoryv1beta1.ChatRoomStatus{Purpose: factoryv1beta1.ChatPurpose(p), ID: room.ID})
	}
	w.create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "slack-bot"},
		Data: map[string][]byte{model.ChatSlackBotTokenKey: []byte(botToken), model.ChatSlackAppTokenKey: []byte(appToken)}})
	w.edit(func(chat *factoryv1beta1.Chat) {
		chat.Spec.Host, chat.Spec.CredentialsSecretRef.Name = factoryv1beta1.ChatHostSlack, "slack-bot"
		chat.Spec.Slack = &factoryv1beta1.ChatSlack{People: []factoryv1beta1.ChatSlackPerson{{SlackID: id, User: "ada"}}}
		chat.Status.Homeserver, chat.Status.Bot, chat.Status.Rooms = ws.URL(), bot, made
	})
	return w, ws
}

// kept is what thopus-chat's ConfigMap holds of the server and the people.
func (w *world) kept() (server string, people map[string]string) {
	w.t.Helper()
	st, err := w.thopusChat().loadState(context.Background(), w.chat)
	if err != nil {
		w.t.Fatal(err)
	}
	return st.server, st.people
}

// The people of a Slack Chat are those of the workspace they were added in,
// though every workspace is at the one address; and thopus-chat waits while
// the rooms in the Chat's status are another workspace's than its token.
func TestPeopleBelongToTheirWorkspace(t *testing.T) {
	t.Parallel()
	w, ws := slackWorld(t)
	pass := func() {
		t.Helper()
		bot := w.thopusChat()
		bot.ChatHosts[model.ChatSlack] = slack.Hosts(nil)
		defer bot.release(types.NamespacedName{Namespace: ns, Name: "chat"})
		if err := w.pass(bot); err != nil {
			t.Fatal(err)
		}
	}
	pass()
	first, people := w.kept()
	if first == ws.URL() || len(people) != 1 || !slices.Contains(slices.Collect(maps.Values(people)), first) {
		t.Fatalf("kept server %q and people %v, want ada in the workspace", first, people)
	}

	// As an earlier release kept it: the address alone.
	st, err := w.thopusChat().loadState(t.Context(), w.chat)
	if err != nil {
		t.Fatal(err)
	}
	st.server, st.dirty = ws.URL(), true
	for key := range st.people {
		st.people[key] = ws.URL()
	}
	if err := w.thopusChat().saveState(t.Context(), w.chat, st); err != nil {
		t.Fatal(err)
	}
	pass()
	if server, people := w.kept(); server != first || !slices.Contains(slices.Collect(maps.Values(people)), first) {
		t.Fatalf("after an upgrade: server %q and people %v, want %q for both", server, people, first)
	}

	// The token is another workspace's now, and the operator hasn't seen it.
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Status.Workspace = "T" + rand.Text() })
	pass()
	if server, _ := w.kept(); server != first {
		t.Fatalf("while the operator is behind: server %q, want %q still", server, first)
	}
	next := "T" + rand.Text()
	ws.SetTeam(next)
	w.edit(func(chat *factoryv1beta1.Chat) { chat.Status.Workspace = next })
	pass()
	server, people := w.kept()
	if server != model.ChatServer(ws.URL(), next) || !slices.Contains(slices.Collect(maps.Values(people)), first) {
		t.Fatalf("in the next workspace: server %q and people %v, want ada still of %q", server, people, first)
	}
}
