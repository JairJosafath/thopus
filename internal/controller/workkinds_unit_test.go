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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// The work kinds know only the Unit they work on (docs/plans/done/ontology.md,
// goal 2 and the anti-goals; #501): Task, Crew, Session and Benchmark never
// read a Problem or its open context. Agent's reconciler only writes its
// status. This test type-checks the package's own files, with its imports as
// empty packages so nothing is compiled, and follows every call from the work kinds'
// reconcilers: a function they reach that names the context's API fails it,
// and so does one that names a Problem type or a field of one, unless it is
// named below.

// workKindReconcilers are the reconcilers whose methods the walk starts at.
var workKindReconcilers = []string{"TaskReconciler", "CrewReconciler", "SessionReconciler", "BenchmarkReconciler"}

// problemReaders are the functions of the work kinds that may use the
// Problem type, each for a reason that is not a Unit's work. The walk
// checks what they call for the context all the same.
var problemReaders = map[string]string{
	// A Plan Task is the Problem's own planner run, on the Problem's
	// repository; the turn's kind functions branch to it.
	"TaskReconciler.reconcilePlan": "the Plan Task's run",
	"taskTurn.kindFacts":           "the Plan Task's run",
	"taskTurn.prepareKind":         "the Plan Task's run",
	"taskTurn.buildKind":           "the Plan Task's run",
	"TaskReconciler.planOutside":   "the Plan Task's run, offered outside",
	"TaskReconciler.planRefused":   "the Plan Task's run, offered outside",
	"taskTurn.planOutsideFor":      "the Plan Task's run, offered outside",
	"taskTurn.prepareOutsidePlan":  "the Plan Task's run, offered outside",
	// A Problem's spec.pauseRuns pauses the Tasks it labels.
	"TaskReconciler.SetupWithManager": "watches a Problem's pause",
	"problemPause":                    "a Problem's pause",
	// A Problem's spec.dailyBudgetUSD stops the runs of its whole app (#755):
	// money, not what a Unit's work is.
	"taskTurn.appBudget": "a Problem's daily budget",
	// Its spec.crewDefaults.taskBudgetUSD is money too: a Crew without a cost
	// cap of its own has the Problem's (#994).
	"followedBudget": "the cost cap a Crew has from its Problem",
	// A Problem's spec.crewDefaults.approval says who approves the changes to
	// its Units: a limit on the whole app too, not what a Unit's work is.
	"TaskReconciler.appRules": "an app's approval rules",
}

// contextAPI are the model's names for the open context: a work kind uses
// none of them. It reads only its Unit's status.context.
var contextAPI = []string{"ContextDir", "PlanContextDir", "SlicesDir", "ContextFile", "ContextLink",
	"ParseContextFile", "ParseContextDir", "ContextAfter", "ContextWhys", "PlanChangesFile", "CheckContext", "UnitSlices", "ContextFilePath",
	"SlicePath", "ReadContextDir", "ReadContext", "ContextReading", "ContextStatus", "ContextItem", "ContextItemLink",
	"ContextItemGap", "ContextGapsFile", "PlanContextUnits", "CurrentContextUnits"}

func TestWorkKindsReadNoProblemNorItsContext(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			data, err := os.ReadFile(n)
			if err != nil {
				t.Fatal(err)
			}
			files[n] = string(data)
		}
	}
	g := parseCallGraph(t, files)
	var roots []*types.Func
	for fn := range g.decls {
		if slices.Contains(workKindReconcilers, recvName(fn)) {
			roots = append(roots, fn)
		}
	}
	if len(roots) == 0 {
		t.Fatal("found no work kind's reconciler")
	}
	for name := range problemReaders {
		if g.byName[name] == nil {
			t.Errorf("problemReaders names %s, which is not in the package any more: take it out", name)
		}
	}
	// The context: nothing reachable uses it, through any function.
	for fn, via := range g.reach(roots, nil) {
		if use := g.uses(fn, isContextAPI); use != "" {
			t.Errorf("%s reads the open context (%s), reached by %s: a work kind reads only its Unit's "+
				"status.context", funcName(fn), use, via)
		}
	}
	// The Problem: only the named functions, which the walk stops at.
	for fn, via := range g.reach(roots, func(fn *types.Func) bool { return problemReaders[funcName(fn)] != "" }) {
		if problemReaders[funcName(fn)] != "" {
			continue
		}
		if use := g.uses(fn, isProblem); use != "" {
			t.Errorf("%s uses the Problem (%s), reached by %s: a work kind knows only its Unit", funcName(fn), use, via)
		}
	}
}

// The guard sees through a chain of calls, and a field of a Problem's type
// (#501).
func TestWorkKindsGuardFollowsCalls(t *testing.T) {
	t.Parallel()
	src := `package p
import api "example.com/x/api/v1beta1"
type R struct{ p *api.Problem }
type turn struct{ p *api.Problem }
func (R) Reconcile() { helper(); turn{}.kind() }
func helper() { var p api.Problem; _ = p }
func (t turn) kind() string { return t.p.Name }
func unreached() { var p api.Problem; _ = p }
`
	g := parseCallGraph(t, map[string]string{"p.go": src})
	reached := g.reach([]*types.Func{g.byName["R.Reconcile"]}, nil)
	if reached[g.byName["helper"]] == "" || reached[g.byName["turn.kind"]] == "" || reached[g.byName["unreached"]] != "" {
		t.Fatalf("reach() = %v", reached)
	}
	for _, name := range []string{"helper", "turn.kind"} {
		if g.uses(g.byName[name], isProblem) == "" {
			t.Errorf("uses() misses %s's Problem", name)
		}
	}
	if stopped := g.reach([]*types.Func{g.byName["R.Reconcile"]}, func(fn *types.Func) bool {
		return funcName(fn) == "helper"
	}); len(stopped) != 3 {
		t.Errorf("a stop is reached and not walked past: %v", stopped)
	}
}

