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

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const examples = "../../internal/ontology/testdata/examples/"

func TestAnswers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	wrong := write("wrong.yaml", "nodes:\n  - {id: a, plane: wy, name: A}\n")
	older := write("older.yaml", "nodes: [{id: a, plane: who, name: A}]\n")
	newer := write("newer.yaml", "nodes: [{id: a, plane: who, name: B}]\n")
	blood, deposit := examples+"blood-bank.json", examples+"deposit.back.json"

	for name, c := range map[string]struct {
		args string
		code int
		want string
	}{
		"help":         {"", 0, "onto asks an ontology a question."},
		"a sound file": {"-in " + blood + " check", 0, "Nothing is wrong with its form."},
		"a wrong file": {
			"-in " + wrong + " check", 1,
			`wrong.yaml:2: box "a": "wy" is no plane (did you mean "why"?); use one of: why, who`,
		},
		"no file": {"-in " + dir + "/none about", 2, "no such file"},
		"about": {
			"-in " + blood + " about", 0,
			"27 boxes, 61 links, 8 rules and questions, 19 facts",
		},
		"words need no file": {"words", 0, "gaps: served, measure, wanted"},
		"list a plane": {
			"-in " + blood + " list -kind build", 0,
			"p2 Inventory service [build, s2, assumed]\n",
		},
		"find":         {"-in " + blood + " find expiry passes", 0, "h7 Unit expires"},
		"find nothing": {"-in " + blood + " find zeppelin", 0, "Nothing matches."},
		"list what isn't": {
			"-in " + blood + " list -kind built", 2,
			`"built" is no kind (did you mean "build"?)`,
		},
		"get by name": {
			"-in " + blood + " get issue units", 0,
			"l52 Issue units (h6) changes Blood unit (t3) [assumed]; effect: reserved > issued\n",
		},
		"get what was seen": {"-in " + blood + " get l31", 0, "seen missing in live at "},
		"get what isn't": {
			"-in " + blood + " get issue unitts", 2,
			`did you mean "Issue units"?`,
		},
		"breaks": {
			"-in " + blood + " breaks -depth 1 Issue units", 0,
			"1 may break: Blood unit (t3), as Issue units changes Blood unit (l52)\n",
		},
		"a flag after a name": {
			"-in " + blood + " breaks Issue units -depth 1", 0,
			"1 may break: Blood unit (t3)",
		},
		"breaks nothing": {
			"-in " + older + " breaks A", 0,
			"Nothing: no link carries it on from A.",
		},
		"rests": {"-in " + deposit + " rests claim", 0, "rests on: "},
		"slice": {
			"-in " + deposit + " slice app -budget 9000", 0,
			"What Case app (app) needs, from version ",
		},
		"slice of no size": {
			"-in " + deposit + " slice app -budget 0", 2,
			"a budget of 0 holds nothing",
		},
		"gaps": {
			"-in " + blood + " gaps", 0,
			"gap: Little expired waste (g1): Nothing we do serves this goal [served]\n",
		},
		"gaps closed":         {"-in " + blood + " gaps -all", 0, "outside"},
		"gaps with reality":   {"-in " + blood + " gaps -where live", 0, "reality: "},
		"gaps nowhere":        {"-in " + blood + " gaps -where lives", 2, `did you mean "live"?`},
		"until without where": {"-in " + blood + " gaps -until 4", 2, "-until needs a -where"},
		"compare": {
			"-in " + newer + " compare " + older, 0,
			`changed box a B: name "A" > "B"`,
		},
		"compare with itself": {"-in " + newer + " compare " + newer, 0, "No difference."},
		"an unknown command": {
			"slyce x", 2,
			`"slyce" is no command; use one of: about, breaks, check`,
		},
		"an unknown flag": {
			"-in " + blood + " breaks -deep h6", 2,
			"flag provided but not defined: -deep",
		},
		"get what":             {"-in " + blood + " get", 2, "get what?"},
		"more than a question": {"-in " + blood + " check it", 2, `check takes no "it"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out, errOut strings.Builder
			code := run(strings.Fields(c.args), &out, &errOut)
			got := out.String()
			if c.code != 0 {
				if got != "" {
					t.Errorf("a failed question printed %q as an answer", got)
				}
				got = errOut.String()
			}
			if code != c.code || !strings.Contains(got, c.want) {
				t.Errorf("onto %s = %d:\n%s\nwant %d with:\n%s", c.args, code, got, c.code, c.want)
			}
		})
	}
}
