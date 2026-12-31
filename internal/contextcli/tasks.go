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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// taskCommand is the command that shows one task.
const taskCommand = "task"

// tasks answers how to cut the work, and task what an issue tells its builder
// (#813), of the context as the plan in the folder leaves it.
func (c CLI) tasks(in string, units []ontology.Unit, command string, args []string, warnings io.Writer) (string, error) {
	files, err := c.planned(in)
	if err != nil {
		return "", err
	}
	if len(units) == 0 {
		units = ontology.UnitsNamedIn(files)
	}
	if command == taskCommand {
		if len(args) < 2 {
			return "", ask("task needs a Unit and what the issue is about, such as task api take-order")
		}
		if !slices.ContainsFunc(units, func(u ontology.Unit) bool { return u.Name == args[0] }) {
			units = withUnit(units, args[0])
		}
	} else if err := none(command, args); err != nil {
		return "", err
	}
	g, wrong := ontology.OpenFiles(files, units)
	c.warn(warnings, in, wrong)
	if command == taskCommand {
		cut, err := g.Cut(ontology.Task{Unit: args[0], About: args[1:]})
		if err != nil {
			return "", errQuestion{err}
		}
		return model.IssueCut{Cut: cut}.Text() + "\n", nil
	}
	written, err := c.issueTasks()
	if err != nil {
		return "", err
	}
	return tasksText(g, written), nil
}

func tasksText(g *ontology.Graph, written []ontology.Task) string {
	var b strings.Builder
	cut := g.Tasks()
	if len(cut) == 0 {
		b.WriteString("Nothing to cut: no file says core: action with a link \"performed by\" to a Unit. " +
			"Write the issues from the idea.\n")
	} else {
		b.WriteString("One way to cut the work. Join, split and name them as one sitting of work each.\n")
	}
	for i, t := range cut {
		fmt.Fprintf(&b, "%d. %s, about: [%s]", i+1, t.Unit, strings.Join(t.About, ", "))
		for j, a := range t.After {
			sep := ", "
			if j == 0 {
				sep = ", after "
			}
			fmt.Fprintf(&b, "%s%d", sep, a+1)
		}
		b.WriteString("\n")
	}
	left, of := g.Uncut(cut), "None of these is about"
	if len(written) > 0 {
		left, of = g.Uncut(written), "No issue in plan/issues is about"
	}
	if len(left) > 0 {
		fmt.Fprintf(&b, "%s: %s\n", of, strings.Join(left, ", "))
	}
	return b.String()
}

// planned is the context as the plan leaves it.
func (c CLI) planned(in string) (ontology.Files, error) {
	now, noContext := contextFiles(c.at(in))
	fresh, noFiles := contextFiles(c.at(filepath.Join("plan", "context")))
	text, noChanges := os.ReadFile(c.at(filepath.Join("plan", "changes.yaml"))) //nolint:gosec // G304: the plan in the folder the agent works in
	for _, err := range []error{noContext, noFiles, noChanges} {
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, errQuestion{err}
		}
	}
	if noContext != nil && noFiles != nil {
		return nil, errQuestion{noContext}
	}
	proposals, err := ontology.ParseProposals("plan/changes.yaml", string(text))
	if err != nil {
		return nil, err
	}
	files, errs := ontology.Rewrite(now, ontology.Ask{Files: fresh, Proposals: proposals})
	if len(errs) > 0 {
		return nil, errs
	}
	return files, nil
}

// issueTasks are the tasks of the issues the plan has so far.
func (c CLI) issueTasks() ([]ontology.Task, error) {
	folder := c.at(filepath.Join("plan", "issues"))
	names, err := fs.Glob(os.DirFS(folder), "*.md")
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, name := range names {
		text, err := os.ReadFile(filepath.Join(folder, name)) //nolint:gosec // G304: an issue of that plan
		if err != nil {
			return nil, errQuestion{err}
		}
		files["plan/issues/"+name] = string(text)
	}
	return model.PlanTasks(files)
}
