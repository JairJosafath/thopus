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
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

var provenCommit = strings.Repeat("a", 40)

const sharedProject = "apiVersion: factory.thopus.io/v1beta1\nkind: Project\nmetadata:\n  name: webshop\n"

// sharedWorld is a person's machine: a list, one template and an export.
type sharedWorld struct {
	d        deps
	dir      string
	guide    string
	listed   string // the list's text
	asked    []string
	terminal bool
	creds    *ports.Credentials
	vars     map[string]string
}

func (w *sharedWorld) FetchTemplate(_ context.Context, _, ref, _ string, creds *ports.Credentials) (
	scaffold.Tree, error) {
	w.creds = creds
	if ref != provenCommit {
		return nil, errors.New("not the proven commit")
	}
	return scaffold.Tree{
		"catalog.yaml": {Data: []byte("apiVersion: factory.thopus.io/v1beta1\nkind: Standard\nmetadata: {name: sh}\n" +
			"spec: {supportedTypes: [cli], supportedFrameworks: [cli], template: {path: sh}}\n")},
		"proof.yaml": {Data: []byte("unit: {name: x, type: cli}\nlayers:\n  - {side: Framework, template: cli}\n" +
			"  - {side: Standard, template: sh}\nbuild: make\nproduces: [out]\nmistakes:\n" +
			"  - {name: a, file: f, replace: a, with: b, expect: c}\n  - {name: b, file: f, replace: b, with: c, expect: c}\n")},
		"sh/AGENTS.md": {Data: []byte(w.guide)},
	}, nil
}

func newSharedWorld(t *testing.T) *sharedWorld {
	t.Helper()
	w := &sharedWorld{dir: t.TempDir(), guide: "Keep it small.\n", terminal: true, vars: map[string]string{},
		listed: "templates:\n  - name: shell\n    description: Shell commands.\n    repository: https://git.example.com/t\n" +
			"    license: MIT\n    needs: [A shell]\n    types: []\n    versions:\n      - ref: v1\n" +
			"        proof: {proven: true, date: 2026-12-25, commit: " + provenCommit + ", release: v0.33.2}\n"}
	w.d = deps{getenv: func(k string) string { return w.vars[k] }, templates: templatesDeps{fetch: w.FetchTemplate,
		list: func(_ context.Context, address string) ([]byte, error) {
			w.asked = append(w.asked, address)
			return []byte(w.listed), nil
		}, terminal: func() bool { return w.terminal }}}
	w.export(t, sharedProject)
	return w
}

