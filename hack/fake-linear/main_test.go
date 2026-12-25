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

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/linear/lineartest"
)

// TestServesTheFakeLinear: the items it was given are at /items, the key
// opens /graphql, and neither /key nor /items answers another machine.
func TestServesTheFakeLinear(t *testing.T) {
	t.Parallel()
	handler, err := newHandler("ENG", "R&D", []string{"Accept me", "Decline me"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	var items []lineartest.Shown
	if err := json.Unmarshal([]byte(get(t, srv.URL+"/items")), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Title != "Accept me" || items[0].Number != 412 || items[1].Number != 413 ||
		len(items[1].Labels) != 1 || items[1].Labels[0] != "R&D" {
		t.Fatalf("items: %+v", items)
	}

	for name, tc := range map[string]struct {
		key  string
		want int
	}{"with its key": {get(t, srv.URL+"/key"), http.StatusOK}, "without": {"", http.StatusBadRequest}} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/graphql",
			strings.NewReader(`{"operationName":"ThopusIssue","variables":{"id":"ENG-412"}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", tc.key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != tc.want {
			t.Errorf("%s: %d %s, want %d", name, res.StatusCode, body, tc.want)
		}
	}

	for _, path := range []string{"/key", "/items"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.RemoteAddr = "172.18.0.2:40000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s answers another machine: %d", path, rec.Code)
		}
	}
}

func get(t *testing.T, url string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %v", url, res.StatusCode, err)
	}
	return string(body)
}
