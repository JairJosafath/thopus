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

import (
	"crypto/rand"
	"strings"
	"testing"
)

// #981: each reason says which Secret and host, and what to do.
func TestGitCredentialMessage981(t *testing.T) {
	t.Parallel()
	for reason, does := range map[string]string{
		GitCredentialValid:            "takes the credential",
		GitCredentialSecretMissing:    "Create it",
		GitCredentialSecretIncomplete: "Add it",
		GitCredentialRefused:          "Make a new token",
	} {
		got := GitCredentialMessage(reason, "git-credentials", "https://git.example")
		for _, want := range []string{does, "git-credentials", "https://git.example"} {
			if !strings.Contains(got, want) {
				t.Errorf("GitCredentialMessage(%s) = %q, want %q in it", reason, got, want)
			}
		}
	}
}

// #981: a log line holds neither the token nor what the host sent as it came.
func TestHostErrorText981(t *testing.T) {
	t.Parallel()
	token := rand.Text()
	got := HostErrorText("HTTP 500:\n\x1b[31mno "+token+"\r\n"+strings.Repeat("x", 1000), token+"\n", "")
	if !strings.HasPrefix(got, "HTTP 500: [31mno [redacted] xxx") || strings.Contains(got, token) ||
		len([]rune(got)) > maxHostError+3 {
		t.Errorf("HostErrorText() = %q", got)
	}
}
