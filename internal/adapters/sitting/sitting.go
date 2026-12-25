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
// Package sitting is what the tests a manual sitting starts have in common
// (hack/manual, #361): a person's sitting runs one by name, with a
// credential in the environment, so that the adapter itself calls the real
// host. Without that environment such a test skips. The same checks run
// against the adapters' fakes in make test.
package sitting

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// prefix starts the name of every variable a sitting hands to a test.
const prefix = "THOPUS_SITTING_"

// maxShown is the most characters of an answer that are logged.
const maxShown = 1500

// Env is the values of THOPUS_SITTING_<name> for each of names. t skips
// without the first, the credential, and fails without another.
func Env(t *testing.T, names ...string) []string {
	t.Helper()
	values := make([]string, 0, len(names))
	for i, name := range names {
		v := os.Getenv(prefix + name)
		if v == "" && i == 0 {
			t.Skip(prefix + name + " is not set: a sitting of hack/manual runs this test, for a person")
		}
		if v == "" {
			t.Fatal(prefix + name + " is not set")
		}
		values = append(values, v)
	}
	return values
}

// Keep hands value to the sitting's script, which reads the line KEEP name=value.
func Keep(t *testing.T, name, value string) {
	t.Helper()
	t.Logf("KEEP %s=%s", name, value)
}

// Wire is a transport that logs each answer as the host gave it, for the
// evidence. It logs no header, so no credential, and no e-mail address.
type Wire struct {
	t    *testing.T
	mu   sync.Mutex
	last []byte
}

// NewWire is a Wire that logs to t.
func NewWire(t *testing.T) *Wire { return &Wire{t: t} }

// Client is an HTTP client over w.
func (w *Wire) Client() *http.Client { return &http.Client{Transport: w, Timeout: time.Minute} }

var email = regexp.MustCompile(`"emailAddress":\s*"[^"]*"`)

// RoundTrip makes the call and logs its answer.
func (w *Wire) RoundTrip(r *http.Request) (*http.Response, error) {
	var asked struct {
		OperationName string `json:"operationName"`
	}
	if r.GetBody != nil {
		if body, err := r.GetBody(); err == nil {
			_ = json.NewDecoder(body).Decode(&asked)
			_ = body.Close()
		}
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		w.t.Logf("%s %s: %v", r.Method, r.URL.Path, err)
		return nil, err
	}
	data, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	w.mu.Lock()
	w.last = data
	w.mu.Unlock()
	shown := []rune(strings.Join(strings.Fields(email.ReplaceAllString(string(data), `"emailAddress":""`)), " "))
	switch {
	case strings.HasSuffix(r.URL.Path, "/myself"):
		shown = []rune("(the account, left out)")
	case len(shown) > maxShown:
		shown = append(shown[:maxShown], '…')
	}
	w.t.Logf("%s %s %s\n  answered %d %s", r.Method, r.URL.Path, asked.OperationName, resp.StatusCode, string(shown))
	return resp, nil
}

// Last is the body of the last answer.
func (w *Wire) Last() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// WantReason fails t unless err is a tracker's failure with one of reasons.
// line says what is wrong if it isn't.
func WantReason(t *testing.T, what string, err error, line string, reasons ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s worked, want a failure with the reason %q: %s", what, reasons, line)
		return
	}
	if got := ports.IssuesReason(err); !slices.Contains(reasons, got) {
		t.Errorf("%s failed with the reason %s, want %q: %s (%v)", what, got, reasons, line, err)
		return
	}
	t.Logf("%s: %s", what, ports.IssuesReason(err))
}

// Items are the numbers of the items a sitting filed, each with the label.
type Items struct {
	// Open stays open, Deleted is deleted, and the other two are for
	// Requests to close.
	Open, Deleted, Complete, Decline int
}

