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

// TestGitLabReleaseShipsAUnitInAFolder666 runs the release job of the host
// release Deployment on GitLab against a stub make and a stub host (#666).
// Its rule was /^v/, so the tag <folder>/v1.2.3 of a Unit in a shared
// repository, the default layout, never ran it and the release got no files.
// From v1.17.0 it runs, make dist runs in the folder with the bare version,
// and the folder's dist/ goes on the tag's release: the API is asked for the
// tag escaped, and the package's version, which holds no slash, is the tag
// as model.GitLabPackageVersion writes it. A v* tag releases the root as before.
func TestGitLabReleaseShipsAUnitInAFolder666(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	gitlab, err := model.CIByName(model.CIGitLabCI)
	if err != nil {
		t.Fatal(err)
	}
	job := func(t *testing.T, typ, framework, standard, name string) gitlabJob {
		t.Helper()
		in, layers := loadCombo(t, typ, []side{{model.SideFramework, framework}, {model.SideStandard, standard},
			{model.SideDeployment, model.DeploymentHostRelease}}, "")
		in.CI = gitlab
		result, err := Build(in, layers, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]gitlabJob
		if err := yaml.Unmarshal(result.Files[gitlab.Dir()+"workflows/release.yaml"].Data, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc[name].Rules) != 1 {
			t.Fatalf("job %s has the rules %v, want one", name, doc[name].Rules)
		}
		return doc[name]
	}
	release := job(t, "cli", "go-cli", "go-standard", "release")
	if got, want := release.Rules[0].If, `$CI_COMMIT_TAG =~ /(^|\/)v/`; got != want {
		t.Errorf("the release job runs on %s, want %s", got, want)
	}
	// A release that builds an image still releases from the root alone.
	for _, name := range []string{"build-image", "release"} {
		operator := job(t, "operator", "go-kubebuilder", "go-operator-standard", name)
		if got, want := operator.Rules[0].If, "$CI_COMMIT_TAG =~ /^v/"; got != want {
			t.Errorf("an operator's %s job runs on %s, want %s", name, got, want)
		}
	}

	for _, c := range []struct{ tag, make, dist, release, version string }{
		{"stand-in-demo/v0.1.0", "-C\nstand-in-demo\n-f\n<root>/Makefile\ndist\nVERSION=v0.1.0\n",
			"stand-in-demo/dist", "stand-in-demo%2Fv0.1.0", "stand-in-demo_2fv0.1.0"},
		{"orders/v0.1.0", "-C\norders\n-f\n<root>/orders/Makefile\ndist\nVERSION=v0.1.0\n",
			"orders/dist", "orders%2Fv0.1.0", "orders_2fv0.1.0"},
		{"v0.1.0", "dist\nVERSION=v0.1.0\n", "dist", "v0.1.0", "v0.1.0"},
	} {
		t.Run(c.tag, func(t *testing.T) {
			t.Parallel()
			if got := model.GitLabPackageVersion(c.tag); got != c.version {
				t.Fatalf("model.GitLabPackageVersion(%s) = %s, want %s", c.tag, got, c.version)
			}
			runGitLabRelease(t, strings.Join(release.Script, "\n"), c.tag, c.make, c.dist, c.release, c.version)
		})
	}
}

// runGitLabRelease runs the release job's script for tag in a checkout whose
// make writes one file into the folder it runs in, on a host whose release of
// tag is missing, and checks make's arguments and the calls to the host.
func runGitLabRelease(t *testing.T, script, tag, wantMake, dist, release, version string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work, bin, home := filepath.Join(dir, "work"), filepath.Join(dir, "bin"), filepath.Join(dir, "home")
	args, asked := filepath.Join(dir, "make.args"), filepath.Join(dir, "curl.calls")
	for _, d := range []string{home, filepath.Join(work, "stand-in-demo")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(work, "orders"), "Makefile", "dist:\n")
	write(t, bin, "make", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+args+"\"\n"+
		"d=.; [ \"$1\" = -C ] && d=$2\nmkdir -p \"$d/dist\" && echo bin > \"$d/dist/app\"\n")
	// Every call is recorded as its URL, then the file or the body it sends.
	write(t, bin, "curl", "#!/bin/sh\nsent=; prev=\nfor a; do\n"+
		"case $prev in -d|--upload-file) sent=$a ;; esac\nprev=$a\n"+
		"case $a in https://*) url=$a ;; esac\ndone\nprintf '%s %s\\n' \"$url\" \"$sent\" >> \""+asked+"\"\n"+
		"case $url in */assets/links\\?*) echo '[]' ;; */releases/*/assets/links|*/releases|*/generic/*) ;; *) exit 22 ;; esac\n")
	for _, f := range []string{"make", "curl"} {
		if err := os.Chmod(filepath.Join(bin, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-e", "-o", "pipefail", "-c", script)
	cmd.Dir = work
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + home, "CI_COMMIT_TAG=" + tag,
		"CI_API_V4_URL=https://gitlab.test/api/v4", "CI_PROJECT_ID=7", "CI_JOB_TOKEN=t0k3n",
		"CI_SERVER_HOST=gitlab.test", "CI_PROJECT_NAMESPACE=webshop", "CI_PROJECT_ROOT_NAMESPACE=webshop"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the release job for %s failed: %v\n%s", tag, err, out)
	}
	got, _ := os.ReadFile(args)
	if want := strings.ReplaceAll(wantMake, "<root>", work); string(got) != want {
		t.Errorf("make received:\n%s\nwant:\n%s", got, want)
	}
	const api = "https://gitlab.test/api/v4/projects/7"
	file := api + "/packages/generic/release/" + version + "/app"
	want := strings.Join([]string{
		api + "/releases/" + release + " ",
		api + `/releases {"tag_name": "` + tag + `", "name": "` + tag + `"}`,
		api + "/releases/" + release + "/assets/links?per_page=100 ",
		file + " " + dist + "/app",
		api + "/releases/" + release + `/assets/links {"name": "app", "url": "` + file + `", "link_type": "package"}`,
	}, "\n") + "\n"
	if calls, _ := os.ReadFile(asked); string(calls) != want {
		t.Errorf("the job asked the host:\n%s\nwant:\n%s", calls, want)
	}
}
