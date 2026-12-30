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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"
)

// The production install for one team (docs/plans/hosted-dedicated.md, step
// 1, #611): deploy/dedicated/values.yaml, the profile, and
// customer.example.yaml, the values one customer differs in.
const (
	dedicatedDir      = "../../deploy/dedicated"
	dedicatedProfile  = dedicatedDir + "/values.yaml"
	dedicatedCustomer = dedicatedDir + "/customer.example.yaml"
	managerKey        = "Deployment/" + releaseNS + "/" + release + "-controller-manager"
	uiIngressKey      = "Ingress/" + releaseNS + "/" + uiName
	giteaDedicatedKey = "Ingress/gitea/gitea"
	giteaPVCKey       = "PersistentVolumeClaim/gitea/gitea-data"
)

// renderFiles renders the whole chart with the values files, then the sets;
// it returns stdout, or stderr when helm fails.
func renderFiles(helm string, files []string, sets ...string) ([]byte, error) {
	args := make([]string, 0, 5+2*len(files)+2*len(sets))
	args = append(args, "template", release, chartDir, "--namespace", releaseNS)
	for _, f := range files {
		args = append(args, "-f", f)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(helm, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stderr.Bytes(), err
	}
	return stdout.Bytes(), nil
}

func renderDedicated(t *testing.T, sets ...string) []byte {
	t.Helper()
	out, err := renderFiles(helmBinary(t), []string{dedicatedProfile, dedicatedCustomer}, sets...)
	if err != nil {
		t.Fatalf("helm template -f %s -f %s: %v\n%s", dedicatedProfile, dedicatedCustomer, err, out)
	}
	return out
}

// uiEnvValue is the value of variable name in the UI Deployment d's
// container ui, or "".
func uiEnvValue(d *appsv1.Deployment, name string) string {
	for _, c := range d.Spec.Template.Spec.Containers {
		if c.Name != "ui" {
			continue
		}
		for _, e := range c.Env {
			if e.Name == name {
				return e.Value
			}
		}
	}
	return ""
}

// checkTLSIngress fails unless objs holds Ingress key for host, with TLS on
// that host from Secret tlsSecret, to Service service.
func checkTLSIngress(t *testing.T, objs map[string]runtime.Object, key, host, tlsSecret, service string) {
	t.Helper()
	ing, ok := objs[key].(*networkingv1.Ingress)
	if !ok {
		t.Errorf("the dedicated install renders no %s", key)
		return
	}
	if len(ing.Spec.TLS) != 1 || !slices.Equal(ing.Spec.TLS[0].Hosts, []string{host}) ||
		ing.Spec.TLS[0].SecretName != tlsSecret {
		t.Errorf("%s has TLS %+v, want host %s from Secret %s", key, ing.Spec.TLS, host, tlsSecret)
	}
	if len(ing.Spec.Rules) != 1 || ing.Spec.Rules[0].Host != host || ing.Spec.Rules[0].HTTP == nil ||
		len(ing.Spec.Rules[0].HTTP.Paths) != 1 ||
		ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service == nil ||
		ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name != service {
		t.Errorf("%s has rules %+v, want host %s to Service %s", key, ing.Spec.Rules, host, service)
	}
	if ing.Spec.IngressClassName == nil || *ing.Spec.IngressClassName != "nginx" {
		t.Errorf("%s has IngressClass %v, want the customer's nginx", key, ing.Spec.IngressClassName)
	}
}

// TestDedicatedInstallHasTheProductionSettings611: the profile and the
// customer's file give the UI's sign-in and actions, an Ingress with TLS for
// the UI and Gitea, two operators spread over nodes and the customer's
// StorageClass for Gitea's volume and the sandboxes' checkpoints.
func TestDedicatedInstallHasTheProductionSettings611(t *testing.T) {
	t.Parallel()
	out := renderDedicated(t)
	objs := objects(t, out)

	ui := deployment(t, objs, uiDeploymentKey)
	if got := uiEnvValue(ui, "UI_ACTIONS"); got != "oidc" {
		t.Errorf("the UI's UI_ACTIONS is %q, want oidc: its actions on, as the person signed in", got)
	}
	if got := uiEnvValue(ui, "OIDC_ISSUER_URL"); got != "https://login.example.com" {
		t.Errorf("the UI's issuer is %q, want the customer's", got)
	}
	if got := uiEnvValue(ui, "UI_ALLOWED_HOSTS"); got != "factory.example.com" {
		t.Errorf("the UI answers hosts %q, want the Ingress's factory.example.com", got)
	}
	checkTLSIngress(t, objs, uiIngressKey, "factory.example.com", "thopus-ui-tls", uiName)
	checkTLSIngress(t, objs, giteaDedicatedKey, "git.example.com", "gitea-tls", "gitea")

	manager := deployment(t, objs, managerKey)
	if manager.Spec.Replicas == nil || *manager.Spec.Replicas != 2 {
		t.Errorf("the operator has %v replicas, want 2", manager.Spec.Replicas)
	}
	spread := manager.Spec.Template.Spec.TopologySpreadConstraints
	if len(spread) != 1 || spread[0].TopologyKey != corev1.LabelHostname || spread[0].LabelSelector == nil {
		t.Fatalf("the operator spreads with %+v, want one constraint over %s", spread, corev1.LabelHostname)
	}
	for k, v := range spread[0].LabelSelector.MatchLabels {
		if manager.Spec.Template.Labels[k] != v {
			t.Errorf("the operator's spread selects %s=%s, which its pods don't carry (%v)",
				k, v, manager.Spec.Template.Labels)
		}
	}

	pvc, ok := objs[giteaPVCKey].(*corev1.PersistentVolumeClaim)
	if !ok {
		t.Fatalf("the dedicated install renders no %s", giteaPVCKey)
	}
	if pvc.Spec.StorageClassName == nil || *pvc.Spec.StorageClassName != "network-block" {
		t.Errorf("Gitea's volume has StorageClass %v, want the customer's network-block", pvc.Spec.StorageClassName)
	}
	if got := managerArg(t, "the dedicated install", out, "--sandbox-checkpoint-storage-class="); got !=
		"--sandbox-checkpoint-storage-class=network-block" {
		t.Errorf("the operator's checkpoint class is %q, want the customer's network-block", got)
	}
	for key := range objs {
		if strings.HasPrefix(key, "Secret/") {
			t.Errorf("the dedicated install renders %s; a Secret is made in the cluster, never from values", key)
		}
	}
}

// secretKey matches a values key that would hold a credential; secretName
// those that only name a Secret made in the cluster.
var (
	secretKey  = regexp.MustCompile(`(?i)(password|passwd|token|secret|apikey|api_key|privatekey|private_key|credential)`)
	secretName = regexp.MustCompile(`(?i)(existingSecret|existingSecretKey|tlsSecretName|secretName|credentialsSecret)$`)
)

// secretValues lists the paths under v whose key would hold a credential.
func secretValues(path string, v any) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			p := path + "." + k
			if secretKey.MatchString(k) && !secretName.MatchString(k) {
				if _, isMap := sub.(map[string]any); !isMap {
					out = append(out, p)
					continue
				}
			}
			out = append(out, secretValues(p, sub)...)
		}
	case []any:
		for i, sub := range x {
			out = append(out, secretValues(fmt.Sprintf("%s[%d]", path, i), sub)...)
		}
	}
	return out
}

