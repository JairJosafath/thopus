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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// factory is an API server with the fixture's Tasks and nothing else, for the
// real thopus-session to read. It answers reads alone: another request fails
// the test.
type factory struct {
	t     *testing.T
	tasks []map[string]any

	mu     sync.Mutex
	writes []string
}

func (f *factory) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		f.mu.Lock()
		f.writes = append(f.writes, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		http.Error(w, "read only", http.StatusForbidden)
		return
	}
	const group, api = "factory.thopus.io", "factory.thopus.io/v1beta1"
	version := map[string]any{"groupVersion": api, "version": "v1beta1"}
	served := map[string]any{"name": group, "versions": []any{version}, "preferredVersion": version}
	resource := func(name, kind string) map[string]any {
		return map[string]any{"name": name, "namespaced": true, "kind": kind, "verbs": []string{"get", "list"}}
	}
	path := strings.TrimPrefix(r.URL.Path, "/apis/"+api+"/")
	var answer map[string]any
	switch {
	case r.URL.Path == "/api":
		answer = map[string]any{"kind": "APIVersions", "versions": []string{}}
	case r.URL.Path == "/apis":
		answer = map[string]any{"kind": "APIGroupList", "apiVersion": "v1", "groups": []any{served}}
	case r.URL.Path == "/apis/"+group:
		answer = map[string]any{"kind": "APIGroup", "apiVersion": "v1"}
		maps.Copy(answer, served)
	case r.URL.Path == "/apis/"+api:
		answer = map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": api,
			"resources": []any{resource("tasks", "Task"), resource("units", "Unit")}}
	case strings.HasSuffix(path, "units"):
		answer = map[string]any{"kind": "UnitList", "apiVersion": api, "items": []any{}}
	case strings.HasSuffix(path, "tasks"):
		namespace, _, one := strings.Cut(strings.TrimPrefix(path, "namespaces/"), "/")
		items := []any{}
		for _, task := range f.tasks {
			if !one || namespaceOf(task) == namespace {
				items = append(items, task)
			}
		}
		answer = map[string]any{"kind": "TaskList", "apiVersion": api, "items": items}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(answer); err != nil {
		f.t.Error(err)
	}
}

func namespaceOf(task map[string]any) string {
	meta, _ := task["metadata"].(map[string]any)
	namespace, _ := meta["namespace"].(string)
	return namespace
}

// The kubectl and gh of the test. kubectl knows the reads the script makes,
// takes its answers from files, and fails on any other call, a write above all.
const fakeKubectl = `#!/usr/bin/env bash
echo "$*" >>"$T/kubectl.log"
case "$*" in
"config current-context") [ -s "$T/context" ] && cat "$T/context" ;;
*"get customresourcedefinition tasks.factory.thopus.io -o name")
  [ ! -s "$T/crd-error" ] || { cat "$T/crd-error" >&2; exit 1; } ;;
*"get tasks.factory.thopus.io -A -o jsonpath="*) cat "$T/namespaces" ;;
*"get tasks.factory.thopus.io -n "*) a=$*; ns=${a#* -n }; grep -x "${ns%% *}" "$T/namespaces" || true ;;
*) echo "kubectl: unexpected $*" >&2; exit 1 ;;
esac
`

const fakeGH = `#!/usr/bin/env bash
case "$*" in
"api repos/o/r/releases --paginate") cat "$T/releases" ;;
*) echo "gh: unexpected $*" >&2; exit 1 ;;
esac
`

// owner is the owner's machine: a checkout, and a kubectl whose cluster has the
// fixture's Tasks.
type owner struct {
	t       *testing.T
	root    string // the checkout the script writes into
	dir     string // the fakes and their answers
	factory *factory
}

