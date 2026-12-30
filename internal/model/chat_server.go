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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// The people of a Chat belong to its server: the same ID on another one may be
// another person (docs/plans/done/nothing-left-behind.md). The operator and
// thopus-chat each keep the server every entry was added on.

// ChatAddressKey is the key of a Chat's Secret that says which server its
// tokens are for, by address. It may be left out. While it names another server
// than the Chat is on, the tokens are sent nowhere.
const ChatAddressKey = "homeserver"

// ChatServer names the server a Chat is on: its address and, on a host that
// has all its workspaces at one address, the workspace.
func ChatServer(address, workspace string) string {
	if workspace == "" {
		return address
	}
	return address + "#" + workspace // no address has a fragment (the CRD)
}

// ChatServerKept is kept, a server recorded before, read beside address and
// workspace, the ones now. A release that didn't know the workspace recorded
// the address alone, which is taken for the workspace the Chat is on now.
func ChatServerKept(kept, address, workspace string) string {
	if kept == address {
		return ChatServer(address, workspace)
	}
	return kept
}

// ChatSecretElsewhere reports whether a Chat's Secret, whose ChatAddressKey
// holds secretFor, is for another server than address. A Secret that says
// nothing is for any.
func ChatSecretElsewhere(secretFor, address string) bool {
	secretFor = strings.TrimSpace(secretFor)
	return secretFor != "" && plainAddress(secretFor) != plainAddress(address)
}

// plainAddress is address with its scheme and host in lower case, and no slash
// at its end.
func plainAddress(address string) string {
	address = strings.TrimRight(address, "/")
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	return u.String()
}

// Entry names p's entry in a Chat's list by all it says, so a changed entry is
// a new one.
func (p ChatPerson) Entry() string {
	groups := p.Groups
	if len(groups) == 0 {
		groups = nil
	}
	b, _ := json.Marshal([]any{p.ID, p.User, groups}) // strings alone: it can't fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ChatPersonAdded is an entry of a Chat's people, by ChatPerson.Entry, and the
// ChatServer it was added on.
type ChatPersonAdded struct {
	ID, Entry, Server string
}

// ChatPeopleListed are the records of added whose entry is still among people:
// one taken out is forgotten, so that it is new when it is added again.
func ChatPeopleListed(added []ChatPersonAdded, people []ChatPerson) []ChatPersonAdded {
	listed := map[string]bool{}
	for _, p := range people {
		listed[p.Entry()] = true
	}
	var out []ChatPersonAdded
	for _, a := range added {
		if listed[a.Entry] {
			out = append(out, a)
		}
	}
	return out
}

// ChatPeopleOn records each of people on the server it was added on, and names
// those of another server than now. One with no record was added on before, the
// server the Chat was last on, or on now when that is "".
func ChatPeopleOn(added []ChatPersonAdded, people []ChatPerson, before, now string) (all []ChatPersonAdded,
	elsewhere []string) {
	if before == "" {
		before = now
	}
	on := map[string]string{}
	for _, a := range added {
		on[a.Entry] = a.Server
	}
	for _, p := range people {
		entry := p.Entry()
		server := on[entry]
		if server == "" {
			server = before
		}
		all = append(all, ChatPersonAdded{ID: p.ID, Entry: entry, Server: server})
		if server != now {
			elsewhere = append(elsewhere, p.ID)
		}
	}
	return all, elsewhere
}

// chatElsewhereMessage says that people, listed in field, were added on another
// server than the Chat is on, and what each does about it.
func chatElsewhereMessage(people []string, field string) string {
	return fmt.Sprintf("%s %s added while the Chat was on another server, so nobody invited them here: take each out "+
		"of %s, and then they add themselves again", strings.Join(people, ", "), plural(len(people), "was", "were"), field)
}
