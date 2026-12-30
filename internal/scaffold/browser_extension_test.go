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
	"encoding/json"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// #929: react-vite as an extension is a browser extension whose release is one
// zip of what the build wrote, and as a static-site it stays a website.
func TestReactViteAsABrowserExtension929(t *testing.T) {
	t.Parallel()
	of := func(typ, deployment string) map[string]string {
		_, result := renderCombo(t, typ, []side{
			{model.SideFramework, "react-vite"},
			{model.SideStandard, "ts-standard"},
			{model.SideDeployment, deployment},
		})
		files := map[string]string{}
		for name, f := range result.Files {
			files[name] = string(f.Data)
		}
		return files
	}
	extension := of("extension", model.DeploymentHostRelease)
	var manifest struct {
		ManifestVersion int    `json:"manifest_version"`
		Name            string `json:"name"`
		Description     string `json:"description"`
		Version         string `json:"version"`
		Action          struct {
			DefaultPopup string `json:"default_popup"`
		} `json:"action"`
		Permissions     []string `json:"permissions"`
		HostPermissions []string `json:"host_permissions"`
	}
	if err := json.Unmarshal([]byte(extension["manifest.json"]), &manifest); err != nil {
		t.Fatalf("manifest.json: %v\n%s", err, extension["manifest.json"])
	}
	if manifest.ManifestVersion != 3 || manifest.Name == "" || manifest.Action.DefaultPopup != "index.html" {
		t.Errorf("manifest.json is %+v, want Manifest V3, a name and index.html as the popup", manifest)
	}
	if manifest.Version != "" {
		t.Errorf("manifest.json has version %q; the build writes package.json's", manifest.Version)
	}
	if len(manifest.Permissions)+len(manifest.HostPermissions) != 0 {
		t.Errorf("manifest.json asks for %v and %v, want nothing", manifest.Permissions, manifest.HostPermissions)
	}
	for file, want := range map[string][]string{
		"vite.config.ts":      {"fileName: 'manifest.json'", "version_name: pkg.version", "outDir: 'out'"},
		"Makefile":            {"dist: release-version deps build", "cd out && zip -qrX ../dist/$(NAME)-$(PACKAGE_VERSION).zip .", "manifest.json index.html"},
		".gitignore":          {"/out/", "/dist/"},
		"eslint.config.mjs":   {"globalIgnores(['out/', 'dist/'])", "reactHooks.configs.flat.recommended"},
		"README.md":           {"Load\n   unpacked", "sample-app-<version>.zip"},
		"RELEASING.md":        {"the browser extension as a `.zip`", "Set the version in `package.json`"},
		"AGENTS.md":           {"browser extension of"},
		"docs/style/react.md": {"## The browser extension"},
	} {
		assertContains(t, file, extension[file], want)
	}

	site := of("static-site", model.DeploymentK8sManifests)
	if _, ok := site["manifest.json"]; ok {
		t.Error("a static-site has a manifest.json")
	}
	for _, file := range []string{"vite.config.ts", "Makefile", ".gitignore", "README.md", "AGENTS.md", "src/index.css", "docs/style/react.md"} {
		for _, word := range []string{"out/", "zip", "browser extension", "manifest.json", "popup"} {
			if strings.Contains(site[file], word) {
				t.Errorf("a static-site's %s says %q", file, word)
			}
		}
	}
}
