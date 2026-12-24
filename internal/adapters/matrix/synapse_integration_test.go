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

package matrix

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// synapse is a real Synapse, as its admin reaches it (#254).
type synapse struct {
	url, token string
	// name is the server's name: user IDs are @localpart:name.
	name string
}

// synapseAt is the Synapse that hack/synapse-local.sh names in the
// environment variables prefix_URL and prefix_TOKEN; t is skipped without.
func synapseAt(t *testing.T, prefix string) synapse {
	t.Helper()
	s := synapse{url: os.Getenv(prefix + "_URL"), token: os.Getenv(prefix + "_TOKEN")}
	if s.url == "" {
		t.Skip(prefix + "_URL not set; run make test-synapse")
	}
	var me struct {
		UserID string `json:"user_id"`
	}
	s.must(t, s.token, http.MethodGet, apiPrefix+"/account/whoami", nil, &me)
	_, s.name, _ = strings.Cut(me.UserID, ":")
	return s
}

// call makes one call with token and returns its status and errcode; a 2xx
// answer goes into out, when out is not nil.
func (s synapse) call(t *testing.T, token, method, path string, body, out any) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if body == nil {
		data = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		t.Fatalf("%s %s: HTTP %d, not JSON: %v", method, path, resp.StatusCode, err)
	}
	if resp.StatusCode >= 300 {
		var refusal struct {
			Code string `json:"errcode"`
		}
		_ = json.Unmarshal(raw, &refusal)
		return resp.StatusCode, refusal.Code
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode, ""
}

// must is call, which has to succeed.
func (s synapse) must(t *testing.T, token, method, path string, body, out any) {
	t.Helper()
	if status, code := s.call(t, token, method, path, body, out); status >= 300 {
		t.Fatalf("%s %s: HTTP %d %s", method, path, status, code)
	}
}

// unique is name with a suffix no other test's has: the tests share a
// server, which keeps every account and room.
func unique(name string) string { return name + "-" + strings.ToLower(rand.Text()[:10]) }

// newUser makes an account, as an admin does, and returns its ID and token.
func (s synapse) newUser(t *testing.T, name string) (userID, token string) {
	t.Helper()
	userID = "@" + unique(name) + ":" + s.name
	s.must(t, s.token, http.MethodPut, "/_synapse/admin/v2/users/"+url.PathEscape(userID), map[string]any{}, nil)
	var login struct {
		Token string `json:"access_token"`
	}
	s.must(t, s.token, http.MethodPost, "/_synapse/admin/v1/users/"+url.PathEscape(userID)+"/login",
		map[string]any{}, &login)
	return userID, login.Token
}

// deactivate closes user's account, as an admin does.
func (s synapse) deactivate(t *testing.T, user string, erase bool) {
	t.Helper()
	s.must(t, s.token, http.MethodPost, "/_synapse/admin/v1/deactivate/"+url.PathEscape(user),
		map[string]bool{"erase": erase}, nil)
}

// createRoom makes a private room with token, of body's settings too.
func (s synapse) createRoom(t *testing.T, token string, body map[string]any) string {
	t.Helper()
	body["preset"] = "private_chat"
	var room struct {
		ID string `json:"room_id"`
	}
	s.must(t, token, http.MethodPost, apiPrefix+"/createRoom", body, &room)
	return room.ID
}

// inRoom is the path of what in room.
func inRoom(room, what string) string { return apiPrefix + pathOf("rooms", room) + "/" + what }

