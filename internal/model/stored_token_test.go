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

package model

import "testing"

// #1046: a token pasted in the UI goes to the address it was given for, whatever an entry names.
func TestStoredForElsewhere(t *testing.T) {
	t.Parallel()
	const id = "ui-0123456789abcdef0123"
	for _, tc := range []struct {
		name, secret, tracker string
		refused               bool
	}{
		{"a token for GitHub, to GitHub", id + ".https.443.github.com", TrackerGitHub, false},
		{"a key for Linear, to Linear", id + ".https.443.api.linear.app", TrackerLinear, false},
		{"a token for Jira, to Jira", id + ".https.443.api.atlassian.com", TrackerJira, false},
		{"a Git host's token, to GitHub", id + ".https.443.git.example.com", TrackerGitHub, true},
		{"a GitHub on another port", id + ".https.8443.github.com", TrackerGitHub, true},
		{"a GitHub without TLS", id + ".http.80.github.com", TrackerGitHub, true},
		{"a host that ends as GitHub does", id + ".https.443.github.com.example.com", TrackerGitHub, true},
		{"a key for Linear, to GitHub", id + ".https.443.api.linear.app", TrackerGitHub, true},
		{"a GitHub token, to Linear", id + ".https.443.github.com", TrackerLinear, true},
		{"a GitHub token, to Jira", id + ".https.443.github.com", TrackerJira, true},
		{"a word that goes to no address", id, TrackerGitHub, true},
		{"the chat's own server", id + ".default", TrackerGitHub, true},
		{"a tracker nobody knows", id + ".https.443.github.com", "", true},
		{"a Secret made by hand", "github-token", TrackerGitHub, false},
		{"one made by hand that starts alike", "ui-token", TrackerGitHub, false},
	} {
		if why := StoredForElsewhere(tc.secret, tc.tracker); (why != "") != tc.refused {
			t.Errorf("%s: StoredForElsewhere(%q, %q) = %q", tc.name, tc.secret, tc.tracker, why)
		}
	}
}