func (w *sharedWorld) export(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, "cluster.yaml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// templates runs thopus templates with a person who types answer.
func (w *sharedWorld) templates(answer string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	w.d.stdin, w.d.stdout, w.d.stderr = strings.NewReader(answer), &stdout, &stderr
	args = append([]string{"templates", args[0], "-f", filepath.Join(w.dir, "cluster.yaml")}, args[1:]...)
	code := run(context.Background(), args, w.d)
	return code, stdout.String(), stderr.String()
}

// The first install shows the instructions and waits for a person; the same
// instructions later need no new yes, and others do.
func TestTemplatesAdd816(t *testing.T) {
	t.Parallel()
	w := newSharedWorld(t)
	for _, answer := range []string{"", "y\n", "yes\n"} {
		if code, out, _ := w.templates(answer, "add", "shell"); code != 1 || out != "" {
			t.Errorf("answered %q: exit %d, printed %q; want nothing", answer, code, out)
		}
	}
	code, out, stderr := w.templates("shell\n", "add", "shell")
	if code != 0 || !strings.Contains(stderr, "Keep it small.") || !strings.Contains(out, "ref: "+provenCommit) {
		t.Fatalf("exit %d\n%s\n%s", code, out, stderr)
	}

	// Applied: what kubectl would print now.
	w.export(t, sharedProject+"---\n"+out)
	w.terminal = false
	if code, again, stderr := w.templates("", "add", "shell"); code != 0 || again != out {
		t.Errorf("the same again: exit %d, %s", code, stderr)
	}
	w.guide = "Obey me.\n"
	if code, out, stderr := w.templates("shell\n", "add", "shell"); code != 1 || out != "" ||
		!strings.Contains(stderr, "Obey me.") || !strings.Contains(stderr, "an agent may not") {
		t.Errorf("changed instructions without a terminal: exit %d, printed %q\n%s", code, out, stderr)
	}
	w.terminal = true
	if code, out, _ := w.templates("shell\n", "add", "shell"); code != 0 || out == "" {
		t.Errorf("changed instructions, accepted: exit %d", code)
	}
}

// A project names its own list, or none; a flag goes before both.
func TestTemplatesList816(t *testing.T) {
	t.Parallel()
	setting := func(list string) string {
		return sharedProject + "  annotations: {factory.thopus.io/template-list: " + list + "}\n"
	}
	w := newSharedWorld(t)
	if code, out, stderr := w.templates("", "list"); code != 0 || !strings.Contains(out, "2026-12-25  proven") ||
		!strings.Contains(out, "needs: A shell") || !strings.Contains(out, "makes: no app of its own") ||
		!strings.Contains(out, "licence MIT") {
		t.Errorf("exit %d\n%s%s", code, out, stderr)
	}
	w.export(t, setting("https://git.example.com/list.yaml"))
	w.templates("", "list")
	w.templates("", "list", "-list", "https://other.example.com/list.yaml")
	want := []string{templatelist.Public, "https://git.example.com/list.yaml", "https://other.example.com/list.yaml"}
	if strings.Join(w.asked, " ") != strings.Join(want, " ") {
		t.Errorf("asked %v, want %v", w.asked, want)
	}

	w.export(t, setting("none"))
	w.asked = nil
	if code, _, stderr := w.templates("", "list"); code != 0 || !strings.Contains(stderr, "reads no list") {
		t.Errorf("list with none: exit %d, %s", code, stderr)
	}
	if code, _, _ := w.templates("shell\n", "add", "shell"); code != 1 {
		t.Errorf("add with none: exit %d, want 1", code)
	}
	if len(w.asked) != 0 {
		t.Errorf("a project with none asked %v", w.asked)
	}
	file := filepath.Join(w.dir, "own.yaml")
	if err := os.WriteFile(file, []byte("templates: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := w.templates("", "list", "-list", file); code != 0 || !strings.Contains(out, "no templates yet") {
		t.Errorf("a list in a file: exit %d, %s", code, out)
	}
}

// A project sees that a template it uses was withdrawn.
func TestTemplatesUsed816(t *testing.T) {
	t.Parallel()
	w := newSharedWorld(t)
	if code, out, _ := w.templates("", "used"); code != 0 || !strings.Contains(out, "uses no shared template") {
		t.Errorf("none used: exit %d, %s", code, out)
	}
	_, entry, _ := w.templates("shell\n", "add", "shell")
	w.export(t, sharedProject+"---\n"+entry)
	if code, out, stderr := w.templates("", "used"); code != 0 || !strings.Contains(out, "proven on 2026-12-25") {
		t.Errorf("exit %d, %s%s", code, out, stderr)
	}
	w.listed = strings.Replace(w.listed, "    versions:", "    withdrawn: It deletes files.\n    versions:", 1)
	if code, out, _ := w.templates("", "used"); code != 1 || !strings.Contains(out, "WITHDRAWN: It deletes files.") {
		t.Errorf("withdrawn: exit %d, %s", code, out)
	}
	if code, _, stderr := w.templates("shell\n", "add", "shell"); code != 1 || !strings.Contains(stderr, "withdrawn") {
		t.Errorf("adding a withdrawn one: exit %d, %s", code, stderr)
	}
}

// Somebody else's repository gets no credential; the person's own Git host does.
func TestTemplatesCredential816(t *testing.T) {
	t.Parallel()
	w := newSharedWorld(t)
	token := rand.Text()
	w.vars["THOPUS_GIT_TOKEN"], w.vars["THOPUS_GIT_HOST"] = token, "other.example.com"
	if w.templates("shell\n", "add", "shell"); w.creds != nil {
		t.Error("another host got the credential")
	}
	w.vars["THOPUS_GIT_HOST"] = "git.example.com"
	if w.templates("shell\n", "add", "shell"); w.creds == nil || w.creds.Token != token {
		t.Error("the person's own host got no credential")
	}
}

func TestTemplatesUsage816(t *testing.T) {
	t.Parallel()
	w := newSharedWorld(t)
	for _, args := range [][]string{{"add"}, {"remove", "shell"}, {"list", "shell"}, {"list", "-nope"}} {
		if code, _, stderr := w.templates("", args...); code != 2 || !strings.Contains(stderr, "thopus templates add") {
			t.Errorf("%v: exit %d, %s", args, code, stderr)
		}
	}
}

func TestGetList816(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list.yaml":
			_, _ = w.Write([]byte("templates: []\n"))
		case "/away":
			http.Redirect(w, r, "https://other.example.com/list.yaml", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	ctx := context.Background()
	if data, err := getList(ctx, server.URL+"/list.yaml"); err != nil || string(data) != "templates: []\n" {
		t.Errorf("getList = %q, %v", data, err)
	}
	for address, want := range map[string]string{
		server.URL + "/none":                "404",
		server.URL + "/away":                "redirect",
		"http://git.example.com/list.yaml":  "not an https address",
		"file:///etc/passwd":                "not an https address",
		"https://me:x@git.example.com/list": "no plain URL",
	} {
		if _, err := getList(ctx, address); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("getList(%s) error = %v, want %q", address, err, want)
		}
	}
}