// TestDedicatedValuesHoldNoSecretAndNoCloud611: neither file holds a
// Secret's data, only the names of Secrets made before the install, so the
// customer's file can sit in Git; and the profile names nothing only AWS has:
// the owner's EKS choices go in the customer's file, which is private.
func TestDedicatedValuesHoldNoSecretAndNoCloud611(t *testing.T) {
	t.Parallel()
	for _, f := range []string{dedicatedProfile, dedicatedCustomer} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]any
		if err := yaml.Unmarshal(raw, &values); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if found := secretValues(filepath.Base(f), values); len(found) > 0 {
			slices.Sort(found)
			t.Errorf("%s holds what looks like a Secret's data at %v; name a Secret made in the cluster instead", f, found)
		}
	}
	raw, err := os.ReadFile(dedicatedProfile)
	if err != nil {
		t.Fatal(err)
	}
	aws := regexp.MustCompile(`(?i)\bgp[23]\b|\balb\b|eks\.amazonaws\.com|\barn:|\baws\b|amazon`)
	for i, line := range strings.Split(string(raw), "\n") {
		if m := aws.FindString(line); m != "" {
			t.Errorf("%s:%d names %q, which only AWS has; it goes in the customer's file", dedicatedProfile, i+1, m)
		}
	}
}

