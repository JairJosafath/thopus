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

package github

import (
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
	"github.com/JairJosafath/thopus/internal/ports"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	message := func(m string) string { return `{"message":` + m + `}` }
	t.Run("the Git host", func(t *testing.T) {
		t.Parallel()
		hosttest.ShortErrors(t, message, func(t *testing.T, url string) error {
			_, err := credentialHost(t, url, rand.Text()).EnsureRepository(t.Context(), "orders-api", "")
			return err
		})
	})
	t.Run("the release target", func(t *testing.T) {
		t.Parallel()
		hosttest.ShortErrors(t, message, func(t *testing.T, url string) error {
			target, err := Client{}.GitHubReleases(ports.GitHubConfig{APIURL: url, Repository: "acme/app", Token: rand.Text()})
			if err != nil {
				t.Fatal(err)
			}
			_, err = target.Repository(t.Context())
			return err
		})
	})
}

// GitHub's errors are objects, or strings, as a ruleset's are.
func TestFailedSaysEachError(t *testing.T) {
	t.Parallel()
	err := failed("adding a ruleset", http.StatusUnprocessableEntity,
		[]byte(`{"message":"Validation Failed","errors":["Name must be unique",{"code":"custom","message":"no such branch"}]}`))
	if want := "github: adding a ruleset failed (HTTP 422): Validation Failed: Name must be unique: no such branch"; err.Error() != want {
		t.Errorf("failed() = %q, want %q", err, want)
	}
}
