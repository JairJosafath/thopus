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
	"testing"

	corev1 "k8s.io/api/core/v1"
)

// TestInstallNeedsListsWhatIsMadeBeforeTheInstall612: ConfigMap
// thopus-install-needs, which deploy/dedicated/install.sh reads, names the
// namespaces made before the install, the Secrets the values name that
// nothing in the release makes, and the addresses the install answers at.
func TestInstallNeedsListsWhatIsMadeBeforeTheInstall612(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	const key = "ConfigMap/" + releaseNS + "/" + release + "-install-needs"
	cases := []struct {
		name                     string
		files                    []string
		sets                     []string
		namespaces, secrets, url string
	}{
		{
			name:       "the chart's defaults: nothing, as the built-in account's Job makes the agents' key",
			namespaces: "thopus-system\n",
		},
		{
			name:       "without the built-in account: the agents' key, made by hand",
			sets:       []string{uiAccountOff},
			secrets:    "thopus-system/claude-credentials agents.credentialsSecret\n",
			namespaces: "thopus-system\n",
		},
		{
			name:       "the dedicated install: the UI's and Gitea's client secrets; cert-manager and the UI make the rest",
			files:      []string{dedicatedProfile, dedicatedCustomer},
			namespaces: "thopus-system\ngitea\n",
			secrets: "thopus-system/thopus-ui-oidc ui.auth.oidc.existingSecret\n" +
				"gitea/thopus-gitea-oidc gitea.auth.oidc.existingSecret\n",
			url: "https://factory.example.com/\nhttps://git.example.com/\n",
		},
		{
			name:  "every value that names a Secret someone makes",
			files: []string{dedicatedProfile, dedicatedCustomer},
			sets: []string{
				"ui.credentials=null",
				"ui.ingress.annotations=null",
				"gitea.ingress.annotations=null",
				"gitea.admin.existingSecret=gitea-admin-own",
				"gitea.auth.oidc.issuerURL=https://login.example.com",
				"gitea.auth.oidc.clientID=thopus-gitea",
				"gitea.auth.oidc.existingSecret=thopus-gitea-oidc",
				"gitea.database.type=postgres",
				"gitea.database.host=db.example.com:5432",
				"gitea.database.existingSecret=gitea-db",
				"global.imagePullSecrets[0].name=pull",
				"gitProviders[0].namespace=shop",
				"gitProviders[0].name=github",
				"gitProviders[0].provider=github",
				"gitProviders[0].owner=acme",
				"gitProviders[0].existingSecret=github-credentials",
				"gitProviders[0].packages.npm.scope=@acme",
				"gitProviders[0].packages.npm.registry=https://npm.example.com/",
				"gitProviders[0].packages.npm.credentialsSecretRef.name=acme-npm",
			},
			namespaces: "thopus-system\ngitea\nshop\n",
			secrets: "thopus-system/thopus-ui-tls ui.ingress.tlsSecretName\n" +
				"thopus-system/thopus-ui-oidc ui.auth.oidc.existingSecret\n" +
				"thopus-system/claude-credentials agents.credentialsSecret\n" +
				"thopus-system/pull global.imagePullSecrets\n" +
				"gitea/pull global.imagePullSecrets\n" +
				"gitea/gitea-tls gitea.ingress.tlsSecretName\n" +
				"gitea/gitea-admin-own gitea.admin.existingSecret\n" +
				"gitea/thopus-gitea-oidc gitea.auth.oidc.existingSecret\n" +
				"gitea/gitea-db gitea.database.existingSecret\n" +
				"shop/github-credentials gitProviders.existingSecret\n" +
				"shop/acme-npm gitProviders.packages.npm.credentialsSecretRef\n",
			url: "https://factory.example.com/\nhttps://git.example.com/\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, err := renderFiles(helm, tc.files, tc.sets...)
			if err != nil {
				t.Fatalf("helm template: %v\n%s", err, out)
			}
			cm, ok := objects(t, out)[key].(*corev1.ConfigMap)
			if !ok {
				t.Fatalf("the chart renders no %s", key)
			}
			for field, want := range map[string]string{
				"namespaces": tc.namespaces, "secrets": tc.secrets, "urls": tc.url,
			} {
				if got := cm.Data[field]; got != want {
					t.Errorf("%s's %s:\n%s\nwant:\n%s", key, field, got, want)
				}
			}
		})
	}
}
