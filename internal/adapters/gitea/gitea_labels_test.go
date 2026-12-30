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

package gitea

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The label entries of an issue's timeline are its label changes: body "1" is
// one put on. Every page is read, a short one too, and entries of another
// kind, of a deleted label or by a deleted user stop nothing.
func TestIssueLabelChanges(t *testing.T) {
	t.Parallel()
	pages := map[string]string{
		"1": `[{"type":"comment","body":"1","user":{"login":"ada"},"created_at":"2026-12-30T09:00:00Z"},
			{"type":"label","body":"1","user":{"login":"ada"},"label":{"name":"risk/high"},"created_at":"2026-12-30T10:00:00Z"}]`,
		"2": `[{"type":"label","body":"","user":{"login":"bot"},"label":{"name":"risk/high"},"created_at":"2026-12-30T11:00:00Z"},
			{"type":"label","body":"","user":{"login":"bot"},"label":null,"created_at":"2026-12-30T11:00:00Z"},
			{"type":"label","body":"1","user":null,"label":{"name":"kind/bug"},"created_at":"2026-12-30T12:00:00Z"}]`,
		"3": `[]`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/repos/shop/orders-api/issues/3/timeline" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(pages[r.URL.Query().Get("page")]))
	}))
	defer srv.Close()
	p, err := Client{}.Provider(ports.Config{URL: srv.URL, Owner: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	history := p.(ports.IssueLabelHistory)
	repo := ports.Repository{Owner: "shop", Name: "orders-api"}
	at := func(hour int) time.Time { return time.Date(2026, 12, 30, hour, 0, 0, 0, time.UTC) }
	want := []ports.LabelChange{{Label: "risk/high", By: "ada", At: at(10)},
		{Label: "risk/high", Removed: true, By: "bot", At: at(11)}, {Label: "kind/bug", At: at(12)}}
	if got, err := history.IssueLabelChanges(t.Context(), repo, 3); err != nil || !slices.Equal(got, want) {
		t.Errorf("IssueLabelChanges() = %+v, %v; want %+v", got, err, want)
	}
	if _, err := history.IssueLabelChanges(t.Context(), repo, 4); !errors.Is(err, ports.ErrIssueNotFound) {
		t.Errorf("IssueLabelChanges() of a missing issue = %v, want ErrIssueNotFound", err)
	}
}
