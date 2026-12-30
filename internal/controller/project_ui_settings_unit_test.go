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

package controller

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// TestSettingsSubjects: the settings grant goes to the people an install names, and
// never to a system: user or group (#939).
func TestSettingsSubjects(t *testing.T) {
	t.Parallel()
	got, err := SettingsSubjects([]string{"thopus:owner", "thopus:owner"}, []string{"oidc:admins"})
	if err != nil || len(got) != 2 || got[0].Kind != "User" || got[0].Name != "thopus:owner" ||
		got[1].Kind != "Group" || got[1].Name != "oidc:admins" {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := SettingsSubjects(nil, nil); err != nil || len(got) != 0 {
		t.Errorf("nobody named: got %v, %v", got, err)
	}
	for _, tt := range [][2][]string{
		{{"system:serviceaccount:thopus-system:thopus-ui"}, nil}, {{"ada", ""}, nil},
		{nil, {"system:authenticated"}}, {nil, {"system:serviceaccounts"}}, {nil, {""}},
	} {
		if got, err := SettingsSubjects(tt[0], tt[1]); err == nil {
			t.Errorf("SettingsSubjects(%q) = %v, want an error", tt, got)
		}
	}
}

// TestSettingsPoliciesKnowEveryField: a field that comes to one of the kinds the
// settings grant writes must be looked at, whether it can say where a token goes or
// what runs beside one, before its policy lets it through (#939). free lists the
// fields someone who can't read Secrets may set; held, those the policy bounds.
func TestSettingsPoliciesKnowEveryField(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		spec       any
		held, free string
	}{
		{factoryv1beta1.GitProviderSpec{}, "provider url owner credentialsSecretRef ci packages", ""},
		{factoryv1beta1.DeployTargetSpec{}, "github gitlab cloudFormation argoCD credentialsSecretRef",
			"approval parameters tier"},
		{factoryv1beta1.DeployTargetGitHub{}, "url repository", "tagPrefix latest source"},
		{factoryv1beta1.DeployTargetGitLab{}, "url project", "tagPrefix source"},
		{factoryv1beta1.DeployTargetCloudFormation{}, "", "region account"},
		{factoryv1beta1.ChatSpec{}, "host homeserver credentialsSecretRef",
			"aliasPrefix digestMinutes people rooms slack space"},
		{factoryv1beta1.AgentSpec{},
			"image credentialsSecretRef env runtimeClassName nodeSelector tolerations affinity",
			"displayName description harness approach model upstream maxRounds sessionTokenLimit timeoutMinutes " +
				"resources external"},
		// Its Secret checks what others send: the operator sends it nowhere.
		{factoryv1beta1.AlertSourceSpec{}, "",
			"type secretRef unitLabel namespaceLabel routes commentInterval dailyLimit"},
		// No field of a Project names a Secret or an address.
		{factoryv1beta1.ProjectSpec{}, "", "dailyBudgetUSD displayName description layout license preferences starter templateDrafts"},
	} {
		typ := reflect.TypeOf(tt.spec)
		known := strings.Fields(tt.held + " " + tt.free)
		var have []string
		for f := range typ.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			have = append(have, name)
		}
		slices.Sort(known)
		slices.Sort(have)
		if !slices.Equal(known, have) {
			t.Errorf("%s has the fields %v, and config/policy/settings_*.yaml were written for %v", typ.Name(), have, known)
		}
	}
}

// TestUISecretEntries: the Project's list of Secrets made in the UI, which anyone who
// may patch the Project can write (#939).
func TestUISecretEntries(t *testing.T) {
	t.Parallel()
	const at = "2026-12-30T10:00:00Z"
	since, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	prefix := factoryv1beta1.AnnotationUISecretPrefix
	got := uiSecretEntries(map[string]string{
		"example.com/other":          "ui-aaaaaaaa",
		prefix + "ui-inuse000":       "ui-inuse000.https.443.github.com",
		prefix + "ui-unused00":       "ui-unused00 " + at,
		prefix + "ui-badtime0":       "ui-badtime0 yesterday",
		prefix + "ui-another0":       "ui-inuse000.https.443.github.com",
		prefix + "model-key":         "claude-credentials " + at,
		prefix + "ui-empty000":       "",
		prefix + "ui-designer agent": "ui-designer agent",
	})
	want := map[string]uiSecretEntry{
		prefix + "ui-inuse000": {name: "ui-inuse000.https.443.github.com"},
		prefix + "ui-unused00": {name: "ui-unused00", since: since},
		prefix + "ui-badtime0": {name: "ui-badtime0"},
		prefix + "ui-another0": {}, prefix + "model-key": {}, prefix + "ui-empty000": {},
		prefix + "ui-designer agent": {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if s := want[prefix+"ui-unused00"].String(); s != "ui-unused00 "+at {
		t.Errorf("written as %q", s)
	}
	named := map[string]bool{}
	uiNamesIn(map[string]any{"displayName": "ui-designer agent", "a": []any{"ui-inuse000.https.443.github.com", "ui-x"}}, named)
	if len(named) != 1 || !named["ui-inuse000.https.443.github.com"] {
		t.Errorf("names %v, want the Secret's alone: other text is no annotation's key", named)
	}
}
