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

package commands

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	text, flags := parse("usage: tool [flags]\n\nMore.\n\nFlags:\n" +
		"  -v\tsay more\n" +
		"  -image string\n    \tthe image; empty uses release 0.33.2 on ghcr.io (default \"a b\")\n" +
		"  -wait duration\n    \thow long (at most a day) (default 3h0m0s)\n" +
		"  -bare\n")
	if text != "usage: tool [flags]\n\nMore." {
		t.Errorf("the text is %q", text)
	}
	want := []option{
		{"-v", "", "say more", ""},
		{"-image", "string", "the image; empty uses the operator's own release on ghcr.io", "a b"},
		{"-wait", "duration", "how long (at most a day)", "3h0m0s"},
		{"-bare", "", "", ""},
	}
	if !slices.Equal(flags, want) {
		t.Errorf("the flags are %q, want %q", flags, want)
	}
}