func newOwner(t *testing.T) *owner {
	t.Helper()
	raw, err := os.ReadFile("../../ui/src/model/testdata/report/tasks.json")
	if err != nil {
		t.Fatal(err)
	}
	var list struct{ Items []map[string]any }
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	o := &owner{t: t, root: checkout(t), dir: t.TempDir(), factory: &factory{t: t, tasks: list.Items}}
	server := httptest.NewServer(o.factory)
	t.Cleanup(server.Close)
	var namespaces strings.Builder
	for _, task := range list.Items {
		fmt.Fprintln(&namespaces, namespaceOf(task))
	}
	for name, text := range map[string]string{
		"kubectl": fakeKubectl, "gh": fakeGH, "context": "home\n", "namespaces": namespaces.String(),
		"releases": `[{"tag_name": "v0.4.0", "published_at": "2026-10-06T12:00:00Z"},
			{"tag_name": "v0.5.0", "published_at": "2026-11-05T12:00:00Z"},
			{"tag_name": "v0.4.1", "draft": true, "published_at": null}]`,
		"kubeconfig": `{"apiVersion": "v1", "kind": "Config", "current-context": "home",
			"clusters": [{"name": "home", "cluster": {"server": "` + server.URL + `"}}],
			"contexts": [{"name": "home", "context": {"cluster": "home", "user": "me"}}],
			"users": [{"name": "me", "user": {}}]}`,
	} {
		//nolint:gosec // two of them are programs
		if err := os.WriteFile(filepath.Join(o.dir, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return o
}

// publish runs the script, and returns its exit code and what it said.
func (o *owner) publish(args ...string) (int, string) {
	o.t.Helper()
	cmd := exec.Command("../publish-results.sh", args...)
	cmd.Env = append(os.Environ(), "PATH="+o.dir+":"+os.Getenv("PATH"), "T="+o.dir, "ROOT="+o.root, "REPO=o/r",
		"KUBECONFIG="+filepath.Join(o.dir, "kubeconfig"), "NO_PROXY=127.0.0.1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		o.t.Fatal(err)
	}
	o.factory.mu.Lock()
	defer o.factory.mu.Unlock()
	if len(o.factory.writes) > 0 {
		o.t.Errorf("it asked the cluster to change: %v", o.factory.writes)
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

// nothing holds the checkout to what it was: no report and no number.
func (o *owner) nothing(why string) {
	o.t.Helper()
	entries, err := os.ReadDir(filepath.Join(o.root, model.ReportDir))
	if err != nil {
		o.t.Fatal(err)
	}
	if len(entries) > 0 || text(o.t, o.root, readme) != readmeText || text(o.t, o.root, siteNumbers) != "" {
		o.t.Errorf("%s: something was written: %v", why, entries)
	}
}

func contains(t *testing.T, said string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(said, want) {
			t.Errorf("it doesn't say %q:\n%s", want, said)
		}
	}
}

// #66: the owner's one command, from a cluster to the commands that open the
// pull request, with the real thopus-session and the real generator.
func TestPublish(t *testing.T) {
	t.Parallel()
	o := newOwner(t)
	code, said := o.publish("v0.5.0", "--projects", "shop,docs")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, said)
	}
	// The release is out, so the period is its own: from v0.4.0's to its.
	contains(t, said, "| Merged a change | 14 |", "**83%** with no commit by a person",
		"The report names no project", "git switch -c docs/results-v0.5.0",
		"git add docs/results/v0.5.0.json docs/results/v0.5.0.md README.md docs/site/numbers.yaml",
		"gh pr create --repo o/r --base main", "v0.5.0 is out already")
	if want := strings.Replace(readmeText, begin, begin+readmeNumbers, 1); text(t, o.root, readme) != want {
		t.Errorf("README is\n%s", text(t, o.root, readme))
	}
	if err := run(o.root, true, "", &bytes.Buffer{}); err != nil {
		t.Errorf("the check of what it wrote: %v", err)
	}
	document := text(t, o.root, "docs/results/v0.5.0.json")
	contains(t, document, `"from": "2026-10-06T12:00:00Z"`, `"to": "2026-11-05T12:00:00Z"`, `"projects": 2`)
	for _, name := range []string{"shop", "docs-19", "checkout", "implementer"} {
		if strings.Contains(document+text(t, o.root, "docs/results/v0.5.0.md"), name) {
			t.Errorf("the report names %s", name)
		}
	}

	// The next release isn't out: it begins where this report ended, ends now,
	// and finds one change, which is refused.
	was := text(t, o.root, readme)
	code, said = o.publish("v0.6.0", "--projects", "shop")
	if code != 1 {
		t.Errorf("exit %d for a period with one Task:\n%s", code, said)
	}
	contains(t, said, "can't be published: it counts 1 merged change, too few", "Nothing was written",
		"from 2026-11-05T12:00:00Z to now", "--from first")
	if text(t, o.root, readme) != was || text(t, o.root, "docs/results/v0.6.0.json") != "" {
		t.Error("a refused report was written")
	}

	// From the first Task, and named, because its owner says so.
	code, said = o.publish("v0.6.0", "--projects", "shop", "--from", "first", "--names")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, said)
	}
	contains(t, said, "The report names these projects",
		"cuts v0.6.0: the release's notes link the report only when the tag has it")
	contains(t, text(t, o.root, "docs/results/v0.6.0.json"), `"namespace": "shop"`)
}

func TestPublishRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
		code  int
		want  string
	}{
		"no tag":     {nil, nil, 2, "usage:"},
		"a bad tag":  {nil, []string{"v1"}, 2, "usage:"},
		"no context": {map[string]string{"context": ""}, []string{"v0.5.0"}, 1, "kubectl has no current context"},
		"no cluster": {map[string]string{"crd-error": "Unable to connect to the server"}, []string{"v0.5.0"}, 1,
			"can't read the cluster of context home: Unable to connect to the server"},
		"no thopus": {map[string]string{"crd-error": "Error from server (NotFound): no such"}, []string{"v0.5.0"}, 1,
			"the cluster of context home runs no thopus"},
		"no Task":   {map[string]string{"namespaces": ""}, []string{"v0.5.0"}, 1, "holds no Task"},
		"no choice": {nil, []string{"v0.5.0"}, 1, "hack/publish-results.sh v0.5.0 --projects docs,shop"},
		"a project it lacks": {nil, []string{"v0.5.0", "--projects", "shop,shpo"}, 1,
			"project shpo has no Task on this cluster"},
		"no releases": {map[string]string{"releases": `{"message": "Bad credentials"}`},
			[]string{"v0.5.0", "--projects", "shop"}, 1, "can't read the releases of o/r"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := newOwner(t)
			for file, text := range c.files {
				write(t, o.dir, file, text)
			}
			code, said := o.publish(c.args...)
			if code != c.code || !strings.Contains(said, c.want) {
				t.Errorf("exit %d, want %d and %q:\n%s", code, c.code, c.want, said)
			}
			o.nothing(name)
		})
	}
}

// A cluster with one project needs no choice: the command is the tag alone.
func TestPublishTheOnlyProject(t *testing.T) {
	t.Parallel()
	o := newOwner(t)
	write(t, o.dir, "namespaces", "shop\nshop\n")
	if code, said := o.publish("v0.5.0"); code != 0 {
		t.Errorf("exit %d:\n%s", code, said)
	}
	contains(t, text(t, o.root, "docs/results/v0.5.0.json"), `"projects": 1`)
}
