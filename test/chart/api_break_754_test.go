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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// TestChartsBreaksAreTheList holds dist/chart/files/breaks.txt, which the
// chart refuses an upgrade by, to test/compat/breaks.txt (#754): a chart
// can't read a file outside itself.
func TestChartsBreaksAreTheList(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	if readFile(t, root, "dist", "chart", "files", "breaks.txt") != readFile(t, root, "test", "compat", "breaks.txt") {
		t.Error("dist/chart/files/breaks.txt differs from test/compat/breaks.txt: cp test/compat/breaks.txt dist/chart/files/breaks.txt")
	}
}

// TestChartRefusesAnUpgradeAcrossABreak renders the chart against an API
// server that holds an older release's manager Deployment, as helm upgrade
// does (#754): across a line of breaks.txt it fails, naming the page, unless
// upgrade.crossedBreak names the break.
//
//nolint:paralleltest // the subtests set the same Deployment on one API server
func TestChartRefusesAnUpgradeAcrossABreak(t *testing.T) {
	t.Parallel()
	helm := os.Getenv("HELM")
	if helm == "" {
		helm = filepath.Join("..", "..", "bin", "helm")
	}
	if _, err := os.Stat(helm); err != nil {
		t.Skipf("no helm at %s (make install-helm, or run make test): %v", helm, err)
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
	admin, err := env.AddUser(envtest.User{Name: "chart-admin", Groups: []string{"system:masters"}}, nil)
	if err != nil {
		t.Fatalf("add user: %v", err)
	}
	kubeconfig, err := admin.KubeConfig()
	if err != nil {
		t.Fatalf("kubeconfig: %v", err)
	}
	kubeconfigPath := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(kubeconfigPath, kubeconfig, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	cs := kubernetes.NewForConfigOrDie(cfg)
	if _, err := cs.CoreV1().Namespaces().Create(ctx,
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: releaseNS}}, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	const notes = "docs/install/upgrade.md#cross-an-api-break"
	for _, tc := range []struct {
		name      string
		installed string // the manager Deployment's chart version; none when empty
		instance  string // its release; the test's when empty
		template  bool   // a plain helm template, which sees no cluster
		crossed   string
		want      string // what the refusal says; the chart renders when empty
	}{
		{name: "a new install"},
		{name: "the version before the break", installed: "0.32.0", want: notes},
		{name: "a version long before it", installed: "0.9.1", want: notes},
		{name: "a build's version before it", installed: "0.32.0_dev.1", want: notes},
		{name: "the break's own version", installed: "0.33.0"},
		{name: "a version after it", installed: "0.33.1"},
		{name: "another release's manager", installed: "0.32.0", instance: "other"},
		{name: "a break crossed by hand", installed: "0.32.0", crossed: "v0.33.0"},
		{name: "only an older break crossed", installed: "0.32.0", crossed: "v0.31.0", want: notes},
		{name: "a crossing that names no release", crossed: "yes", want: "must be a release"},
		{name: "helm template, which can't look", installed: "0.32.0", template: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deployments := cs.AppsV1().Deployments(releaseNS)
			if tc.installed != "" {
				instance := tc.instance
				if instance == "" {
					instance = release
				}
				d := managerDeployment(instance, tc.installed)
				if _, err := deployments.Create(ctx, d, metav1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := deployments.Delete(ctx, d.Name, metav1.DeleteOptions{}); err != nil {
						t.Fatal(err)
					}
				}()
			}
			args := []string{"template", release, chartDir, "--namespace", releaseNS, "--is-upgrade",
				"--set", "upgrade.crossedBreak=" + tc.crossed}
			if !tc.template {
				args = append(args, "--dry-run=server", "--kubeconfig", kubeconfigPath)
			}
			var stderr bytes.Buffer
			cmd := exec.CommandContext(ctx, helm, args...)
			cmd.Stderr = &stderr
			err := cmd.Run()
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("#754: the chart refuses it: %s", stderr.String())
			case tc.want != "" && err == nil:
				t.Error("#754: the chart lets it through")
			case tc.want != "" && !strings.Contains(stderr.String(), tc.want):
				t.Errorf("#754: the refusal doesn't say %q: %s", tc.want, stderr.String())
			}
		})
	}
}

// managerDeployment is a release's manager Deployment, labelled as the chart
// of that version labels it.
func managerDeployment(instance, version string) *appsv1.Deployment {
	pod := map[string]string{"control-plane": "controller-manager"}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: instance + "-controller-manager", Labels: map[string]string{
			"control-plane": "controller-manager", "app.kubernetes.io/instance": instance,
			"helm.sh/chart": "thopus-" + version,
		}},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: pod},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: pod},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "manager", Image: "manager"}}},
			},
		},
	}
}
