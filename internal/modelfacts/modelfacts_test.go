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

package modelfacts_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"go/build"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// sample is the webshop sample (config/samples/webshop) as a caller reads it.
type sample struct {
	objs    modelfacts.Objects
	units   []factoryv1beta1.Unit
	systems []factoryv1beta1.Problem
}

func readSample(t *testing.T, token string) sample {
	t.Helper()
	var s sample
	dir := filepath.Join("..", "..", "config", "samples", "webshop")
	for _, file := range []string{"project.yaml", "factory.yaml", "bundle.yaml", "story.yaml"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
		for {
			doc, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			var head struct{ Kind string }
			if err := yaml.Unmarshal(doc, &head); err != nil {
				t.Fatal(err)
			}
			into := func(obj any) {
				if err := yaml.UnmarshalStrict(doc, obj); err != nil {
					t.Fatalf("%s %s: %v", file, head.Kind, err)
				}
			}
			switch head.Kind {
			case "Project":
				s.objs.Project = &factoryv1beta1.Project{}
				into(s.objs.Project)
			case "GitProvider":
				s.objs.GitProviders = append(s.objs.GitProviders, factoryv1beta1.GitProvider{})
				into(&s.objs.GitProviders[len(s.objs.GitProviders)-1])
			case "Bundle":
				s.objs.Bundles = append(s.objs.Bundles, factoryv1beta1.Bundle{})
				into(&s.objs.Bundles[len(s.objs.Bundles)-1])
			case "Framework":
				s.objs.Frameworks = append(s.objs.Frameworks, factoryv1beta1.Framework{})
				into(&s.objs.Frameworks[len(s.objs.Frameworks)-1])
			case "Standard":
				s.objs.Standards = append(s.objs.Standards, factoryv1beta1.Standard{})
				into(&s.objs.Standards[len(s.objs.Standards)-1])
			case "Compute":
				s.objs.Computes = append(s.objs.Computes, factoryv1beta1.Compute{})
				into(&s.objs.Computes[len(s.objs.Computes)-1])
			case "Deployment":
				s.objs.Deployments = append(s.objs.Deployments, factoryv1beta1.Deployment{})
				into(&s.objs.Deployments[len(s.objs.Deployments)-1])
			case "Connector":
				s.objs.Connectors = append(s.objs.Connectors, factoryv1beta1.Connector{})
				into(&s.objs.Connectors[len(s.objs.Connectors)-1])
			case "Domain":
				s.objs.Domains = append(s.objs.Domains, factoryv1beta1.Domain{})
				into(&s.objs.Domains[len(s.objs.Domains)-1])
			case "Unit":
				s.units = append(s.units, factoryv1beta1.Unit{})
				into(&s.units[len(s.units)-1])
				// The sample's kustomization sets the namespace, the Project's name.
				s.units[len(s.units)-1].Namespace = "webshop"
			case "Problem":
				s.systems = append(s.systems, factoryv1beta1.Problem{})
				into(&s.systems[len(s.systems)-1])
			}
		}
	}
	secret := s.objs.GitProviders[0].Spec.CredentialsSecretRef.Name
	s.objs.Secrets = map[string]ports.Credentials{secret: {Username: "webshop", Token: token}}
	return s
}

// templatesDir is a fetcher reading templates/<the URL's last segment>, the
// templates a pinned ref holds in this checkout.
type templatesDir struct {
	t     *testing.T
	creds []*ports.Credentials
}

func (f *templatesDir) FetchTemplate(_ context.Context, url, ref, dir string, creds *ports.Credentials) (scaffold.Tree, error) {
	f.creds = append(f.creds, creds)
	if ref == "" || dir != "" {
		f.t.Fatalf("fetched %s at %q dir %q: the sample pins every ref and names no path", url, ref, dir)
	}
	return scaffold.ReadTree(os.DirFS(filepath.Join("..", "..", "templates", path.Base(url))))
}

func find[T any, PT interface {
	*T
	GetName() string
}](t *testing.T, items []T, name string) PT {
	t.Helper()
	p := modelfacts.Find[T, PT](items, name)
	if p == nil {
		t.Fatalf("the sample has no %s", name)
	}
	return p
}

