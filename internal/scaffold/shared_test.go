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

package scaffold

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// sharedLayers are webshopLayers with a Standard keeping a check workflow,
// a Deployment keeping an image workflow and a Compute keeping a workflow of
// its own, and a Domain.
func sharedLayers() []Layer {
	layers := webshopLayers()
	standard := Layer{Side: model.SideStandard, Name: "python-standard", Ref: "v1.15.0", Files: tree(
		"Makefile", "check:\n\tuv sync\n",
		"AGENTS.md.tmpl", "Unit {{ .Unit }}",
		".thopus/ci/githubActions/.github/workflows/check.yaml", "name: check",
	)}
	layers[2].Files[".thopus/ci/githubActions/.github/workflows/image.yaml"] = File{
		Data: []byte("name: image of the folder each tag names")}
	layers[1].Files[".thopus/ci/githubActions/.github/workflows/metrics.yaml.tmpl"] = File{
		Data: []byte("name: metrics of {{ .Path }}")}
	domain := Layer{Side: model.SideDomain, Name: "webshop", Ref: "v1.2.0", Files: tree("README.md", "shops")}
	return []Layer{layers[0], standard, layers[1], layers[2], layers[3], domain}
}

func inFolder(unit, dir string) Input {
	in := ordersAPI
	in.Unit, in.Path, in.Standard, in.Domains = unit, dir, "python-standard", []string{"webshop"}
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		panic(err)
	}
	in.CI = ci
	in.License = License{ID: "MIT", Holder: "Webshop", Year: 2026}
	return in
}

func TestBuildInFolderFirstUnit(t *testing.T) {
	t.Parallel()
	units := []RepositoryUnit{{Name: "orders-api", Path: "orders"}}
	res, err := BuildInFolder(inFolder("orders-api", "orders"), sharedLayers(), Options{}, units, true)
	if err != nil {
		t.Fatalf("BuildInFolder() error = %v", err)
	}
	want := []string{
		".devcontainer/compose.postgres.yaml",
		".devcontainer/compose.yaml",
		".devcontainer/devcontainer.json",
		".github/workflows/check.yaml",
		".github/workflows/image.yaml",
		".github/workflows/orders-api-metrics.yaml",
		".thopus.yaml",
		"AGENTS.md",
		"GNUmakefile",
		"LICENSE",
		"orders/.thopus.yaml",
		"orders/AGENTS.md",
		"orders/Dockerfile",
		"orders/Makefile",
		"orders/app/main.py",
		"orders/deploy/k8s/compute.yaml",
		"orders/deploy/k8s/connector-postgres.yaml",
		"orders/deploy/k8s/service.yaml",
		"orders/docs/agents/domain/webshop/README.md",
		"orders/pyproject.toml",
	}
	if got := res.Files.Paths(); !slices.Equal(got, want) {
		t.Fatalf("paths =\n  %v\nwant\n  %v", got, want)
	}
	if got := string(res.Files[".github/workflows/orders-api-metrics.yaml"].Data); got != "name: metrics of orders" {
		t.Errorf("the Unit's own workflow renders with its folder: %q", got)
	}
	root, err := ParseIdentity(res.Files[IdentityPath].Data)
	if err != nil {
		t.Fatal(err)
	}
	units[0].OwnStandard = true
	if root.Unit != "" || !slices.Equal(root.Units, units) ||
		!slices.Equal(root.ScaffoldedFrom, []string{"python-standard@v1.15.0"}) {
		t.Errorf("root identity = %+v", root)
	}
	own, err := ParseIdentity(res.Files["orders/.thopus.yaml"].Data)
	if err != nil {
		t.Fatal(err)
	}
	if own.Unit != "orders-api" || len(own.ScaffoldedFrom) != 6 {
		t.Errorf("the Unit's identity = %+v", own)
	}
	mk := string(res.Files[SharedMakefilePath].Data)
	for _, s := range []string{"UNITS ?= orders-api\n", "path.orders-api := orders\n",
		"makefile.orders-api := $(ROOT)orders/Makefile\n", "-f $(makefile.$(u)) $@"} {
		if !strings.Contains(mk, s) {
			t.Errorf("GNUmakefile lacks %q:\n%s", s, mk)
		}
	}
}

