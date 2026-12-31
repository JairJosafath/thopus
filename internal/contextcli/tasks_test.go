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

package contextcli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The planner cuts from the context as its plan leaves it (#813).
func TestTasksOfAPlan813(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folder, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = folder.Close() })
	write := func(name, text string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(command string, args ...string) string {
		text, err := CLI{Program: "thopus-agent", Root: folder}.tasks("context", []ontology.Unit(nil), command, args,
			io.Discard)
		if err != nil {
			return "error: " + err.Error()
		}
		return text
	}
	if got := run("tasks"); !strings.Contains(got, "error: ") {
		t.Errorf("with nothing there: %s", got)
	}
	write("plan/context/note.md", "---\nkind: Note\nname: note\n---\nText.\n")
	const nothing = "Nothing to cut: no file says core: action with a link \"performed by\" to a Unit. " +
		"Write the issues from the idea.\n"
	if got := run("tasks"); got != nothing {
		t.Errorf("a small idea: %s", got)
	}
	write("context/bake.md", "---\nkind: Step\ncore: action\nname: bake\ntrigger: dawn\n"+
		"links: [{to: oven, as: performed by}, {to: loaf, as: changes}]\n---\n")
	write("context/loaf.md", "---\nkind: Thing\ncore: thing\nname: loaf\nlinks: [{to: oven, as: kept by}]\n---\n")
	write("plan/context/sell.md", "---\nkind: Step\ncore: action\nname: sell\ntrigger: a customer\n"+
		"links: [{to: till, as: performed by}, {to: loaf, as: reads}]\n---\n")
	write("plan/context/fresh.md", "---\nkind: Rule\ncore: rule\nname: fresh\nabout: [sell]\n"+
		"ok: Baked today.\nno: Baked yesterday.\n---\nOnly today's bread is sold.\n")
	const cut = "One way to cut the work. Join, split and name them as one sitting of work each.\n" +
		"1. oven, about: [bake, loaf]\n2. till, about: [sell], after 1\n"
	if got := run("tasks"); got != cut {
		t.Errorf("got\n%s\nwant\n%s", got, cut)
	}
	write("plan/issues/01-oven.md", "---\ntitle: Bake\nabout: [bake]\ncheck: x\n---\nBake.\n")
	if got, want := run("tasks"), cut+"No issue in plan/issues is about: fresh, sell\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	const rule = "- **fresh**: Only today's bread is sold.\n  - Right: Baked today.\n  - Wrong: Baked yesterday.\n"
	if got := run("task", "till", "sell"); !strings.Contains(got, rule) {
		t.Errorf("task: %s", got)
	}
	for _, args := range [][]string{{"till"}, {"till", "sel"}} {
		if got := run("task", args...); !strings.HasPrefix(got, "error: ") {
			t.Errorf("task %v: %s", args, got)
		}
	}
}
