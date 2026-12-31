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
	"context"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// The model keys from the UI, write-only (#614; docs/plans/hosted-dedicated.md,
// decision 8).
const (
	credsRole    = uiName + "-credentials"
	keeperRole   = uiName + "-credentials-keeper"
	keyGroupsSet = "ui.auth.oidc.credentialGroups={key-setters}"
	twoSecrets   = "ui.credentials={claude-credentials,openai-credentials}"
)

// secretRules is every rendered rule that names secrets, by the kind and name
// of the role holding it.
func secretRules(objs []runtime.Object) map[string][]rbacv1.PolicyRule {
	out := map[string][]rbacv1.PolicyRule{}
	add := func(at string, rules []rbacv1.PolicyRule) {
		for _, r := range rules {
			if slices.Contains(r.Resources, "secrets") || slices.Contains(r.Resources, "*") {
				out[at] = append(out[at], r)
			}
		}
	}
	for _, o := range objs {
		switch o := o.(type) {
		case *rbacv1.ClusterRole:
			add("ClusterRole/"+o.Name, o.Rules)
		case *rbacv1.Role:
			add("Role/"+o.Namespace+"/"+o.Name, o.Rules)
		}
	}
	return out
}

// TestUICredentialsGrantOnlyTheListedSecrets renders the UI's RBAC with the
// model keys on and off: on, the only rules naming secrets are the people's
// patch on the listed names and the UI's create and get on them; off, none.
// The built-in account's have no create.
func TestUICredentialsGrantOnlyTheListedSecrets(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	names := []string{"claude-credentials", "openai-credentials"}
	on := map[string][]rbacv1.PolicyRule{
		"ClusterRole/" + credsRole: {{APIGroups: []string{""}, Resources: []string{"secrets"},
			ResourceNames: names, Verbs: []string{"patch"}}},
		"Role/" + releaseNS + "/" + keeperRole: {
			{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"}},
			{APIGroups: []string{""}, Resources: []string{"secrets"}, ResourceNames: names, Verbs: []string{"get"}},
		},
	}
	for _, c := range []struct {
		name string
		sets []string
		want map[string][]rbacv1.PolicyRule
		env  string
	}{
		{name: "OIDC, two Secrets", sets: withOIDC(twoSecrets, keyGroupsSet), want: on,
			env: "claude-credentials,openai-credentials"},
		{name: "the default list with OIDC", sets: withOIDC(), env: "claude-credentials",
			want: map[string][]rbacv1.PolicyRule{
				"ClusterRole/" + credsRole: {{APIGroups: []string{""}, Resources: []string{"secrets"},
					ResourceNames: []string{"claude-credentials"}, Verbs: []string{"patch"}}},
				"Role/" + releaseNS + "/" + keeperRole: {
					{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"}},
					{APIGroups: []string{""}, Resources: []string{"secrets"},
						ResourceNames: []string{"claude-credentials"}, Verbs: []string{"get"}},
				},
			}},
		{name: "an empty list with OIDC", sets: withOIDC("ui.credentials=null"), want: map[string][]rbacv1.PolicyRule{}},
		// With the built-in account the UI makes no Secret (#936): Job thopus-ui-secrets does.
		{name: "the built-in account, two Secrets", sets: []string{twoSecrets}, env: "claude-credentials,openai-credentials",
			want: map[string][]rbacv1.PolicyRule{
				"ClusterRole/" + credsRole:             on["ClusterRole/"+credsRole],
				"Role/" + releaseNS + "/" + keeperRole: on["Role/"+releaseNS+"/"+keeperRole][1:],
				accountRoleKey:                         accountRules,
				"ClusterRole/" + settingsRole:          settingsRules[:1],
			}},
		{name: "the built-in account, an empty list", sets: []string{"ui.credentials=null"},
			want: map[string][]rbacv1.PolicyRule{accountRoleKey: accountRules,
				"ClusterRole/" + settingsRole: settingsRules[:1]}},
		{name: "actions over port-forward", sets: []string{uiActionsOn, uiAccountOff, twoSecrets},
			want: map[string][]rbacv1.PolicyRule{}},
		{name: "actions off", sets: []string{uiAccountOff, twoSecrets}, want: map[string][]rbacv1.PolicyRule{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out, err := helmTemplate(helm, c.sets...)
			if err != nil {
				t.Fatalf("helm template: %v\n%s", err, out)
			}
			objs := decode(t, out)
			if got := secretRules(objs); !reflect.DeepEqual(got, c.want) {
				t.Errorf("rules naming secrets:\n got %+v\nwant %+v", got, c.want)
			}
			env := map[string]string{}
			for _, o := range objs {
				if d, ok := o.(*appsv1.Deployment); ok {
					for _, e := range d.Spec.Template.Spec.Containers[0].Env {
						env[e.Name] = e.Value
						if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil &&
							slices.Contains(strings.Split(c.env, ","), e.ValueFrom.SecretKeyRef.Name) {
							t.Errorf("the UI reads model key Secret %s into %s", e.ValueFrom.SecretKeyRef.Name, e.Name)
						}
					}
				}
			}
			if env["UI_CREDENTIALS"] != c.env {
				t.Errorf("UI_CREDENTIALS = %q, want %q", env["UI_CREDENTIALS"], c.env)
			}
			if c.env != "" && env["UI_CREDENTIALS_NAMESPACE"] != releaseNS {
				t.Errorf("UI_CREDENTIALS_NAMESPACE = %q, want %q", env["UI_CREDENTIALS_NAMESPACE"], releaseNS)
			}
			for _, o := range objs {
				if b, ok := o.(*rbacv1.ClusterRoleBinding); ok && strings.HasPrefix(b.RoleRef.Name, credsRole) {
					t.Errorf("ClusterRoleBinding %s grants %s in every namespace; want a RoleBinding in %s",
						b.Name, b.RoleRef.Name, releaseNS)
				}
			}
		})
	}
}

// TestUICredentialGroupsAreBoundInTheReleaseNamespace: credentialGroups,
// prefixed like the ID token's groups, get the patch in the release namespace.
func TestUICredentialGroupsAreBoundInTheReleaseNamespace(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	out, err := helmTemplate(helm, withOIDC(keyGroupsSet, "ui.auth.oidc.groupsPrefix=sso:")...)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	var bound []string
	for _, o := range decode(t, out) {
		if b, ok := o.(*rbacv1.RoleBinding); ok && b.RoleRef.Name == credsRole {
			if b.Namespace != releaseNS || b.RoleRef.Kind != "ClusterRole" {
				t.Errorf("RoleBinding %s/%s to %s %s; want one in %s", b.Namespace, b.Name, b.RoleRef.Kind,
					b.RoleRef.Name, releaseNS)
			}
			for _, s := range b.Subjects {
				bound = append(bound, s.Kind+"/"+s.Name)
			}
		}
	}
	if want := []string{"Group/sso:key-setters"}; !slices.Equal(bound, want) {
		t.Errorf("bound to %v, want %v", bound, want)
	}
}

// TestUICredentialsRefuseABadName: the render fails naming the value.
func TestUICredentialsRefuseABadName(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	out, err := helmTemplate(helm, withOIDC("ui.credentials={Claude_Credentials}")...)
	if err == nil || !strings.Contains(out, `ui.credentials: "Claude_Credentials" is not a Secret's name`) {
		t.Errorf("helm template with a bad name: err %v, want it refused naming ui.credentials\n%s", err, out)
	}
}

// configMapRules is every rendered rule of a ClusterRole or Role of the UI's
// that names configmaps, by the kind and name of the role holding it.
func configMapRules(objs []runtime.Object) map[string][]rbacv1.PolicyRule {
	out := map[string][]rbacv1.PolicyRule{}
	add := func(kind, name string, rules []rbacv1.PolicyRule) {
		for _, r := range rules {
			if strings.HasPrefix(name, uiName) && slices.Contains(r.Resources, "configmaps") {
				out[kind+"/"+name] = append(out[kind+"/"+name], r)
			}
		}
	}
	for _, o := range objs {
		switch o := o.(type) {
		case *rbacv1.ClusterRole:
			add("ClusterRole", o.Name, o.Rules)
		case *rbacv1.Role:
			add("Role", o.Name, o.Rules)
		}
	}
	return out
}

// TestUICredentialsGrantTheListOfModelServers994: whoever may set a model key
// may read and patch the list of model servers, by its name and in the release
// namespace; nobody else, the UI itself included, and nobody makes one.
func TestUICredentialsGrantTheListOfModelServers994(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	granted := map[string][]rbacv1.PolicyRule{"ClusterRole/" + credsRole: {{APIGroups: []string{""},
		Resources: []string{"configmaps"}, ResourceNames: []string{modelServersName}, Verbs: []string{"get", "patch"}}}}
	none := map[string][]rbacv1.PolicyRule{}
	for _, c := range []struct {
		name string
		sets []string
		want map[string][]rbacv1.PolicyRule
	}{
		{"the built-in account", nil, granted},
		{"OIDC", withOIDC(keyGroupsSet), granted},
		{"no model keys in the UI", []string{"ui.credentials=null"}, none},
		{"actions off", []string{uiAccountOff}, none},
		{"no agents", []string{"agents.enabled=false"}, none},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			out, err := helmTemplate(helm, c.sets...)
			if err != nil {
				t.Fatalf("helm template: %v\n%s", err, out)
			}
			if got := configMapRules(decode(t, out)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("the UI's rules naming configmaps:\n got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

// TestUIReadsScorers994: the UI's own role reads Scorers, so the page can say
// that one's judge is the agent somebody is about to remove; config/ui too.
func TestUIReadsScorers994(t *testing.T) {
	t.Parallel()
	out, err := helmTemplate(helmBinary(t))
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	manifest, err := os.ReadFile(filepath.Join("..", "..", "config", "ui", "rbac.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for where, manifests := range map[string]string{"the chart": out, "config/ui": string(manifest)} {
		found := false
		for _, o := range decode(t, manifests) {
			role, ok := o.(*rbacv1.ClusterRole)
			if !ok || role.Name != uiName+"-reader" {
				continue
			}
			for _, r := range role.Rules {
				if slices.Contains(r.Resources, "scorers") {
					found = slices.Equal(r.Verbs, []string{"get", "list", "watch"})
				}
			}
		}
		if !found {
			t.Errorf("%s: ClusterRole %s-reader doesn't get, list and watch scorers alone", where, uiName)
		}
	}
}

// untilAllowed waits until the API server lets user, in group, do verb to the
// Secrets of the release's namespace, or to the one named. The server learns of a
// new role or binding through a watch, so for a moment it refuses what they
// grant (#369). One it never grants fails the test.
func untilAllowed(t *testing.T, cs kubernetes.Interface, user, group, verb, name string) {
	t.Helper()
	review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
		User: user, Groups: []string{group},
		ResourceAttributes: &authorizationv1.ResourceAttributes{
			Namespace: releaseNS, Verb: verb, Resource: "secrets", Name: name,
		},
	}}
	allowed := func(ctx context.Context) (bool, error) {
		got, err := cs.AuthorizationV1().SubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
		return err == nil && got.Status.Allowed, err
	}
	if err := wait.PollUntilContextTimeout(t.Context(), 20*time.Millisecond, 10*time.Second, true, allowed); err != nil {
		t.Fatalf("%s may not %s secrets %q: %v", user, verb, name, err)
	}
}

// TestUICredentialsRBACOnAnAPIServer applies the rendered roles to envtest's
// API server and acts as the UI and as two people through them: the UI makes
// and reads the listed Secrets and no other; a person in credentialGroups
// patches a listed Secret in the release namespace and nothing else, never a
// get; a person outside them patches nothing.
//
//nolint:paralleltest // the subtests act in order on the same Secrets of one API server
func TestUICredentialsRBACOnAnAPIServer(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	out, err := helmTemplate(helm, withOIDC(keyGroupsSet)...)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}

	env := &envtest.Environment{}
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		env.BinaryAssetsDirectory = envtestBinaryDir()
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("start envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	cs := kubernetes.NewForConfigOrDie(cfg)
	ctx := t.Context()

	for _, ns := range []string{releaseNS, "webshop"} {
		if _, err := cs.CoreV1().Namespaces().Create(ctx,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range decode(t, out) {
		var err error
		switch o := o.(type) {
		case *rbacv1.ClusterRole:
			if o.Name == credsRole {
				_, err = cs.RbacV1().ClusterRoles().Create(ctx, o, metav1.CreateOptions{})
			}
		case *rbacv1.Role:
			_, err = cs.RbacV1().Roles(o.Namespace).Create(ctx, o, metav1.CreateOptions{})
		case *rbacv1.RoleBinding:
			if strings.HasPrefix(o.Name, credsRole) {
				_, err = cs.RbacV1().RoleBindings(o.Namespace).Create(ctx, o, metav1.CreateOptions{})
			}
		}
		if err != nil {
			t.Fatalf("create %T: %v", o, err)
		}
	}

	as := func(user string, groups ...string) kubernetes.Interface {
		c := rest.CopyConfig(cfg)
		c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: groups}
		return kubernetes.NewForConfigOrDie(c)
	}
	uiUser := "system:serviceaccount:" + releaseNS + ":" + uiName
	ui := as(uiUser, "system:serviceaccounts")
	setter := as("oidc:ada@example.com", "oidc:key-setters", "system:authenticated")
	untilAllowed(t, cs, uiUser, "system:serviceaccounts", "create", "")
	untilAllowed(t, cs, uiUser, "system:serviceaccounts", "get", "claude-credentials")
	untilAllowed(t, cs, "oidc:ada@example.com", "oidc:key-setters", "patch", "claude-credentials")
	other := as("oidc:bob@example.com", "oidc:everyone", "system:authenticated")
	empty := func(ns, name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}, Type: corev1.SecretTypeOpaque}
	}
	key := []byte(`{"data":{"CLAUDE_CODE_OAUTH_TOKEN":"` + base64.StdEncoding.EncodeToString([]byte(rand.Text())) + `"}}`)
	forbidden := func(t *testing.T, what string, err error) {
		t.Helper()
		if !apierrors.IsForbidden(err) {
			t.Errorf("%s: %v; want Forbidden", what, err)
		}
	}

	t.Run("the UI makes the empty Secret and reads it", func(t *testing.T) {
		secrets := ui.CoreV1().Secrets(releaseNS)
		if _, err := secrets.Create(ctx, empty(releaseNS, "claude-credentials"), metav1.CreateOptions{}); err != nil {
			t.Fatalf("the UI cannot make claude-credentials: %v", err)
		}
		if _, err := secrets.Get(ctx, "claude-credentials", metav1.GetOptions{}); err != nil {
			t.Errorf("the UI cannot read claude-credentials' metadata: %v", err)
		}
		if _, err := cs.CoreV1().Secrets(releaseNS).Create(ctx, empty(releaseNS, "webhook-cert"),
			metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		_, err := secrets.Get(ctx, "webhook-cert", metav1.GetOptions{})
		forbidden(t, "the UI gets a Secret not listed", err)
		_, err = secrets.Patch(ctx, "claude-credentials", types.MergePatchType, key, metav1.PatchOptions{})
		forbidden(t, "the UI patches a key as itself", err)
		_, err = ui.CoreV1().Secrets("webshop").Create(ctx, empty("webshop", "claude-credentials"), metav1.CreateOptions{})
		forbidden(t, "the UI makes a Secret in a project namespace", err)
	})

	t.Run("they change the list of model servers, and no other ConfigMap (#994)", func(t *testing.T) {
		all := cs.CoreV1().ConfigMaps(releaseNS)
		for _, name := range []string{modelServersName, "settings"} {
			if _, err := all.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name},
				Data: map[string]string{"kept": "{}"}}, metav1.CreateOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		entry := []byte(`{"data":{"local":"{\"url\":\"https://llm.example.com/v1\"}"}}`)
		patch := func(c kubernetes.Interface, name string) error {
			_, err := c.CoreV1().ConfigMaps(releaseNS).Patch(ctx, name, types.MergePatchType, entry, metav1.PatchOptions{})
			return err
		}
		if err := patch(setter, modelServersName); err != nil {
			t.Fatalf("a person in credentialGroups cannot add a model server: %v", err)
		}
		list, err := setter.CoreV1().ConfigMaps(releaseNS).Get(ctx, modelServersName, metav1.GetOptions{})
		if err != nil || len(list.Data) != 2 {
			t.Errorf("the list after one entry's patch: %+v, %v; want the other entry kept", list, err)
		}
		forbidden(t, "a person patches another ConfigMap", patch(setter, "settings"))
		forbidden(t, "a person outside credentialGroups adds a model server", patch(other, modelServersName))
		forbidden(t, "the UI adds a model server as itself", patch(ui, modelServersName))
		agent := as("system:serviceaccount:webshop:default", "system:serviceaccounts", "system:authenticated")
		forbidden(t, "an agent's ServiceAccount adds a model server", patch(agent, modelServersName))
		_, err = setter.CoreV1().ConfigMaps(releaseNS).List(ctx, metav1.ListOptions{})
		forbidden(t, "a person lists the ConfigMaps", err)
		forbidden(t, "a person removes the list",
			setter.CoreV1().ConfigMaps(releaseNS).Delete(ctx, modelServersName, metav1.DeleteOptions{}))
	})

	t.Run("a person in credentialGroups patches a listed Secret, and nothing else", func(t *testing.T) {
		secrets := setter.CoreV1().Secrets(releaseNS)
		if _, err := secrets.Patch(ctx, "claude-credentials", types.MergePatchType, key,
			metav1.PatchOptions{}); err != nil {
			t.Errorf("a person in credentialGroups cannot set the key: %v", err)
		}
		_, err := secrets.Get(ctx, "claude-credentials", metav1.GetOptions{})
		forbidden(t, "a person reads the key back", err)
		_, err = secrets.List(ctx, metav1.ListOptions{})
		forbidden(t, "a person lists the Secrets", err)
		_, err = secrets.Patch(ctx, "webhook-cert", types.MergePatchType, key, metav1.PatchOptions{})
		forbidden(t, "a person patches a Secret not listed", err)
		_, err = secrets.Update(ctx, empty(releaseNS, "claude-credentials"), metav1.UpdateOptions{})
		forbidden(t, "a person updates the whole Secret", err)
		_, err = secrets.Create(ctx, empty(releaseNS, "openai-credentials"), metav1.CreateOptions{})
		forbidden(t, "a person makes a Secret", err)
		if _, err := cs.CoreV1().Secrets("webshop").Create(ctx, empty("webshop", "claude-credentials"),
			metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		_, err = setter.CoreV1().Secrets("webshop").Patch(ctx, "claude-credentials", types.MergePatchType, key,
			metav1.PatchOptions{})
		forbidden(t, "a person patches a project's Secret of the same name", err)
	})

	t.Run("a person outside credentialGroups patches nothing", func(t *testing.T) {
		_, err := other.CoreV1().Secrets(releaseNS).Patch(ctx, "claude-credentials", types.MergePatchType, key,
			metav1.PatchOptions{})
		forbidden(t, "a person outside credentialGroups sets the key", err)
	})
}