// isContextAPI holds for the model's names of the open context, and for all of
// the engine that reads it.
func isContextAPI(pkg, name string) bool {
	return strings.HasSuffix(pkg, "/internal/ontology") || strings.HasSuffix(pkg, "/internal/model") && slices.Contains(contextAPI, name)
}

// isProblem holds for the Problem's types: a Unit's spec.problemRef is
// only a name, which labels what the work kinds make.
func isProblem(pkg, name string) bool {
	return strings.HasSuffix(pkg, "/api/v1beta1") &&
		slices.Contains([]string{"Problem", "ProblemList", "ProblemSpec", "ProblemStatus"}, name)
}

// callGraph is a package's functions, and what each one names.
type callGraph struct {
	info   *types.Info
	decls  map[*types.Func]*ast.FuncDecl
	byName map[string]*types.Func
	// fields are the struct fields whose type names something, by what.
	fields map[*types.Var][2]string
}

// parseCallGraph type-checks a package's files, by name, with each import
// an empty package: what the package calls of its own resolves, and every
// name of another package is read off its selector.
func parseCallGraph(t *testing.T, files map[string]string) callGraph {
	t.Helper()
	fset := token.NewFileSet()
	parsed := make([]*ast.File, 0, len(files))
	for name, src := range files {
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: emptyImporter{}, Error: func(error) {}}
	_, _ = conf.Check("p", fset, parsed, info)
	g := callGraph{info: info, decls: map[*types.Func]*ast.FuncDecl{}, byName: map[string]*types.Func{},
		fields: map[*types.Var][2]string{}}
	for _, file := range parsed {
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if fn, ok := info.Defs[d.Name].(*types.Func); ok && d.Body != nil {
					g.decls[fn], g.byName[funcName(fn)] = d, fn
				}
			case *ast.GenDecl:
				ast.Inspect(d, func(n ast.Node) bool {
					f, ok := n.(*ast.Field)
					if !ok {
						return true
					}
					if pkg, name := g.firstName(f.Type, func(string, string) bool { return true }); name != "" {
						for _, id := range f.Names {
							if v, ok := info.Defs[id].(*types.Var); ok && v.IsField() {
								g.fields[v] = [2]string{pkg, name}
							}
						}
					}
					return true
				})
			}
		}
	}
	return g
}

// emptyImporter gives each import as an empty package of its path.
type emptyImporter struct{}

func (emptyImporter) Import(p string) (*types.Package, error) {
	pkg := types.NewPackage(p, path.Base(p))
	pkg.MarkComplete()
	return pkg, nil
}

// firstName is the first pkg.Name in node that match holds for.
func (g callGraph) firstName(node ast.Node, match func(pkg, name string) bool) (string, string) {
	var pkg, name string
	ast.Inspect(node, func(n ast.Node) bool {
		if name != "" {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok {
			if pn, ok := g.info.Uses[x].(*types.PkgName); ok && match(pn.Imported().Path(), sel.Sel.Name) {
				pkg, name = pn.Imported().Path(), sel.Sel.Name
			}
		}
		return true
	})
	return pkg, name
}

// reach walks the calls from roots and gives each function it reaches
// with the path that got there. It doesn't walk past a function stop
// holds.
func (g callGraph) reach(roots []*types.Func, stop func(*types.Func) bool) map[*types.Func]string {
	out := map[*types.Func]string{}
	var walk func(fn *types.Func, via string)
	walk = func(fn *types.Func, via string) {
		if out[fn] != "" {
			return
		}
		out[fn] = via
		if stop != nil && stop(fn) {
			return
		}
		ast.Inspect(g.decls[fn], func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if callee, ok := g.info.Uses[id].(*types.Func); ok && g.decls[callee] != nil {
					walk(callee, via+" → "+funcName(callee))
				}
			}
			return true
		})
	}
	for _, fn := range roots {
		walk(fn, funcName(fn))
	}
	return out
}

// uses names the first thing fn names that match holds for: another
// package's name, or a field whose type names it.
func (g callGraph) uses(fn *types.Func, match func(pkg, name string) bool) string {
	decl := g.decls[fn]
	if _, name := g.firstName(decl, match); name != "" {
		return name
	}
	found := ""
	ast.Inspect(decl, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && found == "" {
			if v, ok := g.info.Uses[id].(*types.Var); ok {
				if f, ok := g.fields[v]; ok && match(f[0], f[1]) {
					found = f[1] + " (field " + v.Name() + ")"
				}
			}
		}
		return found == ""
	})
	return found
}

func recvName(fn *types.Func) string {
	recv := fn.Type().(*types.Signature).Recv()
	if recv == nil {
		return ""
	}
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

func funcName(fn *types.Func) string {
	if r := recvName(fn); r != "" {
		return r + "." + fn.Name()
	}
	return fn.Name()
}