// #268: modelfacts gives the webshop sample's orders-api its tree from the
// objects alone; TestWebshopOrdersAPIRule gives its rule.
func TestWebshopOrdersAPITree(t *testing.T) {
	t.Parallel()
	token := rand.Text()
	s := readSample(t, token)
	unit := find(t, s.units, "orders-api")
	system := find(t, s.systems, unit.Spec.ProblemRef.Name)

	res, missing := modelfacts.Resolve(unit, system, s.objs)
	if len(missing) > 0 {
		t.Fatalf("missing %v", missing)
	}
	if err := modelfacts.Check(unit, res); err != nil {
		t.Fatalf("the sample's choices are refused: %v", err)
	}
	fetcher := &templatesDir{t: t}
	layers, err := modelfacts.FetchLayers(context.Background(), fetcher, res)
	if err != nil {
		t.Fatal(err)
	}
	for i, creds := range fetcher.creds {
		if creds == nil || creds.Token != token {
			t.Errorf("layer %d was fetched without the GitProvider's credentials, on its own host", i)
		}
	}
	ci, err := modelfacts.CI(res.Provider)
	if err != nil {
		t.Fatal(err)
	}
	license := modelfacts.License(unit, s.objs.Project, time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC))
	render, err := modelfacts.Build(unit, res, layers, ci, ports.Repository{}, license, modelfacts.Settings{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"python-fastapi@v1.8.0", "python-standard@v1.18.0", "small@v1.3.0", "k8s-manifests@v1.16.0",
		"postgres@v1.5.0", "webshop@v1.2.0"}
	if !slices.Equal(render.Result.ScaffoldedFrom, want) {
		t.Errorf("scaffolded from %v, want %v", render.Result.ScaffoldedFrom, want)
	}
	identity, ok := render.Result.Files[scaffold.IdentityPath]
	if !ok {
		t.Fatalf("no %s in the tree", scaffold.IdentityPath)
	}
	id, err := scaffold.ParseIdentity(identity.Data)
	if err != nil {
		t.Fatal(err)
	}
	if id.Project != "webshop" || id.Unit != "orders-api" || !slices.Equal(id.ScaffoldedFrom, want) {
		t.Errorf("identity %+v", id)
	}
	if render.Input.NpmScope != ports.DefaultNpmScope || !slices.Equal(render.Input.Connectors, []string{"postgres"}) ||
		!slices.Equal(render.Input.Domains, []string{"webshop"}) || render.Input.Checks != model.ChecksEveryChange {
		t.Errorf("rendered with %+v", render.Input)
	}
	info, err := scaffold.ParseCommitMessage(render.Message)
	if err != nil || info.Unit != "webshop/orders-api" || !slices.Equal(info.ScaffoldedFrom, want) ||
		!slices.Equal(info.Connectors, []string{"postgres"}) {
		t.Errorf("commit message reads %+v:\n%s", info, render.Message)
	}
	if _, ok := render.Result.Files["AGENTS.md"]; !ok {
		t.Error("the Standard's AGENTS.md is not in the tree")
	}
}

// #268: the rule the webshop sample's orders-api's main is protected with.
func TestWebshopOrdersAPIRule(t *testing.T) {
	t.Parallel()
	s := readSample(t, rand.Text())
	unit := find(t, s.units, "orders-api")
	provider := find(t, s.objs.GitProviders, unit.Spec.GitProviderRef.Name)
	ci, err := modelfacts.CI(provider)
	if err != nil {
		t.Fatal(err)
	}
	standard := find(t, s.objs.Standards, "python-standard")
	rule := modelfacts.Rule(ci, standard.Spec.ProtectedPaths)
	if !slices.Equal(rule.StatusContexts, []string{"check*"}) {
		t.Errorf("rule requires %v", rule.StatusContexts)
	}
	// The host's CI directory and python-standard's own paths, in the rule's
	// order, sorted: the sample's host CI reads one directory, named here
	// through ci so this file stays host-neutral (TestHostNeutral).
	if len(ci.ProtectedPaths) != 1 {
		t.Fatalf("the sample's CI protects %v, want one directory", ci.ProtectedPaths)
	}
	want := []string{".devcontainer/", ".editorconfig", ci.ProtectedPaths[0], ".thopus.yaml", "AGENTS.md", "Makefile",
		"docs/agents/", "docs/style/", "mypy.ini", "ruff.toml"}
	if !slices.Equal(rule.ProtectedPaths, want) {
		t.Errorf("rule protects %q, want %q", rule.ProtectedPaths, want)
	}
	if rule.OperatorPushes {
		t.Error("the rule lets the protecting account push to main")
	}
}

