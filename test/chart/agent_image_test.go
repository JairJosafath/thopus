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
	"os/exec"
	"regexp"
	"testing"
)

// agentImageFlag finds the operator's --agent-image in rendered manifests.
var agentImageFlag = regexp.MustCompile(`(?m)^\s*- "?--agent-image=([^"\s]+)"?$`)

// #941: the operator gets the agent image of its own release, or the one the
// values set, for the Agents that name none: with the chart's own Agents off
// too, as a person makes Agents of their own in the UI.
func TestOperatorGetsTheReleasesAgentImage941(t *testing.T) {
	t.Parallel()
	helm := helmBinary(t)
	version, err := exec.Command(helm, "show", "chart", chartDir).Output()
	if err != nil {
		t.Fatal(err)
	}
	app := regexp.MustCompile(`(?m)^appVersion: "?([^"\s]+)"?$`).FindSubmatch(version)
	if app == nil {
		t.Fatalf("Chart.yaml has no appVersion:\n%s", version)
	}
	const repository = "ghcr.io/jairjosafath/thopus/agent-go:"
	for name, c := range map[string]struct {
		set  []string
		want string
	}{
		"default":          {nil, repository + string(app[1])},
		"a tag":            {[]string{"agents.image.tag=mine"}, repository + "mine"},
		"another registry": {[]string{"agents.image.repository=registry.example/agent", "agents.image.tag=1"},
			"registry.example/agent:1"},
		"the Agents off":   {[]string{"agents.enabled=false", "agents.image.tag=mine"}, repository + "mine"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := make([]string, 0, 7+2*len(c.set))
			args = append(args, "template", release, chartDir, "--namespace", releaseNS,
				"--show-only", "templates/manager/manager.yaml")
			for _, s := range c.set {
				args = append(args, "--set", s)
			}
			out, err := exec.Command(helm, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("helm template: %v\n%s", err, out)
			}
			if m := agentImageFlag.FindAllSubmatch(out, -1); len(m) != 1 || string(m[0][1]) != c.want {
				t.Errorf("--agent-image is %q, want once %s", m, c.want)
			}
		})
	}
}
