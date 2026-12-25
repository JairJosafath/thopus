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

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// workspace is a Problem's repository with a planned storefront and a game
// the catalog has nothing for.
func workspace(t *testing.T) string {
	t.Helper()
	files, err := model.ProblemWorkspaceFiles(model.ProblemWorkspace{Problem: "shop", GitProvider: model.ProviderGitHub,
		Catalog: []model.CatalogEntry{
			{Side: model.SideFramework, Name: "react-vite", SupportedTypes: []string{model.TypeStaticSite}},
			{Side: model.SideStandard, Name: "ts-standard", SupportedTypes: []string{model.TypeStaticSite},
				SupportedFrameworks: []string{"react-vite"}},
			{Side: model.SideDeployment, Name: "k8s-manifests", SupportedTypes: []string{model.TypeStaticSite}}},
		Objects: []model.PlanObject{
			{Kind: model.KindUnit, Name: "storefront", Type: model.TypeStaticSite, Framework: "react-vite",
				Standard: "ts-standard", Deployment: "k8s-manifests"},
			{Kind: model.KindUnit, Name: "game", Type: model.TypeStaticSite, Framework: "godot-web",
				Standard: "godot-standard", Deployment: "k8s-manifests"}}})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestParts814(t *testing.T) {
	t.Parallel()
	dir := workspace(t)
	var out strings.Builder
	if err := run("parts", []string{dir}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"storefront (static-site)", "Framework react-vite", "game (static-site)",
		"Framework godot-web is not installed", "to make: a Framework godot-web for a static-site", "2 missing"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report doesn't say %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	if err := run("parts", []string{"-json", dir}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var reports []model.PartReport
	if err := json.Unmarshal([]byte(out.String()), &reports); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 {
		t.Errorf("%d reports, want one per part", len(reports))
	}

	list := filepath.Join(t.TempDir(), "parts.yaml")
	if err := os.WriteFile(list, []byte("- {name: arcade, type: static-site, tools: [godot]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run("parts", []string{"-parts", list, dir}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "arcade") || strings.Contains(out.String(), "storefront") {
		t.Errorf("-parts reports on the plan:\n%s", out.String())
	}
}

func TestPartsRefuses814(t *testing.T) {
	t.Parallel()
	if err := run("parts", nil, io.Discard, io.Discard); !errors.Is(err, errFlags) {
		t.Errorf("no workspace: error %v", err)
	}
	if err := run("parts", []string{t.TempDir()}, io.Discard, io.Discard); err == nil {
		t.Error("a folder that is no workspace is reported on")
	}
	dir, secret := workspace(t), filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "plan", "model.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := run("parts", []string{dir}, io.Discard, io.Discard); err == nil {
		t.Error("a plan that links out of the workspace is read")
	}
}
