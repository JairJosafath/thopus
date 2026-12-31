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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// taskFolder is a Task's name, as Kubernetes takes one: no other word names a
// folder in WorkDir.
var taskFolder = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// OpenWork opens the clone of a claimed Task in the client's folder dir. What
// reads through it reaches nothing outside the clone, by a name or by a link.
func OpenWork(dir, task string) (*os.Root, error) {
	if !taskFolder.MatchString(task) {
		return nil, errors.New("that is no Task's name; give it as thopus_next does")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	at := WorkDir
	for _, name := range []string{WorkDir, task} {
		if name != WorkDir {
			at = filepath.Join(WorkDir, name)
		}
		info, err := root.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s isn't there: claim the Task first, from the same folder", filepath.Join(WorkDir, task))
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is no folder, so nothing in it is read", at)
		}
	}
	return root.OpenRoot(at)
}

// PlanCheck is what thopus check says of a plan, before it is handed in.
type PlanCheck struct {
	// Wrong are the reasons to refuse it that the files tell.
	Wrong []string `json:"wrong"`
	Says  string   `json:"says"`
}

// CheckPlan checks the plan in clone, a planning repository's. The operator
// checks it again at the commit that done names, and it knows more.
func CheckPlan(clone *os.Root) (PlanCheck, error) {
	files, err := planningFiles(clone.FS())
	if err != nil {
		return PlanCheck{}, err
	}
	found, err := model.CheckPlanFiles(files, roundOf(clone))
	if err != nil {
		return PlanCheck{}, err
	}
	out := PlanCheck{Wrong: make([]string, 0, len(found.Refusals))}
	for _, r := range found.Refusals {
		out.Wrong = append(out.Wrong, r.String())
	}
	switch {
	case len(out.Wrong) > 0:
		out.Says = "the operator would refuse this plan: put right what is wrong, and check again"
	case found.Asks != "":
		out.Says = "the round would end with this question to the person, and make nothing: " + found.Asks
	default:
		out.Says = "nothing is wrong as far as the files tell; commit, push, and call thopus_done. The operator checks it " +
			"again, and then a person approves it"
	}
	return out, nil
}

// planningFiles are the files that a plan is checked by. A link is left out, as
// the operator reads none.
func planningFiles(clone fs.FS) (map[string]string, error) {
	files := map[string]string{}
	for _, top := range []string{model.ProblemFile, "model", model.ContextDir, model.PlanDir} {
		err := fs.WalkDir(clone, top, func(name string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && name == top {
				return nil
			}
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			text, err := fs.ReadFile(clone, name)
			files[name] = string(text)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// roundOf is the round whose branch clone has checked out, 0 when it has another.
func roundOf(clone *os.Root) int {
	head, _ := clone.ReadFile(filepath.Join(".git", "HEAD"))
	branch, _ := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: refs/heads/")
	number, _ := strings.CutPrefix(branch, strings.TrimSuffix(model.PlanBranch(0), "0"))
	round, _ := strconv.Atoi(number)
	return round
}
