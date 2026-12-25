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

package model

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// partsInstalled is a small catalog: a web app and a Python service in the
// cluster, a function on AWS that deploys itself, and a CLI.
func partsInstalled() Installed {
	return Installed{
		Catalog: []CatalogEntry{
			{Side: SideFramework, Name: "react-vite", SupportedTypes: []string{TypeStaticSite}},
			{Side: SideFramework, Name: "python-fastapi", SupportedTypes: []string{TypeService}},
			{Side: SideFramework, Name: "aws-lambda-ts", SupportedTypes: []string{TypeFunction}, DeploysItself: true},
			{Side: SideStandard, Name: "ts-standard", SupportedTypes: []string{TypeStaticSite},
				SupportedFrameworks: []string{"react-vite"}},
			{Side: SideStandard, Name: "python-standard", SupportedTypes: []string{TypeService},
				SupportedFrameworks: []string{"python-fastapi"}},
			{Side: SideCompute, Name: "small", SupportedTypes: []string{TypeStaticSite, TypeService}},
			{Side: SideDeployment, Name: "k8s-manifests", SupportedTypes: []string{TypeStaticSite, TypeService}},
			{Side: SideConnector, Name: "postgres", SupportedTypes: []string{TypeService}},
			{Side: SideConnector, Name: "dynamodb", SupportedTypes: []string{TypeService, TypeFunction},
				WiredBy: []string{"aws-lambda-ts"}},
			{Side: SideDomain, Name: "webshop"},
		},
		Bundles: []Bundle{{Name: "web-app", Framework: "react-vite", Standard: "ts-standard", Compute: "small",
			Deployment: "k8s-manifests"}},
		Environments: []string{"browser", "godot"},
	}
}

