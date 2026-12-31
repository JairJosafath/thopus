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
	"bytes"
	"context"
	"errors"
	"maps"
	"path"
	"strings"

	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The open context (docs/plans/done/ontology.md, "The open context"): the
// Problem is the only controller that reads it. It checks a round's
// context/ files over main's, writes them and each Unit's slice to main
// with the round's plan, and names the slice in the Unit's status, which
// is all a Task reads of it. What is wrong or missing in it goes in gaps.md
// and the Problem's status, and starts or stops nothing.

// mainContext reads the open context on the Problem repository's main, files
// that are wrong too, and whether main holds the plan already.
func (r *ProblemReconciler) mainContext(ctx context.Context, problem *factoryv1beta1.Problem, plan scaffold.Tree) (
	files []model.ContextFile, merged bool, err error) {
	tree, err := r.mainTree(ctx, problem)
	if err != nil {
		return nil, false, err
	}
	return model.ReadContextDir(planFiles(tree), model.ContextDir), planMerged(plan, tree), nil
}

// mainTree reads context/ and plan/ on the Problem repository's main.
func (r *ProblemReconciler) mainTree(ctx context.Context, problem *factoryv1beta1.Problem) (scaffold.Tree, error) {
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return nil, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	tree, _, err := provider.ReadFiles(gitCtx, provider.Repository(problemRepository(problem)),
		ports.DefaultBranch, []string{model.ContextDir + "/", model.PlanDir + "/"})
	return tree, err
}

// planMerged reports whether main holds the plan already: an earlier
// reconcile merged it, and with it made the round's context changes, which
// can't be made twice.
func planMerged(plan, main scaffold.Tree) bool {
	return maps.EqualFunc(plan, planTree(main), func(a, b scaffold.File) bool { return bytes.Equal(a.Data, b.Data) })
}

func planTree(main scaffold.Tree) scaffold.Tree {
	out := scaffold.Tree{}
	for p, f := range main {
		if strings.HasPrefix(p, model.PlanDir+"/") {
			out[p] = f
		}
	}
	return out
}

// contextChanges are what a round's merge writes and removes of the open
// context on main besides its plan: the files the round writes, edits,
// renames and takes away, every Unit's slice, and the slices no Unit has any
// more. It returns the slices by Unit, the whole context as main holds it
// after the merge, and what the round says of its changes.
func contextChanges(problem string, plan, main scaffold.Tree) (writes scaffold.Tree, removes []string,
	unitSlices map[string]string, merged []model.ContextFile, whys string, err error) {
	round, changes, err := roundContext(plan, main)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}
	onMain := model.ReadContextDir(planFiles(main), model.ContextDir)
	merged, refusals := model.ContextAfter(onMain, round, changes)
	if len(refusals) > 0 {
		return nil, nil, nil, nil, "", errors.New(model.RefusalText(refusals))
	}
	writes, removes, unitSlices = contextWrites(problem, merged, main)
	return writes, removes, unitSlices, merged, model.ContextWhys(changes), nil
}

// roundContext is what a round does to the open context: the files it writes
// whole, and its changes, none once main holds its plan.
func roundContext(plan, main scaffold.Tree) (round []model.ContextFile, changes []ontology.Proposal, err error) {
	if round, err = model.ParseContextDir(planFiles(plan), model.PlanContextDir); err != nil || planMerged(plan, main) {
		return round, nil, err
	}
	changes, err = ontology.ParseProposals(model.PlanChangesFile, string(plan[model.PlanChangesFile].Data))
	return round, changes, err
}

// contextWrites are what makes main's context/ and slices/ those of a
// context.
func contextWrites(problem string, merged []model.ContextFile, main scaffold.Tree) (writes scaffold.Tree,
	removes []string, unitSlices map[string]string) {
	writes = scaffold.Tree{}
	kept := map[string]bool{}
	for _, f := range merged {
		// Not by its name: main may hold a file whose name is what is wrong.
		p := model.ContextDir + "/" + path.Base(f.Path)
		kept[p] = true
		if string(main[p].Data) != f.Text {
			writes[p] = scaffold.File{Data: []byte(f.Text)}
		}
	}
	for p := range main {
		if !kept[p] && path.Dir(p) == model.ContextDir && path.Ext(p) == ".md" &&
			!strings.HasPrefix(path.Base(p), ".") {
			removes = append(removes, p)
		}
	}
	unitSlices = model.UnitSlices(problem, merged)
	for unit, text := range unitSlices {
		writes[model.SlicePath(unit)] = scaffold.File{Data: []byte(text)}
	}
	for p := range main {
		if unit, ok := strings.CutPrefix(p, model.SlicesDir+"/"); ok {
			if _, kept := unitSlices[strings.TrimSuffix(unit, ".md")]; !kept {
				removes = append(removes, p)
			}
		}
	}
	return writes, removes, unitSlices
}