// #268: what is missing is named in the order the scaffold reads it, a
// GitProvider's Secret too.
func TestResolveNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	s := readSample(t, rand.Text())
	s.objs.Secrets = nil
	s.objs.Connectors = nil
	s.objs.Domains = nil
	unit := find(t, s.units, "orders-api")
	system := find(t, s.systems, unit.Spec.ProblemRef.Name)
	_, missing := modelfacts.Resolve(unit, system, s.objs)
	want := []string{"Secret " + s.objs.GitProviders[0].Spec.CredentialsSecretRef.Name, "Connector postgres",
		"Domain webshop"}
	if !slices.Equal(missing, want) {
		t.Errorf("missing %v, want %v", missing, want)
	}
}

// copyAll is a deep copy of items.
func copyAll[T any, PT interface {
	*T
	DeepCopy() *T
}](items []T) []T {
	if items == nil {
		return nil
	}
	out := make([]T, len(items))
	for i := range items {
		out[i] = *PT(&items[i]).DeepCopy()
	}
	return out
}

// copyObjects is a deep copy of objs.
func copyObjects(objs modelfacts.Objects) modelfacts.Objects {
	out := modelfacts.Objects{
		GitProviders: copyAll(objs.GitProviders), Bundles: copyAll(objs.Bundles),
		Frameworks: copyAll(objs.Frameworks), Standards: copyAll(objs.Standards),
		Computes: copyAll(objs.Computes), Deployments: copyAll(objs.Deployments),
		Connectors: copyAll(objs.Connectors), Domains: copyAll(objs.Domains),
		Secrets: maps.Clone(objs.Secrets),
	}
	if objs.Project != nil {
		out.Project = objs.Project.DeepCopy()
	}
	return out
}

// #314: the Unit reconciler lists the catalog kinds with
// client.UnsafeDisableDeepCopy, so the objects it hands modelfacts are the
// cache's own. Everything the reconciler does with them before a scaffold
// and through it (resolve, check, layers, CI, build, the checks, the
// Provider's config and the rule), done for each of the webshop sample's
// Units, leaves every object as it was read.
func TestScaffoldWritesNoListedObject314(t *testing.T) {
	t.Parallel()
	s := readSample(t, rand.Text())
	before := copyObjects(s.objs)
	now := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	for i := range s.units {
		unit := &s.units[i]
		t.Run(unit.Name, func(t *testing.T) {
			t.Parallel()
			system := find(t, s.systems, unit.Spec.ProblemRef.Name)
			res, missing := modelfacts.Resolve(unit, system, s.objs)
			if len(missing) > 0 {
				t.Fatalf("missing %v", missing)
			}
			if err := modelfacts.Check(unit, res); err != nil {
				t.Fatal(err)
			}
			view := unit.DeepCopy()
			view.Status.Bundle = res.Bundle.DeepCopy()
			layers, err := modelfacts.FetchLayers(context.Background(), &templatesDir{t: t}, res)
			if err != nil {
				t.Fatal(err)
			}
			ci, err := modelfacts.CI(res.Provider)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := modelfacts.Build(view, res, layers, ci, ports.Repository{NpmScope: modelfacts.Packages(res.Provider).NpmScope},
				modelfacts.License(unit, s.objs.Project, now), modelfacts.Settings{}); err != nil {
				t.Fatal(err)
			}
			_ = res.Checks(unit)
			_ = modelfacts.FrameworkEntry(res.Entries)
			_ = modelfacts.Config(res.Provider, res.Credentials)
			_ = modelfacts.Rule(ci, nil)
		})
	}
	// The subtests run in parallel, after this function returns: what they
	// leave is checked once they all ended.
	t.Cleanup(func() {
		_ = modelfacts.Catalog(s.objs)
		_ = modelfacts.Bundles(s.objs.Bundles)
		if !reflect.DeepEqual(s.objs, before) {
			t.Error("the scaffold wrote to an object it was given; the reconciler's lists share them with the cache")
		}
	})
}

