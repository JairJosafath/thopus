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
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/JairJosafath/thopus/internal/model"
)

// The starter of a project made in the UI (#944): what the chart renders for it, and
// hack/seed/starter.sh under the rights that gives.
const (
	starterName        = release + "-starter"
	starterOperator    = starterName + "-operator"
	starterPlaceholder = "the-starters-project"
	giteaOff           = "gitea.enabled=false"
	giteaAdminSecret   = "gitea-admin"
)

var starterFlags = []string{"--starter-cronjob=" + giteaNS + "/" + starterName, "--starter-role=" + starterName}

// get is the one object of a kind and name in a render, nil without one.
func get[T runtime.Object](t *testing.T, objs map[string]runtime.Object, name string) T {
	t.Helper()
	var found T
	n := 0
	for _, o := range objs {
		m, isMeta := o.(metav1.Object)
		if v, ok := o.(T); ok && isMeta && m.GetName() == name {
			found = v
			n++
		}
	}
	if n > 1 {
		t.Fatalf("%d objects %T %s", n, found, name)
	}
	return found
}

// TestStarterRenders: the starter is there for whoever has the settings grant, so for
// nobody on an OIDC install that says nothing, and where there is something to start
// (#944).
func TestStarterRenders(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	inRelease := []string{"--starter-cronjob=" + releaseNS + "/" + starterName, starterFlags[1]}
	for name, c := range map[string]struct{ sets, flags []string }{
		"the default":                        {flags: starterFlags},
		"OIDC":                               {sets: withOIDC()},
		"OIDC, an empty list":                {sets: withOIDC("ui.auth.oidc.settingsGroups=null")},
		"OIDC, two groups":                   {sets: withOIDC(settingsGroupsSet), flags: starterFlags},
		"no Gitea":                           {sets: []string{giteaOff}, flags: inRelease},
		"no Gitea, OIDC":                     {sets: withOIDC(giteaOff)},
		"no Gitea and no catalog":            {sets: []string{giteaOff, "catalog.enabled=false"}},
		"no Gitea and nowhere the catalog's": {sets: []string{giteaOff, "catalog.templates.url="}},
		"nobody signs in":                    {sets: []string{uiAccountOff}},
		"no UI":                              {sets: []string{"ui.enabled=false"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := mustRender(t, helm, c.sets...)
			if got := managerArgs(t, "the chart", out, "--starter-"); !slices.Equal(got, c.flags) {
				t.Errorf("the operator's flags are %q, want %q", got, c.flags)
			}
			n := 0
			for _, o := range objects(t, out) {
				if m, ok := o.(metav1.Object); ok && strings.HasPrefix(m.GetName(), starterName) {
					n++
				}
			}
			if want := map[bool]int{true: 8}[len(c.flags) > 0]; n != want {
				t.Errorf("%d objects of the starter, want %d", n, want)
			}
		})
	}
}

