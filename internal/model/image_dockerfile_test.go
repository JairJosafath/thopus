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

package model

import (
	"strings"
	"testing"
)

// #806: only k8s-manifests leaves the Dockerfile to a Framework it doesn't
// know, and the message says which file is missing and what it must serve.
func TestDockerfileOwed806(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, deployment, typ, dir, want string
		says, never                      []string
	}{
		{name: "at the root", deployment: "k8s-manifests", typ: TypeStaticSite, want: "Dockerfile",
			says: []string{"no image is built", "there is no Dockerfile,", "port 8000 and GET /healthz",
				" deploy/k8s/deployment.yaml"}},
		{name: "in a folder", deployment: "k8s-manifests", typ: TypeService, dir: "services/game",
			want: "services/game/Dockerfile",
			says: []string{"there is no services/game/Dockerfile,", "services/game/deploy/k8s/deployment.yaml"}},
		{name: "a job serves nothing", deployment: "k8s-manifests", typ: TypeJob, want: "Dockerfile",
			says: []string{"runs once and exits"}, never: []string{"8000", "deployment.yaml"}},
		{name: "another Deployment", deployment: DeploymentHostRelease, typ: TypeOperator},
		{name: "no Deployment", typ: TypeCLI},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := DockerfileOwed(tt.deployment, tt.dir); got != tt.want {
				t.Fatalf("DockerfileOwed = %q, want %q", got, tt.want)
			}
			message := NoDockerfileMessage(tt.typ, tt.dir)
			for _, s := range tt.says {
				if !strings.Contains(message, s) {
					t.Errorf("message lacks %q: %s", s, message)
				}
			}
			for _, s := range tt.never {
				if strings.Contains(message, s) {
					t.Errorf("message says %q: %s", s, message)
				}
			}
		})
	}
}
