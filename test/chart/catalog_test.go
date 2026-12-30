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
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

const (
	catalogConfigMap = "thopus-catalog"
	catalogSource    = "templates/gitea/catalog-configmap.yaml"
	seedSource       = "templates/gitea/seed.yaml"
	project          = "apps"
)

// TestSeedAppliesTheCatalogInPlace renders the chart as two releases apart,
// and applies ConfigMap thopus-catalog's objects with the seed's
// hack/seed/catalog.sh, as the seed's ServiceAccount under the rendered RBAC,
// against envtest's API server: the second apply keeps every object's UID,
// changes the Agents' image in place and keeps a field a person set that the
// chart doesn't. A GitProvider an older chart made as a Helm hook is taken
// over, not re-created.
func TestSeedAppliesTheCatalogInPlace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	helm, dyn, first, seed := seededProject(t)
	apply := func(t *testing.T, objects string) {
		t.Helper()
		if out, err := seed(t, objects); err != nil {
			t.Fatalf("catalog.sh: %v\n%s", err, out)
		}
	}

	// What the chart up to v0.12 made: a hook, created by helm.
	gitea := gvr("gitproviders")
	hook := hookGitProvider("gitea", "http://old.example:3000", "gitea-credentials")
	old, err := dyn.Resource(gitea).Namespace(project).Create(ctx, hook, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}

	apply(t, first.objects)
	uids := map[string]types.UID{}
	for _, o := range decodeObjects(t, first.objects) {
		got := getObject(ctx, t, dyn, o)
		uids[key(o)] = got.GetUID()
	}
	if got := uids["GitProvider/gitea"]; got != old.GetUID() {
		t.Errorf("GitProvider gitea, a hook of the older chart, was re-created: UID %s, was %s", got, old.GetUID())
	}
	if len(uids) < 5 {
		t.Fatalf("ConfigMap %s holds %d objects, want the GitProvider, catalog and Agents", catalogConfigMap, len(uids))
	}
	// The seed's browser (docs/plans/done/test-environments.md, T14), which its
	// Role lets it apply.
	if _, ok := uids["TestEnvironment/browser"]; !ok {
		t.Errorf("ConfigMap %s makes no TestEnvironment browser", catalogConfigMap)
	}

	// A person adds env to the planner, which the chart doesn't set.
	env0 := []byte(`{"spec":{"env":[{"name":"HAND","value":"edit"}]}}`)
	if _, err := dyn.Resource(gvr("agents")).Namespace(project).Patch(ctx, "planner",
		types.MergePatchType, env0, metav1.PatchOptions{}); err != nil {
		t.Fatal(err)
	}

	// An older chart made an Agent designer, which nothing ran (#737): the
	// chart makes it no more, and the upgrade leaves the one there is, which a
	// person may have named in a Crew.
	designer := objectRef("Agent", "designer")
	designer.SetAPIVersion("factory.thopus.io/v1beta1")
	designer.Object["spec"] = getObject(ctx, t, dyn, objectRef("Agent", "planner")).Object["spec"]
	if _, err := dyn.Resource(gvr("agents")).Namespace(project).Create(ctx, designer, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	second := renderCatalog(ctx, t, helm, "second")
	apply(t, second.objects)
	getObject(ctx, t, dyn, designer)
	var agents []string
	for _, o := range decodeObjects(t, second.objects) {
		if o.GetKind() == "Agent" {
			agents = append(agents, o.GetName())
		}
	}
	slices.Sort(agents)
	if want := []string{"implementer", "planner", "reviewer", "stand-in"}; !slices.Equal(agents, want) {
		t.Errorf("the chart makes Agents %q, want %q: one for each spot that something fills", agents, want)
	}
	for _, o := range decodeObjects(t, second.objects) {
		got := getObject(ctx, t, dyn, o)
		if want, ok := uids[key(o)]; !ok {
			t.Errorf("%s is new in the second render", key(o))
		} else if got.GetUID() != want {
			t.Errorf("%s was re-created: UID %s, was %s", key(o), got.GetUID(), want)
		}
		if o.GetKind() != "Agent" {
			continue
		}
		image, _, _ := unstructured.NestedString(got.Object, "spec", "image")
		if !strings.HasSuffix(image, ":second") {
			t.Errorf("Agent %s has image %s, want the second render's tag", o.GetName(), image)
		}
	}
	planner := getObject(ctx, t, dyn, objectRef("Agent", "planner"))
	if env, _, _ := unstructured.NestedSlice(planner.Object, "spec", "env"); len(env) != 1 {
		t.Errorf("Agent planner's env a person set was not kept: %v", env)
	}
	gp := getObject(ctx, t, dyn, objectRef("GitProvider", "gitea"))
	const giteaURL = "http://gitea.gitea.svc.cluster.local:3000"
	if url, _, _ := unstructured.NestedString(gp.Object, "spec", "url"); url != giteaURL {
		t.Errorf("GitProvider gitea's url is %s, want the chart's", url)
	}
}

