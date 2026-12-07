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
		"Makefile",
		"docs/agents/domain/webshop/README.md",
		"orders/.thopus.yaml",
		"orders/Dockerfile",
		"orders/app/main.py",
		"orders/deploy/k8s/compute.yaml",
		"orders/deploy/k8s/connector-postgres.yaml",
		"orders/deploy/k8s/service.yaml",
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
	if root.Unit != "" || !slices.Equal(root.Units, units) ||
		!slices.Equal(root.ScaffoldedFrom, []string{"python-standard@v1.15.0", "webshop@v1.2.0"}) {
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
	for _, s := range []string{"UNITS ?= orders-api\n", "path.orders-api := orders\n", "-f $(ROOT)Makefile $@"} {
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
		"catalog/Dockerfile",
		"catalog/app/main.py",
		"catalog/deploy/k8s/compute.yaml",
		"catalog/deploy/k8s/connector-postgres.yaml",
		"catalog/deploy/k8s/service.yaml",
		"catalog/pyproject.toml",
	}
	if got := res.Files.Paths(); !slices.Equal(got, want) {
		t.Fatalf("paths =\n  %v\nwant\n  %v", got, want)
	}
	root, err := ParseIdentity(res.Files[IdentityPath].Data)
	if err != nil {
		t.Fatal(err)
	}
	wantUnits := []RepositoryUnit{{Name: "catalog-api", Path: "catalog"}, {Name: "orders-api", Path: "orders"}}
	if !slices.Equal(root.Units, wantUnits) {
		t.Errorf("root identity names %v; want %v", root.Units, wantUnits)
	}
	if mk := string(res.Files[SharedMakefilePath].Data); !strings.Contains(mk, "UNITS ?= catalog-api orders-api\n") {
		t.Errorf("GNUmakefile = %s", mk)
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
	// The Standard writes the Unit's root identity path: two owners.
	layers[1].Files["GNUmakefile"] = File{Data: []byte("x")}
	_, err := BuildInFolder(inFolder("orders-api", "orders"), layers, Options{}, nil, true)
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.Path != SharedMakefilePath {
		t.Errorf("BuildInFolder() error = %v; want a conflict on %s", err, SharedMakefilePath)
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
