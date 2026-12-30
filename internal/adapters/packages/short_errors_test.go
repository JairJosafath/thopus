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

package packages

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
	"github.com/JairJosafath/thopus/internal/ports"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"message", "error"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			hosttest.ShortErrors(t, func(m string) string { return `{"` + field + `":` + m + `}` },
				func(t *testing.T, address string) error {
					p := Publisher{Name: "registry", HTTP: http.DefaultClient, Sign: func(*http.Request, *url.URL, string) {}}
					return p.upload(t.Context(), http.MethodPut, address+"/npm/app", ports.EcosystemNpm, "application/json",
						strings.NewReader("{}"), 2, &ports.Package{Name: "app", Version: "1.0.0", File: "app-1.0.0.tgz"})
				})
		})
	}
}
