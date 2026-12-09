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
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// Gitea's single sign-on (#613, docs/plans/hosted-dedicated.md decision 4):
// gitea.auth.oidc makes Gitea's pod add or update its OpenID Connect sign-in
// on every start, with the chart's files/gitea-oidc.sh, sign people up on
// first sign-in only through it, and the seed make the teams groupTeamMap
// names. Unset, Gitea is as before. test/gitea runs the same script against
// a real Gitea and a fake issuer.
const (
	giteaOIDCMap    = "ConfigMap/gitea/gitea-oidc"
	giteaOIDCSecret = "thopus-gitea-oidc"
	giteaOIDCScript = "/thopus/gitea-oidc.sh"
)

// giteaOIDC are the settings gitea.auth.oidc needs.
var giteaOIDC = []string{
	"gitea.externalURL=https://git.example.com",
	"gitea.auth.oidc.issuerURL=https://id.example.com/",
	"gitea.auth.oidc.clientID=thopus-gitea",
	"gitea.auth.oidc.existingSecret=" + giteaOIDCSecret,
}

// renderGitea renders the chart with project and sets, and returns its
// objects.
func renderGitea(t *testing.T, sets ...string) map[string]runtime.Object {
	t.Helper()
	return objects(t, mustRender(t, helmBinary(t), append([]string{"gitea.projects={" + project + "}"}, sets...)...))
}

// giteaSetup is the Gitea pod's setup container and the pod's volumes.
func giteaSetup(t *testing.T, objs map[string]runtime.Object) (corev1.Container, []corev1.Volume) {
	t.Helper()
	d, ok := objs["Deployment/gitea/gitea"].(*appsv1.Deployment)
	if !ok {
		t.Fatal("the chart renders no Deployment gitea/gitea")
	}
	for _, c := range d.Spec.Template.Spec.InitContainers {
		if c.Name == "setup" {
			return c, d.Spec.Template.Spec.Volumes
		}
	}
	t.Fatal("Deployment gitea has no setup container")
	return corev1.Container{}, nil
}

// seedEnv is the seed Job's variable name, and whether it is set.
func seedEnv(t *testing.T, objs map[string]runtime.Object, name string) (string, bool) {
	t.Helper()
	for key, o := range objs {
		job, ok := o.(*batchv1.Job)
		if !ok || !strings.HasPrefix(key, "Job/gitea/seed-") {
			continue
		}
		for _, e := range job.Spec.Template.Spec.Containers[0].Env {
			if e.Name == name {
				return e.Value, true
			}
		}
		return "", false
	}
	t.Fatal("the chart renders no seed Job")
	return "", false
}

func TestGiteaOIDCIsOffByDefault(t *testing.T) {
	t.Parallel()
	objs := renderGitea(t)
	if _, ok := objs[giteaOIDCMap]; ok {
		t.Errorf("the chart renders %s without gitea.auth.oidc", giteaOIDCMap)
	}
	setup, volumes := giteaSetup(t, objs)
	if strings.Contains(strings.Join(setup.Command, " "), giteaOIDCScript) {
		t.Error("Gitea's setup container runs the sign-in step without gitea.auth.oidc")
	}
	for _, e := range setup.Env {
		if strings.HasPrefix(e.Name, "OIDC_") {
			t.Errorf("Gitea's setup container has %s without gitea.auth.oidc", e.Name)
		}
	}
	for _, v := range volumes {
		if v.Name == "oidc" {
			t.Error("Gitea's pod mounts the sign-in step without gitea.auth.oidc")
		}
	}
	env := giteaEnv(t, objs)
	if env["GITEA__service__DISABLE_REGISTRATION"] != "true" {
		t.Errorf("GITEA__service__DISABLE_REGISTRATION = %q without gitea.auth.oidc, want true",
			env["GITEA__service__DISABLE_REGISTRATION"])
	}
	for k := range env {
		if strings.HasPrefix(k, "GITEA__oauth2_client__") || k == "GITEA__service__ALLOW_ONLY_EXTERNAL_REGISTRATION" {
			t.Errorf("gitea-env sets %s without gitea.auth.oidc", k)
		}
	}
	if _, ok := seedEnv(t, objs, "TEAM_MAP"); ok {
		t.Error("the seed has TEAM_MAP without gitea.auth.oidc")
	}
}