// #941: what a person chose in the UI, as field manager thopus-ui, survives
// an upgrade field by field, and the rest of the object follows the release;
// "Back to the release's choice" (docs/design.md, "What a person chose
// survives an upgrade") gives the field back to it.
func TestSeedKeepsWhatAPersonChose941(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	helm, dyn, first, seed := seededProject(t)
	apply := func(objects string) string {
		t.Helper()
		out, err := seed(t, objects)
		if err != nil {
			t.Fatalf("catalog.sh: %v\n%s", err, out)
		}
		return out
	}
	patchAs := func(manager, resource, name, body string) {
		t.Helper()
		if _, err := dyn.Resource(gvr(resource)).Namespace(project).Patch(ctx, name, types.MergePatchType,
			[]byte(body), metav1.PatchOptions{FieldManager: manager}); err != nil {
			t.Fatalf("patch %s %s as %s: %v", resource, name, manager, err)
		}
	}
	agent := func(name string) *unstructured.Unstructured { return getObject(ctx, t, dyn, objectRef("Agent", name)) }
	want := func(name string, value any, path ...string) {
		t.Helper()
		got, _, _ := unstructured.NestedFieldNoCopy(agent(name).Object, append([]string{"spec"}, path...)...)
		if !reflect.DeepEqual(got, value) {
			t.Errorf("Agent %s's %s is %v, want %v", name, strings.Join(path, "."), got, value)
		}
	}
	chartSpec := func(r rendered, name string) map[string]any {
		t.Helper()
		for _, o := range decodeObjects(t, r.objects) {
			if key(o) == "Agent/"+name {
				spec, _, _ := unstructured.NestedMap(o.Object, "spec")
				return spec
			}
		}
		t.Fatalf("the chart makes no Agent %s", name)
		return nil
	}

	apply(first.objects)
	plannerSpec, reviewerSpec := chartSpec(first, "planner"), chartSpec(first, "reviewer")
	for _, field := range []string{"model", "timeoutMinutes"} {
		if plannerSpec[field] == nil {
			t.Fatalf("the chart sets no %s for the planner, which this test needs: %v", field, plannerSpec)
		}
	}
	releaseMemory, _, _ := unstructured.NestedFieldNoCopy(plannerSpec, "resources", "limits", "memory")
	releaseCPU, _, _ := unstructured.NestedFieldNoCopy(plannerSpec, "resources", "requests", "cpu")
	if releaseMemory == nil || releaseCPU == nil {
		t.Fatalf("the chart sets no resources for the planner, which this test needs: %v", plannerSpec)
	}

	// The planner gets another model and one other limit; the reviewer another
	// harness, which takes its model along; the implementer the model it has.
	patchAs("thopus-ui", "agents", "planner",
		`{"spec":{"model":"chosen-model","resources":{"limits":{"memory":"7Gi"}}}}`)
	patchAs("thopus-ui", "agents", "reviewer", `{"spec":{"harness":"opencode","model":"other/model"}}`)
	host := firstOfKind(t, first, "GitProvider")
	patchAs("thopus-ui", "gitproviders", host.GetName(), `{"spec":{"url":"https://chosen.example"}}`)
	// kubectl edit is no choice made in the UI: the release takes it back.
	patchAs("kubectl-edit", "agents", "implementer", `{"spec":{"model":"edited-model"}}`)

	second := renderCatalog(ctx, t, helm, "second")
	out := apply(second.objects)
	for _, line := range []string{"Agent planner in apps: model, resources",
		"GitProvider " + host.GetName() + " in apps: url"} {
		if !strings.Contains(out, "kept as set in the UI: "+line) {
			t.Errorf("the seed doesn't say %q:\n%s", line, out)
		}
	}
	want("planner", "chosen-model", "model")
	want("planner", "7Gi", "resources", "limits", "memory")
	want("planner", releaseCPU, "resources", "requests", "cpu")
	want("reviewer", "opencode", "harness")
	want("reviewer", "other/model", "model")
	want("implementer", chartSpec(second, "implementer")["model"], "model")
	for _, name := range []string{"planner", "reviewer", "implementer"} {
		want(name, chartSpec(second, name)["image"], "image")
	}
	if url, _, _ := unstructured.NestedString(getObject(ctx, t, dyn, host).Object, "spec", "url"); url !=
		"https://chosen.example" {
		t.Errorf("%s's url is %s, want the one chosen in the UI", key(host), url)
	}

	// Another seed without a change keeps the choice again.
	apply(second.objects)
	want("planner", "chosen-model", "model")

	// Back to the release's choice: the field's value from the annotation, and
	// thopus-ui's hold on it given up, which a patch to the same value alone
	// doesn't do.
	back := func(name, field string) {
		t.Helper()
		patchAs("thopus-release", "agents", name, backPatch(t, agent(name), field))
	}
	back("planner", "model")
	want("planner", plannerSpec["model"], "model")
	patchAs("thopus-ui", "agents", "reviewer", `{"spec":{"harness":"`+reviewerSpec["harness"].(string)+
		`","model":"`+reviewerSpec["model"].(string)+`"}}`)
	back("reviewer", "harness")
	back("reviewer", "model")
	for _, name := range []string{"planner", "reviewer"} {
		for _, entry := range agent(name).GetManagedFields() {
			if entry.Manager == "thopus-ui" && strings.Contains(entry.FieldsV1.GetRawString(), `"f:model"`) {
				t.Errorf("Agent %s's model is still thopus-ui's after going back: %s", name, entry.FieldsV1.GetRawString())
			}
		}
	}

	// The next release's model reaches both, and the limit, which nobody took
	// back, stays.
	third := renderCatalog(ctx, t, helm, "third", "agents.planner.model=next-model", "agents.reviewer.model=next-model")
	apply(third.objects)
	want("planner", "next-model", "model")
	want("reviewer", "next-model", "model")
	want("planner", "7Gi", "resources", "limits", "memory")
}

