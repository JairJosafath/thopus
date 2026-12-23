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

package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestHostReleaseShipsAUnitInAFolder538 runs the host release Deployment's
// make dist and attach steps, on the default CI system and on GitHub Actions,
// against a stub make and a stub host. Since #500 a Problem's Units sit in
// folders of a shared repository and the Crew tags <folder>/v1.2.3, and
// v1.14.0's release workflow ran on v* tags alone, so Verify Release's Problem
// without a token, which releases stand-in-demo/v0.1.0, never got its release
// run (#538). From v1.15.0 a <folder>/v* tag starts it, make dist runs in the
// folder with the bare version, and the folder's dist/ goes on the tag's
// release, which the host is asked for by the tag escaped; a v* tag releases
// the root as before.
func TestHostReleaseShipsAUnitInAFolder538(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	github, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	for _, ci := range []string{"default", model.CIGitHubActions} {
		t.Run(ci, func(t *testing.T) {
			t.Parallel()
			in, layers := loadCombo(t, "cli", []side{
				{model.SideFramework, "go-cli"},
				{model.SideStandard, "go-standard"},
				{model.SideDeployment, model.DeploymentHostRelease},
			}, "")
			if ci != "default" {
				in.CI = github
			}
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			workflow := in.CI.Dir() + "workflows/release.yaml"
			var w releaseWorkflow
			if err := yaml.Unmarshal(result.Files[workflow].Data, &w); err != nil {
				t.Fatal(err)
			}
			if want := []string{"v*", "**/v*"}; !slices.Equal(w.On.Push.Tags, want) {
				t.Errorf("%s runs on tags %v, want %v", workflow, w.On.Push.Tags, want)
			}
			steps := map[string]string{}
			for _, s := range w.Jobs["release"].Steps {
				steps[s.Name] = s.Run
			}
			for _, c := range []struct{ tag, make, dist, asks string }{
				{"stand-in-demo/v0.1.0", "-C\nstand-in-demo\n-f\n<root>/Makefile\ndist\nVERSION=v0.1.0\n",
					"stand-in-demo/dist", "/releases/tags/stand-in-demo%2Fv0.1.0"},
				// #659: the Unit's folder has its Standard's Makefile.
				{"orders/v0.1.0", "-C\norders\n-f\n<root>/orders/Makefile\ndist\nVERSION=v0.1.0\n",
					"orders/dist", "/releases/tags/orders%2Fv0.1.0"},
				{"v0.1.0", "dist\nVERSION=v0.1.0\n", "dist", "/releases/tags/v0.1.0"},
			} {
				t.Run(c.tag, func(t *testing.T) {
					t.Parallel()
					runReleaseSteps(t, steps, c.tag, c.make, c.dist, c.asks)
				})
			}
		})
	}

	// A release that builds an image still releases from the root alone.
	in, layers := loadCombo(t, "operator", []side{
		{model.SideFramework, "go-kubebuilder"},
		{model.SideStandard, "go-operator-standard"},
		{model.SideDeployment, model.DeploymentHostRelease},
	}, "")
	result, err := Build(in, layers, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var w releaseWorkflow
	if err := yaml.Unmarshal(result.Files[in.CI.Dir()+"workflows/release.yaml"].Data, &w); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.On.Push.Tags, []string{"v*"}) {
		t.Errorf("an operator's release runs on tags %v, want v* alone", w.On.Push.Tags)
	}
}

// runReleaseSteps runs the make dist and attach steps for tag in a checkout
// whose make writes one file into the folder it runs in, and checks make's
// arguments, the host's release asked for and the files attached.
func runReleaseSteps(t *testing.T, steps map[string]string, tag, wantMake, dist, wantAsks string) {
	t.Helper()
	// The release step names the Makefile by git's path of the repository, with
	// symlinks resolved: a Mac's temporary folder is one (/var is /private/var).
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	bin := filepath.Join(dir, "bin")
	args := filepath.Join(dir, "make.args")
	asked := filepath.Join(dir, "curl.urls")
	// make records its arguments and writes dist/app in its -C folder.
	write(t, bin, "make", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+args+"\"\n"+
		"d=.; [ \"$1\" = -C ] && d=$2\nmkdir -p \"$d/dist\" && echo bin > \"$d/dist/app\"\n")
	// The host: every URL asked is recorded; the release exists, with an
	// upload address for GitHub's.
	write(t, bin, "curl", "#!/bin/sh\nfor a; do url=$a; done\nprintf '%s\\n' \"$url\" >> \""+asked+"\"\n"+
		"case $url in */releases/tags/*) printf '{\"id\": 1, \"assets\": [], "+
		"\"upload_url\": \"https://uploads.test/assets{?name}\"}' ;; esac\n")
	for _, f := range []string{"make", "curl"} {
		if err := os.Chmod(filepath.Join(bin, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(work, "stand-in-demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, "orders"), "Makefile", "dist:\n")
	env := append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TAG="+tag, "TOKEN=t0k3n",
		"API=https://host.test/api/repos/webshop/stand-in-demo")
	for _, name := range []string{"make dist", "Attach dist/ to the release"} {
		script, ok := steps[name]
		if !ok {
			t.Fatalf("the release job has no step %q", name)
		}
		cmd := exec.Command("bash", "-e", "-c", script)
		cmd.Dir, cmd.Env = work, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s for %s failed: %v\n%s", name, tag, err, out)
		}
	}
	got, _ := os.ReadFile(args)
	if want := strings.ReplaceAll(wantMake, "<root>", work); string(got) != want {
		t.Errorf("make received:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(filepath.Join(work, dist, "app")); err != nil {
		t.Errorf("make wrote no %s/app: %v", dist, err)
	}
	urls, _ := os.ReadFile(asked)
	if !strings.Contains(string(urls), "https://host.test/api/repos/webshop/stand-in-demo"+wantAsks+"\n") {
		t.Errorf("the step asked the host:\n%s\nwant the release %s", urls, wantAsks)
	}
	if !strings.Contains(string(urls), "name=app\n") {
		t.Errorf("the step attached nothing named app; it asked:\n%s", urls)
	}
}