// TestStarterRights: the operator may read the one CronJob, make Jobs and read one by
// name beside it, and bind the one ClusterRole. It names no Secret there. The Job's
// ServiceAccount is bound nowhere by the chart (#944).
func TestStarterRights(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	projects := rbacv1.PolicyRule{APIGroups: []string{c4Group}, Resources: []string{"projects"}, Verbs: []string{"get"}}
	entries := func(resources ...string) rbacv1.PolicyRule {
		return rbacv1.PolicyRule{APIGroups: []string{c4Group}, Resources: resources,
			Verbs: []string{"get", "list", "create", "patch"}}
	}
	for name, c := range map[string]struct {
		sets []string
		ns   string
		job  []rbacv1.PolicyRule
	}{
		"Gitea": {ns: giteaNS, job: []rbacv1.PolicyRule{projects,
			{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"}},
			{APIGroups: []string{""}, Resources: []string{"secrets"},
				ResourceNames: []string{"gitea-credentials", "gitea-organization"}, Verbs: []string{"get", "update", "patch"}},
			entries("gitproviders", "agents", "frameworks", "standards", "computes", "deployments", "connectors",
				"bundles", "domains", "testenvironments")}},
		"no Gitea": {sets: []string{giteaOff}, ns: releaseNS, job: []rbacv1.PolicyRule{projects,
			entries("frameworks", "standards", "computes", "deployments", "connectors", "domains", "bundles")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			objs := objects(t, mustRender(t, helm, c.sets...))
			equal := func(what string, got, want any) {
				t.Helper()
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %+v\nwant %+v", what, got, want)
				}
			}
			role := get[*rbacv1.Role](t, objs, starterOperator)
			equal("the Role's namespace", role.Namespace, c.ns)
			equal("the Role", role.Rules, []rbacv1.PolicyRule{
				{APIGroups: []string{"batch"}, Resources: []string{"cronjobs"}, ResourceNames: []string{starterName},
					Verbs: []string{"get"}},
				{APIGroups: []string{"batch"}, Resources: []string{"jobs"}, Verbs: []string{"get", "create"}}})
			equal("the operator's ClusterRole", get[*rbacv1.ClusterRole](t, objs, starterOperator).Rules,
				[]rbacv1.PolicyRule{{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"clusterroles"},
					ResourceNames: []string{starterName}, Verbs: []string{"bind"}}})
			equal("the Job's ClusterRole", get[*rbacv1.ClusterRole](t, objs, starterName).Rules, c.job)

			operator := []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: release + "-controller-manager",
				Namespace: releaseNS}}
			rb := get[*rbacv1.RoleBinding](t, objs, starterOperator)
			crb := get[*rbacv1.ClusterRoleBinding](t, objs, starterOperator)
			equal("the RoleBinding", []any{rb.Namespace, rb.RoleRef.Kind, rb.RoleRef.Name, rb.Subjects},
				[]any{c.ns, "Role", starterOperator, operator})
			equal("the ClusterRoleBinding", []any{crb.RoleRef.Name, crb.Subjects}, []any{starterOperator, operator})

			for key, o := range objs {
				var subjects []rbacv1.Subject
				var rules []rbacv1.PolicyRule
				switch o := o.(type) {
				case *rbacv1.RoleBinding:
					subjects = o.Subjects
				case *rbacv1.ClusterRoleBinding:
					subjects = o.Subjects
				case *rbacv1.ClusterRole:
					if o.Name != starterOperator {
						rules = o.Rules
					}
				}
				if slices.ContainsFunc(subjects, func(s rbacv1.Subject) bool { return s.Name == starterName }) {
					t.Errorf("%s binds the Job's ServiceAccount", key)
				}
				for _, r := range rules {
					if slices.Contains(r.APIGroups, "batch") {
						t.Errorf("%s gives a right on Jobs in every namespace: %+v", key, r)
					}
				}
			}
		})
	}
}

// TestStarterJobGetsTheProjectAsAValue: the CronJob never runs by itself, and what a
// Job of it gets of a project is two environment variables, from annotations. Its
// command is the same for every project (#944).
func TestStarterJobGetsTheProjectAsAValue(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, c := range map[string]struct {
		sets, command []string
		secrets       []string
	}{
		"Gitea": {sets: []string{"gitea.projects={shop}", "catalog.projects={shop,other}"},
			command: []string{"/usr/local/bin/starter.sh", "/catalog/objects.yaml"},
			secrets: []string{giteaAdminSecret, giteaAdminSecret}},
		"no Gitea": {sets: []string{giteaOff, "catalog.projects={shop,other}"},
			command: []string{"/usr/local/bin/starter.sh", "/catalog/objects.yaml", templatesURL}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cron := get[*batchv1.CronJob](t, objects(t, mustRender(t, helm, c.sets...)), starterName)
			if cron.Spec.Suspend == nil || !*cron.Spec.Suspend {
				t.Error("it isn't suspended")
			}
			pod := cron.Spec.JobTemplate.Spec.Template
			if len(pod.Spec.Containers) != 1 || len(pod.Spec.InitContainers) != 0 {
				t.Fatalf("containers %+v", pod.Spec)
			}
			ct := pod.Spec.Containers[0]
			if !slices.Equal(ct.Command, c.command) || len(ct.Args) > 0 {
				t.Errorf("runs %q %q, want %q", ct.Command, ct.Args, c.command)
			}
			got, secrets := map[string]string{}, []string(nil)
			for _, e := range ct.Env {
				got[e.Name] = e.Value
				if e.ValueFrom != nil && e.ValueFrom.FieldRef != nil {
					got[e.Name] = e.ValueFrom.FieldRef.FieldPath
				}
				if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
					secrets = append(secrets, e.ValueFrom.SecretKeyRef.Name)
				}
			}
			for env, want := range map[string]string{
				"PROJECT":        "metadata.annotations['factory.thopus.io/starter-project']",
				"PROJECT_UID":    "metadata.annotations['factory.thopus.io/starter-project-uid']",
				"CHART_PROJECTS": "shop other",
			} {
				if got[env] != want {
					t.Errorf("%s is %q, want %q", env, got[env], want)
				}
			}
			if !slices.Equal(secrets, c.secrets) {
				t.Errorf("it reads Secrets %q, want %q", secrets, c.secrets)
			}
			for _, v := range pod.Spec.Volumes {
				if v.Secret != nil || v.HostPath != nil || v.Projected != nil {
					t.Errorf("volume %+v", v)
				}
			}
		})
	}
}

