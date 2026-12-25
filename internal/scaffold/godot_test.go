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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestGodotIsTheTestEnvironments815 checks that a game is built with the Godot
// the env-godot test environment runs: godot-standard's tools/godot.sh pins
// the version and the sums of hack/env-godot/Dockerfile, and what names the
// version for a person or for Godot names that one (#815).
func TestGodotIsTheTestEnvironments815(t *testing.T) {
	t.Parallel()
	read := func(p string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	value := func(text, pattern string) string {
		m := regexp.MustCompile("(?m)^" + pattern + "=(.+)$").FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("nothing sets %s", pattern)
		}
		return m[1]
	}
	image, script := read("hack/env-godot/Dockerfile"), read("templates/godot-standard/tools/godot.sh")
	for arg, name := range map[string]string{
		"GODOT_VERSION": "VERSION", "GODOT_SHA256": "SHA256_X86_64", "GODOT_SHA256_ARM64": "SHA256_ARM64",
	} {
		if want, got := value(image, "ARG "+arg), value(script, name); got != want {
			t.Errorf("tools/godot.sh has %s=%s, want env-godot's %s", name, got, want)
		}
	}
	version := value(image, "ARG GODOT_VERSION")
	minor := version[:strings.LastIndex(version, ".")]
	for p, want := range map[string]string{
		"templates/godot-web/project.godot.tmpl":         `config/features=PackedStringArray("` + minor + `"`,
		"templates/godot-web/README.md.tmpl":             "Godot " + version,
		"templates/godot-standard/AGENTS.md.tmpl":        "Godot is " + version + ",",
		"templates/godot-standard/.thopus/README.md":     "the version, " + version + ",",
		"templates/godot-standard/docs/style/SOURCES.md": "in the " + minor,
	} {
		if !strings.Contains(read(p), want) {
			t.Errorf("%s doesn't say %q", p, want)
		}
	}
}

// TestGodotWebWritesAnImageOnlyForKubernetes checks that a game released as an
// archive gets no Dockerfile, which nothing would build (#815).
func TestGodotWebWritesAnImageOnlyForKubernetes(t *testing.T) {
	t.Parallel()
	for deployment, want := range map[string]bool{model.DeploymentK8sManifests: true, model.DeploymentHostRelease: false} {
		_, result := renderCombo(t, model.TypeStaticSite, []side{{model.SideFramework, "godot-web"},
			{model.SideStandard, "godot-standard"}, {model.SideDeployment, deployment}})
		for _, p := range []string{"Dockerfile", ".dockerignore", "deploy/nginx.conf"} {
			if _, ok := result.Files[p]; ok != want {
				t.Errorf("%s: %s written = %v, want %v", deployment, p, ok, want)
			}
		}
	}
}

// TestGodotScriptFailsOnAnyErrorGodotPrints runs godot-standard's
// tools/godot.sh with a stand-in for Godot: an error it prints fails the run
// also when it exits 0, as Godot does after a script that doesn't compile, and
// the one about a machine without fontconfig doesn't (#815).
func TestGodotScriptFailsOnAnyErrorGodotPrints(t *testing.T) {
	t.Parallel()
	const fontconfig = "libfontconfig.so.1: cannot open shared object file: No such file or directory\n" +
		"ERROR: Unable to load fontconfig, system font support is disabled.\n   at: get_system_font_path (os.cpp:843)\n"
	cases := []struct {
		name, prints, exit string
		fails              bool
		shows, hides       string
	}{
		{"nothing wrong", "3 tests, 0 failed\n", "0", false, "3 tests, 0 failed", ""},
		{"a failure", "3 tests, 1 failed\n", "1", true, "1 failed", ""},
		{"a script that doesn't compile", "SCRIPT ERROR: Parse Error: Expected end of file.\n", "0", true, "Parse Error", ""},
		{"an error", "ERROR: Failed to load scene.\n", "0", true, "Failed to load scene", ""},
		{"no fontconfig", fontconfig + "6 files load\n", "0", false, "6 files load", "font"},
		{"no fontconfig and an error", fontconfig + "ERROR: Failed to load scene.\n", "0", true, "Failed to load scene", "font"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			prints, godot := filepath.Join(dir, "prints"), filepath.Join(dir, "godot")
			if err := os.WriteFile(prints, []byte(c.prints), 0o600); err != nil {
				t.Fatal(err)
			}
			standIn := "#!/bin/sh\n[ \"$1\" != --version ] || { echo 4.7.2.stable.official; exit; }\ncat '" +
				prints + "'\nexit " + c.exit + "\n"
			if err := os.WriteFile(godot, []byte(standIn), 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", filepath.Join("..", "..", "templates", "godot-standard", "tools", "godot.sh"), "--import")
			cmd.Env = append(os.Environ(), "GODOT="+godot, "GODOT_CACHE="+filepath.Join(dir, "cache"))
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.fails {
				t.Errorf("err = %v, want a failure %v:\n%s", err, c.fails, out)
			}
			if !strings.Contains(string(out), c.shows) || c.hides != "" && strings.Contains(string(out), c.hides) {
				t.Errorf("printed %q, want %q and not %q", out, c.shows, c.hides)
			}
		})
	}
}