// #941: fields that only mean something together are all the person's or all
// the release's. A Secret set by another field manager stays beside the address
// that thopus-ui set, so the release's token never goes there; a github
// provider gets no url back, a TestEnvironment on aws no local member, which
// the CRD refuses with the whole apply, and a template no other ref.
func TestSeedKeepsFieldsTogether941(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	helm, dyn, first, seed := seededProject(t)
	apply := func(r rendered) {
		t.Helper()
		if out, err := seed(t, r.objects); err != nil {
			t.Fatalf("catalog.sh: %v\n%s", err, out)
		}
	}
	patchAs := func(manager string, o *unstructured.Unstructured, body string) {
		t.Helper()
		if _, err := dyn.Resource(gvr(strings.ToLower(o.GetKind())+"s")).Namespace(project).Patch(ctx, o.GetName(),
			types.MergePatchType, []byte(body), metav1.PatchOptions{FieldManager: manager}); err != nil {
			t.Fatalf("patch %s as %s: %v", key(o), manager, err)
		}
	}
	spec := func(o *unstructured.Unstructured) map[string]any {
		t.Helper()
		got, _, _ := unstructured.NestedMap(getObject(ctx, t, dyn, o).Object, "spec")
		return got
	}
	apply(first)
	host, env, framework := firstOfKind(t, first, "GitProvider"), firstOfKind(t, first, "TestEnvironment"),
		firstOfKind(t, first, "Framework")
	second := renderCatalog(ctx, t, helm, "second")
	stays := func(what string, o *unstructured.Unstructured, fields ...string) {
		t.Helper()
		before := spec(o)
		apply(second)
		after := spec(o)
		for _, f := range fields {
			if !reflect.DeepEqual(after[f], before[f]) {
				t.Errorf("%s: %s's %s is %v after the seed, want %v", what, key(o), f, after[f], before[f])
			}
		}
	}

	patchAs("kubectl-edit", host, `{"spec":{"credentialsSecretRef":{"name":"my-host"}}}`)
	patchAs("thopus-ui", host, `{"spec":{"url":"https://chosen.example"}}`)
	stays("an address of the UI, a Secret of kubectl", host, "provider", "url", "owner", "credentialsSecretRef")
	if got, _, _ := unstructured.NestedString(spec(host), "credentialsSecretRef", "name"); got != "my-host" {
		t.Errorf("the seed put Secret %q beside the person's address", got)
	}
	patchAs("thopus-ui", host, `{"spec":{"provider":"github","url":null,"ci":null}}`)
	stays("another provider", host, "provider", "url", "owner", "credentialsSecretRef", "ci")

	patchAs("thopus-ui", env, `{"spec":{"local":null,"ci":null,"limits":{"budgetUSDPerDay":5},`+
		`"aws":{"region":"eu-west-1","instanceType":"g5.xlarge","imageId":"ami-0123456789abcdef0",`+
		`"subnetId":"subnet-0123456789abcdef0","credentialsSecretRef":{"name":"my-aws"}}}}`)
	stays("an environment on aws", env, "local", "aws", "ci")

	patchAs("kubectl-edit", framework, `{"spec":{"template":{"ref":"v9.9.9"}}}`)
	patchAs("thopus-ui", framework, `{"spec":{"template":{"url":"https://chosen.example/templates.git"}}}`)
	stays("a template's address", framework, "template")
}

