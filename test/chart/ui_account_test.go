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
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// The built-in account (#936; docs/plans/done/settings-in-the-ui.md, "The first
// key"; ui/account.mjs).
const (
	uiOwner        = "thopus:owner"
	accountSecret  = "thopus-ui-account"
	modelKeySecret = "claude-credentials"
	secretsJobName = release + "-ui-secrets"
	secretsJobKey  = "Job/" + releaseNS + "/" + secretsJobName
	accountRoleKey = "Role/" + releaseNS + "/" + uiName + "-account"
	uiAccountUser  = "system:serviceaccount:" + releaseNS + ":" + uiName
	configUIDir    = "../../config/ui"
	// notesReset is the patch in NOTES.txt that makes a new setup code.
	notesReset = `[{"op":"remove","path":"/data"}]`
)

// accountRules are the UI's on the account's own Secret.
var accountRules = []rbacv1.PolicyRule{{
	APIGroups: []string{""}, Resources: []string{"secrets"}, ResourceNames: []string{accountSecret},
	Verbs: []string{"get", "patch"},
}}

// rulesOf is every rule that a binding of objs gives a subject for which is is
// true, by the binding and its role.
func rulesOf(objs map[string]runtime.Object, is func(rbacv1.Subject) bool) map[string][]rbacv1.PolicyRule {
	out := map[string][]rbacv1.PolicyRule{}
	add := func(ns string, ref rbacv1.RoleRef, subjects []rbacv1.Subject) {
		if !slices.ContainsFunc(subjects, is) {
			return
		}
		switch role := objs[ref.Kind+"/"+map[string]string{"Role": ns}[ref.Kind]+"/"+ref.Name].(type) {
		case *rbacv1.ClusterRole:
			out[ns+"/"+ref.Name] = role.Rules
		case *rbacv1.Role:
			out[ns+"/"+ref.Name] = role.Rules
		default:
			// A role that isn't rendered can't be judged.
			out[ns+"/"+ref.Name] = []rbacv1.PolicyRule{{Verbs: []string{"*"}, Resources: []string{"*"}}}
		}
	}
	for _, o := range objs {
		switch b := o.(type) {
		case *rbacv1.ClusterRoleBinding:
			add("", b.RoleRef, b.Subjects)
		case *rbacv1.RoleBinding:
			add(b.Namespace, b.RoleRef, b.Subjects)
		}
	}
	return out
}

// tooWide says what is wrong with rules for a pod that may be taken over: a
// wildcard, a right on Secrets that isn't get or patch on names, or
// impersonation of anyone but the owner.
func tooWide(rules map[string][]rbacv1.PolicyRule) []string {
	var found []string
	for at, rs := range rules {
		for _, r := range rs {
			all := slices.Concat(r.APIGroups, r.Resources, r.Verbs, r.ResourceNames)
			switch {
			case slices.Contains(all, "*"):
				found = append(found, fmt.Sprintf("%s has a wildcard: %v", at, r))
			case slices.ContainsFunc(r.Resources, func(s string) bool { return strings.HasPrefix(s, "secrets") }) &&
				(len(r.ResourceNames) == 0 ||
					slices.ContainsFunc(r.Verbs, func(v string) bool { return v != "get" && v != "patch" })):
				found = append(found, fmt.Sprintf("%s has more on Secrets than get and patch on names: %v", at, r))
			case slices.Contains(r.Verbs, "impersonate") &&
				(!slices.Equal(r.Resources, []string{"users"}) || !slices.Equal(r.ResourceNames, []string{uiOwner})):
				found = append(found, fmt.Sprintf("%s may act as others than %s: %v", at, uiOwner, r))
			case slices.ContainsFunc(r.Resources, func(s string) bool {
				return s == "serviceaccounts/token" || s == "pods/exec" || s == "pods/attach" ||
					strings.Contains(s, "role")
			}):
				found = append(found, fmt.Sprintf("%s reaches another account: %v", at, r))
			}
		}
	}
	slices.Sort(found)
	return found
}

