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

package releases

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

func TestPages(t *testing.T) {
	t.Parallel()
	for ref, c := range map[string]struct {
		files fstest.MapFS
		has   string
		lacks string
	}{
		"main":    {fstest.MapFS{upgrade: {}}, "](/" + upgrade + ")", "/tag/"},
		"v0.33.2": {nil, "[v0.33.2](" + notes + "/tag/v0.33.2)", upgrade}, // from before the guide
	} {
		pages, err := Generator{}.Pages(generate.Version{Ref: ref, Files: c.files})
		if err != nil || len(pages) != 1 {
			t.Fatalf("%s: %d pages, %v", ref, len(pages), err)
		}
		body := pages[0].Body
		if !strings.Contains(body, "("+notes+")") || !strings.Contains(body, c.has) || strings.Contains(body, c.lacks) {
			t.Errorf("the page of %s is\n%s", ref, body)
		}
	}
}
