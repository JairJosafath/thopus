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
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TestRenderIdentityFlags264 checks that -project and -problem reach the
// rendered .thopus.yaml, and that without them it names webshop and shop, as
// make test-templates expects (#264).
func TestRenderIdentityFlags264(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name            string
		flags           []string
		project, system string
	}{
		{"no flags give the defaults", nil, "webshop", "shop"},
		{"both flags are written", []string{"-project", "customs", "-problem", "mcp"}, "customs", "mcp"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "app")
			// A one-file layer of its own: a test that reads the repository's
			// templates would make this package one of their readers.
			templates := t.TempDir()
			layer := filepath.Join(templates, "tiny")
			if err := os.MkdirAll(layer, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(layer, "hello.txt"), []byte("hello\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-templates", templates, "-out", out, "-unit", "checker"}, c.flags...)
			args = append(args, "Framework=tiny")
			if err := run("render", args, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(out, scaffold.IdentityPath))
			if err != nil {
				t.Fatal(err)
			}
			id, err := scaffold.ParseIdentity(data)
			if err != nil {
				t.Fatal(err)
			}
			if id.Project != c.project || id.Problem != c.system || id.Unit != "checker" {
				t.Errorf("identity = %q/%q/%q, want %q/%q/checker",
					id.Project, id.Problem, id.Unit, c.project, c.system)
			}
		})
	}
}

// TestRenderPath659 checks that -path renders a Unit into its folder of a
// shared repository, and a second one into the repository the first made.
func TestRenderPath659(t *testing.T) {
	t.Parallel()
	out, templates := filepath.Join(t.TempDir(), "shop"), t.TempDir()
	for _, f := range []string{"tiny/hello.txt", "strict/Makefile"} {
		p := filepath.Join(templates, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("check:\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, unit := range []string{"orders", "catalog"} {
		args := []string{"-templates", templates, "-out", out, "-unit", unit, "-path", unit,
			"Framework=tiny", "Standard=strict"}
		if err := run("render", args, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(out, scaffold.IdentityPath))
	if err != nil {
		t.Fatal(err)
	}
	id, err := scaffold.ParseIdentity(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(id.Units) != 2 {
		t.Errorf("the root names units %v, want both", id.Units)
	}
	for _, f := range []string{"orders/hello.txt", "orders/Makefile", "catalog/Makefile"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Error(err)
		}
	}
}

// TestRenderBadFlag264 checks that a flag that does not parse is the usage
// exit (main maps errFlags to 2, as the old global flag set did) and that the
// error is printed once, under the program's name (#264).
func TestRenderBadFlag264(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-bogus"}, {"-retention-days", "x"}} {
		var stdout, stderr bytes.Buffer
		err := run("prog", args, &stdout, &stderr)
		if !errors.Is(err, errFlags) {
			t.Fatalf("%v: err = %v, want errFlags", args, err)
		}
		got := strings.Count(stderr.String(), "invalid value") + strings.Count(stderr.String(), "not defined")
		if got != 1 {
			t.Errorf("%v: error printed %d times, want once:\n%s", args, got, stderr.String())
		}
		if !strings.Contains(stderr.String(), "Usage of prog:") {
			t.Errorf("%v: usage does not name the program:\n%s", args, stderr.String())
		}
	}
	var stderr bytes.Buffer
	if err := run("prog", []string{"-h"}, io.Discard, &stderr); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: err = %v, want flag.ErrHelp", err)
	}
}

// TestRenderCIImageFlags263 checks that a GitHub check rendered without the
// operator falls back to the release's pinned toolchain images, that
// -ci-image-go and -ci-image-base name others, and that an image that isn't
// pinned is refused (#263).
func TestRenderCIImageFlags263(t *testing.T) {
	t.Parallel()
	defaults := model.DefaultCIImages()
	cases := []struct {
		name    string
		flags   []string
		want    string
		refused string
	}{
		{"no flags give the release's images", nil, defaults.Go + " " + defaults.Base, ""},
		{"flags name others", []string{"-ci-image-go", "example.com/go:1.0.0", "-ci-image-base", "example.com/base:1.0.0"},
			"example.com/go:1.0.0 example.com/base:1.0.0", ""},
		{"a moving tag is refused", []string{"-ci-image-go", "example.com/go:latest"}, "", "-ci-image-go"},
		{"no tag is refused", []string{"-ci-image-base", "example.com/base"}, "", "-ci-image-base"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "app")
			// A one-file layer of its own, as in TestRenderIdentityFlags264.
			templates := t.TempDir()
			layer := filepath.Join(templates, "tiny")
			if err := os.MkdirAll(layer, 0o755); err != nil {
				t.Fatal(err)
			}
			tmpl := []byte("{{ .CIImages.Go }} {{ .CIImages.Base }}\n")
			if err := os.WriteFile(filepath.Join(layer, "images.txt.tmpl"), tmpl, 0o644); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-templates", templates, "-out", out}, c.flags...)
			err := run("render", append(args, "Framework=tiny"), io.Discard, io.Discard)
			if c.refused != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.refused+":") {
					t.Fatalf("err = %v, want %s refused", err, c.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(out, "images.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(string(data)); got != c.want {
				t.Errorf("rendered %q, want %q", got, c.want)
			}
		})
	}
}

