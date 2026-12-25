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
package sharedlist

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGet816(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list.yaml":
			_, _ = w.Write([]byte("templates: []\n"))
		case "/away":
			http.Redirect(w, r, "https://other.example.com/list.yaml", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	ctx := context.Background()
	if data, err := Get(ctx, server.URL+"/list.yaml"); err != nil || string(data) != "templates: []\n" {
		t.Errorf("Get = %q, %v", data, err)
	}
	for address, want := range map[string]string{
		server.URL + "/none":                "404",
		server.URL + "/away":                "redirect",
		"http://git.example.com/list.yaml":  "not an https address",
		"file:///etc/passwd":                "not an https address",
		"https://me:x@git.example.com/list": "no plain URL",
	} {
		if _, err := Get(ctx, address); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Get(%s) error = %v, want %q", address, err, want)
		}
	}
}
