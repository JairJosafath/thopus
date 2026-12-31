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
	"reflect"
	"slices"
	"strings"
	"testing"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// The settings grant (#939; docs/plans/done/settings-in-the-ui.md, step 8).
const (
	settingsRole         = uiName + "-settings"
	settingsProjectsRole = settingsRole + "-projects"
	settingsOperatorRole = settingsRole + "-operator"
	settingsGroupsSet    = "ui.auth.oidc.settingsGroups={factory-admins,leads}"
)

// settingsRules are the grant's part in a project, and settingsProjectsRules its part
// in the cluster. Neither reads a Secret, or changes or deletes one, and the part in the
// cluster deletes nothing (#994). settingsOperatorRules let the operator bind the first,
// and nothing else.
var (
	settingsRules = []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"create"}},
		{APIGroups: []string{"factory.thopus.io"},
			Resources: []string{"agents", "chats", "deploytargets", "gitproviders", "projects"},
			Verbs:     []string{"create", "patch"}},
		{APIGroups: []string{"factory.thopus.io"}, Resources: []string{"alertsources"},
			Verbs: []string{"create", "patch", "delete"}},
		{APIGroups: []string{"factory.thopus.io"},
			Resources: []string{"agents", "chats", "deploytargets", "gitproviders", "problems", "units", "testenvironments"},
			Verbs:     []string{"delete"}},
		{APIGroups: []string{""}, Resources: []string{"namespaces"}, Verbs: []string{"delete"}},
		{APIGroups: []string{"ui.thopus.io"}, Resources: []string{"settings"}, Verbs: []string{"use"}},
	}
	settingsProjectsRules = []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"namespaces"}, Verbs: []string{"create"}},
		{APIGroups: []string{"ui.thopus.io"}, Resources: []string{"projects"}, Verbs: []string{"use"}},
	}
	settingsOperatorRules = []rbacv1.PolicyRule{{APIGroups: []string{rbacv1.GroupName},
		Resources: []string{"clusterroles"}, ResourceNames: []string{settingsRole}, Verbs: []string{"bind"}}}
	settingsRoles = map[string][]rbacv1.PolicyRule{settingsRole: settingsRules,
		settingsProjectsRole: settingsProjectsRules, settingsOperatorRole: settingsOperatorRules}
)

// settingsOf is what a render has of the grant: the rules of its two ClusterRoles,
// every binding to either, and the operator's flags.
func settingsOf(objs map[string]runtime.Object) (rules map[string][]rbacv1.PolicyRule, bound, args []string) {
	rules = map[string][]rbacv1.PolicyRule{}
	bind := func(kind string, ref rbacv1.RoleRef, subjects []rbacv1.Subject) {
		if strings.HasPrefix(ref.Name, settingsRole) {
			for _, s := range subjects {
				bound = append(bound, kind+" "+ref.Name+" "+s.Kind+"/"+s.Name)
			}
		}
	}
	for _, o := range objs {
		switch o := o.(type) {
		case *rbacv1.ClusterRole:
			if strings.HasPrefix(o.Name, settingsRole) {
				rules[o.Name] = o.Rules
			}
		case *rbacv1.ClusterRoleBinding:
			bind(o.Kind, o.RoleRef, o.Subjects)
		case *rbacv1.RoleBinding:
			bind(o.Kind, o.RoleRef, o.Subjects)
		case *appsv1.Deployment:
			for _, c := range o.Spec.Template.Spec.Containers {
				for _, a := range c.Args {
					if strings.HasPrefix(a, "--ui-settings-") {
						args = append(args, a)
					}
				}
			}
		}
	}
	slices.Sort(bound)
	return rules, bound, args
}

// TestSettingsGrant: with the built-in account thopus:owner has the grant, and with
// OIDC the groups of settingsGroups, nobody by default. The chart binds only the part
// that makes namespaces; the operator binds the other in each project, for whom its
// flags name. Without the grant nothing of it renders but the policies (#939).
func TestSettingsGrant(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	none := map[string][]rbacv1.PolicyRule{}
	const to = "ClusterRoleBinding " + settingsProjectsRole + " "
	const operator = "ClusterRoleBinding " + settingsOperatorRole + " ServiceAccount/" + release + "-controller-manager"
	for name, c := range map[string]struct {
		sets        []string
		rules       map[string][]rbacv1.PolicyRule
		bound, args []string
	}{
		"the built-in account": {rules: settingsRoles, bound: []string{operator, to + "User/" + uiOwner},
			args: []string{"--ui-settings-user=" + uiOwner, "--ui-settings-role=" + settingsRole}},
		"OIDC":                {sets: withOIDC(), rules: none},
		"OIDC, an empty list": {sets: withOIDC("ui.auth.oidc.settingsGroups=null"), rules: none},
		"OIDC, two groups": {sets: withOIDC(settingsGroupsSet), rules: settingsRoles,
			bound: []string{operator, to + "Group/oidc:factory-admins", to + "Group/oidc:leads"},
			args: []string{"--ui-settings-group=oidc:factory-admins", "--ui-settings-group=oidc:leads",
				"--ui-settings-role=" + settingsRole}},
		"groups with the actions off": {sets: append(slices.Clone(uiAuthOIDC), settingsGroupsSet), rules: none},
		"nobody signs in":             {sets: []string{uiAccountOff}, rules: none},
		"nobody signs in, actions on": {sets: []string{uiAccountOff, uiActionsOn}, rules: none},
		"no UI":                       {sets: []string{"ui.enabled=false"}, rules: none},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rules, bound, args := settingsOf(objects(t, mustRender(t, helm, c.sets...)))
			if !reflect.DeepEqual(rules, c.rules) {
				t.Errorf("ClusterRoles:\n got %+v\nwant %+v", rules, c.rules)
			}
			if !slices.Equal(bound, c.bound) {
				t.Errorf("bound:\n got %q\nwant %q", bound, c.bound)
			}
			if !slices.Equal(args, c.args) {
				t.Errorf("the operator's flags:\n got %q\nwant %q", args, c.args)
			}
		})
	}
}