// TestRenderRefusesBadNames273 checks that a -project, -problem or -unit
// that is not a DNS label, which the templates would splice raw into YAML,
// go.mod and TypeScript, is refused with exit 2 and the flag named, before
// anything is written, and that a valid set of names renders (#273).
func TestRenderRefusesBadNames273(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		flags []string
		flag  string // the flag the refusal names; "" renders
	}{
		{"valid names render", []string{"-project", "webshop", "-problem", "shop-2", "-unit", "checker"}, ""},
		{"a colon and space in -problem", []string{"-problem", "a: b"}, "-problem"},
		{"a template action in -problem", []string{"-problem", "{{ .Foo }}"}, "-problem"},
		{"a lone dash in -problem", []string{"-problem", "-"}, "-problem"},
		{"a newline in -problem", []string{"-problem", "shop\nkind: Secret"}, "-problem"},
		{"an empty -project", []string{"-project", ""}, "-project"},
		{"an upper-case -container", []string{"-unit", "Checker"}, "-unit"},
		{"a -container longer than 63", []string{"-unit", strings.Repeat("a", 64)}, "-unit"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "app")
			// A layer of its own that splices the names in, as in TestRenderIdentityFlags264.
			templates := t.TempDir()
			layer := filepath.Join(templates, "tiny")
			if err := os.MkdirAll(layer, 0o755); err != nil {
				t.Fatal(err)
			}
			tmpl := []byte("{{ .Project }}/{{ .Problem }}/{{ .Unit }}\n")
			if err := os.WriteFile(filepath.Join(layer, "names.txt.tmpl"), tmpl, 0o644); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-templates", templates, "-out", out}, c.flags...)
			err := run("render", append(args, "Framework=tiny"), io.Discard, io.Discard)
			var stderr bytes.Buffer
			code := exit(err, &stderr)
			if c.flag == "" {
				if code != 0 {
					t.Fatalf("exit %d, want 0: %s", code, stderr.String())
				}
				if _, err := os.Stat(filepath.Join(out, "names.txt")); err != nil {
					t.Fatal(err)
				}
				return
			}
			if code != 2 {
				t.Errorf("exit %d, want 2 (err = %v)", code, err)
			}
			msg := stderr.String()
			if !strings.HasPrefix(msg, "render: "+c.flag+": ") || !strings.Contains(msg, "is not a DNS label") {
				t.Errorf("stderr = %q, want the flag %s and the DNS-label rule", msg, c.flag)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("%s was written for a refused name (stat: %v)", out, err)
			}
		})
	}
}

// TestRenderSaysNoImage806 checks that a Framework k8s-manifests writes no
// Dockerfile for is said to have no image, with what to add, that the files
// are still rendered, and that one that brings its own is fine (#806).
func TestRenderSaysNoImage806(t *testing.T) {
	t.Parallel()
	const missing = "no image is built"
	cases := []struct {
		name       string
		dockerfile bool // the Framework brings one
		deployment string
		path       string
		says       string // the file the warning names; "" for no warning
	}{
		{"no Dockerfile", false, "k8s-manifests", "", "there is no Dockerfile,"},
		{"no Dockerfile in its folder", false, "k8s-manifests", "game", "there is no game/Dockerfile,"},
		{"its own Dockerfile", true, "k8s-manifests", "", ""},
		{"its own Dockerfile in its folder", true, "k8s-manifests", "game", ""},
		{"a Deployment that builds no image", false, "files", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// Layers of its own, as in TestRenderIdentityFlags264.
			templates := t.TempDir()
			files := []string{"godot-web/project.godot", "strict/Makefile", c.deployment + "/deploy/k8s/deployment.yaml"}
			if c.dockerfile {
				files = append(files, "godot-web/Dockerfile")
			}
			for _, f := range files {
				p := filepath.Join(templates, filepath.FromSlash(f))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("check:\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(t.TempDir(), "app")
			args := []string{"-templates", templates, "-out", out, "-type", "service", "-path", c.path,
				"Framework=godot-web", "Standard=strict", "Deployment=" + c.deployment}
			var stderr bytes.Buffer
			if err := run("render", args, io.Discard, &stderr); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(out, c.path, "deploy/k8s/deployment.yaml")); err != nil {
				t.Error(err)
			}
			if c.says == "" {
				if stderr.Len() > 0 {
					t.Errorf("stderr = %q, want nothing", stderr.String())
				}
				return
			}
			for _, want := range []string{missing, c.says, "add a Dockerfile"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, want %q in it", stderr.String(), want)
				}
			}
		})
	}
}