// TestStarterCronJobChangesWithTheRelease: an upgrade reaches the projects it started
// by this change of the CronJob (#944).
func TestStarterCronJobChangesWithTheRelease(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	sum := func(sets ...string) string {
		a := get[*batchv1.CronJob](t, objects(t, mustRender(t, helm, sets...)), starterName).
			Spec.JobTemplate.Spec.Template.Annotations
		if a["factory.thopus.io/release-revision"] != "1" {
			t.Errorf("annotations %v, want the release's revision", a)
		}
		return a["factory.thopus.io/catalog-checksum"]
	}
	if a, b := sum(), sum("agents.image.tag=other"); a == "" || a == b {
		t.Errorf("checksums %q and %q, want two", a, b)
	}
}

// TestOperatorNamesNoAdminSecret: the Secret of the Git host's administrator stands in
// the chart and in no code of the operator (#944).
func TestOperatorNamesNoAdminSecret(t *testing.T) {
	t.Parallel()
	seen := 0
	for _, dir := range []string{"api", "cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path) //nolint:gosec // the repository's own files
			if err != nil {
				return err
			}
			seen++
			for _, word := range []string{giteaAdminSecret, "adminSecret", "GITEA_PASSWORD"} {
				if bytes.Contains(src, []byte(word)) {
					t.Errorf("%s has %q", path, word)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 100 {
		t.Errorf("read %d files only", seen)
	}
}

// TestSeedImageHasTheStarter: with the scripts it calls beside it (#944).
func TestSeedImageHasTheStarter(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"Dockerfile":              "COPY --chmod=0755 hack/seed/starter.sh /usr/local/bin/starter.sh\n",
		"Dockerfile.dockerignore": "!hack/seed/starter.sh\n",
	} {
		if got := readFile(t, "../../hack/seed", file); !strings.Contains(got, want) {
			t.Errorf("hack/seed/%s lacks %q", file, want)
		}
	}
}

// seedGitea stands in for the Gitea of a release whose own seed ran: it has the
// templates, every one of them tagged.
type seedGitea struct {
	*httptest.Server
	password string

	mu       sync.Mutex
	orgs     map[string]string // the description by name
	ids      map[string]int
	broken   string // the method that answers 500
	tokens   map[string]string
	untagged bool
	made     int // writes
}

func startSeedGitea(t *testing.T) *seedGitea {
	t.Helper()
	g := &seedGitea{password: rand.Text(), orgs: map[string]string{"templates": "Template repositories"},
		tokens: map[string]string{}, ids: map[string]int{}}
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, code int, body any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, 200, nil) })
	mux.HandleFunc("GET /api/v1/user", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 200, map[string]any{"login": "admin", "is_admin": true})
	})
	mux.HandleFunc("GET /api/v1/orgs/{org}", func(w http.ResponseWriter, r *http.Request) {
		d, ok := g.orgs[r.PathValue("org")]
		if !ok {
			reply(w, 404, map[string]any{})
			return
		}
		reply(w, 200, map[string]any{"name": r.PathValue("org"), "description": d, "id": 7 + g.ids[r.PathValue("org")]})
	})
	mux.HandleFunc("PATCH /api/v1/orgs/{org}", func(w http.ResponseWriter, r *http.Request) {
		var org struct{ Description string }
		_ = json.NewDecoder(r.Body).Decode(&org)
		g.orgs[r.PathValue("org")] = org.Description
		reply(w, 200, map[string]any{})
	})
	mux.HandleFunc("POST /api/v1/orgs", func(w http.ResponseWriter, r *http.Request) {
		var org struct{ Username, Description string }
		_ = json.NewDecoder(r.Body).Decode(&org)
		// Gitea's own rules for a name.
		if len(org.Username) > 40 || strings.Contains(org.Username, "--") || org.Username == "admin" {
			reply(w, 422, map[string]any{"message": "name is reserved or invalid"})
			return
		}
		g.orgs[org.Username] = org.Description
		g.ids[org.Username] = len(g.orgs)
		reply(w, 201, map[string]any{"id": 7 + g.ids[org.Username]})
	})
	mux.HandleFunc("GET /api/v1/repos/templates/{name}/tags/{tag}", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[bool]int{false: 200, true: 404}[g.untagged], map[string]any{})
	})
	mux.HandleFunc("DELETE /api/v1/users/admin/tokens/{name}", func(w http.ResponseWriter, r *http.Request) {
		_, ok := g.tokens[r.PathValue("name")]
		delete(g.tokens, r.PathValue("name"))
		w.WriteHeader(map[bool]int{false: 404, true: 204}[ok])
	})
	mux.HandleFunc("POST /api/v1/users/admin/tokens", func(w http.ResponseWriter, r *http.Request) {
		var token struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&token)
		g.tokens[token.Name] = rand.Text()
		reply(w, 201, map[string]any{"sha1": g.tokens[token.Name]})
	})
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.Method != http.MethodGet {
			g.made++
		}
		user, password, _ := r.BasicAuth()
		ok := user == "admin" && password == g.password
		if token, has := strings.CutPrefix(r.Header.Get("Authorization"), "token "); has {
			for _, t := range g.tokens {
				ok = ok || t == token
			}
		}
		if !ok && r.URL.Path != "/api/healthz" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == g.broken {
			// It did what was asked and the answer is lost.
			mux.ServeHTTP(httptest.NewRecorder(), r)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(g.Close)
	return g
}