func TestGiteaOIDCSignIn(t *testing.T) {
	t.Parallel()
	objs := renderGitea(t, append(giteaOIDC,
		"gitea.auth.oidc.scopes={openid,email,profile,groups}",
		"gitea.auth.oidc.adminGroup=factory-admins",
		"gitea.auth.oidc.groupTeamMap.factory-actors."+project+"={builders,Owners}",
	)...)

	t.Run("the pod runs the chart's sign-in step", func(t *testing.T) {
		t.Parallel()
		cm, ok := objs[giteaOIDCMap].(*corev1.ConfigMap)
		if !ok {
			t.Fatalf("the chart renders no %s with gitea.auth.oidc", giteaOIDCMap)
		}
		want, err := os.ReadFile(filepath.Join(chartDir, "files", "gitea-oidc.sh"))
		if err != nil {
			t.Fatal(err)
		}
		if cm.Data["gitea-oidc.sh"] != string(want) {
			t.Error("ConfigMap gitea-oidc doesn't hold files/gitea-oidc.sh as it is")
		}
		setup, volumes := giteaSetup(t, objs)
		script := strings.Join(setup.Command, " ")
		admin, step := strings.Index(script, "gitea admin user create"), strings.Index(script, giteaOIDCScript)
		if step < 0 || step < admin {
			t.Errorf("Gitea's setup container doesn't run %s after making the admin:\n%s", giteaOIDCScript, script)
		}
		mounted := false
		for _, m := range setup.VolumeMounts {
			mounted = mounted || (m.Name == "oidc" && m.MountPath == filepath.Dir(giteaOIDCScript) && m.ReadOnly)
		}
		fromMap := false
		for _, v := range volumes {
			fromMap = fromMap || (v.Name == "oidc" && v.ConfigMap != nil && v.ConfigMap.Name == "gitea-oidc")
		}
		if !mounted || !fromMap {
			t.Errorf("the setup container mounts ConfigMap gitea-oidc at %s read-only: %v, %v",
				filepath.Dir(giteaOIDCScript), mounted, fromMap)
		}
	})

	t.Run("the step gets the settings, and the secret only by reference", func(t *testing.T) {
		t.Parallel()
		setup, _ := giteaSetup(t, objs)
		got := map[string]string{}
		for _, e := range setup.Env {
			if !strings.HasPrefix(e.Name, "OIDC_") {
				continue
			}
			if e.Name == "OIDC_CLIENT_SECRET" {
				ref := e.ValueFrom
				if e.Value != "" || ref == nil || ref.SecretKeyRef == nil ||
					ref.SecretKeyRef.Name != giteaOIDCSecret || ref.SecretKeyRef.Key != "client-secret" {
					t.Errorf("OIDC_CLIENT_SECRET is %+v, want key client-secret of Secret %s", e, giteaOIDCSecret)
				}
				continue
			}
			got[e.Name] = e.Value
		}
		want := map[string]string{
			"OIDC_NAME":           "sso",
			"OIDC_ISSUER_URL":     "https://id.example.com",
			"OIDC_CLIENT_ID":      "thopus-gitea",
			"OIDC_SCOPES":         "openid email profile groups",
			"OIDC_GROUPS_CLAIM":   "groups",
			"OIDC_ADMIN_GROUP":    "factory-admins",
			"OIDC_GROUP_TEAM_MAP": `{"factory-actors":{"` + project + `":["builders","Owners"]}}`,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the sign-in step's settings are\n%v\nwant\n%v", got, want)
		}
	})

	t.Run("sign-up is through the sign-in only", func(t *testing.T) {
		t.Parallel()
		env := giteaEnv(t, objs)
		for k, v := range map[string]string{
			"GITEA__service__DISABLE_REGISTRATION":             "false",
			"GITEA__service__ALLOW_ONLY_EXTERNAL_REGISTRATION": "true",
			"GITEA__service__SHOW_REGISTRATION_BUTTON":         "false",
			"GITEA__oauth2_client__ENABLE_AUTO_REGISTRATION":   "true",
			"GITEA__oauth2_client__USERNAME":                   "email",
		} {
			if env[k] != v {
				t.Errorf("gitea-env %s = %q, want %q", k, env[k], v)
			}
		}
	})

	t.Run("the seed makes the map's teams", func(t *testing.T) {
		t.Parallel()
		got, _ := seedEnv(t, objs, "TEAM_MAP")
		var m map[string]map[string][]string
		if err := json.Unmarshal([]byte(got), &m); err != nil {
			t.Fatalf("the seed's TEAM_MAP %q: %v", got, err)
		}
		want := map[string]map[string][]string{"factory-actors": {project: {"builders", "Owners"}}}
		if !reflect.DeepEqual(m, want) {
			t.Errorf("the seed's TEAM_MAP = %v, want %v", m, want)
		}
	})
}

