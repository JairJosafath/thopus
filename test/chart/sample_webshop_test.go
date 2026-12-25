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

package chart

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// webshopGaps are the webshop's Units whose type an entry of the
// sample's catalog doesn't support yet (the operator's UnsupportedType), each
// with the issue that closes the gap. Once it lands, the Unit's choices
// fit and the test says to remove its line. None is left: payments-worker's
// was #1468, python-cli's worker on Kubernetes.
var webshopGaps = map[string]string{}

// TestWebshopSampleIsTheReferenceApp holds config/samples/webshop to the
// reference application of docs/plans/done/fresh-start.md (#1428): a
// hand-written Problem and its four Units, each Unit's choices in the
// sample's catalog, and a planned Problem beside it whose stand-in plan
// leaves the hand-written Units alone: it plans from the catalog and the
// idea's words, so it adds Units of its own, named after the Problem.
func TestWebshopSampleIsTheReferenceApp(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", "config", "samples", "webshop")
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	story, err := model.ParsePlan(map[string]string{model.PlanModelFile: string(withoutDeploy(t, read("story.yaml")))})
	if err != nil {
		t.Fatalf("story.yaml: %v", err)
	}
	var objects []model.PlanObject
	for _, o := range story.Objects {
		if o.Kind == model.KindUnit {
			o.APIVersion = "" // the namespace's objects, not a plan's
			objects = append(objects, o)
		}
	}
	catalog := webshopCatalog(t, read("factory.yaml"))
	var problem struct {
		Metadata struct {
			Name string `yaml:"name"`
		} `yaml:"metadata"`
		Spec struct {
			Idea string `yaml:"idea"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal(read("problem.yaml"), &problem); err != nil || problem.Spec.Idea == "" {
		t.Fatalf("problem.yaml: want a Problem with an idea, got %+v (%v)", problem, err)
	}

	wantUnits := []string{"catalog-api", "orders-api", "payments-worker", "storefront"}
	if c := webshopNames(objects, model.KindUnit); !slices.Equal(c, wantUnits) {
		t.Fatalf("story.yaml has Units %v, want %v", c, wantUnits)
	}

	// The hand-written Problem's domainRefs name Domains of factory.yaml (#1759).
	for _, p := range webshopProblems(t, read("story.yaml")) {
		for _, name := range p.Spec.DomainRefs {
			installed := func(e model.CatalogEntry) bool { return e.Side == model.SideDomain && e.Name == name }
			if !slices.ContainsFunc(catalog, installed) {
				t.Errorf("Problem %s names Domain %q, which factory.yaml doesn't install", p.Metadata.Name, name)
			}
		}
	}

	for _, o := range objects {
		if o.Kind != model.KindUnit {
			continue
		}
		err := webshopChoices(o, catalog)
		gap, isGap := webshopGaps[o.Name]
		switch {
		case isGap && err == nil:
			t.Errorf("Unit %s's choices fit now: remove its line from webshopGaps (%s)", o.Name, gap)
		case isGap && !isChoiceError(err):
			t.Errorf("Unit %s: %v, want only the unsupported type of webshopGaps (%s)", o.Name, err, gap)
		case !isGap && err != nil:
			t.Errorf("Unit %s: %v", o.Name, err)
		}
	}

	webshopStandIn(t, problem.Metadata.Name, problem.Spec.Idea, catalog, wantUnits)
}

// webshopStandIn runs the stand-in planner on the webshop's idea beside the
// hand-written Units, others, and checks its plan: it keeps the model, and
// fits the setup to the idea (#502).
func webshopStandIn(t *testing.T, name, idea string, catalog []model.CatalogEntry, others []string) {
	t.Helper()
	ws := model.ProblemWorkspace{Problem: name, Idea: idea, Namespace: "webshop",
		GitProvider: "gitea", Catalog: catalog}
	workspace, err := model.ProblemWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	files, err := model.StandInPlan(workspace)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.ParsePlan(files)
	if err != nil {
		t.Fatalf("ParsePlan: %v\n%v", err, files)
	}
	current := model.CurrentModel{Namespace: ws.Namespace, Problem: ws.Problem, OtherUnits: others,
		Catalog: catalog, GitProvider: ws.GitProvider, Said: []string{ws.Idea}}
	if refusals := model.CheckPlan(plan, current); len(refusals) > 0 {
		t.Fatalf("CheckPlan refuses the stand-in's plan: %v\n%s", refusals, files[model.PlanModelFile])
	}
	if _, changed := model.PlanDiff(plan, current); len(changed) > 0 {
		t.Errorf("the plan changes %v, want the model kept", changed)
	}
	// #502: the setup fits the problem. The webshop's idea names a screen
	// (a customer browses) and work with an outside system (an external
	// payment provider), so the stand-in plans a Unit for each beside the
	// Problem's own; the first-app idea below names neither.
	want := []string{name, name + "-web", name + "-worker"}
	if c := webshopNames(plan.Objects, model.KindUnit); !slices.Equal(c, want) {
		t.Errorf("the stand-in's plan lists Units %v, want its own %v", c, want)
	}
	if len(plan.Issues) != len(want) {
		t.Errorf("the stand-in's plan files %d issues, want one per Unit", len(plan.Issues))
	}
	// Under the default layout, monorepo, the operator puts the two Python
	// Units in one repository and the storefront in its own (#504).
	places := map[string]string{}
	for _, o := range model.LayOut(plan, current).Objects {
		if o.Kind == model.KindUnit && o.Place != nil {
			places[o.Name] = o.Place.Repository
		}
	}
	web, worker := name+"-web", name+"-worker"
	if places[name] == "" || places[name] != places[worker] ||
		places[web] == places[worker] {
		t.Errorf("laid out in repositories %v, want %s and %s in one and %s in another",
			places, name, worker, web)
	}
}

// TestFirstAppIdeaIsOneUnit (#502): the first-app sample's Unit, said as an
// idea, is one Unit in the stand-in's plan, on the webshop sample's
// catalog: a one-line idea takes no more objects than the sample has.
func TestFirstAppIdeaIsOneUnit(t *testing.T) {
	t.Parallel()
	read := func(path ...string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "config", "samples"}, path...)...))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	firstApp := withoutDeploy(t, read("first-app", "story.yaml"))
	story, err := model.ParsePlan(map[string]string{model.PlanModelFile: string(firstApp)})
	if err != nil {
		t.Fatalf("first-app/story.yaml: %v", err)
	}
	var idea string
	for _, o := range story.Objects {
		if o.Kind == model.KindUnit {
			if idea != "" {
				t.Fatalf("first-app/story.yaml has more than one Unit")
			}
			idea = o.Description
		}
	}
	if idea == "" {
		t.Fatal("first-app/story.yaml has no Unit with a description")
	}
	catalog := webshopCatalog(t, read("webshop", "factory.yaml"))
	workspace, err := model.ProblemWorkspaceFiles(model.ProblemWorkspace{Problem: "orders", Idea: idea,
		Namespace: "webshop", GitProvider: "forge", Catalog: catalog})
	if err != nil {
		t.Fatal(err)
	}
	files, err := model.StandInPlan(workspace)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := model.ParsePlan(files)
	if err != nil {
		t.Fatalf("ParsePlan: %v\n%v", err, files)
	}
	current := model.CurrentModel{Namespace: "webshop", Problem: "orders", Catalog: catalog, GitProvider: "forge",
		Said: []string{idea}}
	if refusals := model.CheckPlan(plan, current); len(refusals) > 0 {
		t.Fatalf("CheckPlan refuses the stand-in's plan: %v\n%s", refusals, files[model.PlanModelFile])
	}
	if c := webshopNames(plan.Objects, model.KindUnit); !slices.Equal(c, []string{"orders"}) {
		t.Errorf("the idea %q plans Units %v, want one, orders", idea, c)
	}
}

// webshopProblem is a Problem of the sample, as far as the test reads it.
type webshopProblem struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		DomainRefs []string `yaml:"domainRefs"`
	} `yaml:"spec"`
}

// webshopProblems are the Problems of a sample file.
func webshopProblems(t *testing.T, data []byte) []webshopProblem {
	t.Helper()
	var out []webshopProblem
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var p webshopProblem
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return out
		} else if err != nil {
			t.Fatal(err)
		}
		if p.Kind == "Problem" {
			out = append(out, p)
		}
	}
}

// withoutDeploy is the sample's documents without their spec.deploy. Where a
// Unit's releases ship is the person's to say, not a plan's, so the
// planner's reader refuses the field; the sample names its kind-cluster
// DeployTarget on every k8s-manifests Unit (#1589), and the stand-in
// plans from the rest.
func withoutDeploy(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	dec := yaml.NewDecoder(bytes.NewReader(data))
	enc := yaml.NewEncoder(&out)
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if spec := mappingValue(doc.Content[0], "spec"); spec != nil {
			for i := 0; i+1 < len(spec.Content); i += 2 {
				if spec.Content[i].Value == "deploy" {
					spec.Content = slices.Delete(spec.Content, i, i+2)
					break
				}
			}
		}
		if err := enc.Encode(&doc); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

// mappingValue is the value of key in mapping n, nil when n is no mapping or
// has no such key.
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// webshopCatalog is the catalog entries of the sample's factory.yaml.
func webshopCatalog(t *testing.T, data []byte) []model.CatalogEntry {
	t.Helper()
	var entries []model.CatalogEntry
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var o struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
			Spec struct {
				SupportedTypes      []string `yaml:"supportedTypes"`
				SupportedFrameworks []string `yaml:"supportedFrameworks"`
				DeploysItself       bool     `yaml:"deploysItself"`
			} `yaml:"spec"`
		}
		if err := dec.Decode(&o); errors.Is(err, io.EOF) {
			return entries
		} else if err != nil {
			t.Fatalf("factory.yaml: %v", err)
		}
		switch o.Kind {
		case model.SideFramework, model.SideStandard, model.SideCompute, model.SideDeployment,
			model.SideConnector, model.SideDomain:
			entries = append(entries, model.CatalogEntry{Side: o.Kind, Name: o.Metadata.Name,
				SupportedTypes: o.Spec.SupportedTypes, SupportedFrameworks: o.Spec.SupportedFrameworks,
				DeploysItself: o.Spec.DeploysItself})
		}
	}
}

// webshopChoices checks Unit c's choices as the operator does: each in
// the catalog and supporting c's type, the Connectors it names included,
// its Standard fitting its Framework, and no Compute or Deployment on a
// Framework that deploys itself.
func webshopChoices(c model.PlanObject, catalog []model.CatalogEntry) error {
	find := func(side, name string) (model.CatalogEntry, error) {
		i := slices.IndexFunc(catalog, func(e model.CatalogEntry) bool { return e.Side == side && e.Name == name })
		if i < 0 {
			return model.CatalogEntry{}, errors.New("the catalog has no " + side + " " + name)
		}
		return catalog[i], nil
	}
	refs := make([][2]string, 0, 4+len(c.Connectors))
	refs = append(refs, [2]string{model.SideFramework, c.Framework}, [2]string{model.SideStandard, c.Standard},
		[2]string{model.SideCompute, c.Compute}, [2]string{model.SideDeployment, c.Deployment})
	for _, name := range c.Connectors {
		refs = append(refs, [2]string{model.SideConnector, name})
	}
	var entries []model.CatalogEntry
	var standard *model.CatalogEntry
	for _, r := range refs {
		if r[1] == "" {
			continue
		}
		e, err := find(r[0], r[1])
		if err != nil {
			return err
		}
		if r[0] == model.SideStandard {
			standard = &e
		}
		entries = append(entries, e)
	}
	if err := model.CheckChoices(c.Type, entries); err != nil {
		return err
	}
	if err := model.CheckStandard(c.Framework, standard); err != nil {
		return err
	}
	return model.CheckDeploysItself(entries[0], c.Type, c.Compute, c.Deployment)
}

// isChoiceError says err is the operator's UnsupportedType: an entry that
// doesn't support the Unit's type.
func isChoiceError(err error) bool {
	_, ok := errors.AsType[*model.ChoiceError](err)
	return ok
}

// webshopNames is the sorted names of objects of kind.
func webshopNames(objects []model.PlanObject, kind string) []string {
	var names []string
	for _, o := range objects {
		if o.Kind == kind {
			names = append(names, o.Name)
		}
	}
	slices.Sort(names)
	return names
}
