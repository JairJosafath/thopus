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

package chart

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/JairJosafath/thopus/internal/adapters/git"
)

const (
	projectCatalogConfigMap = "thopus-project-catalog"
	projectCatalogSource    = "templates/catalog/configmap.yaml"
	projectCatalogApply     = "templates/catalog/apply.yaml"
	templatesURL            = "https://github.com/JairJosafath/thopus"
)

var templatesDir = filepath.Join("..", "..", "templates")

// TestProjectCatalogIsTheGiteaCatalog779 renders the chart without Gitea and
// with catalog.projects (#779): the entries and bundles are the ones a project
// of gitea.projects gets, the template's address and ref apart, each pinned to
// its version in templates/versions.txt.
func TestProjectCatalogIsTheGiteaCatalog779(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	ctx := t.Context()
	versions := templateVersions(t)

	entries := func(objects string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, o := range decodeObjects(t, objects) {
			switch o.GetKind() {
			case "GitProvider", "Agent", "TestEnvironment":
				continue
			}
			spec, _, _ := unstructured.NestedMap(o.Object, "spec")
			out[key(o)] = spec
		}
		return out
	}
	want := entries(renderCatalog(ctx, t, helm, "any").objects)
	const mirror = "https://git.example.com/platform/thopus-templates"
	for url, sets := range map[string][]string{
		templatesURL: nil,
		mirror:       {"catalog.templates.url=" + mirror + "/"},
	} {
		got := entries(render(ctx, t, helm, projectCatalogConfigMap, []string{projectCatalogSource, projectCatalogApply},
			append([]string{"gitea.enabled=false", "catalog.projects={" + project + "}"}, sets...)...).objects)
		if len(got) != len(want) || len(got) < 20 {
			t.Fatalf("%s: %d entries, want the %d of a project on the chart's Gitea", url, len(got), len(want))
		}
		for name, spec := range got {
			if template, ok := spec["template"].(map[string]any); ok {
				if template["url"] != url {
					t.Errorf("%s: template.url is %v, want %s", name, template["url"], url)
				}
				ref, _ := template["ref"].(string)
				tmpl, version, _ := strings.Cut(ref, "/")
				if version == "" || versions[tmpl] != version {
					t.Errorf("%s: template.ref is %s, want <name>/<version> of templates/versions.txt", name, ref)
				}
				giteaTemplate, _ := want[name]["template"].(map[string]any)
				if giteaTemplate["ref"] != version {
					t.Errorf("%s: pinned to %s, and to %v on the chart's Gitea", name, version, giteaTemplate["ref"])
				}
			}
			a, b := withoutTemplate(spec), withoutTemplate(want[name])
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s differs from the chart's Gitea's: %v, want %v", name, a, b)
			}
		}
	}
}

// TestProjectCatalogValues779 checks what the values turn off and refuse.
func TestProjectCatalogValues779(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for _, tt := range []struct {
		name   string
		sets   string
		render bool
		fails  string
	}{
		{name: "no projects", sets: "gitea.enabled=false"},
		{name: "catalog off", sets: "gitea.enabled=false,catalog.enabled=false,catalog.projects={shop}"},
		{name: "the seed's own project", sets: "gitea.projects={shop},catalog.projects={shop}"},
		{name: "beside the chart's Gitea", sets: "gitea.projects={shop},catalog.projects={shop,other}", render: true},
		{name: "a user in the url", sets: "gitea.enabled=false,catalog.projects={shop}," +
			"catalog.templates.url=https://me@git.example.com/a/b",
			fails: "without a user or token"},
		{name: "ssh", sets: "gitea.enabled=false,catalog.projects={shop}," +
			"catalog.templates.url=git@git.example.com:a/b",
			fails: "http(s)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, err := exec.CommandContext(t.Context(), helm, "template", release, chartDir, "--set", tt.sets).CombinedOutput()
			if tt.fails != "" {
				if err == nil || !strings.Contains(string(out), tt.fails) {
					t.Errorf("helm template = %v, want an error with %q", err, tt.fails)
				}
				return
			}
			if err != nil {
				t.Fatalf("helm template: %v\n%s", err, out)
			}
			if got := bytes.Contains(out, []byte("name: "+projectCatalogConfigMap+"\n")); got != tt.render {
				t.Errorf("renders ConfigMap %s: %v, want %v", projectCatalogConfigMap, got, tt.render)
			}
			if tt.render && bytes.Count(out, []byte("  name: "+release+"-catalog\n  namespace: shop\n")) != 0 {
				t.Error("the Job may write in a project of gitea.projects, whose catalog is the seed's")
			}
		})
	}
}

