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
	"strconv"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/JairJosafath/thopus/internal/controller"
	"github.com/JairJosafath/thopus/internal/model"
)

// lastFlags is each --name=value flag of args by name, the last one given
// winning, as Go's flag package takes them.
func lastFlags(args []string) map[string]string {
	out := map[string]string{}
	for _, a := range args {
		name, value, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if ok && strings.HasPrefix(a, "--") {
			out[name] = value
		}
	}
	return out
}

// TestChartAgentSandboxes checks agentSandboxes (#123): a fresh install's
// slots follow its nodes and its workspaces are on disk, not the one-node
// rig's four sandboxes in memory; placement reaches the operator as a flag it
// parses; and a flag in manager.args still wins.
func TestChartAgentSandboxes(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	flags := func(sets ...string) map[string]string {
		t.Helper()
		return lastFlags(managerOf(t, objects(t, mustRender(t, helm, sets...))).Args)
	}

	got := flags()
	if got["agent-sandboxes-per-node"] != "2" || got["max-agent-sandboxes"] != "0" {
		t.Errorf("by default the manager has --agent-sandboxes-per-node=%q and --max-agent-sandboxes=%q, "+
			"want 2 per node and no cap", got["agent-sandboxes-per-node"], got["max-agent-sandboxes"])
	}
	for _, flag := range []string{"sandbox-workspace-memory", "sandbox-placement"} {
		if v, ok := got[flag]; ok {
			t.Errorf("by default the manager has --%s=%s, want none", flag, v)
		}
	}

	got = flags("agentSandboxes.perNode=0", "agentSandboxes.max=4", "agentSandboxes.workspaceMemory=3Gi",
		"agentSandboxes.placement.nodeSelector.pool=agents",
		"agentSandboxes.placement.tolerations[0].key=spot",
		"agentSandboxes.placement.tolerations[0].operator=Exists",
		"agentSandboxes.placement.runtimeClassName=gvisor")
	if got["agent-sandboxes-per-node"] != "0" || got["max-agent-sandboxes"] != "4" ||
		got["sandbox-workspace-memory"] != "3Gi" {
		t.Errorf("the quickstart's tuning gives %v", got)
	}
	placement, err := controller.ParseSandboxPlacement(got["sandbox-placement"])
	if err != nil {
		t.Fatalf("the operator would refuse --sandbox-placement=%s: %v", got["sandbox-placement"], err)
	}
	want := controller.SandboxPlacement{
		NodeSelector:     map[string]string{"pool": "agents"},
		Tolerations:      []corev1.Toleration{{Key: "spot", Operator: corev1.TolerationOpExists}},
		RuntimeClassName: "gvisor",
	}
	if !reflect.DeepEqual(placement, want) {
		t.Errorf("--sandbox-placement is %+v, want %+v", placement, want)
	}

	got = flags("manager.args={--leader-elect,--max-agent-sandboxes=7}")
	if got["max-agent-sandboxes"] != "7" {
		t.Errorf("manager.args' --max-agent-sandboxes=7 gives %q: a flag given there must win", got["max-agent-sandboxes"])
	}
}

// TestChartClusterPeople checks clusterPeople (#812): how many people one
// cluster is good for reaches the operator as the user set it, also a number
// that Helm reads as a float, and unset it is the operator's own default.
func TestChartClusterPeople(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	for name, tc := range map[string]struct {
		sets []string
		want string
	}{
		"default": {nil, strconv.Itoa(model.DefaultClusterPeople)},
		"unset":   {[]string{"clusterPeople=null"}, strconv.Itoa(model.DefaultClusterPeople)},
		"small":   {[]string{"clusterPeople=500"}, "500"},
		"large":   {[]string{"clusterPeople=2000000"}, "2000000"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := managerOf(t, objects(t, mustRender(t, helm, tc.sets...))).Args
			if got := lastFlags(args)["cluster-people"]; got != tc.want {
				t.Errorf("the manager has --cluster-people=%q, want %s", got, tc.want)
			}
		})
	}
}
