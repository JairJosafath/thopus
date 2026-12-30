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
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

// The reasons of a GitProvider's condition CredentialsValid (#981), a
// TestEnvironment's and a DeployTarget's words for the same. An adapter may
// name another for what it refuses besides the token
// (ports.CredentialRefusedError).
const (
	GitCredentialValid            = "Valid"
	GitCredentialSecretMissing    = "SecretMissing"
	GitCredentialSecretIncomplete = "SecretIncomplete"
	GitCredentialRefused          = "CredentialRefused" //nolint:gosec // a condition's reason, no credential
)

// GitCredentialMessage is what CredentialsValid says for reason: what is wrong
// with the credential in secret for the Git host at url, and what to do.
func GitCredentialMessage(reason, secret, url string) string {
	switch reason {
	case GitCredentialSecretMissing:
		return fmt.Sprintf("Secret %s is missing, so thopus can't sign in to %s. Create it with the token under the "+
			"key token.", secret, url)
	case GitCredentialSecretIncomplete:
		return fmt.Sprintf("Secret %s has no token under the key token, so thopus can't sign in to %s. Add it.",
			secret, url)
	case GitCredentialRefused:
		return fmt.Sprintf("%s refused the token in Secret %s: it is wrong, expired or revoked. Make a new token there "+
			"and put it in the Secret under the key token.", url, secret)
	}
	return fmt.Sprintf("%s takes the credential in Secret %s.", url, secret)
}

// GitCredentialUnsendable is what CredentialsValid says, with reason
// SecretIncomplete, of a token with a line break in it, as a file saved with
// one gives: no request can carry it.
func GitCredentialUnsendable(secret, url string) string {
	return fmt.Sprintf("The token in Secret %s has a line break or another control character in it, so it can't be "+
		"sent to %s. Put it in again without one.", secret, url)
}

// maxHostError bounds a host's error in a condition, an event or a log line.
const maxHostError = 300

// HostErrorText is a host's error fit for a condition, an event or a log line:
// on one line, with nothing that isn't printable, each of secrets taken out,
// and cut, with "..." where it was.
func HostErrorText(text string, secrets ...string) string {
	for _, s := range secrets {
		if s = strings.TrimSpace(s); s != "" {
			text = strings.ReplaceAll(text, s, "[redacted]")
		}
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if short := Clip(text, maxHostError); short != text {
		return short + "..."
	}
	return text
}

// HostAPIMessage is the message of a host's API error whose body is JSON with
// a message or an error field, as HostErrorText. Of a body that is anything
// else, a proxy's page say, it repeats nothing and says so.
func HostAPIMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	// A field of another type leaves the others read.
	_ = json.Unmarshal(body, &e)
	return cmp.Or(HostErrorText(e.Message), HostErrorText(e.Error), "the answer holds no API error message")
}

// ShortHostError is err reading as HostErrorText of text, for an error of a
// library that holds more of a host's answer than anyone should read. What
// errors.Is and errors.As find in err they find in it.
func ShortHostError(text string, err error) error {
	return &shortHostError{text: HostErrorText(text), err: err}
}

type shortHostError struct {
	text string
	err  error
}

func (e *shortHostError) Error() string { return e.text }

func (e *shortHostError) Unwrap() error { return e.err }