// client is the adapter speaking with token.
func (s synapse) client(t *testing.T, token string) *Client {
	t.Helper()
	c, err := New(ports.ChatConfig{Address: s.url, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// post sends a person's m.text message with token, with more in its content.
func (s synapse) post(t *testing.T, token, room, text string, more map[string]any) string {
	t.Helper()
	content := map[string]any{"msgtype": "m.text", "body": text}
	for k, v := range more {
		content[k] = v
	}
	var sent struct {
		ID string `json:"event_id"`
	}
	s.must(t, token, http.MethodPut, inRoom(room, "send/"+typeMessage+"/"+rand.Text()), content, &sent)
	return sent.ID
}

// view is room as the server's admin sees it, whoever is in it.
func (s synapse) view(t *testing.T, room string) contract.ChatRoomView {
	t.Helper()
	admin := "/_synapse/admin/v1/rooms/" + url.PathEscape(room)
	var state struct {
		State []struct {
			Type    string         `json:"type"`
			Key     string         `json:"state_key"`
			Content map[string]any `json:"content"`
		} `json:"state"`
	}
	s.must(t, s.token, http.MethodGet, admin+"/state", nil, &state)
	var view contract.ChatRoomView
	for _, e := range state.State {
		text := func(key string) string { v, _ := e.Content[key].(string); return v }
		switch e.Type {
		case typeRoomName:
			view.Name = text("name")
		case "m.room.topic":
			view.Topic = text("topic")
		case "m.room.join_rules":
			view.Private = text("join_rule") == "invite"
		case typeMember:
			if m := text("membership"); m == "join" || m == "invite" {
				view.Members = append(view.Members, e.Key)
			}
		}
	}
	slices.Sort(view.Members)
	var timeline struct {
		Chunk []shownEvent `json:"chunk"`
	}
	s.must(t, s.token, http.MethodGet, admin+"/messages?dir=f&limit=500", nil, &timeline)
	view.Posts = shownPosts(timeline.Chunk)
	return view
}

// ownAliases is a Client whose rooms' aliases end in suffix: the contract's
// subtests use the same aliases, each on a host that holds no room, and
// here they share one server.
type ownAliases struct {
	*Client
	suffix string
}

func (o ownAliases) EnsureRoom(ctx context.Context, spec ports.ChatRoomSpec) (ports.ChatRoom, error) {
	if spec.Alias != "" {
		spec.Alias += o.suffix
	}
	return o.Client.EnsureRoom(ctx, spec)
}

// TestChatHostContractIntegration covers #254: the Matrix adapter passes the
// ChatHost contract against a real Synapse, each subtest as a bot of its
// own. People post, edit, join and hold aliases with their own tokens, and
// the rooms are read as the server's admin, not through the adapter.
func TestChatHostContractIntegration(t *testing.T) {
	t.Parallel()
	s := synapseAt(t, "THOPUS_SYNAPSE")
	contract.ChatHost(t, contract.ChatHostEnv{
		New: func(t *testing.T) contract.ChatServer {
			t.Helper()
			_, bot := s.newUser(t, "thopus")
			suffix := unique("")
			tokens := map[string]string{}
			return contract.ChatServer{
				Host:    ownAliases{s.client(t, bot), suffix},
				Refused: ownAliases{s.client(t, rand.Text()), suffix},
				Person: func(t *testing.T, name string) string {
					user, token := s.newUser(t, name)
					tokens[user] = token
					return user
				},
				Stranger: "@" + unique("ghost") + ":" + s.name,
				Join: func(t *testing.T, room, user string) {
					s.must(t, tokens[user], http.MethodPost, apiPrefix+pathOf("join", room), map[string]any{}, nil)
				},
				Post: func(t *testing.T, room, user, text, threadRoot string) string {
					more := map[string]any{}
					if threadRoot != "" {
						more["m.relates_to"] = map[string]any{keyRelType: relThread, keyEventID: threadRoot}
					}
					return s.post(t, tokens[user], room, text, more)
				},
				Amend: func(t *testing.T, room, user, message, text string) string {
					return s.post(t, tokens[user], room, "* "+text, map[string]any{
						"m.new_content": map[string]any{"msgtype": "m.text", "body": text},
						"m.relates_to":  map[string]any{keyRelType: relReplace, keyEventID: message}})
				},
				Squat: func(t *testing.T, alias string) {
					_, mallory := s.newUser(t, "mallory")
					s.createRoom(t, mallory, map[string]any{"room_alias_name": alias + suffix})
				},
				// In room version 12 nobody has the power to remove a room's
				// creator, so the bot is out of a room it made only once it
				// leaves: its own token does it, not the adapter.
				Remove: func(t *testing.T, room string) {
					s.must(t, bot, http.MethodPost, inRoom(room, "leave"), map[string]any{}, nil)
				},
				Room: s.view,
			}
		},
		// Synapse can do all of it: nothing is skipped.
		Cannot: map[string]string{},
	})
}

// invited is what an invite came to.
type invited struct {
	// status and code are what Synapse itself answers to POST
	// /rooms/{room}/invite, asked without the adapter.
	status int
	code   string
	// refused is the code of the adapter's ChatInviteRefusedError, "" when it
	// invited the person.
	refused string
	// loud says the adapter's error is not the person's.
	loud bool
}

// TestInviteCodesIntegration covers the Matrix half of #254: what a real
// Synapse answers to an invite, and what the adapter makes of it. A Synapse
// that answers otherwise after an update of its pin fails here, and the
// adapter and matrixtest follow it.
func TestInviteCodesIntegration(t *testing.T) {
	t.Parallel()
	s := synapseAt(t, "THOPUS_SYNAPSE")
	old := synapseAt(t, "THOPUS_SYNAPSE_OLD")
	bot, token := s.newUser(t, "thopus")
	c := s.client(t, token)
	room := s.createRoom(t, token, map[string]any{})
	person := func(name string) string { user, _ := s.newUser(t, name); return user }

	joined, joinedToken := s.newUser(t, "joined")
	s.must(t, token, http.MethodPost, inRoom(room, "invite"), map[string]string{"user_id": joined}, nil)
	s.must(t, joinedToken, http.MethodPost, apiPrefix+pathOf("join", room), map[string]any{}, nil)
	waiting := person("waiting")
	s.must(t, token, http.MethodPost, inRoom(room, "invite"), map[string]string{"user_id": waiting}, nil)

	nameless, namelessToken := s.newUser(t, "nameless")
	s.must(t, namelessToken, http.MethodPut, apiPrefix+pathOf("profile", nameless, "displayname"),
		map[string]string{"displayname": ""}, nil)
	deactivated, erased := person("deactivated"), person("erased")
	s.deactivate(t, deactivated, false)
	s.deactivate(t, erased, true)
	banned := person("banned")
	s.must(t, token, http.MethodPost, inRoom(room, "ban"), map[string]string{"user_id": banned}, nil)
	blocking, blockingToken := s.newUser(t, "blocking")
	s.must(t, blockingToken, http.MethodPut,
		apiPrefix+pathOf("user", blocking, "account_data", "m.invite_permission_config"),
		map[string]string{"default_action": "block"}, nil)

	// A room of someone else's: the bot is in it, without the power to
	// invite, and one it isn't in.
	_, ownerToken := s.newUser(t, "owner")
	powerless := s.createRoom(t, ownerToken, map[string]any{"invite": []string{bot},
		"power_level_content_override": map[string]any{"invite": 50}})
	s.must(t, token, http.MethodPost, apiPrefix+pathOf("join", powerless), map[string]any{}, nil)
	bannedThere := person("banned")
	s.must(t, ownerToken, http.MethodPost, inRoom(powerless, "ban"), map[string]string{"user_id": bannedThere}, nil)
	foreign := s.createRoom(t, ownerToken, map[string]any{})

	oldFriend, _ := old.newUser(t, "friend")
	room11 := s.createRoom(t, token, map[string]any{"room_version": "11"})

	const forbidden, badState, notFound = "M_FORBIDDEN", "M_BAD_STATE", "M_NOT_FOUND"
	for _, tt := range []struct {
		name, room, user string
		want             invited
	}{
		{"a person", room, person("ada"), invited{status: 200}},
		{"someone invited already", room, waiting, invited{status: 200}},
		{"someone in the room", room, joined, invited{status: 403, code: forbidden}},
		// Synapse invites whoever it is asked to: the adapter finds out from
		// the profile, and tells an account with an empty one from none.
		{"an unknown user", room, "@" + unique("ghost") + ":" + s.name, invited{status: 200, refused: notFound}},
		{"an erased account", room, erased, invited{status: 200, refused: notFound}},
		{"a person with no display name", room, nameless, invited{status: 200}},
		// Nothing tells a bot that an account is closed.
		{"a deactivated account", room, deactivated, invited{status: 200}},
		{"an unknown user of another server", room11, "@" + unique("ghost") + ":" + old.name, invited{status: 200}},
		{"not a user ID", room, "ghost", invited{status: 400, code: "M_INVALID_PARAM", refused: "M_INVALID_PARAM"}},
		// The room's ban and the bot's own 403s.
		{"a banned person", room, banned, invited{status: 403, code: badState, refused: badState}},
		{"a banned person, by a bot without the power", powerless, bannedThere,
			invited{status: 403, code: badState, refused: badState}},
		{"a person, by a bot without the power", powerless, person("bob"),
			invited{status: 403, code: forbidden, loud: true}},
		{"a person, by a bot not in the room", foreign, person("carol"),
			invited{status: 403, code: forbidden, loud: true}},
		{"a person who blocks invites", room, blocking,
			invited{status: 403, code: "M_INVITE_BLOCKED", refused: "M_INVITE_BLOCKED"}},
		{"a person whose server can't take the room's version", room, oldFriend,
			invited{status: 400, code: "M_UNSUPPORTED_ROOM_VERSION", refused: "M_UNSUPPORTED_ROOM_VERSION"}},
		{"the same person, to a room of a version it knows", room11, oldFriend, invited{status: 200}},
		// Port 1 of loopback: nobody listens.
		{"a person whose server can't be reached", room, "@ada:127.0.0.1:1",
			invited{status: 502, code: "M_UNKNOWN", refused: "M_UNKNOWN"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got invited
			// The adapter first: asked second, it would meet the raw call's
			// invite.
			err := c.Invite(t.Context(), tt.room, tt.user)
			refused, ok := errors.AsType[*ports.ChatInviteRefusedError](err)
			switch {
			case ok:
				got.refused = refused.Code
				if refused.User != tt.user {
					t.Errorf("Invite refused %q, want %q named", refused.User, tt.user)
				}
			case err != nil:
				got.loud = true
			}
			got.status, got.code = s.call(t, token, http.MethodPost, inRoom(tt.room, "invite"),
				map[string]string{"user_id": tt.user}, nil)
			t.Logf("%s: Synapse: %d %s; the adapter: %v", tt.name, got.status, got.code, err)
			if got != tt.want {
				t.Errorf("the invite came to %+v, want %+v", got, tt.want)
			}
		})
	}
}