func isUIOrOwner(s rbacv1.Subject) bool {
	return s.Kind == rbacv1.ServiceAccountKind && s.Name == uiName ||
		s.Kind == rbacv1.UserKind && s.Name == uiOwner
}

// TestUIAccountGrantsNothingWider: in account mode nothing that the UI's
// ServiceAccount or thopus:owner is bound to, in the chart or in config/ui, has a
// wildcard, create or an unnamed get on Secrets, or acts as anyone else. The OIDC
// render, which has two of these, shows that the check sees them.
func TestUIAccountGrantsNothingWider(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, sets := range map[string][]string{
		"the chart's defaults":    nil,
		"with a chat and actions": {"chat.enabled=true", uiActionsOn},
		"with two model keys":     {twoSecrets},
	} {
		rules := rulesOf(objects(t, mustRender(t, helm, sets...)), isUIOrOwner)
		if len(rules) < 7 {
			t.Errorf("%s: found only the roles %v", name, slices.Sorted(maps.Keys(rules)))
		}
		for _, wrong := range tooWide(rules) {
			t.Errorf("%s: %s", name, wrong)
		}
	}
	overlay := rulesOf(configUI(t), isUIOrOwner)
	if len(overlay) < 7 {
		t.Errorf("config/ui: found only the roles %v", slices.Sorted(maps.Keys(overlay)))
	}
	for _, wrong := range tooWide(overlay) {
		t.Errorf("config/ui: %s", wrong)
	}
	if got := tooWide(rulesOf(objects(t, mustRender(t, helm, withOIDC()...)), isUIOrOwner)); len(got) != 2 {
		t.Errorf("the check finds %q with OIDC, want its create on Secrets and its impersonation of anyone", got)
	}
}

// configUI is config/ui's objects by kind, namespace and name, with the namespace
// that its kustomization gives those without one: thopus-ui.
func configUI(t *testing.T) map[string]runtime.Object {
	t.Helper()
	var out bytes.Buffer
	for _, f := range []string{"rbac.yaml", "account.yaml", "deployment.yaml"} {
		out.WriteString("---\n" + readFile(t, configUIDir, f) + "\n")
	}
	objs := map[string]runtime.Object{}
	for key, o := range objects(t, out.Bytes()) {
		if kind, name, unset := strings.Cut(key, "//"); unset && !strings.HasPrefix(kind, "ClusterRole") {
			o.(metav1.Object).SetNamespace(uiName)
			key = kind + "/" + uiName + "/" + name
		}
		objs[key] = o
	}
	return objs
}