func TestBuildInFolderLaterUnit(t *testing.T) {
	t.Parallel()
	units := []RepositoryUnit{{Name: "orders-api", Path: "orders"}, {Name: "catalog-api", Path: "catalog"}}
	res, err := BuildInFolder(inFolder("catalog-api", "catalog"), sharedLayers(), Options{}, units, false)
	if err != nil {
		t.Fatalf("BuildInFolder() error = %v", err)
	}
	want := []string{
		".github/workflows/catalog-api-metrics.yaml",
		".thopus.yaml",
		"GNUmakefile",
		"catalog/.thopus.yaml",
		"catalog/AGENTS.md",
		"catalog/Dockerfile",
		"catalog/Makefile",
		"catalog/app/main.py",
		"catalog/deploy/k8s/compute.yaml",
		"catalog/deploy/k8s/connector-postgres.yaml",
		"catalog/deploy/k8s/service.yaml",
		"catalog/docs/agents/domain/webshop/README.md",
		"catalog/pyproject.toml",
	}
	if got := res.Files.Paths(); !slices.Equal(got, want) {
		t.Fatalf("paths =\n  %v\nwant\n  %v", got, want)
	}
	root, err := ParseIdentity(res.Files[IdentityPath].Data)
	if err != nil {
		t.Fatal(err)
	}
	wantUnits := []RepositoryUnit{{Name: "catalog-api", Path: "catalog", OwnStandard: true}, {Name: "orders-api", Path: "orders"}}
	if !slices.Equal(root.Units, wantUnits) {
		t.Errorf("root identity names %v; want %v", root.Units, wantUnits)
	}
	// orders-api, scaffolded before #659, still runs the root's Makefile.
	mk := string(res.Files[SharedMakefilePath].Data)
	for _, s := range []string{"UNITS ?= catalog-api orders-api\n", "makefile.orders-api := $(ROOT)Makefile\n",
		"makefile.catalog-api := $(ROOT)catalog/Makefile\n"} {
		if !strings.Contains(mk, s) {
			t.Errorf("GNUmakefile lacks %q:\n%s", s, mk)
		}
	}
}

func TestBuildInFolderNeedsAFolder(t *testing.T) {
	t.Parallel()
	if _, err := BuildInFolder(inFolder("orders-api", ""), sharedLayers(), Options{}, nil, true); err == nil {
		t.Error("BuildInFolder() of a Unit at the root: want an error")
	}
}

func TestBuildInFolderConflict(t *testing.T) {
	t.Parallel()
	layers := sharedLayers()
	// The Framework writes the Standard's Makefile in the Unit's folder: two owners.
	layers[0].Files["Makefile"] = File{Data: []byte("x")}
	_, err := BuildInFolder(inFolder("orders-api", "orders"), layers, Options{}, nil, true)
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.Path != "orders/Makefile" {
		t.Errorf("BuildInFolder() error = %v; want a conflict on orders/Makefile", err)
	}
}

func TestParseIdentityOfASharedRoot(t *testing.T) {
	t.Parallel()
	if _, err := ParseIdentity([]byte("project: p\nunits:\n- {name: a, path: a}\n")); err != nil {
		t.Errorf("a root naming units: %v", err)
	}
	if _, err := ParseIdentity([]byte("project: p\n")); err == nil {
		t.Error("neither unit nor units: want an error")
	}
	if _, err := ParseIdentity([]byte("project: p\nunit: a\nunits:\n- {name: a, path: a}\n")); err == nil {
		t.Error("both unit and units: want an error")
	}
}