// token is the one made for a project, and org its organization's description.
func (g *seedGitea) token(project string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.tokens["thopus-"+project]
}

func (g *seedGitea) org(project string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.orgs[project]
}

func (g *seedGitea) writes() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.made
}

// starterRun runs hack/seed/starter.sh as a Job's pod does, and returns its log and
// the word it leaves for the operator.
type starterRun struct {
	kubeconfig, assets, objects string
	args, env                   []string
}

func (s starterRun) start(t *testing.T, projectName, uid string, env ...string) (log, why string, err error) {
	t.Helper()
	dir := t.TempDir()
	file, whyFile := filepath.Join(dir, "objects.yaml"), filepath.Join(dir, "why")
	if err := os.WriteFile(file, []byte(s.objects), 0o600); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // the repository's own script
	cmd := exec.CommandContext(t.Context(), filepath.Join("..", "..", "hack", "seed", "starter.sh"),
		append([]string{file}, s.args...)...)
	cmd.Env = slices.Concat(os.Environ(), []string{"KUBECONFIG=" + s.kubeconfig, "TEMPLATES_DIR=" + templatesDir,
		"PATH=" + s.assets + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STARTER_WHY=" + whyFile, "PROJECT=" + projectName, "PROJECT_UID=" + uid}, s.env, env)
	out, err := cmd.CombinedOutput()
	word, _ := os.ReadFile(whyFile) //nolint:gosec // made above
	return string(out), string(word), err
}

// starterCluster is envtest with the ClusterRoles the chart renders for the starter,
// and a stand-in Gitea.
type starterCluster struct {
	helm  string
	cs    kubernetes.Interface
	dyn   dynamic.Interface
	gitea *seedGitea
	run   starterRun
}

func startStarterCluster(t *testing.T) *starterCluster {
	t.Helper()
	helm, env, assets := startEnv(t)
	c := &starterCluster{helm: helm, cs: kubernetes.NewForConfigOrDie(env.Config),
		dyn: dynamic.NewForConfigOrDie(env.Config), gitea: startSeedGitea(t)}
	objs := objects(t, mustRender(t, helm))
	for _, name := range []string{starterName, starterOperator} {
		if _, err := c.cs.RbacV1().ClusterRoles().Create(t.Context(), get[*rbacv1.ClusterRole](t, objs, name),
			metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	c.run = starterRun{kubeconfig: accountKubeconfig(t, env, giteaNS, starterName), assets: assets,
		objects: get[*corev1.ConfigMap](t, objs, starterName).Data["objects.yaml"],
		env: []string{"GITEA_URL=" + c.gitea.URL, "GITEA_WAIT=20", "GITEA_USERNAME=admin",
			"GITEA_PASSWORD=" + c.gitea.password, "CHART_PROJECTS=webshop office"}}
	return c
}

// project makes one, binds the Job's ClusterRole in it as the operator does, and
// returns its UID.
func (c *starterCluster) project(t *testing.T, name string) string {
	t.Helper()
	ctx := t.Context()
	bindStarterIn(t, c.cs, name, giteaNS)
	p := &unstructured.Unstructured{Object: map[string]any{"apiVersion": c4Group + "/v1beta1", "kind": "Project",
		"metadata": map[string]any{"name": name}, "spec": map[string]any{"displayName": "New", "starter": "Default"}}}
	p, err := c.dyn.Resource(gvr("projects")).Namespace(name).Create(ctx, p, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return string(p.GetUID())
}

// bindStarterIn makes namespace name and binds the Job's ServiceAccount of ns in it.
func bindStarterIn(t *testing.T, cs kubernetes.Interface, name, ns string) {
	t.Helper()
	if _, err := cs.CoreV1().Namespaces().Create(t.Context(),
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.RbacV1().RoleBindings(name).Create(t.Context(), &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: starterName},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: starterName},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: ns, Name: starterName}},
	}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

// has is whether anything was made in a project, but for the note of which organization is its own.
func (c *starterCluster) has(t *testing.T, name string) bool {
	t.Helper()
	secrets, err := c.cs.CoreV1().Secrets(name).List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.dyn.Resource(gvr("gitproviders")).Namespace(name).List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return len(list.Items) > 0 || slices.ContainsFunc(secrets.Items, func(s corev1.Secret) bool {
		return s.Name != "gitea-organization"
	})
}

// TestStarterJob runs the starter for a project of a chart's release as the Job's
// ServiceAccount, with the ClusterRole the chart renders bound in the project alone.
// The project gets what one of gitea.projects does, and a second run changes nothing
// (#944).
func TestStarterJob(t *testing.T) {
	t.Parallel()
	c := startStarterCluster(t)
	ctx := t.Context()
	uid := c.project(t, project)
	if out, why, err := c.run.start(t, project, uid); err != nil || why != "" {
		t.Fatalf("starter.sh: %v, %q\n%s", err, why, out)
	}
	want := decodeObjects(t, renderCatalog(ctx, t, c.helm, "").objects)
	versions := map[string]string{}
	for _, o := range want {
		if o.GetNamespace() != project {
			t.Fatalf("%s is in %s", key(o), o.GetNamespace())
		}
		got := getObject(ctx, t, c.dyn, o)
		versions[key(o)] = got.GetResourceVersion()
		have := flatten(got.Object["spec"])
		for path, v := range flatten(o.Object["spec"]) {
			if have[path] != v {
				t.Errorf("%s: spec%s is %v, want %v as in a project of gitea.projects", key(o), path, have[path], v)
			}
		}
	}
	if len(versions) < 20 {
		t.Errorf("%d objects only", len(versions))
	}
	secret, err := c.cs.CoreV1().Secrets(project).Get(ctx, "gitea-credentials", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if string(secret.Data["token"]) != c.gitea.token(project) || c.gitea.org(project) == "" {
		t.Errorf("the Secret %v or the organization %q isn't the project's", secret.Annotations, c.gitea.org(project))
	}

	made := c.gitea.writes()
	if out, why, err := c.run.start(t, project, uid); err != nil || why != "" {
		t.Fatalf("starter.sh again: %v, %q\n%s", err, why, out)
	}
	if n := c.gitea.writes(); n != made {
		t.Errorf("a second run made %d changes on the Git host", n-made)
	}
	for _, o := range want {
		if v := getObject(ctx, t, c.dyn, o).GetResourceVersion(); v != versions[key(o)] {
			t.Errorf("a second run changed %s", key(o))
		}
	}
}

// TestStarterJobLeavesAlone: another project, one of the chart's values, and
// whatever is on the Git host under the name already. Each failure leaves its word
// for the operator, no token and nothing in the project (#944).
func TestStarterJobLeavesAlone(t *testing.T) {
	t.Parallel()
	c := startStarterCluster(t)
	c.gitea.mu.Lock()
	c.gitea.orgs["acme"] = "Our own work"
	c.gitea.orgs["kept"] = "Unit repositories of project kept"
	c.gitea.mu.Unlock()

	uid := c.project(t, "unbound")
	if err := c.cs.RbacV1().RoleBindings("unbound").Delete(t.Context(), starterName, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if out, _, err := c.run.start(t, "unbound", uid); err == nil || c.has(t, "unbound") {
		t.Errorf("starter.sh = %v without a binding\n%s", err, out)
	}
	if out, why, err := c.run.start(t, "office", c.project(t, "office")); err != nil || why != "" || c.has(t, "office") {
		t.Errorf("starter.sh for a project of the chart: %v, %q\n%s", err, why, out)
	}

	for name, tt := range map[string]struct {
		project, uid, why string
		env               []string
	}{
		"somebody's organization":       {project: "acme", why: model.StarterNameTaken},
		"the templates' organization":   {project: "templates", why: model.StarterNameTaken},
		"a name the Git host refuses":   {project: "a--b", why: model.StarterNameRefused},
		"63 characters":                 {project: strings.Repeat("a", 63), why: model.StarterNameRefused},
		"a project that was made again": {project: "again", uid: "of-the-first", why: model.StarterProjectGone},
		"a Git host that doesn't answer": {project: "down", why: model.StarterGitHostDown,
			env: []string{"GITEA_URL=http://127.0.0.1:1", "GITEA_WAIT=1"}},
		"one that says it is a project's": {project: "kept", why: model.StarterNameTaken},
		"a name that reads as a number":   {project: "0"},
		"a name that reads as null":       {project: "null"},
		"a name that reads as true":       {project: "true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			uid := c.project(t, tt.project)
			out, why, err := c.run.start(t, tt.project, cmp.Or(tt.uid, uid), tt.env...)
			if why != tt.why || (err != nil) != (tt.why != "") {
				t.Fatalf("starter.sh: %v, %q, want %q\n%s", err, why, tt.why, out)
			}
			if c.has(t, tt.project) != (tt.why == "") || (c.gitea.token(tt.project) != "") != (tt.why == "") {
				t.Errorf("made in the project: %v; a token: %v", c.has(t, tt.project), c.gitea.token(tt.project) != "")
			}
		})
	}
}

// TestStarterJobWaitsForTheTemplates, which the release's own seed pushes (#944).
func TestStarterJobWaitsForTheTemplates(t *testing.T) {
	t.Parallel()
	c := startStarterCluster(t)
	c.gitea.untagged = true
	out, why, err := c.run.start(t, "early", c.project(t, "early"), "GITEA_WAIT=1")
	if err == nil || why != model.StarterTemplatesMissing || c.has(t, "early") {
		t.Errorf("starter.sh: %v, %q\n%s", err, why, out)
	}
}

// TestStarterJobKnowsItsOrganization: anyone who signs in to Gitea may have made an
// organization with a project's name and description before. The starter takes only the one
// it made for this namespace, whoever is in it by now, and finishes a first run that ended
// just after making it (#944).
func TestStarterJobKnowsItsOrganization(t *testing.T) {
	t.Parallel()
	c := startStarterCluster(t)
	own := func(name string) string { return "Unit repositories of project " + name }
	set := func(f func()) {
		c.gitea.mu.Lock()
		defer c.gitea.mu.Unlock()
		f()
	}
	run := func(t *testing.T, name, uid, want string) {
		t.Helper()
		if out, why, err := c.run.start(t, name, uid); why != want || (err != nil) != (want != "") {
			t.Fatalf("starter.sh: %v, %q, want %q\n%s", err, why, want, out)
		}
	}

	set(func() { c.gitea.orgs["forged"] = own("forged") })
	uid := c.project(t, "forged")
	before := c.gitea.writes()
	run(t, "forged", uid, model.StarterNameTaken)
	secrets, err := c.cs.CoreV1().Secrets("forged").List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n := c.gitea.writes(); n != before || c.has(t, "forged") || len(secrets.Items) > 0 {
		t.Errorf("%d changes on the Git host, %d Secrets in the namespace; want nothing", n-before, len(secrets.Items))
	}

	// The first run ends right after the organization is made.
	uid = c.project(t, "early")
	set(func() { c.gitea.broken = http.MethodPost })
	if out, _, err := c.run.start(t, "early", uid); err == nil || c.gitea.org("early") == "" {
		t.Fatalf("starter.sh = %v, want it cut short with the organization there\n%s", err, out)
	}
	set(func() { c.gitea.broken = "" })
	if c.gitea.org("early") == own("early") {
		t.Error("the organization has no mark, so whoever makes one could be taken for the starter")
	}
	run(t, "early", uid, "")
	if got := c.gitea.org("early"); got != own("early") {
		t.Errorf("its description is %q afterwards", got)
	}

	// Its people may change it, and an upgrade goes on; another in its place isn't it.
	set(func() { c.gitea.orgs["early"] = "The team's shop" })
	run(t, "early", uid, "")
	if got := c.gitea.org("early"); got != "The team's shop" {
		t.Errorf("an upgrade made the description %q", got)
	}
	set(func() { c.gitea.orgs["early"], c.gitea.ids["early"] = own("early"), 900 })
	run(t, "early", uid, model.StarterNameTaken)
}

// TestStarterJobKeepsTheHostThatIsThere: whoever makes the namespace may make its Git
// host before the Job runs, with the address held by the UI's field manager and the
// Secret by another. The project's token doesn't go there (#944).
func TestStarterJobKeepsTheHostThatIsThere(t *testing.T) {
	t.Parallel()
	c := startStarterCluster(t)
	uid := c.project(t, project)
	providers := c.dyn.Resource(gvr("gitproviders")).Namespace(project)
	const origin, name = ".https.443.git.example.com", "gitea"
	gp := objectRef("GitProvider", name)
	gp.SetAPIVersion(c4Group + "/v1beta1")
	gp.Object["spec"] = map[string]any{"provider": "gitea", "url": "https://git.example.com", "owner": "ours",
		"credentialsSecretRef": map[string]any{"name": "ui-first" + origin}}
	if _, err := providers.Create(t.Context(), gp, metav1.CreateOptions{FieldManager: "other"}); err != nil {
		t.Fatal(err)
	}
	for _, w := range [][2]string{
		{"thopus-ui", `{"url":"https://git.example.com/a","credentialsSecretRef":{"name":"ui-second` + origin + `"}}`},
		{"other", `{"credentialsSecretRef":{"name":"ui-third` + origin + `"}}`},
	} {
		if _, err := providers.Patch(t.Context(), name, types.MergePatchType, []byte(`{"spec":`+w[1]+`}`),
			metav1.PatchOptions{FieldManager: w[0]}); err != nil {
			t.Fatal(err)
		}
	}
	want := flatten(getObject(t.Context(), t, c.dyn, gp).Object["spec"])
	if out, why, err := c.run.start(t, project, uid); err != nil {
		t.Fatalf("starter.sh: %v, %q\n%s", err, why, out)
	}
	if got := flatten(getObject(t.Context(), t, c.dyn, gp).Object["spec"]); !reflect.DeepEqual(got, want) {
		t.Errorf("its spec is %v, want it as it was: %v", got, want)
	}
}

// flatten is every leaf of v by its path.
func flatten(v any) map[string]any {
	out := map[string]any{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				walk(path+"."+k, e)
			}
		case []any:
			for i, e := range v {
				walk(fmt.Sprintf("%s[%d]", path, i), e)
			}
		default:
			out[path] = fmt.Sprint(v)
		}
	}
	walk("", v)
	return out
}

// TestStarterRefusesWhatIsNoName: no name with an option, a path, a pattern, a second
// word or a line of its own gets past the script's first check, should the API's rules
// ever let one through. Nothing is called: there is no cluster here (#944).
func TestStarterRefusesWhatIsNoName(t *testing.T) {
	t.Parallel()
	ran := filepath.Join(t.TempDir(), "ran")
	for _, name := range []string{"", "-x", "--as=system:admin", "a b", "a\nb", "a\n", "../a", "a/b", "a.b",
		"$(touch " + ran + ")", "`touch " + ran + "`", "a;touch " + ran, "A", "é", "a-", "*", "?", `a"b`, "a'b", "a\\b",
		strings.Repeat("a", 64)} {
		out, why, err := starterRun{objects: "kind: x"}.start(t, name, "x")
		if err == nil || why != model.StarterNameRefused {
			t.Errorf("%q: %v, %q\n%s", name, err, why, out)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a name was run")
	}
}

// TestStarterJobWithoutGitea: the Job is the catalog's then (#944).
func TestStarterJobWithoutGitea(t *testing.T) {
	t.Parallel()
	helm, env, assets := startEnv(t)
	cs, dyn := kubernetes.NewForConfigOrDie(env.Config), dynamic.NewForConfigOrDie(env.Config)
	ctx := t.Context()
	objs := objects(t, mustRender(t, helm, giteaOff))
	if _, err := cs.RbacV1().ClusterRoles().Create(ctx, get[*rbacv1.ClusterRole](t, objs, starterName),
		metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	bindStarterIn(t, cs, project, releaseNS)
	host := filepath.Join(t.TempDir(), "templates.git")
	if out, err := exec.CommandContext(ctx, "git", "init", "-q", "--bare", host).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	run := starterRun{kubeconfig: accountKubeconfig(t, env, releaseNS, starterName), assets: assets, args: []string{host},
		objects: get[*corev1.ConfigMap](t, objs, starterName).Data["objects.yaml"]}
	if out, why, err := run.start(t, project, "x"); err == nil || why != model.StarterTemplatesMissing ||
		count(t, dyn, "standards") > 0 {
		t.Fatalf("starter.sh on a host without the tags: %v, %q\n%s", err, why, out)
	}
	push := exec.CommandContext(ctx, filepath.Join("..", "..", "hack", "seed", "push-templates.sh"), host)
	push.Env = append(os.Environ(), "TEMPLATES_DIR="+templatesDir)
	if out, err := push.CombinedOutput(); err != nil {
		t.Fatalf("push-templates.sh: %v\n%s", err, out)
	}
	if out, why, err := run.start(t, project, "x"); err != nil || why != "" {
		t.Fatalf("starter.sh: %v, %q\n%s", err, why, out)
	}
	n := 0
	for _, o := range decodeObjects(t, run.objects) {
		if o.GetNamespace() != starterPlaceholder {
			t.Errorf("%s is for %s", key(o), o.GetNamespace())
		}
		o.SetNamespace(project)
		getObject(ctx, t, dyn, o)
		n++
	}
	if n < 20 || count(t, dyn, "gitproviders") != 0 {
		t.Errorf("%d objects and %d GitProviders", n, count(t, dyn, "gitproviders"))
	}
}
