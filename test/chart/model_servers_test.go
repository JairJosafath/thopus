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
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/JairJosafath/thopus/internal/modelproxy"
)

// modelServersName is the ConfigMap with the list of model servers (#994;
// docs/design.md, "Model servers").
const modelServersName = "thopus-models"

// modelServersPod is what a pod has of the list: where it is mounted, and the
// flags about it.
type modelServersPod struct {
	mounted string
	flags   []string
}

// wholeChart renders the whole chart with sets; a failed render's output is
// what Helm said.
func wholeChart(helm string, sets ...string) (string, error) {
	args := make([]string, 0, 5+2*len(sets))
	args = append(args, "template", release, chartDir, "--namespace", releaseNS)
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	out, err := exec.Command(helm, args...).CombinedOutput()
	return string(out), err
}

// serversPod reads the pod of Deployment name in objs, whose container has the
// list mounted. It fails when the volume isn't the whole ConfigMap, optional.
func serversPod(t *testing.T, where, name string, objs []runtime.Object) modelServersPod {
	t.Helper()
	var got modelServersPod
	for _, o := range objs {
		d, ok := o.(*appsv1.Deployment)
		if !ok || d.Name != name {
			continue
		}
		pod := d.Spec.Template.Spec
		volume := ""
		for _, v := range pod.Volumes {
			if v.ConfigMap == nil || v.ConfigMap.Name != modelServersName {
				continue
			}
			volume = v.Name
			if v.ConfigMap.Optional == nil || !*v.ConfigMap.Optional || len(v.ConfigMap.Items) > 0 {
				t.Errorf("%s: %s wants the ConfigMap, whole and optional; it has %+v", where, name, v.ConfigMap)
			}
		}
		for _, m := range pod.Containers[0].VolumeMounts {
			if volume == "" || m.Name != volume {
				continue
			}
			got.mounted = m.MountPath
			if m.SubPath != "" || !m.ReadOnly {
				t.Errorf("%s: %s mounts the list with a subPath, which the kubelet never refreshes, or writable", where, name)
			}
		}
		for _, a := range pod.Containers[0].Args {
			for _, flag := range []string{"--servers-dir=", "--allow-private=", "--model-servers-dir=", "--model-upstream="} {
				if strings.HasPrefix(a, flag) {
					got.flags = append(got.flags, a)
				}
			}
		}
		return got
	}
	t.Fatalf("%s renders no Deployment %s", where, name)
	return got
}

// TestModelServersList994: the chart and config/ have the list of model
// servers, with no entry in the manifest, so that an upgrade changes none; the
// proxy and the operator both mount it, and both know the install's own
// upstreams. By default no private address is allowed.
func TestModelServersList994(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	rendered, err := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	var config []byte
	for _, f := range []string{"model-proxy/models.yaml", "model-proxy/deployment.yaml", "manager/manager.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "config", filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		config = append(append(config, "\n---\n"...), b...)
	}
	for _, c := range []struct {
		where, manifests, list, proxy, manager string
	}{
		{"the chart", string(rendered), modelServersName, modelProxyName, release + "-controller-manager"},
		{"config", string(config), "models", "model-proxy", "controller-manager"},
	} {
		objs := decode(t, c.manifests)
		var list *corev1.ConfigMap
		for _, o := range objs {
			if cm, ok := o.(*corev1.ConfigMap); ok && cm.Name == c.list {
				list = cm
			}
		}
		if list == nil || list.Data != nil || list.BinaryData != nil {
			t.Errorf("%s: ConfigMap %s is %+v, want one without data", c.where, c.list, list)
		}
		proxy := serversPod(t, c.where, c.proxy, objs)
		if want := []string{"--servers-dir=" + proxy.mounted}; proxy.mounted == "" || !slices.Equal(proxy.flags, want) {
			t.Errorf("%s: the proxy has the list at %q and the flags %q, want %q", c.where, proxy.mounted, proxy.flags, want)
		}
		manager := serversPod(t, c.where, c.manager, objs)
		want := []string{"--model-servers-dir=" + manager.mounted, "--model-upstream=openai", "--model-upstream=gemini"}
		if manager.mounted == "" || !slices.Equal(manager.flags, want) {
			t.Errorf("%s: the manager has the list at %q and the flags %q, want %q", c.where, manager.mounted,
				manager.flags, want)
		}
	}

	out, err := wholeChart(helm, "agents.enabled=false")
	if err != nil {
		t.Fatalf("helm template agents.enabled=false: %v\n%s", err, out)
	}
	if strings.Contains(out, modelServersName) || strings.Contains(out, "--model-servers-dir") {
		t.Errorf("the chart has a list of model servers with agents.enabled=false")
	}
}

// TestModelServersAllowPrivate994: agents.modelProxy.privateServers reaches the
// proxy as it reads it, and what it would refuse fails the render.
func TestModelServersAllowPrivate994(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	allowed := []string{"192.168.1.20", "10.20.0.0/16", "fd00:1::/64", "ollama.models.svc", "*.models.svc", "vllm"}
	out, err := wholeChart(helm, "agents.modelProxy.privateServers={"+strings.Join(allowed, ",")+"}")
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	var got []string
	for _, a := range serversPod(t, "the chart", modelProxyName, decode(t, out)).flags {
		if v, ok := strings.CutPrefix(a, "--allow-private="); ok {
			got = append(got, v)
		}
	}
	if !slices.Equal(got, allowed) {
		t.Errorf("the proxy may reach %q, want %q", got, allowed)
	}
	if _, err := modelproxy.NewReach(got, "10.96.0.1"); err != nil {
		t.Errorf("the proxy would refuse the flags: %v", err)
	}
	bad := map[string]string{"a URL": "http://ollama:11434", "a star alone": "*", "a port": "ollama:11434", "nothing": ""}
	for _, what := range slices.Sorted(maps.Keys(bad)) {
		out, err := wholeChart(helm, "agents.modelProxy.privateServers[0]="+bad[what])
		if err == nil || !strings.Contains(out, "agents.modelProxy.privateServers: ") {
			t.Errorf("helm template with %s: err %v, want it refused naming the setting", what, err)
		}
	}
}

// TestTheUIReadsAnEntryAsTheProxyDoes holds the proxy's reader to the table
// that ui/test/model-servers.test.mjs holds the UI server's to, so the two
// can't take an entry, or the name of its key, for something else (#994).
func TestTheUIReadsAnEntryAsTheProxyDoes(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/model-servers.json")
	if err != nil {
		t.Fatal(err)
	}
	type price struct{ Input, Output, CacheRead, CacheWrite float64 }
	type want struct {
		URL, Auth, KeyFile string
		Price              *price
	}
	var table []struct {
		Why, Name, Entry string
		Want             *want
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	for _, c := range table {
		t.Run(c.Why, func(t *testing.T) {
			t.Parallel()
			s, err := modelproxy.ParseServer(c.Name, []byte(c.Entry))
			if (err != nil) != (c.Want == nil) {
				t.Fatalf("got error %v, want an entry: %t", err, c.Want != nil)
			}
			if err != nil {
				return
			}
			got := want{URL: s.URL.String(), Auth: s.Auth, KeyFile: s.KeyFile()}
			if s.Price != nil {
				p := price(*s.Price)
				got.Price = &p
			}
			if !reflect.DeepEqual(got, *c.Want) {
				t.Errorf("got %+v, want %+v", got, *c.Want)
			}
		})
	}
}
