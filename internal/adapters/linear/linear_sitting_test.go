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
package linear

import (
	"context"
	"crypto/rand"
	"strconv"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/linear/lineartest"
	"github.com/JairJosafath/thopus/internal/adapters/sitting"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Linear checks of the sitting hack/manual/trackers.sh (#227, #370). A
// person's sitting runs each TestSitting test by name, against a workspace
// of theirs; TestSittingOnTheFake runs the same checks in make test.

// noItem is a number no item of a new team has.
const noItem = 999999

// sat is the tracker of team and label with key, its answers logged.
func sat(t *testing.T, address, key, team, label string) ports.IssueTracker {
	t.Helper()
	tr, err := Client{HTTP: sitting.NewWire(t).Client()}.Issues(Config{Team: team, Label: label, Token: key, APIURL: address})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSittingErrors(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "LINEAR_KEY", "TEAM", "LABEL")
	sitErrors(t, "", env[0], env[1], env[2])
}

func TestSittingRequests(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "LINEAR_KEY", "TEAM", "LABEL", "OPEN", "DELETED", "COMPLETE", "DECLINE")
	sitting.Requests(t, sat(t, "", env[0], env[1], env[2]), sitting.Items{Open: atoi(t, env[3]), Deleted: atoi(t, env[4]),
		Complete: atoi(t, env[5]), Decline: atoi(t, env[6])}, time.Minute)
}

func TestSittingMarker(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "LINEAR_KEY", "TEAM", "LABEL", "OPEN")
	sitting.Marker(t, sat(t, "", env[0], env[1], env[2]), atoi(t, env[3]))
}

func TestSittingMoved(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "LINEAR_KEY", "TEAM", "LABEL", "MOVED")
	sitMoved(t, sat(t, "", env[0], env[1], env[2]), atoi(t, env[3]))
}

func TestSittingRestricted(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "RESTRICTED_KEY", "TEAM", "LABEL", "OTHER_TEAM", "OTHER")
	sitHidden(t, "", env[0], env[1], env[2])
	_, err := sat(t, "", env[0], env[3], env[2]).Comment(context.Background(), atoi(t, env[4]), "no")
	sitting.WantReason(t, "a comment with a key that may only read", err,
		"failure doesn't know what Linear says of a permission", ports.ReasonTokenLacksIssues)
}

func TestSittingRenamed(t *testing.T) {
	t.Parallel()
	env := sitting.Env(t, "LINEAR_KEY", "TEAM", "LABEL", "OLD_TEAM", "OPEN")
	open := atoi(t, env[4])
	old := sat(t, "", env[0], env[3], env[2])
	_, err := old.ListOpenIssues(context.Background(), "")
	sitting.WantReason(t, "the list of a team by the key it had", err,
		"teamField finds a team by its old key, so openPages must compare the key", ports.ReasonTrackerNotFound)
	_, err = old.Comment(context.Background(), open, "no")
	sitting.WantReason(t, "a comment on an item by the key it had", err, "own is wrong", ports.ReasonIssueNotFound)
	if is, err := sat(t, "", env[0], env[1], env[2]).(ports.IssueReader).IssueOpen(context.Background(), open); err != nil || !is {
		t.Errorf("IssueOpen() by the new key = %v, %v, want true", is, err)
	}
}

func TestSittingOnTheFake(t *testing.T) {
	t.Parallel()
	s := lineartest.New(t)
	s.Team(testTeam)
	s.Team("OPS")
	key := s.Account(testAccount)
	const label = "thopus-manual R&D"
	file := func() int {
		return s.File(lineartest.Item{Team: testTeam, Title: "thopus-manual", Labels: []string{label}})
	}
	items := sitting.Items{Open: file(), Deleted: file(), Complete: file(), Decline: file()}
	s.Trash(testTeam, items.Deleted)
	moved := file()
	s.Skip("OPS", 100)
	s.Move(testTeam, moved, "OPS")
	tr := sat(t, s.URL(), key, testTeam, label)
	sitErrors(t, s.URL(), key, testTeam, label)
	sitting.Requests(t, tr, items, 0)
	sitting.Marker(t, tr, items.Open)
	sitMoved(t, tr, moved)
	sitHidden(t, s.URL(), s.Restricted("limited"), testTeam, label)
}

// sitErrors checks what Linear answers to a key it doesn't know, for a team
// that isn't there and for an item that isn't.
func sitErrors(t *testing.T, address, key, team, label string) {
	t.Helper()
	ctx := context.Background()
	_, err := sat(t, address, "lin_api_"+rand.Text(), team, label).ListOpenIssues(ctx, "")
	sitting.WantReason(t, "a list with a wrong key", err, "failure's AUTHENTICATION_ERROR is wrong", ports.ReasonUnauthorized)
	_, err = sat(t, address, key, "QX"+rand.Text()[:4], label).ListOpenIssues(ctx, "")
	sitting.WantReason(t, "the list of a team that isn't there", err, "openPages is wrong", ports.ReasonTrackerNotFound)
	tr := sat(t, address, key, team, label)
	_, err = tr.Comment(ctx, noItem, "no")
	sitting.WantReason(t, "a comment on an item that isn't there", err, "failure's \"not found\" is wrong", ports.ReasonIssueNotFound)
	if is, err := tr.(ports.IssueReader).IssueOpen(ctx, noItem); err != nil || is {
		t.Errorf("IssueOpen() of an item that isn't there = %v, %v, want false", is, err)
	}
}

// sitMoved checks that the adapter leaves an item alone that is another
// team's now, whether or not Linear still finds it by its old key.
func sitMoved(t *testing.T, tr ports.IssueTracker, moved int) {
	t.Helper()
	if is, err := tr.(ports.IssueReader).IssueOpen(context.Background(), moved); err != nil || is {
		t.Errorf("IssueOpen() of an item that moved = %v, %v, want false: own is wrong", is, err)
	}
	_, err := tr.Comment(context.Background(), moved, "no")
	sitting.WantReason(t, "a comment on an item that moved", err, "own is wrong", ports.ReasonIssueNotFound)
}

// sitHidden checks a key that may not see the team. Which of the two
// reasons it is says whether lineartest's Restricted is right.
func sitHidden(t *testing.T, address, key, team, label string) {
	t.Helper()
	_, err := sat(t, address, key, team, label).ListOpenIssues(context.Background(), "")
	sitting.WantReason(t, "the list of a team the key may not see", err, "failure or openPages is wrong",
		ports.ReasonTokenLacksIssues, ports.ReasonTrackerNotFound)
	if ports.IssuesReason(err) == ports.ReasonTrackerNotFound {
		t.Log("Linear lists no such team, where lineartest's Restricted answers FORBIDDEN: change the fake (#227)")
	}
}
