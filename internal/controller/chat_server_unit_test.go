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

package controller

import (
	"crypto/rand"
	"net/http"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/matrix"
	"github.com/JairJosafath/thopus/internal/adapters/matrix/matrixtest"
	"github.com/JairJosafath/thopus/internal/adapters/slack"
	"github.com/JairJosafath/thopus/internal/adapters/slack/slacktest"
	"github.com/JairJosafath/thopus/internal/model"
)

// chatSecretOf writes data into the Secret name of x's Chat.
func (x *chatReconcile) chatSecretOf(t *testing.T, name string, data map[string]string) {
	t.Helper()
	var secret corev1.Secret
	if err := x.cl.Get(t.Context(), types.NamespacedName{Namespace: "shop", Name: name}, &secret); err != nil {
		t.Fatal(err)
	}
	for k, v := range data {
		secret.Data[k] = []byte(v)
	}
	if err := x.cl.Update(t.Context(), &secret); err != nil {
		t.Fatal(err)
	}
}

// change writes x's Chat, its spec or its status, as change leaves it.
func (x *chatReconcile) change(t *testing.T, change func(chat *factoryv1beta1.Chat)) {
	t.Helper()
	var chat factoryv1beta1.Chat
	if err := x.cl.Get(t.Context(), x.req.NamespacedName, &chat); err != nil {
		t.Fatal(err)
	}
	change(&chat)
	status := chat.Status
	if err := x.cl.Update(t.Context(), &chat); err != nil {
		t.Fatal(err)
	}
	chat.Status = status
	if err := x.cl.Status().Update(t.Context(), &chat); err != nil {
		t.Fatal(err)
	}
}

// invitedCondition is the reason and message of chat's Invited condition.
func invitedCondition(t *testing.T, chat *factoryv1beta1.Chat) (string, string) {
	t.Helper()
	c := apimeta.FindStatusCondition(chat.Status.Conditions, factoryv1beta1.ConditionChatInvited)
	if c == nil {
		t.Fatal("no Invited condition")
	}
	return c.Reason, c.Message
}

// matrixCalls counts the calls to each address, by host.
type matrixCalls struct{ to map[string]int }

func (c *matrixCalls) RoundTrip(r *http.Request) (*http.Response, error) {
	c.to[r.URL.Host]++
	return http.DefaultTransport.RoundTrip(r)
}

// matrixOnFlag is a Matrix Chat of ada that names no homeserver, so the
// operator's --chat-homeserver, first, says where it is. Both servers name
// their accounts @name:example.org.
func matrixOnFlag(t *testing.T) (x chatReconcile, first, second *matrixtest.Server, secondToken string, calls *matrixCalls) {
	t.Helper()
	first, second = matrixtest.New(t), matrixtest.New(t)
	_, token := first.NewUser("bot")
	_, secondToken = second.NewUser("bot")
	ada, _ := first.NewUser("ada")
	second.NewUser("ada")
	chat := &factoryv1beta1.Chat{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "chat", Generation: 1},
		Spec: factoryv1beta1.ChatSpec{CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "matrix-bot"},
			People: []factoryv1beta1.ChatPerson{{MatrixID: ada, User: "ada"}}}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "matrix-bot"},
		Data: map[string][]byte{model.ChatTokenKey: []byte(token)}}
	calls = &matrixCalls{to: map[string]int{}}
	x = newChatReconcile(t, chat, secret, model.ChatMatrix, first.URL(), matrix.Hosts)
	x.r.ChatHosts[model.ChatMatrix] = matrix.Hosts(&http.Client{Transport: calls})
	return x, first, second, secondToken, calls
}

// The people of a Chat are those of the server they were added on: after the
// operator's --chat-homeserver changes nobody is invited until they add
// themselves again, whether or not an earlier release recorded them.
func TestChatInvitesNobodyOfAnotherHomeserver(t *testing.T) {
	t.Parallel()
	for _, recorded := range []bool{true, false} {
		x, first, second, token, _ := matrixOnFlag(t)
		chat := x.ready(t)
		ada := chat.Spec.People[0]
		if !slices.Equal(chat.Status.Invited, []string{ada.MatrixID}) || len(chat.Status.People) != 1 ||
			chat.Status.People[0].Server != first.URL() {
			t.Fatalf("on the first server: invited %v, people %+v", chat.Status.Invited, chat.Status.People)
		}
		if !recorded {
			x.change(t, func(chat *factoryv1beta1.Chat) { chat.Status.People = nil })
		}

		x.r.Addresses[model.ChatMatrix] = second.URL()
		x.chatSecretOf(t, "matrix-bot", map[string]string{model.ChatTokenKey: token})
		for range 2 {
			chat = x.ready(t)
			if len(chat.Status.Invited) != 0 {
				t.Fatalf("recorded %v: invited %v on the second server, want nobody", recorded, chat.Status.Invited)
			}
			if reason, message := invitedCondition(t, chat); reason != model.ChatAddedElsewhere ||
				!strings.Contains(message, ada.MatrixID) {
				t.Errorf("Invited = %s: %s, want %s naming ada", reason, message, model.ChatAddedElsewhere)
			}
		}

		x.change(t, func(chat *factoryv1beta1.Chat) { chat.Spec.People = nil })
		x.ready(t)
		x.change(t, func(chat *factoryv1beta1.Chat) { chat.Spec.People = []factoryv1beta1.ChatPerson{ada} })
		chat = x.ready(t)
		if reason, _ := invitedCondition(t, chat); reason != model.ChatInvited ||
			!slices.Equal(chat.Status.Invited, []string{ada.MatrixID}) {
			t.Errorf("added again: invited %v, %s", chat.Status.Invited, reason)
		}
	}
}