// TestStandardInAFolder659 checks that each Unit of a shared repository gets
// its Standard's tool files in its folder, rendered for it: at the root the
// TypeScript, Python and AWS ones failed their own make check, and a second
// Unit's Makefile was the first one's. So do the guides (#660). CI's files and
// the harness's settings stay at the root, the keeper's.
func TestStandardInAFolder659(t *testing.T) {
	t.Parallel()
	files := tree("Makefile.tmpl", "NAME := {{ .Unit }}", "infra/standard.ts", "x", "AGENTS.md", "a",
		".claude/agents/explorer.md", "e", "docs/agents/reviewer.md", "r", "docs/style/go.md", "g",
		"docs/runbook.md", "b", ".thopus/ci/githubActions/.github/workflows/check.yaml", "name: check")
	own := []string{"catalog/AGENTS.md", "catalog/Makefile", "catalog/docs/agents/reviewer.md",
		"catalog/docs/runbook.md", "catalog/docs/style/go.md", "catalog/infra/standard.ts"}
	root := []string{".claude/agents/explorer.md", ".github/workflows/check.yaml"}
	for _, c := range []struct {
		files StandardFiles
		want  []string
	}{
		{StandardFolder, own},
		{StandardRootAndFolder, slices.Sorted(slices.Values(slices.Concat(root, own)))},
		{StandardAsRendered, []string{".claude/agents/explorer.md", ".github/workflows/check.yaml", "AGENTS.md",
			"Makefile", "docs/agents/reviewer.md", "docs/runbook.md", "docs/style/go.md", "infra/standard.ts"}},
	} {
		t.Run(string(c.files), func(t *testing.T) {
			t.Parallel()
			in := inFolder("catalog-api", "catalog")
			in.StandardFiles = c.files
			got, err := RenderStandard(in, "python-standard", model.StandardVersion{Ref: "v1.0.0"}, model.CIImages{}, files)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Paths(), c.want) {
				t.Errorf("paths = %v, want %v", got.Paths(), c.want)
			}
			if f, ok := got["catalog/Makefile"]; ok && string(f.Data) != "NAME := catalog-api" {
				t.Errorf("the Makefile in the folder = %q, want it rendered for catalog-api", f.Data)
			}
		})
	}
}

// TestGuidesOfEachFramework660 renders two Units of different Frameworks of
// each seeded Standard into one repository: each Unit's folder has the guides
// it would have in a repository of its own, and the root's AGENTS.md has no
// Framework's rules. The second Unit's agents read the first one's before.
func TestGuidesOfEachFramework660(t *testing.T) {
	t.Parallel()
	type unit struct {
		name, typ string
		sides     []side
	}
	of := func(name, typ, framework, standard string) unit {
		return unit{name, typ, []side{{model.SideFramework, framework}, {model.SideStandard, standard},
			{model.SideDeployment, "gitea-release"}, {model.SideDomain, "webshop-domain"}}}
	}
	for _, units := range [][2]unit{
		{of("storefront", "static-site", "react-vite", "ts-standard"), of("shop-tool", "cli", "node-cli", "ts-standard")},
		{of("shop-tool", "cli", "node-cli", "ts-standard"),
			of("shop-helper", "extension", "vscode-extension", "ts-standard")},
		{of("orders", "service", "python-fastapi", "python-standard"), of("shop-admin", "cli", "python-cli", "python-standard")},
		{of("price-fn", "function", "aws-lambda-ts", "aws-standard"), of("stock-fn", "function", "aws-lambda-go", "aws-standard")},
	} {
		t.Run(units[0].name+" and "+units[1].name, func(t *testing.T) {
			t.Parallel()
			repo := Tree{}
			var placed []RepositoryUnit
			for i, u := range units {
				in, layers := loadCombo(t, u.typ, u.sides, "")
				in.Unit, in.Path = u.name, u.name
				placed = append(placed, RepositoryUnit{Name: u.name, Path: u.name})
				res, err := BuildInFolder(in, layers, Options{}, placed, i == 0)
				if err != nil {
					t.Fatal(err)
				}
				maps.Copy(repo, res.Files)
			}
			for _, u := range units {
				in, layers := loadCombo(t, u.typ, u.sides, "")
				in.Unit = u.name
				alone, err := Build(in, layers, Options{})
				if err != nil {
					t.Fatal(err)
				}
				n := 0
				for _, p := range alone.Files.Paths() {
					if p != "AGENTS.md" && !strings.HasPrefix(p, "docs/agents/") && !strings.HasPrefix(p, "docs/style/") {
						continue
					}
					n++
					if got := string(repo[u.name+"/"+p].Data); got != string(alone.Files[p].Data) {
						t.Errorf("%s/%s isn't the guide %s has in a repository of its own", u.name, p, u.name)
					}
				}
				if n < 9 {
					t.Errorf("%s has %d guides in a repository of its own: the comparison shows nothing", u.name, n)
				}
			}
			for _, p := range repo.Paths() {
				if strings.HasPrefix(p, "docs/") {
					t.Errorf("%s is at the root, one Unit's", p)
				}
			}
			if got := string(repo["AGENTS.md"].Data); got != sharedAgentsGuide {
				t.Errorf("the root's AGENTS.md = %q, want the one that sends an agent to its Unit's", got)
			}
			if _, ok := repo[".claude/agents/explorer.md"]; !ok {
				t.Error("the harness's subagents aren't at the root, where it looks for them")
			}
		})
	}
}