// Requests checks what the Problem asks of a tracker, from the list to the
// close (#370's half that needs no cluster): the open item is listed, a
// deleted one is no request, and one that is closed isn't any more. A list
// may lag, so it is read until it has the item, for at most within.
func Requests(t *testing.T, tr ports.IssueTracker, items Items, within time.Duration) {
	t.Helper()
	ctx := context.Background()
	reader, ok := tr.(ports.IssueReader)
	if !ok {
		t.Fatal("the tracker is no ports.IssueReader")
	}
	for end := time.Now().Add(within); ; time.Sleep(5 * time.Second) {
		list, err := tr.ListOpenIssues(ctx, "")
		if err != nil {
			t.Fatalf("ListOpenIssues() = %v", err)
		}
		listed := func(n int) bool {
			return slices.ContainsFunc(list.Issues, func(i ports.TrackerIssue) bool { return i.Number == n })
		}
		if listed(items.Open) {
			t.Logf("the list has item %d", items.Open)
			break
		}
		if time.Now().After(end) {
			t.Errorf("the list doesn't have item %d, which is open and has the label: the filter of ListOpenIssues "+
				"is wrong, by its label first", items.Open)
			break
		}
	}
	isOpen := func(what string, n int, want bool, line string) {
		if got, err := reader.IssueOpen(ctx, n); err != nil || got != want {
			t.Errorf("IssueOpen() of %s = %v, %v, want %v: %s", what, got, err, want, line)
			return
		}
		t.Logf("IssueOpen() of %s = %v", what, want)
	}
	isOpen("the open item", items.Open, true, "IssueOpen reads the label or the state wrong")
	isOpen("the deleted item", items.Deleted, false, "IssueOpen takes a deleted item for a request")
	for _, c := range []struct {
		number int
		reason ports.CloseReason
	}{{items.Complete, ports.CloseCompleted}, {items.Decline, ports.CloseNotPlanned}} {
		if err := tr.CloseIssue(ctx, c.number, c.reason); err != nil {
			t.Errorf("CloseIssue(%s) = %v: the state or the transition it picks is wrong", c.reason, err)
			continue
		}
		isOpen("the item closed as "+string(c.reason), c.number, false, "the types or the category of a closed state are wrong")
	}
}

// Marker checks that a comment as the Problem posts it on a tracker comes
// back with its markers, by which it is found again (#227). Without them the
// Problem answers a request twice.
func Marker(t *testing.T, tr ports.IssueTracker, number int) {
	t.Helper()
	ctx := context.Background()
	// A Problem and a round of this run's own: the comments of an earlier
	// one don't count.
	problem, round := "thopus-manual", 1+rand.IntN(1<<30) //nolint:gosec // a name, no secret
	roundMarker := model.RequestRoundMarker(problem, round)
	body := model.MarkersLast(model.PlannedComment(problem, []model.PlannedIssue{{Title: "Add a dark theme",
		URL: "https://example.com/1"}}, "v0.3.0") + roundMarker + "\n")
	said, err := tr.Comment(ctx, number, body)
	if err != nil {
		t.Fatalf("Comment() = %v", err)
	}
	found, err := tr.FindComment(ctx, number, roundMarker)
	switch {
	case err != nil:
		t.Fatalf("FindComment() = %v", err)
	case found == nil:
		t.Fatalf("FindComment() finds no comment with %q: the host changed the marker, so the Problem would answer "+
			"twice. The marker needs a form that this host keeps (model.MarkersLast)", roundMarker)
	case found.ID != said.ID:
		t.Errorf("FindComment() = comment %s, want %s", found.ID, said.ID)
	}
	if !strings.Contains(found.Body, model.RequestMarker(problem, model.CommentPlanned)) {
		t.Errorf("the comment came back without its first marker: %q", found.Body)
	}
	if strings.TrimSpace(found.Body) != strings.TrimSpace(body) {
		t.Logf("the text around the markers came back changed, which harms nothing:\n%q\nwas\n%q", found.Body, body)
	}
	t.Log("the markers came back as they were written")
}