// TestProjectCatalogJob779 pushes the real templates to an empty repository
// with hack/seed/push-templates.sh and applies the chart's catalog against
// envtest's API server with hack/seed/project-catalog.sh, as Job
// thopus-catalog's ServiceAccount under the rendered RBAC. The operator's
// own Git client reads each entry's template there. An entry a person made is
// left as it is, an upgrade keeps UIDs, and one whose tags are missing changes
// nothing.
func TestProjectCatalogJob779(t *testing.T) {
	t.Parallel()
	helm, env, assets := startEnv(t)
	cs := kubernetes.NewForConfigOrDie(env.Config)
	dyn := dynamic.NewForConfigOrDie(env.Config)
	ctx := t.Context()
	for _, ns := range []string{releaseNS, project} {
		if _, err := cs.CoreV1().Namespaces().Create(ctx,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	renderWith := func(sets ...string) rendered {
		return render(ctx, t, helm, projectCatalogConfigMap, []string{projectCatalogSource, projectCatalogApply},
			append([]string{"gitea.enabled=false", "catalog.projects={" + project + "}"}, sets...)...)
	}
	first := renderWith()
	createRBAC(ctx, t, cs, first.rbac)
	run := seedScript(ctx, t, env, assets, releaseNS, release+"-catalog", "project-catalog.sh")

	// A person's own go-cli, from before the setting.
	own := objectRef("Framework", "go-cli")
	own.SetAPIVersion("factory.thopus.io/v1beta1")
	own.Object["spec"] = map[string]any{
		"displayName": "Ours", "supportedTypes": []any{"cli"},
		"template": map[string]any{"url": "https://git.example.com/us/go-cli", "ref": "v9.0.0"},
	}
	if _, err := dyn.Resource(gvr("frameworks")).Namespace(project).Create(ctx, own, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	// Nothing is pushed yet: it says which tags are missing and applies nothing.
	host := filepath.Join(t.TempDir(), "templates.git")
	if out, err := exec.CommandContext(ctx, "git", "init", "-q", "--bare", host).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	out, err := run(t, first.objects, host)
	if err == nil || !strings.Contains(out, "go-standard/") || !strings.Contains(out, "push-templates") {
		t.Fatalf("project-catalog.sh on a host without the tags = %v, want an error naming them\n%s", err, out)
	}
	if n := count(t, dyn, "standards"); n != 0 {
		t.Fatalf("%d Standards were applied without their templates", n)
	}

	push := exec.CommandContext(ctx, filepath.Join("..", "..", "hack", "seed", "push-templates.sh"), host)
	push.Env = append(os.Environ(), "TEMPLATES_DIR="+templatesDir)
	if out, err := push.CombinedOutput(); err != nil {
		t.Fatalf("push-templates.sh: %v\n%s", err, out)
	}
	if out, err = run(t, first.objects, host); err != nil {
		t.Fatalf("project-catalog.sh: %v\n%s", err, out)
	}
	if !strings.Contains(out, "left alone, not the chart's: Framework go-cli in "+project) {
		t.Errorf("it doesn't say it left Framework go-cli alone:\n%s", out)
	}

	uids := map[string]types.UID{}
	for _, o := range decodeObjects(t, first.objects) {
		got := getObject(ctx, t, dyn, o)
		uids[key(o)] = got.GetUID()
		if key(o) == "Framework/go-cli" {
			if ref, _, _ := unstructured.NestedString(got.Object, "spec", "template", "ref"); ref != "v9.0.0" {
				t.Errorf("a person's Framework go-cli was overwritten: ref %s", ref)
			}
			if len(got.GetLabels()) != 0 {
				t.Errorf("a person's Framework go-cli got labels %v", got.GetLabels())
			}
			continue
		}
		ref, _, _ := unstructured.NestedString(o.Object, "spec", "template", "ref")
		if ref == "" {
			continue // a Bundle
		}
		tree, err := git.Client{}.FetchTemplate(ctx, host, ref, "", nil)
		if err != nil {
			t.Errorf("%s: %v", key(o), err)
			continue
		}
		name, _, _ := strings.Cut(ref, "/")
		var files []string
		for p := range tree {
			files = append(files, p)
		}
		slices.Sort(files)
		if want := trackedFiles(t, name); !slices.Equal(files, want) {
			t.Errorf("%s: tag %s holds %q, want templates/%s's %q", key(o), ref, files, name, want)
		}
	}

	// An upgrade to a version nobody pushed keeps every pin.
	next := strings.ReplaceAll(first.objects, `"go-standard/v`, `"go-standard/v9`)
	if out, err := run(t, next, host); err == nil || !strings.Contains(out, "go-standard/v9") {
		t.Errorf("an upgrade without its tags = %v, want an error naming go-standard's\n%s", err, out)
	}
	pin := func() string {
		std := getObject(ctx, t, dyn, objectRef("Standard", "go-standard"))
		ref, _, _ := unstructured.NestedString(std.Object, "spec", "template", "ref")
		return ref
	}
	if ref := pin(); strings.HasPrefix(ref, "go-standard/v9") {
		t.Errorf("Standard go-standard moved to %s, which its host doesn't have", ref)
	}
	// A host the Job can't read, a private one, isn't checked, and says so.
	out, err = run(t, next, filepath.Join(t.TempDir(), "private.git"))
	if err != nil || !strings.Contains(out, "not checked") {
		t.Errorf("project-catalog.sh on a host it can't read = %v, want it applied and said\n%s", err, out)
	}
	if ref := pin(); !strings.HasPrefix(ref, "go-standard/v9") {
		t.Errorf("Standard go-standard is at %s, want the upgrade's", ref)
	}
	for _, o := range decodeObjects(t, next) {
		if got := getObject(ctx, t, dyn, o).GetUID(); got != uids[key(o)] {
			t.Errorf("%s was re-created: UID %s, was %s", key(o), got, uids[key(o)])
		}
	}
}

// TestSeedImageHasProjectCatalogScripts779 checks that the seed image carries
// the Job's script and push-templates, at the paths the Job and docs/guides/github.md
// name, and that Release pushes the tags before the chart that names them.
func TestSeedImageHasProjectCatalogScripts779(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	for file, wants := range map[string][]string{
		"hack/seed/Dockerfile": {
			"COPY --chmod=0755 hack/seed/project-catalog.sh /usr/local/bin/project-catalog.sh\n",
			"COPY --chmod=0755 hack/seed/push-templates.sh /usr/local/bin/push-templates\n",
		},
		"hack/seed/Dockerfile.dockerignore":       {"!hack/seed/project-catalog.sh\n", "!hack/seed/push-templates.sh\n"},
		"dist/chart/templates/catalog/apply.yaml": {"/usr/local/bin/project-catalog.sh"},
		"docs/guides/github.md":                          {"--entrypoint push-templates"},
		".github/workflows/release.yml": {
			"hack/seed/push-templates.sh \"$SOURCE\"", "- name: Push the images and the chart\n",
		},
	} {
		got, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a file the test names
		if err != nil {
			t.Fatal(err)
		}
		at := 0
		for _, want := range wants {
			i := bytes.Index(got[at:], []byte(want))
			if i < 0 {
				t.Errorf("%s lacks %q, or has it too early", file, want)
				break
			}
			at += i
		}
	}
}

func withoutTemplate(spec map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range spec {
		if k != "template" {
			out[k] = v
		}
	}
	return out
}

func count(t *testing.T, dyn dynamic.Interface, resource string) int {
	t.Helper()
	list, err := dyn.Resource(gvr(resource)).Namespace(project).List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

// templateVersions is templates/versions.txt by template.
func templateVersions(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(templatesDir, "versions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		if name, version, ok := strings.Cut(lines.Text(), " "); ok {
			out[name] = version
		}
	}
	return out
}

// trackedFiles lists the files of templates/name, by paths relative to it.
func trackedFiles(t *testing.T, name string) []string {
	t.Helper()
	dir := filepath.Join(templatesDir, name)
	var out []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}