// backPatch is what the UI sends for "Back to the release's choice" of
// spec.<field>: the merge patch docs/design.md gives.
func backPatch(t *testing.T, agent *unstructured.Unstructured, field string) string {
	t.Helper()
	var release map[string]any
	if err := json.Unmarshal([]byte(agent.GetAnnotations()["factory.thopus.io/release-spec"]), &release); err != nil {
		t.Fatalf("%s has no release-spec: %v", key(agent), err)
	}
	managed := []any{}
	entries, _, _ := unstructured.NestedSlice(agent.Object, "metadata", "managedFields")
	for _, entry := range entries {
		e := entry.(map[string]any)
		if e["manager"] == "thopus-ui" && e["subresource"] == nil {
			unstructured.RemoveNestedField(e, "fieldsV1", "f:spec", "f:"+field)
			if spec, _, _ := unstructured.NestedMap(e, "fieldsV1", "f:spec"); len(spec) == 0 {
				continue
			}
		}
		managed = append(managed, e)
	}
	body, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"resourceVersion": agent.GetResourceVersion(), "managedFields": managed},
		"spec":     map[string]any{field: release[field]},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// #941: each Agent of the chart carries the whole spec the release sets, for
// the UI to go back to.
func TestChartAgentsCarryTheReleasesSpec941(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for _, o := range decodeObjects(t, renderCatalog(t.Context(), t, helm, "first").objects) {
		if o.GetKind() != "Agent" {
			continue
		}
		var release map[string]any
		if err := json.Unmarshal([]byte(o.GetAnnotations()["factory.thopus.io/release-spec"]), &release); err != nil {
			t.Errorf("%s: %v", key(o), err)
			continue
		}
		spec, err := json.Marshal(o.Object["spec"])
		if err != nil {
			t.Fatal(err)
		}
		var want map[string]any
		if err := json.Unmarshal(spec, &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(release, want) {
			t.Errorf("%s: release-spec is %v, want its spec %v", key(o), release, want)
		}
	}
}

// rendered is what the test needs of a render: the ConfigMap's objects and
// the seed's RBAC in the project namespace.
type rendered struct {
	objects string
	rbac    []any
}

// renderCatalog renders the chart with the Agents on image tag tag, and the
// values sets.
func renderCatalog(ctx context.Context, t *testing.T, helm, tag string, sets ...string) rendered {
	t.Helper()
	return render(ctx, t, helm, catalogConfigMap, []string{catalogSource, seedSource},
		append([]string{"gitea.projects={" + project + "}", "agents.image.tag=" + tag}, sets...)...)
}

// seededProject starts envtest with the seed's and the project's namespaces
// and the RBAC of a first render, tag first, which it returns with a func that
// runs catalog.sh as the seed's ServiceAccount.
func seededProject(t *testing.T) (helm string, dyn dynamic.Interface, first rendered,
	seed func(t *testing.T, objects string, args ...string) (string, error)) {
	t.Helper()
	ctx := t.Context()
	helm, env, assets := startEnv(t)
	cs := kubernetes.NewForConfigOrDie(env.Config)
	for _, ns := range []string{giteaNS, project} {
		if _, err := cs.CoreV1().Namespaces().Create(ctx,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	first = renderCatalog(ctx, t, helm, "first")
	createRBAC(ctx, t, cs, first.rbac)
	return helm, dynamic.NewForConfigOrDie(env.Config), first,
		seedScript(ctx, t, env, assets, giteaNS, "seed", "catalog.sh")
}

// firstOfKind is the first object of kind in r.
func firstOfKind(t *testing.T, r rendered, kind string) *unstructured.Unstructured {
	t.Helper()
	for _, o := range decodeObjects(t, r.objects) {
		if o.GetKind() == kind {
			return o
		}
	}
	t.Fatalf("the chart makes no %s", kind)
	return nil
}

// render renders the chart's templates sources with the values sets, and
// returns ConfigMap configMap's objects and the Role and RoleBinding in the
// project namespace.
func render(ctx context.Context, t *testing.T, helm, configMap string, sources []string, sets ...string) rendered {
	t.Helper()
	args := make([]string, 0, 5+2*len(sources)+2*len(sets))
	args = append(args, "template", release, chartDir, "--namespace", releaseNS)
	for _, s := range sources {
		args = append(args, "--show-only", s)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, helm, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("helm %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	var r rendered
	reader := utilyaml.NewYAMLReader(bufio.NewReader(&stdout))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		obj, _, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
		if err != nil {
			t.Fatalf("decode: %v\n%s", err, doc)
		}
		switch o := obj.(type) {
		case *corev1.ConfigMap:
			if o.Name == configMap {
				r.objects = o.Data["objects.yaml"]
			}
		case *rbacv1.Role:
			if o.Namespace == project {
				r.rbac = append(r.rbac, o)
			}
		case *rbacv1.RoleBinding:
			if o.Namespace == project {
				r.rbac = append(r.rbac, o)
			}
		}
	}
	if r.objects == "" || len(r.rbac) != 2 {
		t.Fatalf("the render has no ConfigMap %s or not one Role and RoleBinding in %s", configMap, project)
	}
	return r
}

// startEnv finds helm and envtest's binaries, skipping the test without them,
// and starts envtest's API server with the CRDs.
func startEnv(t *testing.T) (helm string, env *envtest.Environment, assets string) {
	t.Helper()
	helm = os.Getenv("HELM")
	if helm == "" {
		helm = filepath.Join("..", "..", "bin", "helm")
	}
	if _, err := os.Stat(helm); err != nil {
		t.Skipf("no helm at %s (make install-helm, or run make test): %v", helm, err)
	}
	assets = os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		assets = envtestBinaryDir()
	}
	if _, err := os.Stat(filepath.Join(assets, "kubectl")); err != nil {
		t.Skipf("no kubectl among envtest's binaries in %q (run make test): %v", assets, err)
	}
	env = &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
		BinaryAssetsDirectory: assets,
	}
	if _, err := env.Start(); err != nil {
		t.Fatalf("start envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	return helm, env, assets
}

// applier returns a func that applies objects with hack/seed/catalog.sh as
// ServiceAccount namespace/name, so only the RBAC the chart renders lets it.
func applier(
	ctx context.Context, t *testing.T, env *envtest.Environment, assets, namespace, name string,
) func(t *testing.T, objects string) {
	t.Helper()
	run := seedScript(ctx, t, env, assets, namespace, name, "catalog.sh")
	return func(t *testing.T, objects string) {
		t.Helper()
		if out, err := run(t, objects); err != nil {
			t.Fatalf("catalog.sh as %s/%s: %v\n%s", namespace, name, err, out)
		}
	}
}

// seedScript returns a func that runs hack/seed/<script> on a file of objects,
// with args after it, as ServiceAccount namespace/name.
func seedScript(
	ctx context.Context, t *testing.T, env *envtest.Environment, assets, namespace, name, script string,
) func(t *testing.T, objects string, args ...string) (string, error) {
	t.Helper()
	kubeconfigPath := accountKubeconfig(t, env, namespace, name)
	return func(t *testing.T, objects string, args ...string) (string, error) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "objects.yaml")
		if err := os.WriteFile(file, []byte(objects), 0o600); err != nil {
			t.Fatal(err)
		}
		//nolint:gosec // a script the test names
		cmd := exec.CommandContext(ctx, filepath.Join("..", "..", "hack", "seed", script),
			append([]string{file}, args...)...)
		cmd.Env = append(os.Environ(), "KUBECONFIG="+kubeconfigPath,
			"PATH="+assets+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

// accountKubeconfig writes a kubeconfig of ServiceAccount namespace/name and returns its path.
func accountKubeconfig(t *testing.T, env *envtest.Environment, namespace, name string) string {
	t.Helper()
	user, err := env.AddUser(envtest.User{
		Name:   "system:serviceaccount:" + namespace + ":" + name,
		Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + namespace, "system:authenticated"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	kubeconfig, err := user.KubeConfig()
	if err != nil {
		t.Fatal(err)
	}
	kubeconfigPath := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(kubeconfigPath, kubeconfig, 0o600); err != nil {
		t.Fatal(err)
	}
	return kubeconfigPath
}

// hookGitProvider is a GitProvider in the project namespace as the chart up
// to v0.12 made it: a Helm hook, created by helm.
func hookGitProvider(name, url, secret string) *unstructured.Unstructured {
	hook := &unstructured.Unstructured{}
	hook.SetAPIVersion("factory.thopus.io/v1beta1")
	hook.SetKind("GitProvider")
	hook.SetName(name)
	hook.SetNamespace(project)
	hook.SetAnnotations(map[string]string{"helm.sh/hook": "post-install,post-upgrade"})
	_ = unstructured.SetNestedMap(hook.Object, map[string]any{
		"provider": "gitea", "url": url, "owner": project,
		"credentialsSecretRef": map[string]any{"name": secret},
	}, "spec")
	return hook
}

func createRBAC(ctx context.Context, t *testing.T, cs kubernetes.Interface, objs []any) {
	t.Helper()
	for _, o := range objs {
		var err error
		switch o := o.(type) {
		case *rbacv1.Role:
			_, err = cs.RbacV1().Roles(o.Namespace).Create(ctx, o, metav1.CreateOptions{})
		case *rbacv1.RoleBinding:
			_, err = cs.RbacV1().RoleBindings(o.Namespace).Create(ctx, o, metav1.CreateOptions{})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func decodeObjects(t *testing.T, objects string) []*unstructured.Unstructured {
	t.Helper()
	var out []*unstructured.Unstructured
	reader := utilyaml.NewYAMLReader(bufio.NewReader(strings.NewReader(objects)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		u := &unstructured.Unstructured{}
		if err := utilyaml.Unmarshal(doc, &u.Object); err != nil {
			t.Fatal(err)
		}
		if len(u.Object) == 0 {
			continue
		}
		if a := u.GetAnnotations(); a["helm.sh/hook"] != "" {
			t.Errorf("%s in the ConfigMap is a Helm hook", key(u))
		}
		out = append(out, u)
	}
}

func objectRef(kind, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetKind(kind)
	u.SetName(name)
	u.SetNamespace(project)
	return u
}

func gvr(resource string) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: "factory.thopus.io", Version: "v1beta1", Resource: resource}
}

func key(u *unstructured.Unstructured) string { return u.GetKind() + "/" + u.GetName() }

func getObject(
	ctx context.Context, t *testing.T, dyn dynamic.Interface, u *unstructured.Unstructured,
) *unstructured.Unstructured {
	t.Helper()
	resource := strings.ToLower(u.GetKind()) + "s"
	got, err := dyn.Resource(gvr(resource)).Namespace(project).Get(ctx, u.GetName(), metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get %s: %v", key(u), err)
	}
	return got
}

// TestSeedImageHasCatalogScript checks that the seed image puts catalog.sh
// next to the seed, where seed.sh calls it, and that its build context lets it in.
func TestSeedImageHasCatalogScript(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"Dockerfile":              "COPY --chmod=0755 hack/seed/catalog.sh /usr/local/bin/catalog.sh\n",
		"Dockerfile.dockerignore": "!hack/seed/catalog.sh\n",
		"seed.sh":                 `"$(dirname "$0")/catalog.sh" "$CATALOG"`,
	} {
		got, err := os.ReadFile(filepath.Join("..", "..", "hack", "seed", file))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("hack/seed/%s lacks %q", file, want)
		}
	}
}
