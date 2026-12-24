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
package slack

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/sitting"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The checks of the manual sitting "slack" (#254, #368). A person's
// sitting runs each TestSitting test by name, against a workspace of theirs;
// TestSittingOnTheFake runs the same checks in make test.

// sittingRoom is the sitting's client and its channel, found or made.
func sittingRoom(t *testing.T, address, token, alias string) (*Client, *sitting.Wire, string) {
	t.Helper()
	wire := sitting.NewWire(t)
	c, err := New(ports.ChatConfig{Address: address, Token: token}, WithHTTPClient(wire.Client()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	room, err := c.EnsureRoom(t.Context(), ports.ChatRoomSpec{Alias: alias, Topic: "Made by a manual sitting of thopus"})
	if err != nil {
		t.Fatalf("EnsureRoom() = %v", err)
	}
	sitting.Keep(t, "room", room.ID)
	return c, wire, room.ID
}

func TestSittingInvites(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "SLACK_TOKEN", "ROOM", "PERSON")
	c, wire, room := sittingRoom(t, DefaultAddress, env[0], env[1])
	sitInvites(t, c, wire, room, env[2])
}

func TestSittingDeactivated(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "SLACK_TOKEN", "ROOM", "DEACTIVATED")
	c, _, room := sittingRoom(t, DefaultAddress, env[0], env[1])
	sitRefused(t, c, room, env[2], "")
}

func TestSittingUpdate(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "SLACK_TOKEN", "ROOM")
	c, _, room := sittingRoom(t, DefaultAddress, env[0], env[1])
	sitUpdate(t, c, room)
}

func TestSittingUpdateOmitted(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "SLACK_TOKEN", "ROOM")
	c, _, room := sittingRoom(t, DefaultAddress, env[0], env[1])
	sitUpdateOmitted(t, c, room)
}

func TestSittingOnTheFake(t *testing.T) {
	t.Parallel()
	x := newWorkspace(t)
	ada := x.ws.NewUser("ada")
	c, wire, room := sittingRoom(t, x.ws.URL(), x.c.token, "thopus-manual-1")
	sitInvites(t, c, wire, room, ada)
	sitUpdate(t, c, room)
	sitUpdateOmitted(t, c, room)
}

// lastCode is the error code of the last answer, "" for none.
func lastCode(wire *sitting.Wire) string {
	var answer struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(wire.Last(), &answer)
	return answer.Error
}

// sitInvites brings about every answer to conversations.invite that one
// person with one workspace can.
func sitInvites(t *testing.T, c *Client, wire *sitting.Wire, room, person string) {
	t.Helper()
	ctx := t.Context()
	if err := c.Invite(ctx, room, person); err != nil {
		t.Fatalf("Invite() of %s = %v", person, err)
	}
	me, err := c.WhoAmI(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, again := range []struct{ who, user, code string }{
		{"a person who is in the channel", person, codeAlreadyInChannel}, {"the bot itself", me, codeCantInviteSelf},
	} {
		if err := c.Invite(ctx, room, again.user); err != nil {
			t.Errorf("Invite() of %s = %v, want no error: the codes Invite takes as done are wrong", again.who, err)
		}
		if got := lastCode(wire); got != again.code {
			t.Errorf("Slack answered %q for %s, want %q: slacktest's invite is wrong", got, again.who, again.code)
		}
	}
	sitRefused(t, c, room, "U0"+rand.Text()[:9], "user_not_found")
	err = c.Invite(ctx, "C0"+rand.Text()[:9], person)
	if err == nil || errors.Is(err, ports.ErrChatInviteRefused) || errCode(err) != "channel_not_found" {
		t.Errorf("Invite() to a channel that isn't there = %v, want channel_not_found, which is not the person's: "+
			"refusedInviteCodes is wrong", err)
	}
}

// sitRefused checks that Slack refuses user alone, with code unless it is "".
func sitRefused(t *testing.T, c *Client, room, user, code string) {
	t.Helper()
	err := c.Invite(t.Context(), room, user)
	refused, ok := errors.AsType[*ports.ChatInviteRefusedError](err)
	if !ok || code != "" && refused.Code != code {
		t.Errorf("Invite() of %s = %v, want them refused alone with the code %q: refusedInviteCodes lacks the code",
			user, err, code)
		return
	}
	t.Logf("%s is refused alone, with %s", user, refused.Code)
}

// sitPost posts a message with a block, reads it back, and returns its ts
// and the words of the block.
func sitPost(t *testing.T, c *Client, room string) (ts, block string) {
	t.Helper()
	block = "OLD BLOCK " + rand.Text()[:8]
	ts, err := c.Send(t.Context(), room, ports.ChatMessage{Text: "as posted", Formatted: "*" + block + "*"})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}
	if got := sitRead(t, c, room, ts); !strings.Contains(got, block) {
		t.Fatalf("the message as posted doesn't hold its block %q, so an edit would show nothing: %s", block, got)
	}
	return ts, block
}

// sitRead is message ts as conversations.history gives it.
func sitRead(t *testing.T, c *Client, room, ts string) string {
	t.Helper()
	var answer struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := c.bot(t.Context(), "conversations.history", url.Values{argChannel: {room}, argLimit: {"20"}},
		&answer); err != nil {
		t.Fatalf("conversations.history = %v", err)
	}
	for _, m := range answer.Messages {
		var stamp struct {
			TS string `json:"ts"`
		}
		if json.Unmarshal(m, &stamp) == nil && stamp.TS == ts {
			return string(m)
		}
	}
	t.Fatalf("the channel's history doesn't have the message %s", ts)
	return ""
}

// sitGone checks that message ts reads text and holds nothing of block.
func sitGone(t *testing.T, c *Client, room, ts, block, text, line string) {
	t.Helper()
	got := sitRead(t, c, room, ts)
	if strings.Contains(got, block) || !strings.Contains(got, text) {
		t.Errorf("after the edit the message is %s, want %q and nothing of %q: %s", got, text, block, line)
		return
	}
	t.Logf("the edit left nothing of the earlier blocks")
}

func sitUpdate(t *testing.T, c *Client, room string) {
	t.Helper()
	ts, block := sitPost(t, c, room)
	if _, err := c.Edit(t.Context(), room, ts, ports.ChatMessage{Text: "edited with blocks: []"}); err != nil {
		t.Fatalf("Edit() without mrkdwn = %v: Edit's blocks: [] is wrong", err)
	}
	sitGone(t, c, room, ts, block, "edited with blocks: []", "Edit's blocks: [] is wrong")
	sitting.Keep(t, "empty", ts)

	ts, block = sitPost(t, c, room)
	if _, err := c.Edit(t.Context(), room, ts, ports.ChatMessage{Text: "edited, long " + strings.Repeat("& ", 3000)}); err != nil {
		t.Fatalf("Edit() with a text of 6,000 characters = %v: maxUpdateText is wrong", err)
	}
	sitGone(t, c, room, ts, block, "edited, long", "cutText is wrong")
}

func sitUpdateOmitted(t *testing.T, c *Client, room string) {
	t.Helper()
	ts, block := sitPost(t, c, room)
	if err := c.bot(t.Context(), "chat.update", url.Values{argChannel: {room}, "ts": {ts},
		argText: {"edited with blocks left out"}}, nil); err != nil {
		t.Fatalf("chat.update without blocks = %v", err)
	}
	sitGone(t, c, room, ts, block, "edited with blocks left out", "Edit must go on sending blocks: []")
	sitting.Keep(t, "omitted", ts)
}