// Somebody taken out while the server can't be reached is new once they are
// added again.
func TestChatForgetsWhoWasTakenOutWhileUnreachable(t *testing.T) {
	t.Parallel()
	x, _, second, token, _ := matrixOnFlag(t)
	ada := x.ready(t).Spec.People[0]
	x.r.Addresses[model.ChatMatrix] = "http://127.0.0.1:1"
	x.change(t, func(chat *factoryv1beta1.Chat) { chat.Spec.People = nil })
	if chat := x.notReady(t, "the server went"); len(chat.Status.People) != 0 {
		t.Fatalf("people = %+v, want nobody", chat.Status.People)
	}
	x.r.Addresses[model.ChatMatrix] = second.URL()
	x.chatSecretOf(t, "matrix-bot", map[string]string{model.ChatTokenKey: token})
	x.ready(t)
	x.change(t, func(chat *factoryv1beta1.Chat) { chat.Spec.People = []factoryv1beta1.ChatPerson{ada} })
	if chat := x.ready(t); !slices.Equal(chat.Status.Invited, []string{ada.MatrixID}) {
		t.Errorf("invited %v, want ada", chat.Status.Invited)
	}
}

// A Secret that says which address its token is for can change before the
// Chat's address does, or after: the token goes to no other server.
func TestChatSecretNamesItsServer(t *testing.T) {
	t.Parallel()
	x, first, second, token, calls := matrixOnFlag(t)
	x.chatSecretOf(t, "matrix-bot", map[string]string{model.ChatAddressKey: first.URL() + "/"})
	x.ready(t)

	x.chatSecretOf(t, "matrix-bot", map[string]string{model.ChatAddressKey: second.URL(), model.ChatTokenKey: token})
	clear(calls.to)
	chat := x.notReady(t, "the Secret changed before the address")
	if c := apimeta.FindStatusCondition(chat.Status.Conditions, factoryv1beta1.ConditionChatReady); c.Reason !=
		model.ChatSecretForAnotherServer || !strings.Contains(c.Message, second.URL()) {
		t.Errorf("Ready = %+v, want %s naming %s", c, model.ChatSecretForAnotherServer, second.URL())
	}
	if len(calls.to) != 0 {
		t.Errorf("calls = %v, want none", calls.to)
	}
	x.r.Addresses[model.ChatMatrix] = second.URL()
	if chat = x.ready(t); chat.Status.Homeserver != second.URL() {
		t.Errorf("on %s, want %s", chat.Status.Homeserver, second.URL())
	}
}

// workspaces sends each call to the workspace its token is of, as Slack does:
// they are all at one address.
type workspaces map[string]*slacktest.Server

func (w workspaces) RoundTrip(r *http.Request) (*http.Response, error) {
	ws := w[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	r = r.Clone(r.Context())
	at, err := http.NewRequest(http.MethodGet, ws.URL(), nil)
	if err != nil {
		return nil, err
	}
	r.URL.Scheme, r.URL.Host, r.Host = at.URL.Scheme, at.URL.Host, ""
	return http.DefaultTransport.RoundTrip(r)
}

// The people of a Slack Chat are those of their workspace, which the bot's
// token names: every workspace is at the one address.
func TestSlackChatInvitesNobodyOfAnotherWorkspace(t *testing.T) {
	t.Parallel()
	x := newSlackWorkspaceChat(t)
	first, second := x.ws, slacktest.New(t)
	first.SetTeam("T" + rand.Text())
	second.SetTeam("T" + rand.Text())
	_, botToken, appToken := second.NewApp("thopus")
	if id := second.NewUser("ada"); id != x.ada {
		t.Fatalf("ada is %s in one workspace and %s in the other, want one ID", x.ada, id)
	}
	var secret corev1.Secret
	if err := x.cl.Get(t.Context(), types.NamespacedName{Namespace: "shop", Name: "slack-bot"}, &secret); err != nil {
		t.Fatal(err)
	}
	x.r.Addresses[model.ChatSlack] = "http://slack.invalid/api"
	x.r.ChatHosts[model.ChatSlack] = slack.Hosts(&http.Client{Transport: workspaces{
		string(secret.Data[model.ChatSlackBotTokenKey]): first, botToken: second}})

	chat := x.ready(t)
	was := chat.Status.Workspace
	if was == "" || !slices.Equal(chat.Status.Invited, []string{x.ada}) {
		t.Fatalf("in workspace %q, invited %v", was, chat.Status.Invited)
	}
	// As an earlier release left it: no workspace, nobody recorded.
	x.change(t, func(chat *factoryv1beta1.Chat) { chat.Status.Workspace, chat.Status.People = "", nil })
	if chat = x.ready(t); !slices.Equal(chat.Status.Invited, []string{x.ada}) || chat.Status.Workspace != was {
		t.Fatalf("after an upgrade: workspace %q, invited %v", chat.Status.Workspace, chat.Status.Invited)
	}

	x.chatSecretOf(t, "slack-bot", map[string]string{model.ChatSlackBotTokenKey: botToken,
		model.ChatSlackAppTokenKey: appToken})
	invites := second.Calls("conversations.invite")
	chat = x.ready(t)
	if reason, _ := invitedCondition(t, chat); reason != model.ChatAddedElsewhere || len(chat.Status.Invited) != 0 ||
		chat.Status.Workspace == was {
		t.Errorf("in the second workspace: %s, invited %v, workspace %q", reason, chat.Status.Invited, chat.Status.Workspace)
	}
	if got := second.Calls("conversations.invite") - invites; got != 0 {
		t.Errorf("conversations.invite called %d times, want none", got)
	}
}
