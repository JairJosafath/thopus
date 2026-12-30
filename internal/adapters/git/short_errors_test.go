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

package git

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// What a host answers a failed call with stays out of the error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	hosttest.ShortErrors(t, nil, func(t *testing.T, url string) error {
		_, err := History(t.Context(), url+"/acme/app.git", nil, 5)
		return err
	})
	hosttest.ShortErrors(t, nil, func(t *testing.T, url string) error {
		_, _, err := ReadFiles(t.Context(), url+"/acme/app.git", nil, "main", []string{"README.md"})
		return err
	})
}

// A missing repository's page stays out too, and the error is still that.
func TestAMissingRepositorysErrorIsShort(t *testing.T) {
	t.Parallel()
	line := rand.Text()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "<html>\n"+line, http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	_, err := PinnedCommit(t.Context(), srv.URL+"/acme/app.git", "v1.0.0", nil)
	if !errors.Is(err, transport.ErrRepositoryNotFound) || strings.Contains(err.Error(), line) ||
		strings.Contains(err.Error(), "\n") {
		t.Errorf("PinnedCommit() = %q, want a short error that is go-git's", err)
	}
}