// TestCheckParts814 says, for each kind of part, how each row of #814's table
// stands.
func TestCheckParts814(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		part Part
		have func(*Installed)
		want []string
	}{
		{"a service with everything", Part{Type: TypeService, Framework: "python-fastapi", Standard: "python-standard",
			Compute: "small", Deployment: "k8s-manifests", Connectors: []string{"postgres"}, Domains: []string{"webshop"},
			Environments: []string{"browser"}, Tools: []string{"uv", "make"}}, nil,
			[]string{"first code: exists", "rules and make check: exists", "tools in CI and the sandbox: exists",
				"special ways to test: exists", "a way to run and to release: exists", "a way to run and to release: exists",
				"data: exists", "knowledge of the field: exists"}},
		{"a Bundle stands for its sides", Part{Type: TypeStaticSite, Bundle: "web-app"}, nil,
			[]string{"first code: exists", "rules and make check: exists", "tools in CI and the sandbox: unknown",
				"special ways to test: not needed", "a way to run and to release: exists",
				"a way to run and to release: exists", "data: not needed", "knowledge of the field: not needed"}},
		{"a game nothing is made for", Part{Type: TypeStaticSite, Framework: "godot-web", Standard: "godot-standard",
			Deployment: "k8s-manifests", Environments: []string{"godot"}, Domains: []string{"games"},
			Tools: []string{"make", "godot"}}, nil,
			[]string{"first code: missing", "rules and make check: missing", "tools in CI and the sandbox: missing",
				"special ways to test: exists", "a way to run and to release: exists", "data: not needed",
				"knowledge of the field: missing"}},
		{"a type no Framework has", Part{Type: TypeMobileApp}, func(i *Installed) { i.Environments = nil },
			[]string{"first code: missing", "rules and make check: unknown", "tools in CI and the sandbox: unknown",
				"special ways to test: missing", "a way to run and to release: missing", "data: not needed",
				"knowledge of the field: not needed"}},
		{"nothing chosen yet", Part{Type: TypeStaticSite}, nil,
			[]string{"first code: to choose", "rules and make check: unknown", "tools in CI and the sandbox: unknown",
				"special ways to test: not needed", "a way to run and to release: to choose", "data: not needed",
				"knowledge of the field: not needed"}},
		{"a Framework that deploys itself", Part{Type: TypeFunction, Framework: "aws-lambda-ts",
			Connectors: []string{"dynamodb"}}, nil,
			[]string{"first code: exists", "rules and make check: missing", "tools in CI and the sandbox: unknown",
				"special ways to test: not needed", "a way to run and to release: exists", "data: exists",
				"knowledge of the field: not needed"}},
		{"entries that don't fit each other", Part{Type: TypeService, Framework: "python-fastapi", Standard: "ts-standard",
			Deployment: "k8s-manifests", Connectors: []string{"dynamodb"}}, nil,
			[]string{"first code: exists", "rules and make check: missing", "tools in CI and the sandbox: unknown",
				"special ways to test: not needed", "a way to run and to release: exists", "data: missing",
				"knowledge of the field: not needed"}},
		{"a Bundle that isn't installed", Part{Type: TypeStaticSite, Bundle: "game"}, nil,
			[]string{"its set of templates: missing", "first code: to choose", "rules and make check: unknown",
				"tools in CI and the sandbox: unknown", "special ways to test: not needed",
				"a way to run and to release: to choose", "data: not needed", "knowledge of the field: not needed"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			have := partsInstalled()
			if c.have != nil {
				c.have(&have)
			}
			c.part.Name = "p"
			reports := CheckParts([]Part{c.part}, have)
			if len(reports) != 1 {
				t.Fatalf("%d reports for one part", len(reports))
			}
			var got []string
			for _, n := range reports[0].Needs {
				got = append(got, n.For+": "+string(n.Status))
				if (n.Status == NeedMissing) != (n.Make != "") {
					t.Errorf("%s is %s, and to make is %q", n.For, n.Status, n.Make)
				}
				if n.What == "" {
					t.Errorf("%s says nothing about what there is", n.For)
				}
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("needs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestReadPlanWorkspace814 reads the files the operator writes, so the check
// sees the catalog the planner sees.
func TestReadPlanWorkspace814(t *testing.T) {
	t.Parallel()
	have := partsInstalled()
	files, err := ProblemWorkspaceFiles(ProblemWorkspace{Problem: "shop", Namespace: "webshop", GitProvider: ProviderGitHub,
		Domains: []string{"webshop", "games"}, Catalog: have.Catalog, Bundles: have.Bundles,
		Environments: []WorkspaceEnvironment{{Name: "godot"}},
		Objects:      []PlanObject{{Kind: KindUnit, Name: "storefront", Type: TypeStaticSite, Bundle: "web-app"}}})
	if err != nil {
		t.Fatal(err)
	}
	parts, got, err := ReadPlanWorkspace(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].Name != "storefront" || strings.Join(parts[0].Domains, " ") != "webshop games" {
		t.Errorf("parts = %+v, want storefront about webshop and games", parts)
	}
	if len(got.Catalog) != len(have.Catalog) || len(got.Bundles) != 1 || strings.Join(got.Environments, " ") != "godot" {
		t.Errorf("installed = %+v", got)
	}
	want := CheckParts(parts, Installed{Catalog: have.Catalog, Bundles: have.Bundles, Environments: []string{"godot"}})
	for i, n := range CheckParts(parts, got)[0].Needs {
		if n != want[0].Needs[i] {
			t.Errorf("read from the workspace: %+v, want %+v", n, want[0].Needs[i])
		}
	}

	// A plan wins over what is built, and its Domains over problem.md's.
	files[PlanModelFile] = "apiVersion: " + PlanAPIVersion + "\nkind: Unit\nmetadata: {name: game}\nspec: {type: static-site}\n"
	files[PlanDomainsFile] = "domains: [games]\n"
	parts, _, err = ReadPlanWorkspace(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].Name != "game" || strings.Join(parts[0].Domains, " ") != "games" {
		t.Errorf("parts = %+v, want the plan's game about games", parts)
	}
	delete(files, WorkspaceCatalogFile)
	if _, _, err := ReadPlanWorkspace(files); err == nil {
		t.Error("a workspace without a catalog reads as an empty one")
	}
}

func TestParseParts814(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, want string }{
		"a part":           {"- {name: game, type: static-site, tools: [godot]}", ""},
		"none":             {"", "names no part"},
		"no name":          {"- {type: cli}", "part 1 has no name"},
		"an unknown type":  {"- {name: game, type: game}", `type "game"`},
		"an unknown field": {"- {name: game, type: cli, engine: godot}", "field engine not found"},
	} {
		_, err := ParseParts([]byte(c.text))
		if (c.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
}

// TestToolchainTools814 holds the list to the images' Dockerfiles: each names
// every tool of its list, in its last stage or what that copies.
func TestToolchainTools814(t *testing.T) {
	t.Parallel()
	for image, dockerfile := range map[string]string{
		"base": filepath.Join("..", "..", "hack", "toolchain-base", "Dockerfile"),
		"go":   filepath.Join("..", "..", "hack", "toolchain-go", "Dockerfile"),
	} {
		data, err := os.ReadFile(dockerfile)
		if err != nil {
			t.Fatal(err)
		}
		// In a package's name, or in that of the image or the tool it is from.
		from := map[string]string{"npm": "node", "go": "golang", "xz": "xz-utils"}
		for _, tool := range ToolchainTools[image] {
			name := tool
			if from[tool] != "" {
				name = from[tool]
			}
			if !regexp.MustCompile(`(?m)^[^#]*\b` + regexp.QuoteMeta(name) + `\b`).Match(data) {
				t.Errorf("%s names no %s, which ToolchainTools gives the image %s", dockerfile, name, image)
			}
		}
	}
}