// TestSettingsGrantIsConfigUIs: config/ui, which envtest runs the operator with, has
// the same roles (#939).
func TestSettingsGrantIsConfigUIs(t *testing.T) {
	t.Parallel()
	rules, bound, _ := settingsOf(configUI(t))
	if !reflect.DeepEqual(rules, settingsRoles) {
		t.Errorf("got %+v\nwant %+v", rules, settingsRoles)
	}
	if w := []string{"ClusterRoleBinding " + settingsOperatorRole + " ServiceAccount/thopus-controller-manager",
		"ClusterRoleBinding " + settingsProjectsRole + " User/" + uiOwner}; !slices.Equal(bound, w) {
		t.Errorf("bound %q, want %q", bound, w)
	}
	manager := readFile(t, "../../config/manager", "manager.yaml")
	for _, arg := range []string{"- --ui-settings-user=" + uiOwner + "\n", "- --ui-settings-role=" + settingsRole + "\n"} {
		if !strings.Contains(manager, arg) {
			t.Errorf("config/manager lacks %q", arg)
		}
	}
}

// TestSettingsGroupsRefuseTheClusters: no group of the cluster's own gets the grant,
// whatever the prefix (#939).
func TestSettingsGroupsRefuseTheClusters(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for _, sets := range [][]string{
		{"ui.auth.oidc.groupsPrefix=", "ui.auth.oidc.settingsGroups={system:authenticated}"},
		{"ui.auth.oidc.groupsPrefix=system:", "ui.auth.oidc.settingsGroups={masters}"},
		{`ui.auth.oidc.settingsGroups[0]=`},
	} {
		if out, err := helmTemplate(helm, withOIDC(sets...)...); err == nil ||
			!strings.Contains(out, "can't have the settings grant") {
			t.Errorf("%q: err %v, want it refused naming the grant\n%.300s", sets, err, out)
		}
	}
}

// TestSettingsAgentPolicyNamesTheSharedKey: the one Secret an Agent may be put on is
// the install's agents.credentialsSecret (#939).
func TestSettingsAgentPolicyNamesTheSharedKey(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for set, want := range map[string]string{"agents.credentialsSecret=our-key": "['our-key']",
		// Without the model proxy a sandbox would get the project's Secret of that name.
		"agents.enabled=false": "['']"} {
		key := "ValidatingAdmissionPolicy/" + releaseNS + "/" + release + "-agents-keep-image-and-secrets"
		policy, ok := objects(t, mustRender(t, helm, set))[key].(*admissionv1.ValidatingAdmissionPolicy)
		if !ok {
			t.Fatalf("no %s", key)
		}
		i := slices.IndexFunc(policy.Spec.Variables, func(v admissionv1.Variable) bool { return v.Name == "shared" })
		if i < 0 || policy.Spec.Variables[i].Expression != want {
			t.Errorf("%s: variables %+v, want shared %s", set, policy.Spec.Variables, want)
		}
	}
}

// TestUIKnowsWhereAlertsGo: the UI's server gets the address that senders of alerts use
// only where the receiver listens and somebody gave it a public name (#994).
func TestUIKnowsWhereAlertsGo(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, c := range map[string]struct {
		sets []string
		want string
	}{
		"no public name": {},
		"an address":     {[]string{"alerts.url=https://factory.example.com/hooks/"}, "https://factory.example.com/hooks"},
		"no listener":    {[]string{"alerts.url=https://factory.example.com", "gitEvents.enabled=false"}, ""},
		"the alert host's": {[]string{"alerts.ingress.enabled=true", "alerts.ingress.host=alerts.example.com",
			"alerts.from[0].podSelector.matchLabels.app=ingress"}, "https://alerts.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := renderUI(t, helm, c.sets...)
			if got := r.env["UI_ALERTS_URL"].Value; got != c.want {
				t.Errorf("UI_ALERTS_URL %q, want %q", got, c.want)
			}
			if _, set := r.env["UI_ALERTS_URL"]; set != (c.want != "") {
				t.Errorf("UI_ALERTS_URL is set: %v", set)
			}
		})
	}
}
