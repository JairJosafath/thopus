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

package model

import (
	"slices"
	"strings"
	"testing"
)

func TestChatServer(t *testing.T) {
	t.Parallel()
	const slack = "https://slack.com/api"
	if got := ChatServer("https://matrix.example", ""); got != "https://matrix.example" {
		t.Errorf("a server without workspaces = %q", got)
	}
	one, two := ChatServer(slack, "T1"), ChatServer(slack, "T2")
	if one == two || one == slack {
		t.Errorf("two workspaces are %q and %q, want two servers", one, two)
	}
	for _, tt := range []struct{ name, kept, want string }{
		{"recorded before workspaces were", slack, one},
		{"this workspace", one, one},
		{"another workspace", two, two},
		{"another address", "https://slack.test/api", "https://slack.test/api"},
		{"nothing", "", ""},
	} {
		if got := ChatServerKept(tt.kept, slack, "T1"); got != tt.want {
			t.Errorf("%s: ChatServerKept = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestChatSecretElsewhere(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, secretFor, address string
		want                     bool
	}{
		{"says nothing", "", "https://matrix.example", false},
		{"the same", "https://matrix.example", "https://matrix.example", false},
		{"written another way", " HTTPS://Matrix.Example/\n", "https://matrix.example", false},
		{"another server", "https://second.example", "https://matrix.example", true},
		{"another port", "https://matrix.example:8448", "https://matrix.example", true},
		{"another path", "https://matrix.example/b", "https://matrix.example/a", true},
		{"no encryption", "http://matrix.example", "https://matrix.example", true},
	} {
		if got := ChatSecretElsewhere(tt.secretFor, tt.address); got != tt.want {
			t.Errorf("%s: ChatSecretElsewhere = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Each entry belongs to the server it was added on, and one that changed is new.
func TestChatPeopleOn(t *testing.T) {
	t.Parallel()
	ada, bob := ChatPerson{ID: "@ada:x", User: "ada"}, ChatPerson{ID: "@bob:x", User: "bob", Groups: []string{"shop"}}
	people := []ChatPerson{ada, bob}
	all, elsewhere := ChatPeopleOn(nil, people, "", "one")
	if len(all) != 2 || len(elsewhere) != 0 {
		t.Fatalf("a new Chat's people = %v, %v elsewhere", all, elsewhere)
	}
	if _, elsewhere = ChatPeopleOn(all, people, "one", "two"); !slices.Equal(elsewhere, []string{ada.ID, bob.ID}) {
		t.Errorf("on another server: %v elsewhere, want both", elsewhere)
	}
	if _, elsewhere = ChatPeopleOn(nil, people, "one", "two"); !slices.Equal(elsewhere, []string{ada.ID, bob.ID}) {
		t.Errorf("with no record, on another server: %v elsewhere, want both", elsewhere)
	}

	all = ChatPeopleListed(all, []ChatPerson{bob})
	if len(all) != 1 || all[0].ID != bob.ID {
		t.Fatalf("after ada was taken out: %v", all)
	}
	if _, elsewhere = ChatPeopleOn(all, people, "two", "two"); !slices.Equal(elsewhere, []string{bob.ID}) {
		t.Errorf("ada added again on the second server: %v elsewhere, want bob alone", elsewhere)
	}
	bob.Groups = nil
	if got := ChatPeopleListed(all, []ChatPerson{bob}); len(got) != 0 {
		t.Errorf("a changed entry kept its record: %v", got)
	}
}

func TestChatElsewhereMessages(t *testing.T) {
	t.Parallel()
	c := ChatCheck{Homeserver: "https://matrix.example", Elsewhere: []string{"@ada:x"}}
	if got := ChatInvitedReason(c); got != ChatAddedElsewhere {
		t.Errorf("reason = %s, want %s", got, ChatAddedElsewhere)
	}
	if got := ChatInvitedMessage(c); !strings.HasPrefix(got, "@ada:x was added while the Chat was on another server") ||
		strings.Contains(got, "other 0") {
		t.Errorf("message = %q", got)
	}
	c.People = 2
	if got := ChatInvitedMessage(c); !strings.HasSuffix(got, "The other 2 people in spec.people are invited to every room") {
		t.Errorf("message = %q", got)
	}
	c.Refused = []ChatRefusal{{Person: "@ghost:x", Code: "M_NOT_FOUND"}}
	if got := ChatInvitedMessage(c); !strings.Contains(got, "@ghost:x (M_NOT_FOUND)") || !strings.Contains(got, "@ada:x was added") ||
		ChatInvitedReason(c) != ChatInviteRefused {
		t.Errorf("message = %q", got)
	}
	got := ChatReadyMessage(ChatSecretForAnotherServer, ChatCheck{Secret: "bot", SecretFor: "https://second.example",
		Homeserver: "https://matrix.example"})
	for _, want := range []string{"Secret bot is for https://second.example", "https://matrix.example", "sent nowhere"} {
		if !strings.Contains(got, want) {
			t.Errorf("message = %q, want %q in it", got, want)
		}
	}
}
