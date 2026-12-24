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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

// TestMatrixBackupFitsTheChart holds the pod deploy/dedicated/lib.sh copies
// and loads the chat homeserver's volume from to the StatefulSet the chart
// renders (#754): its volume, its images and its bot's Secret, under the
// restricted Pod Security Standard, with the password in no field.
func TestMatrixBackupFitsTheChart(t *testing.T) {
	t.Parallel()
	helm := os.Getenv("HELM")
	if helm == "" {
		helm = filepath.Join("..", "..", "bin", "helm")
	}
	if _, err := os.Stat(helm); err != nil {
		t.Skipf("no helm at %s (make install-helm, or run make test): %v", helm, err)
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq on PATH, which lib.sh needs")
	}
	out, err := renderChat(helm, chatOn, homeserverOn, "chat.homeserver.serverName=chat.example.internal",
		"global.imagePullSecrets[0].name=ghcr", "chat.homeserver.config.TUWUNEL_ADMIN_EXECUTE=[]")
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	var sts appsv1.StatefulSet
	for doc := range strings.SplitSeq(string(out), "\n---\n") {
		if strings.Contains(doc, "\nkind: StatefulSet\n") {
			if err := yaml.UnmarshalStrict([]byte(doc), &sts); err != nil {
				t.Fatal(err)
			}
		}
	}
	if sts.Name != matrixName {
		t.Fatalf("the chart renders StatefulSet %q, want %s", sts.Name, matrixName)
	}
	list, err := json.Marshal(map[string]any{"items": []any{sts}})
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	for name, content := range map[string]string{
		"sts.json": string(list),
		"kubectl": "#!/bin/sh\ncase \" $* \" in\n*\" get statefulsets \"*) cat " + dir + "/sts.json ;;\n" +
			"*\" apply \"*) cat >" + dir + "/pod.json ;;\nesac\n",
	} {
		//nolint:gosec // the fake kubectl must be executable
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	lib := filepath.Join("..", "..", "deploy", "dedicated", "lib.sh")
	cmd := exec.CommandContext(t.Context(), "bash", "-euc",
		`PROG=test WAIT=1; . "$1"; find_matrix; matrix_pod matrix-restore reset; matrix_env TUWUNEL_SERVER_NAME`, "test", lib)
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	server, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("lib.sh: %v\n%s", err, server)
	}
	if got := strings.TrimSpace(string(server)); got != "chat.example.internal" {
		t.Errorf("lib.sh reads server name %q, want chat.example.internal", got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pod.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pod corev1.Pod
	if err := yaml.UnmarshalStrict(raw, &pod); err != nil {
		t.Fatalf("matrix_pod makes no Pod: %v\n%s", err, raw)
	}

	hs := sts.Spec.Template.Spec
	if got, want := pod.Spec.Volumes[0].PersistentVolumeClaim, sts.Spec.VolumeClaimTemplates[0].Name+"-"+sts.Name+"-0"; got == nil ||
		got.ClaimName != want {
		t.Errorf("the pod's volume is %+v, want claim %s", got, want)
	}
	if got, want := len(pod.Spec.Containers), 2; got != want {
		t.Fatalf("the pod has %d containers, want %d", got, want)
	}
	files, server2 := pod.Spec.Containers[0], pod.Spec.Containers[1]
	if files.Image != hs.InitContainers[0].Image || server2.Image != hs.Containers[0].Image {
		t.Errorf("the pod runs %s and %s, want the chart's %s and %s",
			files.Image, server2.Image, hs.InitContainers[0].Image, hs.Containers[0].Image)
	}
	for _, m := range []corev1.VolumeMount{files.VolumeMounts[0], server2.VolumeMounts[0]} {
		if m.Name != "data" || m.MountPath != hs.Containers[0].VolumeMounts[0].MountPath {
			t.Errorf("the data is mounted as %+v, want at %s", m, hs.Containers[0].VolumeMounts[0].MountPath)
		}
	}
	if ref := files.Env[0].ValueFrom; ref == nil || ref.SecretKeyRef == nil ||
		ref.SecretKeyRef.Name != matrixName+"-bot" || ref.SecretKeyRef.Key != "password" {
		t.Errorf("BOT_PASSWORD comes from %+v, want Secret %s-bot, key password", ref, matrixName)
	}
	for _, e := range server2.Env {
		if e.Name == "TUWUNEL_ADMIN_EXECUTE" {
			t.Error("the install's own TUWUNEL_ADMIN_EXECUTE would run over the reset's")
		}
	}
	for _, c := range pod.Spec.Containers {
		sc := c.SecurityContext
		if sc == nil || sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation ||
			sc.Capabilities == nil || len(sc.Capabilities.Drop) != 1 || sc.Capabilities.Drop[0] != "ALL" {
			t.Errorf("container %s is not restricted: %+v", c.Name, sc)
		}
	}
	if sc := pod.Spec.SecurityContext; sc == nil || sc.RunAsNonRoot == nil || !*sc.RunAsNonRoot || sc.FSGroup == nil {
		t.Errorf("the pod doesn't run as the homeserver's user: %+v", sc)
	}
	if len(pod.Spec.ImagePullSecrets) != 1 || pod.Spec.ImagePullSecrets[0].Name != "ghcr" {
		t.Errorf("the pod's pull secrets are %+v, want ghcr", pod.Spec.ImagePullSecrets)
	}
}
