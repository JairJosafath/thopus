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
	"crypto/rand"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	hosttest.ShortErrors(t, func(m string) string { return `{"errorMessages":[` + m + `]}` },
		func(t *testing.T, url string) error {
			tr, err := Client{}.Issues(Config{Site: "https://acme.example", CloudID: "a1", Project: "SHOP",
				Label: testLabel, Email: "ada@example.com", Token: rand.Text(), Address: url})
			if err != nil {
				t.Fatal(err)
			}
			_, err = tr.ListOpenIssues(t.Context(), "")
			return err
		})
}
