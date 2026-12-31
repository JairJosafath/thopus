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

package outside

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// planBase is how many commits of main a plan's branch is held against: main
// moves on while a round is planned, by the operator's own files.
const planBase = 10

// planHead is the head of a plan's branch, when the branch changes files in
// plan/ alone: the operator takes nothing else of it, so what it holds beside
// them would be lost without a word. Links and submodules aren't seen here, and
// the operator reads none.
func planHead(ctx context.Context, t target, branch string) (string, error) {
	whole := []string{"/"}
	files, head, err := t.host.ReadFiles(ctx, t.repo, branch, whole)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", branch, err)
	}
	main, _, err := t.host.ReadFiles(ctx, t.repo, ports.DefaultBranch, whole)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", ports.DefaultBranch, err)
	}
	commits, err := t.host.History(ctx, t.repo, planBase)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(commits, func(c ports.Commit) bool { return c.Hash == head }) || !hasPlan(files) {
		return "", fmt.Errorf("%s has no plan: commit the files of %s/ and push them first", branch, model.PlanDir)
	}
	changed := changedBesidePlan(main, files)
	for i := 1; len(changed) > 0 && i < len(commits); i++ {
		then, err := t.host.ReadMainAt(ctx, t.repo, commits[i].Hash, whole)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", commits[i].Hash, err)
		}
		if len(changedBesidePlan(then, files)) == 0 {
			changed = nil
		}
	}
	if n := len(changed); n > 0 {
		more := ""
		if n > planBase {
			changed, more = changed[:planBase], fmt.Sprintf(" and %d more", n-planBase)
		}
		return "", fmt.Errorf("%s changes files outside %s/: %s%s. A plan changes no other: put them back as they are on "+
			"%s, commit, push, and call done again", branch, model.PlanDir, strings.Join(changed, ", "), more, ports.DefaultBranch)
	}
	return head, nil
}

func hasPlan(files scaffold.Tree) bool {
	for name := range files {
		if inPlan(name) {
			return true
		}
	}
	return false
}

func inPlan(name string) bool { return strings.HasPrefix(name, model.PlanDir+"/") }

// changedBesidePlan are the files outside plan/ that a and b don't have alike.
func changedBesidePlan(a, b scaffold.Tree) []string {
	names := map[string]bool{}
	for _, tree := range []scaffold.Tree{a, b} {
		for name := range tree {
			x, inA := a[name]
			y, inB := b[name]
			if !inPlan(name) && (inA != inB || x.Executable != y.Executable || !bytes.Equal(x.Data, y.Data)) {
				names[name] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(names))
}
