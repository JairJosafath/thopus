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
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A label an approval rule names goes on asking for a person once it was
// seen on the issue (docs/design.md, "Approval rules"), until a person who
// may loosen it takes it off. A Task keeps the labels that ask in a
// condition of its status, whose message PersonLabelsMessage writes and
// PersonLabelsSeen reads back.

// LabelChange is a label put on an issue, or taken off it (Removed), by the
// Git host account By.
type LabelChange struct {
	Label   string
	Removed bool
	By      string
}

// PersonLabels are the labels rules that ask for a person name, each once.
// The status/ labels are left out: the operator moves an issue through them
// itself, so a rule reads them as they are.
func PersonLabels(rules []ApprovalRule) []string {
	var out []string
	for _, r := range rules {
		if r.Require != ApprovalPerson {
			continue
		}
		for _, l := range r.Labels {
			if !strings.HasPrefix(l, "status/") && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out
}

// HeldLabels are those of asking (PersonLabels) that ask for a person of an
// issue's change: the ones on the issue, and the ones it had, by what the
// Task saw or by the host's changes, oldest first, unless the last change of
// the label is its removal by an account that mayLoosen it. A label that is
// gone with no such change, as one deleted from the repository, goes on
// asking. With no changes read, what the Task saw stands.
func HeldLabels(asking, seen, onIssue []string, changes []LabelChange, mayLoosen func(by string) bool) []string {
	var out []string
	for _, label := range asking {
		held := slices.Contains(onIssue, label)
		if !held {
			held = slices.Contains(seen, label)
			for _, c := range slices.Backward(changes) {
				if c.Label == label {
					held = !c.Removed || !mayLoosen(c.By)
					break
				}
			}
		}
		if held {
			out = append(out, label)
		}
	}
	return out
}

// AppAccount reports whether login is a bot by how its Git host names it: a
// GitHub App's (name[bot]), or a GitLab project's or group's access token's
// (project_12_bot_ab, group_7_bot_ab). It is no person's.
func AppAccount(login string) bool { return appAccount.MatchString(strings.ToLower(login)) }

var appAccount = regexp.MustCompile(`\[bot\]$|^(project|group)_\d+_bot(_|\d*$)`)

// DeletedAccount reports whether login is how a Git host shows an account that
// is gone: ghost, in any case and with a number where that name was taken, or
// no name. Whose it was can't be told, so what it did is no person's.
func DeletedAccount(login string) bool { return deletedAccount.MatchString(strings.ToLower(login)) }

var deletedAccount = regexp.MustCompile(`^(ghost\d*)?$`)

// personLabelsPrefix starts PersonLabelsMessage.
const personLabelsPrefix = "The Crew's approval rules ask for a person for these labels, seen on the issue: "

// PersonLabelsMessage says which labels ask for a person of a Task's change.
func PersonLabelsMessage(labels []string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = strconv.Quote(l)
	}
	return personLabelsPrefix + strings.Join(quoted, ", ")
}

// quotedLabel is one label in PersonLabelsMessage.
var quotedLabel = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// PersonLabelsSeen are the labels a PersonLabelsMessage names; none for
// another message.
func PersonLabelsSeen(message string) []string {
	list, ok := strings.CutPrefix(message, personLabelsPrefix)
	if !ok {
		return nil
	}
	var out []string
	for _, q := range quotedLabel.FindAllString(list, -1) {
		if l, err := strconv.Unquote(q); err == nil {
			out = append(out, l)
		}
	}
	return out
}

// HeldLabelsKey names a set of held labels, to go after an ApprovalRulesKey:
// an answer of the rules is of the labels too, so it is asked again when
// they change. "" for none.
func HeldLabelsKey(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	h := sha256.New()
	for _, l := range slices.Sorted(slices.Values(labels)) {
		h.Write([]byte(strconv.Quote(l)))
	}
	return "+" + hex.EncodeToString(h.Sum(nil))[:16]
}
