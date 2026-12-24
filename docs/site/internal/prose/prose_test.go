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

package prose

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestMarkdown(t *testing.T) {
	t.Parallel()
	w := &Writer{
		Files: fstest.MapFS{
			"docs/design.md":       {Data: []byte("# Design\n\n## Session client\n")},
			"dist/chart/README.md": {Data: []byte("# Chart\n")},
		},
		Dir: "dist/chart", Breaks: true,
		Names: map[string]string{"ui.port": "ui-port"},
	}
	for name, c := range map[string]struct{ text, want string }{
		"lines of a paragraph":    {"One line\nand the next.\n\nTwo.", "One line and the next.\n\nTwo."},
		"a line ended on purpose": {"First thing\nSecond thing", "First thing\\\nSecond thing"},
		"a list":                  {"Either:\n- one\n  more\n- two", "Either:\n\n- one more\n- two"},
		"names and what they are": {"Its keys:\n\n  user   who\n           it is\n  token  a secret", "Its keys:\n\n- `user`: who it is\n- `token`: a secret"},
		"YAML":                    {"Say:\n\n  a:\n    b: 1", "Say:\n\n```yaml\na:\n  b: 1\n```"},
		"a command":               {"Run\n\n    kubectl get units", "Run\n\n```sh\nkubectl get units\n```"},
		"a file":                  {"See docs/design.md.", "See [docs/design.md](/docs/design.md)."},
		"a heading of a file":     {`See docs/design.md, "Session client".`, `See [docs/design.md, "Session client"](/docs/design.md#session-client).`},
		"a heading that is gone":  {`See docs/design.md, "Gone".`, `See [docs/design.md](/docs/design.md), "Gone".`},
		"a file that is gone":     {"See docs/gone.md.", "See `docs/gone.md`."},
		"the README beside it":    {"See README.md.", "See [README.md](/dist/chart/README.md)."},
		"another repository's":    {"It writes AGENTS.md.", "It writes AGENTS.md."},
		"a name on the page":      {"Set ui.port or ui.host.", "Set [`ui.port`](#ui-port) or ui.host."},
		"a flag":                  {"the operator's --max-agents, or -v", "the operator's `--max-agents`, or -v"},
		"a dash in a word":        {"a read-only-file", "a read-only-file"},
		"a placeholder":           {"Secret <release>-ui holds <key>", "Secret `<release>-ui` holds `<key>`"},
		"an address":              {"at https://slack.com/api, or http://a.example.com", "at <https://slack.com/api>, or `http://a.example.com`"},
		"what Markdown would eat": {"a * b, [x] and a|b", `a \* b, \[x\] and a\|b`},
		"a number at the start":   {"1. of these", `1\. of these`},
		"code already":            {"run `a_b <c>`", "run `a_b <c>`"},
	} {
		if got := w.Markdown(c.text); got != c.want {
			t.Errorf("%s: Markdown(%q) =\n%q, want\n%q", name, c.text, got, c.want)
		}
	}
}

// A comment of Go's is wrapped where its author's editor did it.
func TestWrapped(t *testing.T) {
	t.Parallel()
	if got := (&Writer{}).Markdown("the owner of new repositories: on\nGitLab, a group"); strings.Contains(got, "\n") {
		t.Errorf("a wrapped line ends the line: %q", got)
	}
}

// Who uses thopus has no use for the plan or the issue behind a line.
func TestForReaders(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Alerts become bugs (docs/plans/done/alerts.md).":          "Alerts become bugs.",
		"with no model (#53, #610): a cluster":                     "with no model: a cluster",
		"Retired (#120) and ignored":                               "Retired and ignored",
		"The receiver (docs/plans/x.md,\ndecision 10): it listens": "The receiver: it listens",
		"its files\n(docs/plans/x.md, steps 6 and 7). No":          "its files.\nNo",
		"names it (docs/plans/x.md, \"The UI\").":                  "names it.",
		"across leases (mac; docs/plans/x.md, step 9).":            "across leases (mac).",
		"(so it needs no login,\n#1151): http":                     "(so it needs no login): http",
		"caches (#120, docs/architecture.md, \"Caches\"). Empty":   "caches (docs/architecture.md, \"Caches\"). Empty",
		"waits for a person (docs/design.md, \"Approval rules\").": "waits for a person (docs/design.md, \"Approval rules\").",
		"the colour (#fff) of one (or two)":                        "the colour (#fff) of one (or two)",
	} {
		if got := ForReaders(text); got != want {
			t.Errorf("ForReaders(%q) =\n%q, want\n%q", text, got, want)
		}
	}
}

func TestSentence(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"One. Two.":              "One.",
		"One\nline\n\nAnother":   "One line",
		"At v1.2 it works. Yes.": "At v1.2 it works.",
	} {
		if got := Sentence(text); got != want {
			t.Errorf("Sentence(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestCode(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"a": "`a`", "a`b": "``a`b``", "`a`": "`` `a` ``"} {
		if got := Code(text); got != want {
			t.Errorf("Code(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestID(t *testing.T) {
	t.Parallel()
	if got := ID("spec.approval[].maxPaths"); got != "spec-approval-maxpaths" {
		t.Errorf("ID = %q", got)
	}
}