// TestConfigUIHasTheAccount: config/ui signs people in as the chart does. Its
// Secret is a manifest with no data, so kubectl apply never writes any.
func TestConfigUIHasTheAccount(t *testing.T) {
	t.Parallel()
	objs := configUI(t)
	d := deployment(t, objs, "Deployment/"+uiName+"/"+uiName)
	for name, want := range map[string]string{
		"UI_ACTIONS": "account", "UI_ACCOUNT_NAMESPACE": uiName,
		"UI_CREDENTIALS": modelKeySecret, "UI_CREDENTIALS_NAMESPACE": releaseNS,
	} {
		if got := uiEnvValue(d, name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	s, ok := objs["Secret/"+uiName+"/"+accountSecret].(*corev1.Secret)
	if !ok {
		t.Fatalf("config/ui has no Secret %s", accountSecret)
	}
	if s.Type != corev1.SecretTypeOpaque || len(s.Data)+len(s.StringData) > 0 {
		t.Errorf("Secret %s is %+v, want an Opaque one with no data", accountSecret, s)
	}
}

// TestUIAccountIsNowhereBesideOIDCOrAHost: with ui.auth.oidc, a host name or no UI
// the setting changes no byte of the render, and nothing of the account is in it.
func TestUIAccountIsNowhereBesideOIDCOrAHost(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, sets := range map[string][]string{
		"OIDC behind an Ingress":  withOIDC(keyGroupsSet),
		"OIDC on a port-forward":  append([]string{uiActionsOn}, uiAuthOIDC...),
		"OIDC with actions off":   uiAuthOIDC,
		"allowedHosts":            {uiIngress},
		"the chart's own Ingress": {"ui.ingress.enabled=true", "ui.ingress.host=factory.example.com"},
		"no UI":                   {"ui.enabled=false"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			on := mustRender(t, helm, append([]string{"ui.auth.account.enabled=true"}, sets...)...)
			if off := mustRender(t, helm, append([]string{uiAccountOff}, sets...)...); !bytes.Equal(on, off) {
				t.Error("ui.auth.account.enabled changes the render")
			}
			for _, word := range []string{accountSecret, uiOwner, "UI_ACCOUNT", secretsJobName, `value: "account"`} {
				if bytes.Contains(on, []byte(word)) {
					t.Errorf("the render has %s", word)
				}
			}
		})
	}
}

// TestUIAccountRefusesItsSecretAsAModelKey: a person who may patch the account's
// Secret as a model key could write themselves a password.
func TestUIAccountRefusesItsSecretAsAModelKey(t *testing.T) {
	t.Parallel()
	out, err := helmTemplate(helmBinary(t), "ui.credentials={"+accountSecret+"}")
	if err == nil || !strings.Contains(out, "ui.credentials: "+accountSecret) {
		t.Errorf("helm template with ui.credentials=%s: err %v, want it refused\n%s", accountSecret, err, out)
	}
	// A bool in place of the table is refused by name, not taken for on or off.
	out, err = helmTemplate(helmBinary(t), "ui.auth.account=false")
	if err == nil || !strings.Contains(out, "set ui.auth.account.enabled") {
		t.Errorf("helm template with ui.auth.account=false: err %v, want it refused\n%s", err, out)
	}
}

// TestUIAccountSecretsJob: the chart renders no Secret. A Job makes them, with a
// ServiceAccount that may only create Secrets, never read one, and that goes
// with its role once the Job is done; and the UI's Service never picks its pod.
func TestUIAccountSecretsJob(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	objs := objects(t, mustRender(t, helm, twoSecrets))
	job, ok := objs[secretsJobKey].(*batchv1.Job)
	if !ok {
		t.Fatalf("the chart renders no %s", secretsJobKey)
	}
	spec := job.Spec.Template.Spec
	if got, want := spec.Containers[0].Args[1:],
		[]string{"secrets", accountSecret, modelKeySecret, "openai-credentials"}; !slices.Equal(got, want) {
		t.Errorf("the Job makes %v, want %v", got, want)
	}
	if spec.ServiceAccountName != secretsJobName {
		t.Errorf("the Job runs as %s, want an account of its own", spec.ServiceAccountName)
	}
	users := 0
	for key, o := range objs {
		if strings.HasPrefix(key, "Secret/") {
			t.Errorf("the chart renders %s", key)
		}
		if d, ok := o.(*appsv1.Deployment); ok && d.Spec.Template.Spec.ServiceAccountName == secretsJobName {
			t.Errorf("%s runs as the Job's ServiceAccount", key)
		}
		if strings.HasSuffix(key, "/"+secretsJobName) {
			users++
			a := o.(metav1.Object).GetAnnotations()
			if a["helm.sh/hook"] != "post-install,post-upgrade" ||
				a["helm.sh/hook-delete-policy"] != "before-hook-creation,hook-succeeded" {
				t.Errorf("%s stays after the Job is done: %v", key, a)
			}
		}
	}
	if users != 4 {
		t.Errorf("%d objects are named %s, want its ServiceAccount, Role, RoleBinding and Job", users, secretsJobName)
	}
	got := rulesOf(objs, func(s rbacv1.Subject) bool { return s.Name == secretsJobName })
	want := map[string][]rbacv1.PolicyRule{releaseNS + "/" + secretsJobName: {{
		APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the Job may %v, want only %v", got, want)
	}
	svc, ok := objs["Service/"+releaseNS+"/"+uiName].(*corev1.Service)
	if !ok {
		t.Fatal("the chart renders no Service for the UI")
	}
	picked := true
	for k, v := range svc.Spec.Selector {
		picked = picked && job.Spec.Template.Labels[k] == v
	}
	if picked {
		t.Errorf("the UI's Service %v picks the Job's pod %v", svc.Spec.Selector, job.Spec.Template.Labels)
	}
}

// accountCluster is an API server with the default render's roles, its rule for a
// person's word on a Task, and the Job's.
type accountCluster struct {
	env    *envtest.Environment
	cs     kubernetes.Interface
	assets string
	job    *batchv1.Job
}

func startAccountCluster(t *testing.T) accountCluster {
	t.Helper()
	helm, env, assets := startEnv(t)
	c := accountCluster{env: env, assets: assets, cs: kubernetes.NewForConfigOrDie(env.Config)}
	ctx := t.Context()
	for _, ns := range []string{releaseNS, uiName, project} {
		if _, err := c.cs.CoreV1().Namespaces().Create(ctx,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objects(t, mustRender(t, helm)) {
		var err error
		switch o := o.(type) {
		case *rbacv1.ClusterRole:
			if strings.HasPrefix(o.Name, uiName) {
				_, err = c.cs.RbacV1().ClusterRoles().Create(ctx, o, metav1.CreateOptions{})
			}
		case *rbacv1.ClusterRoleBinding:
			if strings.HasPrefix(o.Name, uiName) {
				_, err = c.cs.RbacV1().ClusterRoleBindings().Create(ctx, o, metav1.CreateOptions{})
			}
		case *rbacv1.Role:
			if o.Namespace == releaseNS {
				_, err = c.cs.RbacV1().Roles(releaseNS).Create(ctx, o, metav1.CreateOptions{})
			}
		case *rbacv1.RoleBinding:
			if o.Namespace == releaseNS {
				_, err = c.cs.RbacV1().RoleBindings(releaseNS).Create(ctx, o, metav1.CreateOptions{})
			}
		case *admissionv1.ValidatingAdmissionPolicy:
			_, err = c.cs.AdmissionregistrationV1().ValidatingAdmissionPolicies().Create(ctx, o, metav1.CreateOptions{})
		case *admissionv1.ValidatingAdmissionPolicyBinding:
			_, err = c.cs.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings().Create(ctx, o,
				metav1.CreateOptions{})
		case *batchv1.Job:
			if o.Name == secretsJobName {
				c.job = o
				_, err = c.cs.BatchV1().Jobs(releaseNS).Create(ctx, o, metav1.CreateOptions{})
			}
		}
		if err != nil {
			t.Fatalf("create %T: %v", o, err)
		}
	}
	if c.job == nil {
		t.Fatalf("the chart renders no %s", secretsJobKey)
	}
	serviceAccounts := "system:serviceaccounts"
	untilAllowed(t, c.cs, uiAccountUser, serviceAccounts, "patch", accountSecret)
	untilAllowed(t, c.cs, uiAccountUser, serviceAccounts, "get", modelKeySecret)
	untilAllowed(t, c.cs, uiOwner, "system:authenticated", "patch", modelKeySecret)
	untilAllowed(t, c.cs, "system:serviceaccount:"+releaseNS+":"+secretsJobName, serviceAccounts, "create", "")
	return c
}

// user signs in as a ServiceAccount of the release with a certificate of its own,
// so that it impersonates only whom its roles let it.
func (c accountCluster) user(t *testing.T, name string) *envtest.AuthenticatedUser {
	t.Helper()
	u, err := c.env.AddUser(envtest.User{
		Name:   "system:serviceaccount:" + releaseNS + ":" + name,
		Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + releaseNS},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// runJob runs the Job's own command, with kubectl, as its ServiceAccount.
func (c accountCluster) runJob(ctx context.Context, t *testing.T, u *envtest.AuthenticatedUser) (string, error) {
	t.Helper()
	kubeconfig, err := u.KubeConfig()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	file := filepath.Join(home, "kubeconfig")
	if err := os.WriteFile(file, kubeconfig, 0o600); err != nil {
		t.Fatal(err)
	}
	box := c.job.Spec.Template.Spec.Containers[0]
	args := slices.Concat(box.Command, box.Args)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // the chart's own command
	cmd.Env = append(os.Environ(), "KUBECONFIG="+file,
		"PATH="+c.assets+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, e := range box.Env {
		value := e.Value
		if e.Name == "HOME" {
			value = home
		}
		cmd.Env = append(cmd.Env, e.Name+"="+value)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// fill is a merge patch that gives a Secret made-up data.
func fill(t *testing.T, keys ...string) ([]byte, map[string][]byte) {
	t.Helper()
	data := map[string][]byte{}
	for _, k := range keys {
		data[k] = []byte(rand.Text())
	}
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		t.Fatal(err)
	}
	return patch, data
}

func (c accountCluster) secret(ctx context.Context, t *testing.T, ns, name string) *corev1.Secret {
	t.Helper()
	s, err := c.cs.CoreV1().Secrets(ns).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func impersonating(cfg *rest.Config, as rest.ImpersonationConfig) *rest.Config {
	c := rest.CopyConfig(cfg)
	c.Impersonate = as
	return c
}

func wantForbidden(t *testing.T, what string, err error) {
	t.Helper()
	if !apierrors.IsForbidden(err) {
		t.Errorf("%s: %v; want Forbidden", what, err)
	}
}

// TestUIAccountOnAnAPIServer runs the default render's roles, policies and Job
// against envtest's API server, as the ServiceAccounts themselves.
//
//nolint:paralleltest // the subtests act in order on the same Secrets of one API server
func TestUIAccountOnAnAPIServer(t *testing.T) {
	t.Parallel()
	c := startAccountCluster(t)
	ctx := t.Context()
	maker, uiUser := c.user(t, secretsJobName), c.user(t, uiName)
	ui := kubernetes.NewForConfigOrDie(uiUser.Config())
	secrets := ui.CoreV1().Secrets(releaseNS)

	t.Run("before the Job, the UI can't make its Secret", func(t *testing.T) {
		_, err := secrets.Get(ctx, accountSecret, metav1.GetOptions{})
		if !apierrors.IsNotFound(err) {
			t.Errorf("the UI gets %s: %v; want NotFound, which closes the account", accountSecret, err)
		}
		token := &corev1.Secret{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Secret"},
			ObjectMeta: metav1.ObjectMeta{Name: accountSecret, Namespace: releaseNS,
				Annotations: map[string]string{corev1.ServiceAccountNameKey: release + "-controller-manager"}},
			Type: corev1.SecretTypeServiceAccountToken,
		}
		_, err = secrets.Create(ctx, token, metav1.CreateOptions{})
		wantForbidden(t, "the UI makes a token of the operator under its own name", err)
		// Server-side apply makes what is missing, with the verb patch.
		body, err := json.Marshal(token)
		if err != nil {
			t.Fatal(err)
		}
		_, err = secrets.Patch(ctx, accountSecret, types.ApplyPatchType, body, metav1.PatchOptions{FieldManager: "x"})
		wantForbidden(t, "the UI applies such a token", err)
	})

	t.Run("the Job makes them, empty, and may read none", func(t *testing.T) {
		if out, err := c.runJob(ctx, t, maker); err != nil {
			t.Fatalf("the Job: %v\n%s", err, out)
		}
		for _, name := range []string{accountSecret, modelKeySecret} {
			if s := c.secret(ctx, t, releaseNS, name); s.Type != corev1.SecretTypeOpaque || len(s.Data) > 0 {
				t.Errorf("the Job made %s as %s with %d keys, want Opaque and empty", name, s.Type, len(s.Data))
			}
		}
		_, err := kubernetes.NewForConfigOrDie(maker.Config()).CoreV1().Secrets(releaseNS).
			Get(ctx, accountSecret, metav1.GetOptions{})
		wantForbidden(t, "the Job's ServiceAccount reads a Secret", err)
	})

	t.Run("an upgrade resets nothing", func(t *testing.T) {
		// What ui/account.mjs writes at a claim, and ui/credentials.mjs for a key.
		claim, claimed := fill(t, "password-hash", "password-set-at", "signing-key")
		if _, err := secrets.Patch(ctx, accountSecret, types.MergePatchType, claim, metav1.PatchOptions{}); err != nil {
			t.Fatalf("the UI can't fill %s: %v", accountSecret, err)
		}
		owner := kubernetes.NewForConfigOrDie(impersonating(uiUser.Config(), rest.ImpersonationConfig{UserName: uiOwner}))
		key, stored := fill(t, "CLAUDE_CODE_OAUTH_TOKEN")
		if _, err := owner.CoreV1().Secrets(releaseNS).Patch(ctx, modelKeySecret, types.MergePatchType, key,
			metav1.PatchOptions{}); err != nil {
			t.Fatalf("%s can't set a model key: %v", uiOwner, err)
		}
		before := c.secret(ctx, t, releaseNS, accountSecret)
		out, err := c.runJob(ctx, t, maker)
		if err != nil {
			t.Fatalf("the Job after an upgrade: %v\n%s", err, out)
		}
		after := c.secret(ctx, t, releaseNS, accountSecret)
		if !reflect.DeepEqual(after.Data, claimed) || after.UID != before.UID ||
			after.ResourceVersion != before.ResourceVersion {
			t.Error("the second run changed the account")
		}
		if !reflect.DeepEqual(c.secret(ctx, t, releaseNS, modelKeySecret).Data, stored) {
			t.Error("the second run changed the model key")
		}
	})

	t.Run("a refused Job fails, and says why", func(t *testing.T) {
		out, err := c.runJob(ctx, t, c.user(t, "nobody"))
		if err == nil || !strings.Contains(out, "Secret "+accountSecret) || !strings.Contains(out, "forbidden") {
			t.Errorf("the Job without its role: err %v, want it to name the Secret and the refusal\n%s", err, out)
		}
	})

	t.Run("thopus:owner approves, sets a key and reads none", func(t *testing.T) { c.actAsOwner(ctx, t, uiUser) })
	t.Run("a UI that is taken over goes no further", func(t *testing.T) { c.takeOver(ctx, t, uiUser) })
	t.Run("the notes' reset empties the account, and nothing else", func(t *testing.T) {
		before := c.secret(ctx, t, releaseNS, accountSecret)
		after, err := c.cs.CoreV1().Secrets(releaseNS).Patch(ctx, accountSecret, types.JSONPatchType,
			[]byte(notesReset), metav1.PatchOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(before.Data) == 0 || len(after.Data) > 0 || after.UID != before.UID {
			t.Errorf("the reset leaves %d of %d keys", len(after.Data), len(before.Data))
		}
	})
	t.Run("config/ui applies over a claim", func(t *testing.T) { c.applyConfigUI(ctx, t) })
}

// actAsOwner does what a person signed in does: approves a Task's spec, under the
// chart's admission policy, and can't read the key they set.
func (c accountCluster) actAsOwner(ctx context.Context, t *testing.T, uiUser *envtest.AuthenticatedUser) {
	t.Helper()
	cfg := impersonating(uiUser.Config(), rest.ImpersonationConfig{UserName: uiOwner})
	owner := kubernetes.NewForConfigOrDie(cfg).CoreV1().Secrets(releaseNS)
	_, err := owner.Get(ctx, modelKeySecret, metav1.GetOptions{})
	wantForbidden(t, "the owner reads a model key back", err)
	_, err = owner.List(ctx, metav1.ListOptions{})
	wantForbidden(t, "the owner lists the Secrets", err)
	patch, _ := fill(t, "password-hash")
	_, err = owner.Patch(ctx, accountSecret, types.MergePatchType, patch, metav1.PatchOptions{})
	wantForbidden(t, "the owner writes the account's Secret", err)

	tasks := gvr("tasks")
	task := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "factory.thopus.io/v1beta1", "kind": "Task",
		"metadata": map[string]any{"name": "orders-api-1", "namespace": project},
		"spec": map[string]any{
			"kind": "Implement", "unitRef": map[string]any{"name": "orders-api"},
			"agentRef": map[string]any{"name": "implementer"}, "reviewerRef": map[string]any{"name": "reviewer"},
			"goal": "Reorder at today's prices",
		},
	}}
	asOwner := dynamic.NewForConfigOrDie(cfg).Resource(tasks).Namespace(project)
	if _, err := asOwner.Create(ctx, task, metav1.CreateOptions{}); err != nil {
		t.Fatalf("the owner can't make a Task: %v", err)
	}
	approve := func(by string) []byte {
		return fmt.Appendf(nil, `{"metadata":{"annotations":{"factory.thopus.io/approve-spec":%q,`+
			`"factory.thopus.io/approve-spec-by":%q}}}`, strings.Repeat("a", 40), by)
	}
	// A policy takes a moment to become active after it is made (#531), longer the
	// more there are (#939), so ask by dry run until it answers.
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, err := asOwner.Patch(ctx, "orders-api-1", types.MergePatchType, approve("ada"),
			metav1.PatchOptions{DryRun: []string{metav1.DryRunAll}}); err != nil {
			break
		}
	}
	_, err = asOwner.Patch(ctx, "orders-api-1", types.MergePatchType, approve("ada"), metav1.PatchOptions{})
	wantForbidden(t, "the owner approves in another's name", err)
	if _, err := asOwner.Patch(ctx, "orders-api-1", types.MergePatchType, approve(uiOwner),
		metav1.PatchOptions{}); err != nil {
		t.Errorf("the owner can't approve a spec: %v", err)
	}
	_, err = asOwner.Get(ctx, "orders-api-1", metav1.GetOptions{})
	wantForbidden(t, "the owner reads a Task, which the UI does as itself", err)
}

// takeOver tries what someone in the UI's pod could, beyond what the pod is for.
func (c accountCluster) takeOver(ctx context.Context, t *testing.T, uiUser *envtest.AuthenticatedUser) {
	t.Helper()
	ui := kubernetes.NewForConfigOrDie(uiUser.Config())
	secrets := ui.CoreV1().Secrets(releaseNS)
	if _, err := c.cs.CoreV1().Secrets(releaseNS).Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "webhook-cert"}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	_, err := secrets.Get(ctx, "webhook-cert", metav1.GetOptions{})
	wantForbidden(t, "reads another Secret", err)
	_, err = secrets.List(ctx, metav1.ListOptions{})
	wantForbidden(t, "lists the Secrets", err)
	wantForbidden(t, "deletes the account's Secret, to make it anew",
		secrets.Delete(ctx, accountSecret, metav1.DeleteOptions{}))
	key, _ := fill(t, "CLAUDE_CODE_OAUTH_TOKEN")
	_, err = secrets.Patch(ctx, modelKeySecret, types.MergePatchType, key, metav1.PatchOptions{})
	wantForbidden(t, "sets a model key as itself", err)
	_, err = secrets.Patch(ctx, accountSecret, types.MergePatchType, []byte(`{"type":"kubernetes.io/service-account-token",
		"metadata":{"annotations":{"kubernetes.io/service-account.name":"`+release+`-controller-manager"}}}`),
		metav1.PatchOptions{})
	if !apierrors.IsInvalid(err) {
		t.Errorf("turns the account's Secret into a token: %v; want Invalid, as a type never changes", err)
	}
	for _, account := range []string{secretsJobName, release + "-controller-manager"} {
		_, err = ui.CoreV1().ServiceAccounts(releaseNS).CreateToken(ctx, account,
			&authenticationv1.TokenRequest{}, metav1.CreateOptions{})
		wantForbidden(t, "asks for a token of "+account, err)
	}
	_, err = ui.CoreV1().Pods(releaseNS).Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p"},
		Spec: corev1.PodSpec{ServiceAccountName: secretsJobName,
			Containers: []corev1.Container{{Name: "c", Image: "c"}}}}, metav1.CreateOptions{})
	wantForbidden(t, "starts a pod as the Job's ServiceAccount", err)

	operator := "system:serviceaccount:" + releaseNS + ":" + release + "-controller-manager"
	for what, as := range map[string]rest.ImpersonationConfig{
		"acts as another user":                  {UserName: "oidc:ada@example.com"},
		"acts as the operator":                  {UserName: operator},
		"acts as the cluster's admin":           {UserName: "kubernetes-admin"},
		"acts as the owner in an admin's group": {UserName: uiOwner, Groups: []string{"system:masters"}},
	} {
		_, err := kubernetes.NewForConfigOrDie(impersonating(uiUser.Config(), as)).CoreV1().Secrets(releaseNS).
			Get(ctx, modelKeySecret, metav1.GetOptions{})
		wantForbidden(t, what, err)
		if err != nil && !strings.Contains(err.Error(), "impersonate") {
			t.Errorf("%s: %v; want the impersonation itself refused", what, err)
		}
	}
	word := []byte(`{"spec":{"goal":"x"}}`)
	_, err = dynamic.NewForConfigOrDie(uiUser.Config()).Resource(gvr("tasks")).Namespace(project).
		Patch(ctx, "orders-api-1", types.MergePatchType, word, metav1.PatchOptions{})
	wantForbidden(t, "writes a Task as itself", err)
}

// applyConfigUI applies config/ui's Secret with kubectl, twice around a claim.
func (c accountCluster) applyConfigUI(ctx context.Context, t *testing.T) {
	t.Helper()
	admin, err := c.env.AddUser(envtest.User{Name: "admin", Groups: []string{"system:masters"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	kubectl, err := admin.Kubectl()
	if err != nil {
		t.Fatal(err)
	}
	apply := func() {
		if _, errs, err := kubectl.Run("-n", uiName, "apply", "-f", filepath.Join(configUIDir, "account.yaml")); err != nil {
			out := new(bytes.Buffer)
			_, _ = out.ReadFrom(errs)
			t.Fatalf("kubectl apply: %v\n%s", err, out)
		}
	}
	apply()
	claim, claimed := fill(t, "password-hash", "signing-key")
	if _, err := c.cs.CoreV1().Secrets(uiName).Patch(ctx, accountSecret, types.MergePatchType, claim,
		metav1.PatchOptions{FieldManager: "thopus-ui"}); err != nil {
		t.Fatal(err)
	}
	apply()
	if got := c.secret(ctx, t, uiName, accountSecret); !reflect.DeepEqual(got.Data, claimed) {
		t.Errorf("a second kubectl apply left the keys %v", slices.Sorted(maps.Keys(got.Data)))
	}
}

// TestUIAccountNotes: the notes after an install say how to get the setup
// code, where there is an account, and hold no code: only the command.
func TestUIAccountNotes(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, c := range map[string]struct {
		sets []string
		want bool
	}{
		"the default":  {want: true},
		"account off":  {sets: []string{uiAccountOff}},
		"allowedHosts": {sets: []string{uiIngress}},
		"OIDC":         {sets: withOIDC()},
	} {
		args := []string{"install", release, chartDir, "--namespace", releaseNS, "--dry-run=client"}
		for _, s := range c.sets {
			args = append(args, "--set", s)
		}
		out, err := exec.CommandContext(t.Context(), helm, args...).Output() //nolint:gosec // the chart's own render
		if err != nil {
			t.Fatalf("%s: helm install --dry-run: %v", name, err)
		}
		_, notes, _ := strings.Cut(string(out), "\nNOTES:\n")
		if !strings.Contains(notes, "port-forward svc/"+uiName) {
			t.Fatalf("%s: the notes lack the UI's port-forward:\n%s", name, notes)
		}
		if got := strings.Contains(notes, "get secret "+accountSecret); got != c.want {
			t.Errorf("%s: the notes name the setup code: %t, want %t", name, got, c.want)
		}
		if got := strings.Contains(notes, notesReset); got != c.want {
			t.Errorf("%s: the notes have the reset: %t, want %t", name, got, c.want)
		}
	}
}