// TestDedicatedProfileRefusesWhatOnlyTheCustomerGives611: the profile
// without the customer's file, or with the host or the StorageClass left
// empty, is refused, naming each value missing.
func TestDedicatedProfileRefusesWhatOnlyTheCustomerGives611(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for _, tc := range []struct {
		name  string
		files []string
		sets  []string
		want  []string
	}{{
		name:  "the profile alone",
		files: []string{dedicatedProfile},
		want: []string{"ui.ingress.host", "ui.auth.oidc.issuerURL", "ui.auth.oidc.clientID",
			"ui.auth.oidc.actionGroups", "gitea.externalURL", "gitea.auth.oidc.issuerURL",
			"gitea.auth.oidc.clientID", "gitea.persistence.storageClassName",
			"gitea.projects", "checkpointStorageClass"},
	}, {
		name:  "no UI host",
		files: []string{dedicatedProfile, dedicatedCustomer},
		sets:  []string{"ui.ingress.host="},
		want:  []string{"ui.ingress.host"},
	}, {
		name:  "no StorageClass",
		files: []string{dedicatedProfile, dedicatedCustomer},
		sets:  []string{"gitea.persistence.storageClassName=", "checkpointStorageClass="},
		want:  []string{"gitea.persistence.storageClassName", "checkpointStorageClass"},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, err := renderFiles(helm, tc.files, tc.sets...)
			if err == nil {
				t.Fatalf("helm template renders %s; the chart must refuse it", tc.name)
			}
			for _, w := range tc.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("the refusal of %s doesn't name %s:\n%s", tc.name, w, out)
				}
			}
		})
	}
}

// TestRequiredValuesNamesEachMissingPath611: requiredValues refuses a path
// that is missing, empty or under a value that isn't a map, and passes one
// that is set; with none listed the chart renders as before.
func TestRequiredValuesNamesEachMissingPath611(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	if out, err := renderFiles(helm, nil, "requiredValues={gitea.namespace,ui.service.port}"); err != nil {
		t.Fatalf("requiredValues of two set values is refused: %v\n%s", err, out)
	}
	out, err := renderFiles(helm, nil,
		"requiredValues={gitea.namespace,nothing.here,gitea.namespace.deeper,ui.allowedHosts}")
	if err == nil {
		t.Fatal("requiredValues of missing values renders")
	}
	for _, w := range []string{"nothing.here", "gitea.namespace.deeper", "ui.allowedHosts"} {
		if !strings.Contains(string(out), w) {
			t.Errorf("the refusal doesn't name %s:\n%s", w, out)
		}
	}
	if strings.Contains(string(out), "gitea.namespace,") || strings.Contains(string(out), "set gitea.namespace ") {
		t.Errorf("the refusal names gitea.namespace, which is set:\n%s", out)
	}
}

// TestDedicatedInstallRunsChat938: thopus-chat runs in the production install,
// its links lead to the customer's host, and no homeserver comes with it.
func TestDedicatedInstallRunsChat938(t *testing.T) {
	t.Parallel()
	objs := objects(t, renderDedicated(t))
	chat := deployment(t, objs, "Deployment/"+releaseNS+"/"+chatName)
	if args := chat.Spec.Template.Spec.Containers[0].Args; !slices.Contains(args, "--ui-url=https://factory.example.com") {
		t.Errorf("thopus-chat runs with %v, want its links under the customer's host", args)
	}
	if _, ok := objs["StatefulSet/"+releaseNS+"/"+matrixName]; ok {
		t.Error("the dedicated install renders a Matrix homeserver nobody asked for")
	}
}

