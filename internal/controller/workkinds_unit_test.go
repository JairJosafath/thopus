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
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// The work kinds know only the Unit they work on (docs/plans/ontology.md,
// goal 2 and the anti-goals; #501): Task, Crew, Session and Benchmark never
// read a Problem or its open context. Agent has no reconciler. This test
// type-checks the package and follows every call from the work kinds'
// reconcilers: a function they reach that uses the context's API fails it,
// and so does one that uses the Problem type, unless it is named below.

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
	// A Problem's spec.pauseRuns pauses the Tasks it labels.
	"TaskReconciler.SetupWithManager": "watches a Problem's pause",
	"problemPause":                    "a Problem's pause",
}

// contextAPI are the model's names for the open context: a work kind uses
// none of them. It reads only its Unit's status.context.
var contextAPI = []string{"ContextDir", "PlanContextDir", "SlicesDir", "ContextFile", "ContextLink",
	"ParseContextFile", "ParseContextDir", "MergeContext", "CheckContext", "UnitSlices", "ContextFilePath",
	"SlicePath"}

func TestWorkKindsReadNoProblemNorItsContext(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the package")
	}
	// The package's own syntax and types; its imports' types come from the
	// build cache's export data, so the load stays light beside the suite.
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax |
		packages.NeedTypesInfo, Tests: false}, ".")
	if err != nil || len(pkgs) != 1 || len(pkgs[0].Errors) > 0 {
		t.Fatalf("loading the package: %v %v", err, pkgs)
	}
	g := newCallGraph(pkgs[0])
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
	for fn, path := range g.reach(roots, nil) {
		if use := g.uses(fn, isContextAPI); use != "" {
			t.Errorf("%s reads the open context (%s), reached by %s: a work kind reads only its Unit's "+
				"status.context", funcName(fn), use, path)
		}
	}
	// The Problem: only the named functions, which the walk stops at.
	for fn, path := range g.reach(roots, func(fn *types.Func) bool { return problemReaders[funcName(fn)] != "" }) {
		if problemReaders[funcName(fn)] != "" {
			continue
		}
		if use := g.uses(fn, isProblem); use != "" {
			t.Errorf("%s uses the Problem (%s), reached by %s: a work kind knows only its Unit", funcName(fn), use, path)
		}
	}
}

// The guard sees through a chain of calls (#501).
func TestWorkKindsGuardFollowsCalls(t *testing.T) {
	src := `package p
type Problem struct{}
type R struct{}
func (R) Reconcile() { helper() }
func helper() { var p Problem; _ = p }
func unreached() { var p Problem; _ = p }
`
	g := parseCallGraph(t, src)
	reached := g.reach([]*types.Func{g.byName["R.Reconcile"]}, nil)
	if reached[g.byName["helper"]] == "" || reached[g.byName["unreached"]] != "" {
		t.Fatalf("reach() = %v", reached)
	}
	if g.uses(g.byName["helper"], func(o types.Object) bool { return o.Name() == "Problem" }) == "" {
		t.Error("uses() misses helper's Problem")
	}
	if stopped := g.reach([]*types.Func{g.byName["R.Reconcile"]}, func(fn *types.Func) bool {
		return funcName(fn) == "helper"
	}); len(stopped) != 2 {
		t.Errorf("a stop is reached and not walked past: %v", stopped)
	}
}

// parseCallGraph type-checks one file of package p.
func parseCallGraph(t *testing.T, src string) callGraph {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{}}
	pkg, err := new(types.Config).Check("p", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	return newCallGraph(&packages.Package{Types: pkg, TypesInfo: info, Syntax: []*ast.File{file}})
}

func isContextAPI(o types.Object) bool {
	return o.Pkg() != nil && strings.HasSuffix(o.Pkg().Path(), "/internal/model") && slices.Contains(contextAPI, o.Name())
}

// isProblem holds for the Problem's types: a Unit's spec.problemRef is
// only a name, which labels what the work kinds make.
func isProblem(o types.Object) bool {
	_, isType := o.(*types.TypeName)
	return isType && o.Pkg() != nil && strings.HasSuffix(o.Pkg().Path(), "/api/v1beta1") &&
		slices.Contains([]string{"Problem", "ProblemList", "ProblemSpec", "ProblemStatus"}, o.Name())
}

// callGraph is a package's functions and what each one's body uses.
type callGraph struct {
	info   *types.Info
	decls  map[*types.Func]*ast.FuncDecl
	byName map[string]*types.Func
}

func newCallGraph(pkg *packages.Package) callGraph {
	g := callGraph{info: pkg.TypesInfo, decls: map[*types.Func]*ast.FuncDecl{}, byName: map[string]*types.Func{}}
	for _, file := range pkg.Syntax {
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				if fn, ok := pkg.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					g.decls[fn], g.byName[funcName(fn)] = fd, fn
				}
			}
		}
	}
	return g
}

// reach walks the calls from roots and gives each function it reaches
// with the path that got there. It doesn't walk past a function stop
// holds.
func (g callGraph) reach(roots []*types.Func, stop func(*types.Func) bool) map[*types.Func]string {
	out := map[*types.Func]string{}
	var walk func(fn *types.Func, path string)
	walk = func(fn *types.Func, path string) {
		if out[fn] != "" {
			return
		}
		out[fn] = path
		if stop != nil && stop(fn) {
			return
		}
		ast.Inspect(g.decls[fn], func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if callee, ok := g.info.Uses[id].(*types.Func); ok && g.decls[callee] != nil {
					walk(callee, path+" → "+funcName(callee))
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

// uses names the first thing in fn's body that match holds: a name it
// uses, or the type of an expression.
func (g callGraph) uses(fn *types.Func, match func(types.Object) bool) string {
	found := ""
	ast.Inspect(g.decls[fn], func(n ast.Node) bool {
		if found != "" {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			if o := g.info.Uses[id]; o != nil && match(o) {
				found = o.Name()
			}
		}
		if e, ok := n.(ast.Expr); ok {
			if named := namedOf(g.info.TypeOf(e)); named != nil && match(named.Obj()) {
				found = named.Obj().Name()
			}
		}
		return true
	})
	return found
}

// namedOf is t's named type, through pointers and slices.
func namedOf(t types.Type) *types.Named {
	for t != nil {
		switch u := t.(type) {
		case *types.Named:
			return u
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		default:
			return nil
		}
	}
	return nil
}

func recvName(fn *types.Func) string {
	recv := fn.Type().(*types.Signature).Recv()
	if recv == nil {
		return ""
	}
	if named := namedOf(recv.Type()); named != nil {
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