// TestGiteaOIDCDefaults: an existingSecretKey and a name are taken, and
// without groupTeamMap the seed has no TEAM_MAP.
func TestGiteaOIDCDefaults(t *testing.T) {
	t.Parallel()
	objs := renderGitea(t, append(giteaOIDC, "gitea.auth.oidc.existingSecretKey=secret", "gitea.auth.oidc.name=acme")...)
	setup, _ := giteaSetup(t, objs)
	for _, e := range setup.Env {
		switch e.Name {
		case "OIDC_NAME":
			if e.Value != "acme" {
				t.Errorf("OIDC_NAME = %q, want acme", e.Value)
			}
		case "OIDC_GROUP_TEAM_MAP":
			if e.Value != "{}" {
				t.Errorf("OIDC_GROUP_TEAM_MAP = %q without groupTeamMap, want {}", e.Value)
			}
		case "OIDC_SCOPES":
			if e.Value != "openid email profile" {
				t.Errorf("OIDC_SCOPES = %q, want openid email profile", e.Value)
			}
		case "OIDC_CLIENT_SECRET":
			if e.ValueFrom.SecretKeyRef.Key != "secret" {
				t.Errorf("OIDC_CLIENT_SECRET reads key %q, want secret", e.ValueFrom.SecretKeyRef.Key)
			}
		}
	}
	if _, ok := seedEnv(t, objs, "TEAM_MAP"); ok {
		t.Error("the seed has TEAM_MAP without groupTeamMap")
	}
}

// TestGiteaOIDCRefusals: the chart refuses gitea.auth.oidc without what the
// sign-in needs, naming the value.
func TestGiteaOIDCRefusals(t *testing.T) {
	t.Parallel()
	without := func(prefix string) []string {
		var out []string
		for _, s := range giteaOIDC {
			if !strings.HasPrefix(s, prefix) {
				out = append(out, s)
			}
		}
		return out
	}
	for _, tc := range []struct {
		name string
		sets []string
		want string
	}{
		{"no issuer", without("gitea.auth.oidc.issuerURL"), "gitea.auth.oidc.issuerURL is required"},
		{"no client", without("gitea.auth.oidc.clientID"), "gitea.auth.oidc.clientID is required"},
		{"no Secret", without("gitea.auth.oidc.existingSecret"), "gitea.auth.oidc.existingSecret is required"},
		{"no external URL", without("gitea.externalURL"), "gitea.auth.oidc needs gitea.externalURL"},
		{"an http issuer", append(without("gitea.auth.oidc.issuerURL"), "gitea.auth.oidc.issuerURL=http://id.example.com"),
			"gitea.auth.oidc.issuerURL must be https"},
		{"a name with a slash", append(giteaOIDC, "gitea.auth.oidc.name=a/b"), "gitea.auth.oidc.name"},
		{"a team that isn't a list", append(giteaOIDC, "gitea.auth.oidc.groupTeamMap.devs."+project+"=builders"),
			"gitea.auth.oidc.groupTeamMap.devs." + project + " must be a list of teams"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, err := renderChat(helmBinary(t), append([]string{"gitea.projects={" + project + "}"}, tc.sets...)...)
			if err == nil {
				t.Fatalf("the chart renders gitea.auth.oidc with %v", tc.sets)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("the refusal doesn't say %q:\n%s", tc.want, out)
			}
		})
	}
}
