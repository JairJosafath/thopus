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
package jira

import (
	"context"
	"crypto/rand"
	"strconv"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/jira/jiratest"
	"github.com/JairJosafath/thopus/internal/adapters/sitting"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Jira checks of the sitting hack/manual/trackers.sh (#227, #370). A
// person's sitting runs each TestSitting test by name, against a site of
// theirs; TestSittingOnTheFake runs the same checks in make test.

// noItem is a number no item of a new project has.
const noItem = 999999

// sat is the tracker of cfg, its answers logged.
func sat(t *testing.T, cfg Config) ports.IssueTracker {
	t.Helper()
	tr, err := Client{HTTP: sitting.NewWire(t).Client()}.Issues(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// satEnv is the Config the sitting names, and the numbers of its items.
func satEnv(t *testing.T, token string, numbers ...string) (Config, []int) {
	t.Helper()
	env := sitting.Env(t, append([]string{token, "SITE", "CLOUD_ID", "PROJECT", "LABEL", "EMAIL"}, numbers...)...)
	items := make([]int, 0, len(numbers))
	for _, s := range env[6:] {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, n)
	}
	return Config{Token: env[0], Site: env[1], CloudID: env[2], Project: env[3], Label: env[4], Email: env[5]}, items
}

func TestSittingErrors(t *testing.T) {
	t.Parallel()
	cfg, _ := satEnv(t, "JIRA_TOKEN")
	sitErrors(t, cfg)
}

func TestSittingRequests(t *testing.T) {
	t.Parallel()
	cfg, n := satEnv(t, "JIRA_TOKEN", "OPEN", "DELETED", "COMPLETE", "DECLINE")
	sitting.Requests(t, sat(t, cfg), sitting.Items{Open: n[0], Deleted: n[1], Complete: n[2], Decline: n[3]}, 3*time.Minute)
}

func TestSittingMarker(t *testing.T) {
	t.Parallel()
	cfg, n := satEnv(t, "JIRA_TOKEN", "OPEN")
	sitting.Marker(t, sat(t, cfg), n[0])
}

func TestSittingScopes(t *testing.T) {
	t.Parallel()
	cfg, n := satEnv(t, "JIRA_READ_TOKEN", "OPEN")
	sitScopes(t, cfg, n[0])
}

func TestSittingOnTheFake(t *testing.T) {
	t.Parallel()
	s := jiratest.New(t)
	s.Project(testProject)
	const label = "thopus-manual-R&D"
	config := func(c jiratest.Credentials) Config {
		return Config{Site: "https://acme.atlassian.net", CloudID: s.CloudID(), Project: testProject, Label: label,
			Email: c.Email, Token: c.Token, Address: s.URL()}
	}
	file := func() int {
		return s.File(jiratest.Item{Project: testProject, Title: "thopus-manual", Labels: []string{label}})
	}
	cfg := config(s.Account("bot"))
	items := sitting.Items{Open: file(), Deleted: noItem, Complete: file(), Decline: file()}
	sitErrors(t, cfg)
	sitting.Requests(t, sat(t, cfg), items, 0)
	sitting.Marker(t, sat(t, cfg), items.Open)
	sitScopes(t, config(s.Restricted("reader", ScopeRead)), items.Open)
}

// sitErrors checks what Jira answers to a token it doesn't know, for a
// project that isn't there and for an item that isn't.
func sitErrors(t *testing.T, cfg Config) {
	t.Helper()
	ctx := context.Background()
	wrong, elsewhere := cfg, cfg
	wrong.Token, elsewhere.Project = rand.Text(), "QX"+rand.Text()[:6]
	_, err := sat(t, wrong).ListOpenIssues(ctx, "")
	sitting.WantReason(t, "a list with a wrong token", err, "failure's 401 is wrong", ports.ReasonUnauthorized)
	_, err = sat(t, elsewhere).ListOpenIssues(ctx, "")
	sitting.WantReason(t, "the list of a project that isn't there", err,
		"failure's \"does not exist for the field 'project'\" is wrong", ports.ReasonTrackerNotFound)
	tr := sat(t, cfg)
	_, err = tr.Comment(ctx, noItem, "no")
	sitting.WantReason(t, "a comment on an item that isn't there", err, "failure's 404 is wrong", ports.ReasonIssueNotFound)
	if is, err := tr.(ports.IssueReader).IssueOpen(ctx, noItem); err != nil || is {
		t.Errorf("IssueOpen() of an item that isn't there = %v, %v, want false", is, err)
	}
}

// sitScopes checks a token that may read and not write.
func sitScopes(t *testing.T, cfg Config, open int) {
	t.Helper()
	_, err := sat(t, cfg).Comment(context.Background(), open, "no")
	sitting.WantReason(t, "a comment with a token that lacks "+ScopeWrite, err,
		"failure's 401 that says \"scope\" is wrong", ports.ReasonTokenLacksIssues)
}
