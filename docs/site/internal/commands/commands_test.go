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
	"strings"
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

// What a reader looks up comes first, in tables.
func TestScript(t *testing.T) {
	t.Parallel()
	got := command{example: "A=1 bash x.sh"}.script("One command (docs/x.md).\n\n" +
		"  tools/x.sh          bring it up\n  tools/x.sh --down   take it away\n  tools/x.sh --open it   show it\n\nIt gets kind\nat the versions below.\n\n" +
		"  MY_HOME  where it goes (default ~/.x)\n" +
		"  MY_WAIT  how long (default\n           20, and 45 with a key)\n  U_A, U_B  a user\n           and a token\n")
	want := "\n## Options\n\n| Command | What it does |\n| --- | --- |\n" +
		"| `bash x.sh` | bring it up |\n| `bash x.sh --down` | take it away |\n| `bash x.sh --open it` | show it |\n" +
		"\n## Variables\n\nSet one before the command, as in `A=1 bash x.sh`.\n\n| Variable | What it is | Default |\n| --- | --- | --- |\n" +
		"| `MY_HOME` | where it goes | `~/.x` |\n| `MY_WAIT` | how long | 20, and 45 with a key |\n| `U_A`, `U_B` | a user and a token |  |\n" +
		"\n## What it does\n\nOne command (`docs/x.md`).\n\nIt gets kind at the versions that the script names.\n"
	if got != want {
		t.Errorf("the page is\n%s\nwant\n%s", strings.ReplaceAll(got, "\n", "$\n"), strings.ReplaceAll(want, "\n", "$\n"))
	}
}
