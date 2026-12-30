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

package gitlab

import (
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	bodies := map[string]func(string) string{
		"a message": func(m string) string { return `{"message":` + m + `}` },
		"a list":    func(m string) string { return `{"message":[` + m + `]}` },
		"an error":  func(m string) string { return `{"error":` + m + `}` },
	}
	for name, body := range bodies {
		t.Run("the Git host, "+name, func(t *testing.T) {
			t.Parallel()
			hosttest.ShortErrors(t, body, func(t *testing.T, url string) error {
				_, err := credentialHost(t, url, rand.Text()).EnsureRepository(t.Context(), "orders-api", "")
				return err
			})
		})
		t.Run("the release target, "+name, func(t *testing.T) {
			t.Parallel()
			hosttest.ShortErrors(t, body, func(t *testing.T, url string) error {
				p, err := Client{}.GitLab(GitLabConfig{URL: url, Project: "acme/app", Token: rand.Text()})
				if err != nil {
					t.Fatal(err)
				}
				_, err = p.PackageFiles(t.Context(), "app", "v1.0.0")
				return err
			})
		})
	}
}

// A message that is neither text nor texts is not repeated.
func TestGitLabMessageOfAnotherShape(t *testing.T) {
	t.Parallel()
	got := gitlabMessage(&http.Response{StatusCode: http.StatusBadRequest}, []byte(`{"message":[{"a":1}]}`))
	if got != "Bad Request" {
		t.Errorf("gitlabMessage() = %q, want the status alone", got)
	}
}