// gapsChange is what makes main's gaps.md say what a context lacks: a write,
// a removal once it lacks nothing, or neither.
func gapsChange(problem string, reading model.ContextReading, main scaffold.Tree) (writes scaffold.Tree, removes []string) {
	was, there := main[model.ContextGapsFile]
	text := reading.GapsFile(problem)
	switch {
	case text == "" && there:
		return nil, []string{model.ContextGapsFile}
	case text != string(was.Data):
		return scaffold.Tree{model.ContextGapsFile: {Data: []byte(text)}}, nil
	}
	return nil, nil
}

// refreshContext brings gaps.md and the Problem's status up to date with main's
// context and the Problem's Units, for the round that starts: a Unit may be
// gone since the last one, and a new release may check more. The caller
// writes the status.
func (r *ProblemReconciler) refreshContext(ctx context.Context, problem *factoryv1beta1.Problem) error {
	units, err := r.contextUnits(ctx, problem)
	if err != nil {
		return err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(problemRepository(problem))
	main, head, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch,
		[]string{model.ContextDir + "/", model.SeenDir + "/", model.ContextGapsFile})
	if err != nil {
		return err
	}
	reading := model.ReadContext(model.ReadContextDir(planFiles(main), model.ContextDir), units).WithSeen(seenOnMain(ctx, main))
	recordContextGraph(ctx, &problem.Status, reading)
	recordQuestions(&problem.Status, reading, r.now())
	problem.Status.ContextCommit = head
	writes, removes := gapsChange(problem.Name, reading, main)
	if len(writes)+len(removes) == 0 {
		return nil
	}
	_, err = provider.PushDefaultBranch(gitCtx, repo, head, writes, removes, "Say what the context lacks\n", problemAuthor())
	if errors.Is(err, ports.ErrEmptyChange) {
		return nil
	}
	return err
}

// contextUnits are the Units a Problem's context may name between two plans.
func (r *ProblemReconciler) contextUnits(ctx context.Context, problem *factoryv1beta1.Problem) ([]ontology.Unit, error) {
	objects, _, err := problemUnits(ctx, r.Client, problem)
	if err != nil {
		return nil, err
	}
	return model.CurrentContextUnits(objects, modelReshapes(&problem.Status)), nil
}

// recordContextGraph puts the context's form in the Problem's status, for
// the UI to draw (#505), with what is missing or wrong (#807): no text.
func recordContextGraph(ctx context.Context, status *factoryv1beta1.ProblemStatus, reading model.ContextReading) {
	graph := reading.Status()
	status.Context = nil
	for _, f := range graph.Items {
		item := factoryv1beta1.ProblemContextItem{Kind: f.Kind, Name: f.Name, Units: f.Units, Core: f.Core,
			Scope: f.Scope, Standing: f.Standing, Origin: f.Origin, About: f.About, Because: f.Because, Wrong: f.Wrong}
		for _, l := range f.Links {
			item.Links = append(item.Links, factoryv1beta1.ProblemContextLink(l))
		}
		for _, g := range f.Gaps {
			item.Gaps = append(item.Gaps, factoryv1beta1.ProblemContextGap(g))
		}
		status.Context = append(status.Context, item)
	}
	recordSeen(status, reading)
	status.ContextFiles, status.ContextGaps = int32(graph.Files), int32(graph.Gaps)
	if graph.Wrong > 0 {
		logf.FromContext(ctx).Info("Found wrong files in Problem's context", "files", graph.Wrong)
	}
}

// recordContexts names each of the Problem's Units' slice in its status,
// and clears it on a Unit no context file names. It lists the Units live, a
// request for each round and each change a person makes to the context:
// nothing runs it again before the next one, so a slice compared with a cache
// behind the last one would stay wrong until then (#969).
func (r *ProblemReconciler) recordContexts(ctx context.Context, problem *factoryv1beta1.Problem,
	unitSlices map[string]string) error {
	var units factoryv1beta1.UnitList
	if err := r.APIReader.List(ctx, &units, client.InNamespace(problem.Namespace)); err != nil {
		return err
	}
	for i := range units.Items {
		unit := &units.Items[i]
		if unit.Spec.ProblemRef.Name != problem.Name {
			continue
		}
		var want *factoryv1beta1.UnitContextStatus
		if _, ok := unitSlices[unit.Name]; ok {
			want = &factoryv1beta1.UnitContextStatus{Repository: problemRepository(problem),
				Path: model.SlicePath(unit.Name)}
		}
		if equality.Semantic.DeepEqual(unit.Status.Context, want) {
			continue
		}
		orig := unit.DeepCopy()
		unit.Status.Context = want
		if err := r.Status().Patch(ctx, unit, client.MergeFrom(orig)); err != nil {
			return err
		}
		logf.FromContext(ctx).Info("Recorded Unit's context", "unit", unit.Name, "slice", want != nil)
	}
	return nil
}