// TestUIIngressJoinsTheAllowedHosts611: ui.ingress needs a host, adds it
// first to the hosts the UI answers, and, like allowedHosts, refuses actions
// without sign-in.
func TestUIIngressJoinsTheAllowedHosts611(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	out := mustRender(t, helm, "ui.ingress.enabled=true", "ui.ingress.host=ui.example.com",
		"ui.allowedHosts={other.example.com,ui.example.com}")
	objs := objects(t, out)
	if got := uiEnvValue(deployment(t, objs, uiDeploymentKey), "UI_ALLOWED_HOSTS"); got !=
		"ui.example.com,other.example.com" {
		t.Errorf("UI_ALLOWED_HOSTS is %q, want the Ingress's host first, once", got)
	}
	ing, ok := objs[uiIngressKey].(*networkingv1.Ingress)
	if !ok {
		t.Fatalf("ui.ingress.enabled renders no %s", uiIngressKey)
	}
	if len(ing.Spec.TLS) != 1 || ing.Spec.TLS[0].SecretName != "" {
		t.Errorf("the UI's Ingress has TLS %+v, want TLS on its host from the controller's default certificate", ing.Spec.TLS)
	}
	if _, ok := objects(t, mustRender(t, helm))[uiIngressKey]; ok {
		t.Errorf("the default chart renders %s", uiIngressKey)
	}
	for _, tc := range []struct {
		sets []string
		want string
	}{
		{[]string{"ui.ingress.enabled=true"}, "ui.ingress.host"},
		{[]string{"ui.ingress.enabled=true", "ui.ingress.host=https://ui.example.com"}, "ui.ingress.host"},
		{[]string{"ui.ingress.enabled=true", "ui.ingress.host=ui.example.com", uiActionsOn}, "needs ui.auth.oidc"},
	} {
		out, err := renderChat(helm, tc.sets...)
		if err == nil {
			t.Errorf("helm template --set %v renders; the chart must refuse it", tc.sets)
			continue
		}
		if !strings.Contains(string(out), tc.want) {
			t.Errorf("the refusal of %v doesn't say %q:\n%s", tc.sets, tc.want, out)
		}
	}
}

// TestDedicatedInstallSignsInToGiteaAtTheUIsIssuer613: the profile and the
// customer's file sign people in to Gitea at the UI's issuer, as a client of
// their own with a Secret of its own (docs/plans/hosted-dedicated.md,
// decision 4), the seed makes the mapped team, and the chart leaves Gitea's
// namespace to whoever installs, who makes that Secret in it first.
func TestDedicatedInstallSignsInToGiteaAtTheUIsIssuer613(t *testing.T) {
	t.Parallel()
	objs := objects(t, renderDedicated(t))
	setup, _ := giteaSetup(t, objs)
	env := map[string]corev1.EnvVar{}
	for _, e := range setup.Env {
		env[e.Name] = e
	}
	ui := deployment(t, objs, uiDeploymentKey)
	if got, want := env["OIDC_ISSUER_URL"].Value, uiEnvValue(ui, "OIDC_ISSUER_URL"); got == "" || got != want {
		t.Errorf("Gitea's issuer is %q, the UI's %q: want one issuer", got, want)
	}
	if got := env["OIDC_CLIENT_ID"].Value; got == "" || got == uiEnvValue(ui, "OIDC_CLIENT_ID") {
		t.Errorf("Gitea's client is %q, the UI's %q: want a client each", got, uiEnvValue(ui, "OIDC_CLIENT_ID"))
	}
	ref := env["OIDC_CLIENT_SECRET"].ValueFrom
	if ref == nil || ref.SecretKeyRef == nil || ref.SecretKeyRef.Name != giteaOIDCSecret {
		t.Errorf("Gitea's client secret comes from %+v, want Secret %s", ref, giteaOIDCSecret)
	}
	if got, _ := seedTeamMap(t, objs); got != `{"factory-actors":{"webshop":["builders"]}}` {
		t.Errorf("the seed's TEAM_MAP is %q, want the customer's map", got)
	}
	if _, ok := objs["Namespace//gitea"]; ok {
		t.Error("the dedicated install renders Namespace gitea; it is made before, with Gitea's client's Secret")
	}
}
