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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheProgramIsNamed says that a text names the program that prints it and
// no other, and is the same but for that (#962).
func TestTheProgramIsNamed(t *testing.T) {
	t.Parallel()
	dir := writeContext(t, map[string]string{
		"sold.md":  bakery["sold.md"],
		"baker.md": "---\n{kind: Role, core: acter, name: baker}\n---\n",
	})
	sound := writeContext(t, map[string]string{"sold.md": bakery["sold.md"]})
	for _, args := range []string{
		"-h", "-deep", "-in " + sound + " gaps -deep", "-in " + dir + " gaps", "-in " + sound + " check",
	} {
		say := func(program string) string {
			var out, errOut strings.Builder
			CLI{Program: program}.Main(strings.Fields(args), &out, &errOut)
			return out.String() + errOut.String()
		}
		got, inside := say("thopus"), say("thopus-agent")
		if !strings.Contains(got, "thopus context") || strings.Contains(got, "thopus-agent") {
			t.Errorf("%s doesn't name thopus alone:\n%s", args, got)
		}
		if want := strings.ReplaceAll(inside, "thopus-agent", "thopus"); got != want {
			t.Errorf("%s differs in more than the name:\n%s\nwant\n%s", args, got, want)
		}
	}
}

// round writes a clone of a planning repository, in a folder whose name holds
// what a pattern would read, and returns it.
func round(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "plan [webshop]")
	for name, text := range map[string]string{
		"context/sell-loaf.md": bakery["sell-loaf.md"],
		"context/sold.md":      bakery["sold.md"],
		"context/loaf.md":      "---\n{kind: Thing, core: thing, name: loaf}\n---\n",
		"older/sold.md":        bakery["sold.md"],
		"seen/till.yaml": "- {about: sell-loaf/changes/loaf, seen: confirmed, where: ci/till, " +
			"at: '2026-06-01T10:00:00Z', commit: 5f0c2a9b}\n",
		"plan/changes.yaml":      "- {set: sell-loaf, key: trigger, value: a customer asks, why: prompt 2}\n",
		"plan/issues/01-till.md": "---\ntitle: Sell\nabout: [loaf]\ncheck: x\n---\nSell.\n",
		"plan/context/ok.md":     "---\nkind: Note\nname: ok\n---\nText.\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// confined asks args of thopus in dir, which holds it.
func confined(t *testing.T, dir, args string) (int, string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	var out strings.Builder
	code := CLI{Program: "thopus", Root: root}.Main(strings.Fields(args), &out, &out)
	return code, out.String()
}

// TestPathsStartFromRoot asks about a folder the process doesn't run in, as
// thopus does for a clone (#962).
func TestPathsStartFromRoot(t *testing.T) {
	t.Parallel()
	dir := round(t)
	for args, want := range map[string]string{
		"about":                     "scopes: shop",
		"-in plan/../context about": "scopes: shop",
		"seen":                      "worked in ci/till",
		"seen -from nowhere":        "never seen working",
		"compare older":             "added box loaf loaf",
		"plan":                      "trigger: a customer asks",
		"tasks":                     "No issue in plan/issues is about: sell-loaf",
		"-in older find sold":       "sold [goal",
	} {
		if code, out := confined(t, dir, args); code != 0 || !strings.Contains(out, want) {
			t.Errorf("%s exits %d without %q:\n%s", args, code, want, out)
		}
	}
}

// TestNothingOutsideRootIsRead962 names files outside the clone, as text that
// others wrote can make an AI do: by their whole path, by .. and by a link in
// the clone, to a folder and to a file. Each is refused and nothing of it shown.
func TestNothingOutsideRootIsRead962(t *testing.T) {
	t.Parallel()
	const hidden = "hidden-word"
	outside := t.TempDir()
	for name, text := range map[string]string{
		"box.md":        "---\n{kind: Thing, core: thing, name: " + hidden + "}\n---\n",
		"till.yaml":     "- {about: " + hidden + "}\n",
		"changes.yaml":  "- {set: " + hidden + "}\n",
		"Arch_X_64.svg": "<svg>" + hidden + "</svg>",
	} {
		if err := os.WriteFile(filepath.Join(outside, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dir := round(t)
	link := func(to, name string) {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(outside, "out")
	link(filepath.Join("..", "..", filepath.Base(filepath.Dir(outside))), "up")
	link(filepath.Join(outside, "changes.yaml"), "changes.yaml")
	if err := os.Mkdir(filepath.Join(dir, "mixed"), 0o700); err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(outside, "box.md"), "mixed/box.md")
	link(filepath.Join(outside, "till.yaml"), "mixed/till.yaml")
	link(filepath.Join(outside, "Arch_X_64.svg"), "mixed/Arch_X_64.svg")
	relative, err := filepath.Rel(dir, outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{outside, relative, "context/../" + relative, "out", "mixed", "up"} {
		for _, args := range []string{
			"-in " + folder + " list", "-in " + folder + " check", "-in " + folder + " plan",
			"-in " + folder + " tasks", "seen -from " + folder, "compare " + folder, "plan -files " + folder,
			"draw -aws-icons " + folder,
		} {
			if code, out := confined(t, dir, args); code == 0 || strings.Contains(out, hidden) {
				t.Errorf("%s exits %d:\n%s", args, code, out)
			}
		}
	}
	for _, file := range []string{filepath.Join(outside, "changes.yaml"), relative + "/changes.yaml",
		"changes.yaml", "out/changes.yaml"} {
		if code, out := confined(t, dir, "plan -changes "+file); code != 2 || strings.Contains(out, hidden) {
			t.Errorf("plan -changes %s exits %d:\n%s", file, code, out)
		}
	}
	// The files of the plan itself, which no argument names.
	for _, name := range []string{"plan/issues/02-out.md", "plan/context/out.md", "context/out.md"} {
		link(filepath.Join(outside, "box.md"), name)
		if code, out := confined(t, dir, "tasks"); code == 0 || strings.Contains(out, hidden) {
			t.Errorf("tasks with a link %s exits %d:\n%s", name, code, out)
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}