// #268: modelfacts is what the operator and the thopus binary, an outside
// agent's client, both link, so it stays the API's types,
// apimachinery, the business rules and the ports, with nothing of
// controller-runtime or client-go below it.
func TestImports(t *testing.T) {
	t.Parallel()
	const module = "github.com/JairJosafath/thopus/"
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.Imports) == 0 {
		t.Fatal("the package's imports were not read")
	}
	for _, p := range pkg.Imports {
		switch {
		case p == module+"api/v1beta1", p == module+"internal/model", p == module+"internal/scaffold",
			p == module+"internal/ports", strings.HasPrefix(p, "k8s.io/apimachinery/"):
		case strings.HasPrefix(p, module), strings.Contains(p, "k8s.io/"):
			t.Errorf("internal/modelfacts imports %s: it reads the API's objects into the business rules' values, "+
				"and the thopus binary links it without the operator (docs/architecture.md)", p)
		}
	}
	noClusterDeps(t, ".")
}

// noClusterDeps fails when pkg depends on controller-runtime or client-go.
func noClusterDeps(t *testing.T, pkg string) {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if strings.HasPrefix(dep, "sigs.k8s.io/controller-runtime") || strings.HasPrefix(dep, "k8s.io/client-go") {
			t.Errorf("%s depends on %s", pkg, dep)
		}
	}
}

// #660: the branch rule protects the guides in every Unit's folder of a
// shared repository, as it does the root's, even for a Standard that names no
// protected path. A Unit with no Standard, or at a root of its own, has none.
func TestSharedStandardPathsHoldTheGuides660(t *testing.T) {
	t.Parallel()
	unit := func(name, repository, folder, standard string) factoryv1beta1.Unit {
		u := factoryv1beta1.Unit{}
		u.Name = name
		u.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: standard}
		if standard == "" {
			u.Spec.StandardRef = nil
		}
		u.Spec.Place = &factoryv1beta1.UnitPlace{Repository: repository, Path: folder}
		return u
	}
	units := []factoryv1beta1.Unit{unit("orders", "webshop", "orders", "ts-standard"),
		unit("shop-tool", "webshop", "tool", "ts-standard"), unit("other", "elsewhere", "other", "ts-standard")}
	ci := model.CI{ProtectedPaths: []string{".ci/"}}
	got := modelfacts.SharedStandardPaths(&units[0], units, ci, nil)
	for _, want := range []string{"orders/AGENTS.md", "orders/docs/agents/", "orders/docs/style/", "tool/AGENTS.md",
		"tool/docs/agents/", "tool/docs/style/"} {
		if !slices.Contains(got, want) {
			t.Errorf("SharedStandardPaths() = %v, lacks %s", got, want)
		}
	}
	if slices.Contains(got, "other/AGENTS.md") {
		t.Errorf("SharedStandardPaths() = %v, has another repository's folder", got)
	}
	for name, u := range map[string]factoryv1beta1.Unit{"no Standard": unit("orders", "webshop", "orders", ""),
		"a root of its own": unit("orders", "orders", "", "ts-standard")} {
		if got := modelfacts.SharedStandardPaths(&u, units, ci, nil); got != nil {
			t.Errorf("SharedStandardPaths() with %s = %v, want none", name, got)
		}
	}
}

// #816: a shared template's files are used only while its agent guides are
// the ones a person accepted; an entry of the project's own passes.
func TestCheckGuides816(t *testing.T) {
	t.Parallel()
	files := scaffold.Tree{"AGENTS.md": {Data: []byte("Keep it small.")}, "Makefile": {Data: []byte("check:")}}
	accepted := scaffold.GuidesDigest(scaffold.Layer{Side: model.SideStandard, Name: "sh", Files: files})
	for name, tt := range map[string]struct {
		annotations map[string]string
		ok          bool
	}{
		"the project's own": {nil, true},
		"accepted": {map[string]string{factoryv1beta1.AnnotationSharedTemplate: "shell@v1",
			factoryv1beta1.AnnotationGuidesAccepted: accepted}, true},
		"never accepted": {map[string]string{factoryv1beta1.AnnotationSharedTemplate: "shell@v1"}, false},
		"other guides accepted": {map[string]string{factoryv1beta1.AnnotationGuidesAccepted: "sha256:other"},
			false},
	} {
		standard := &factoryv1beta1.Standard{}
		standard.Name = "sh"
		standard.Annotations = tt.annotations
		err := modelfacts.CheckGuides(modelfacts.CatalogEntry(model.SideStandard, standard), files)
		if tt.ok && err != nil || !tt.ok && !errors.Is(err, modelfacts.ErrGuidesNotAccepted) {
			t.Errorf("%s: %v, want ok %v", name, err, tt.ok)
		}
	}
}
