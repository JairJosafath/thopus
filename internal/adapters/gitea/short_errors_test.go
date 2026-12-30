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
	"crypto/rand"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	hosttest.ShortErrors(t, func(m string) string { return `{"message":` + m + `}` },
		func(t *testing.T, url string) error {
			_, err := credentialHost(t, url, rand.Text()).EnsureRepository(t.Context(), "orders-api", "")
			return err
		})
}

// A runner's registration that lacks a part fails without the token it holds.
func TestAnIncompleteRegistrationKeepsItsToken(t *testing.T) {
	t.Parallel()
	if got := apiMessage([]byte(`{"runner":{"token":"` + rand.Text() + `"}}`)); got != apiMessage(nil) {
		t.Errorf("apiMessage() = %q, want nothing of the answer", got)
	}
}
