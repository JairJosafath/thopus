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

package controller

import (
	"maps"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// #808: a reconcile that merges a round's plan again, after a crash between
// the push and the status, finds its changes made and makes none twice.
func TestContextChangesAreMadeOnce(t *testing.T) {
	t.Parallel()
	file := func(text string) scaffold.File { return scaffold.File{Data: []byte(text)} }
	plan := scaffold.Tree{
		"plan/model.yaml":      file("x"),
		model.PlanChangesFile:  file("- {rename: rules, to: checks, why: the person's word}\n- {remove: style, why: w}\n"),
		"plan/context/lint.md": file("---\nkind: Concept\nname: lint\nlinks: [{to: checks, as: about}]\n---\n"),
	}
	main := scaffold.Tree{
		"context/rules.md": file(rulesContext),
		"context/style.md": file("---\nkind: Decision\nname: style\n---\n"),
	}
	writes, removes, _, merged, whys, err := contextChanges("cel-lens", plan, main)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 2 || !strings.Contains(whys, "- rename rules to checks: the person's word\n") {
		t.Fatalf("the first merge leaves %v, and says %q", merged, whys)
	}
	for _, p := range removes {
		delete(main, p)
	}
	maps.Copy(main, writes)
	maps.Copy(main, plan)
	if _, ok := main["context/rules.md"]; ok || len(removes) != 2 {
		t.Fatalf("the first merge removes %v", removes)
	}
	writes, removes, _, again, whys, err := contextChanges("cel-lens", plan, main)
	if err != nil || len(writes) != 0 || len(removes) != 0 || whys != "" || len(again) != len(merged) {
		t.Errorf("merging it again writes %v, removes %v, says %q, %v", writes, removes, whys, err)
	}
}
