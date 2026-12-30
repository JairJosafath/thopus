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

// TestPathsStartFromDir asks about a folder the process doesn't run in, as
// thopus will for a clone (#962). Its name holds what a pattern would read.
func TestPathsStartFromDir(t *testing.T) {
	t.Parallel()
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
	for args, want := range map[string]string{
		"about":         "scopes: shop",
		"seen":          "worked in ci/till",
		"compare older": "added box loaf loaf",
		"plan":          "trigger: a customer asks",
		"tasks":         "No issue in plan/issues is about: sell-loaf",
		"-in " + writeContext(t, map[string]string{"sold.md": bakery["sold.md"]}) + " find sold": "sold [goal",
	} {
		var out, errOut strings.Builder
		if code := (CLI{Program: "thopus", Dir: dir}).Main(strings.Fields(args), &out, &errOut); code != 0 ||
			!strings.Contains(out.String(), want) {
			t.Errorf("%s exits %d without %q:\n%s%s", args, code, want, &out, &errOut)
		}
	}
}
