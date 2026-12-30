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
	"crypto/rand"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// builtDigest is the digest the stub BuildKit gives every image it builds.
const builtDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// defaultCI is the CI system loadCombo renders for, the built-in Git host's.
const defaultCI = "default"

// folderUnit is a Unit in a folder of a shared repository, released by the
// host release Deployment.
type folderUnit struct {
	path, typ, framework, standard string
	image                          bool
}

// TestFolderReleaseBuildsItsImageWhicheverUnitCameFirst753 covers #753: the
// release workflow of a shared repository is written once, with its first
// Unit, and v1.17.0's was that Unit's. With an operator or a Fargate service
// first it ran on v* alone, so no <folder>/v1.2.3 released anything; with a
// CLI or a Lambda first it ran, and built no image for a later Unit that has
// one. From v1.18.0 one workflow decides for the tagged folder. Both orders
// of Units, on all three hosts: a folder's tag builds that folder's image
// when its Unit has one, and attaches that folder's files.
func TestFolderReleaseBuildsItsImageWhicheverUnitCameFirst753(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	operator := folderUnit{"operator", "operator", "go-kubebuilder", "go-operator-standard", true}
	cli := folderUnit{"tools/cli", "cli", "go-cli", "go-standard", false}
	fargate := folderUnit{"orders", "service", model.FrameworkAWSFargate, "aws-standard", true}
	lambda := folderUnit{"thumbs", "function", "aws-lambda-ts", "aws-standard", false}
	for _, system := range []string{defaultCI, model.CIGitHubActions, model.CIGitLabCI} {
		for _, units := range [][2]folderUnit{{operator, cli}, {cli, operator}, {fargate, lambda}, {lambda, fargate}} {
			t.Run(system+"/"+units[0].framework+" first, then "+units[1].framework, func(t *testing.T) {
				t.Parallel()
				files, workflow := sharedRepository(t, system, units[:])
				for _, u := range units {
					t.Run(u.path, func(t *testing.T) {
						t.Parallel()
						r := newFolderRelease(t, files, u.path+"/v1.2.3")
						if system == model.CIGitLabCI {
							r.gitlab(t, files[workflow].Data)
						} else {
							r.actions(t, files[workflow].Data, u.image)
						}
						r.check(t, system, u)
						assertContains(t, u.path+"/RELEASING.md", string(files[u.path+"/RELEASING.md"].Data),
							[]string{"git tag " + u.path + "/v0.2.0", "git push origin " + u.path + "/v0.2.0"})
					})
				}
			})
		}
	}
}

// sharedRepository is main of a repository whose Units joined in the order of
// units, on CI system: the first with the root's files, each later one by its
// folder. It returns the path of the release workflow too.
func sharedRepository(t *testing.T, system string, units []folderUnit) (files Tree, workflow string) {
	t.Helper()
	files = Tree{}
	joined := make([]RepositoryUnit, 0, len(units))
	for i, u := range units {
		in, layers := loadCombo(t, u.typ, []side{{model.SideFramework, u.framework}, {model.SideStandard, u.standard},
			{model.SideDeployment, model.DeploymentHostRelease}}, "")
		if system != defaultCI {
			ci, err := model.CIByName(system)
			if err != nil {
				t.Fatal(err)
			}
			in.CI = ci
		}
		workflow = in.CI.Dir() + "workflows/release.yaml"
		in.Path, in.Unit = u.path, filepath.Base(u.path)+"-unit"
		joined = append(joined, RepositoryUnit{Name: in.Unit, Path: u.path})
		result, err := BuildInFolder(in, layers, Options{}, joined, i == 0)
		if err != nil {
			t.Fatal(err)
		}
		if built := model.BuildsImage(in.Deployment, in.Framework, in.Type, result.ScaffoldedFrom); built != u.image {
			t.Fatalf("model.BuildsImage of %s = %v, want %v", u.framework, built, u.image)
		}
		maps.Copy(files, result.Files)
	}
	return files, workflow
}

// folderRelease runs a release workflow's scripts for one tag in a checkout
// of the repository, with a stub make, BuildKit and host.
type folderRelease struct {
	tag, work, dir string
	env            []string
}

func newFolderRelease(t *testing.T, files Tree, tag string) *folderRelease {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &folderRelease{tag: tag, work: filepath.Join(dir, "work"), dir: dir}
	bin := filepath.Join(dir, "bin")
	for p, f := range files {
		// What the release reads; the Units' sources are not built here.
		if base := filepath.Base(p); base == "Makefile" || base == "Dockerfile" || base == ".thopus.yaml" {
			write(t, r.work, p, string(f.Data))
		}
	}
	for _, d := range []string{"home", "temp"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stubs := map[string]string{
		"make": "printf '%s\\n' \"$@\" > \"$LOGS/make\"\nd=.; [ \"$1\" = -C ] && d=$2\n" +
			"mkdir -p \"$d/dist\" && echo bin > \"$d/dist/app\"\n",
		// BuildKit, by either client: its arguments, and the metadata it writes.
		// Its login reads the password, as docker does: a pipe nobody reads
		// ends the script now and then.
		// Over TLS, as GitLab.com's Docker-in-Docker service is reached,
		// buildx makes a builder only from a context that holds the
		// certificates (#369).
		"docker": "[ \"$1\" = login ] && cat > /dev/null\n" +
			"[ \"$1 $2\" = 'context create' ] && touch \"$LOGS/context-$3\"\n" +
			"if [ \"$1 $2\" = 'buildx create' ] && [ -n \"${DOCKER_TLS_VERIFY:-}\" ]; then\n" +
			"for last; do :; done\n[ -f \"$LOGS/context-$last\" ] || {\n" +
			"echo 'could not create a builder instance with TLS data loaded from environment' >&2; exit 1; }\nfi\n[ \"$1 $2\" = 'buildx create' ] && echo builder\n[ \"$1 $2\" = 'buildx build' ] || exit 0\n" +
			"printf '%s\\n' \"$@\" > \"$LOGS/build\"\nwhile [ $# -gt 0 ]; do\n" +
			"[ \"$1\" = --metadata-file ] && printf '{\\n  \"containerimage.digest\": \"" + builtDigest + "\"\\n}\\n' > \"$2\"\nshift\ndone\n",
		"buildctl-daemonless.sh": "exec docker buildx \"$@\"\n",
		// The host: no release yet, a registry that holds nothing, and every
		// upload recorded as the file sent and the URL it goes to.
		"curl": "sent=; prev=; url=\nfor a; do\ncase $prev in -T|--upload-file) sent=$a ;; esac\n" +
			"case $a in attachment=@*) sent=${a#attachment=@} ;; https://*) url=$a ;; esac\nprev=$a\ndone\n" +
			"[ -z \"$sent\" ] || printf '%s %s\\n' \"$sent\" \"$url\" >> \"$LOGS/attached\"\n" +
			"case $url in\n*/v2/*) printf '%s\\n' \"$url\" > \"$LOGS/registry\"; printf 404 ;;\n" +
			"*/token\\?*) echo '{\"token\": \"" + rand.Text() + "\"}' ;;\n*/assets/links\\?*) echo '[]' ;;\n" +
			"*/releases/tags/*) printf '%s\\n' \"$url\" >> \"$LOGS/release\"; exit 22 ;;\n" +
			"*/releases/*/assets*|*/generic/*) ;;\n" +
			"*/releases/*) printf '%s\\n' \"$url\" >> \"$LOGS/release\"; exit 22 ;;\n" +
			"*/releases) echo '{\"id\": 1, \"assets\": [], \"upload_url\": \"https://uploads.test/releases/1/assets{?name}\"}' ;;\nesac\n",
	}
	for name, script := range stubs {
		write(t, bin, name, "#!/bin/sh\n"+script)
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + filepath.Join(dir, "home"), "LOGS=" + dir,
		"RUNNER_TEMP=" + filepath.Join(dir, "temp"), "GITHUB_OUTPUT=" + filepath.Join(dir, "output")}
	return r
}

// run runs one script with env beside the release's own.
func (r *folderRelease) run(t *testing.T, name, script string, env ...string) {
	t.Helper()
	cmd := exec.Command("bash", "-e", "-o", "pipefail", "-c", script)
	cmd.Dir, cmd.Env = r.work, slices.Concat(r.env, env)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s of %s failed: %v\n%s", name, r.tag, err, out)
	}
}

// log is what a stub recorded in name, "" for nothing.
func (r *folderRelease) log(name string) string {
	data, _ := os.ReadFile(filepath.Join(r.dir, name))
	return string(data)
}

// output is the value the last step gave key, in the form NAME=value.
func output(data, key string) string {
	value := ""
	for line := range strings.Lines(data) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			value = v
		}
	}
	return value
}

// actions runs the workflow as the default CI system and GitHub Actions do: the plan job, the
// image job when the plan's output says so, and the release job.
func (r *folderRelease) actions(t *testing.T, data []byte, image bool) {
	t.Helper()
	var w releaseWorkflow
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	if want := []string{"v*", "**/v*"}; !slices.Equal(w.On.Push.Tags, want) {
		t.Errorf("the tag %s starts no release: the workflow runs on %v, want %v", r.tag, w.On.Push.Tags, want)
	}
	if _, ok := w.Jobs["image"]; !ok && image {
		t.Errorf("no job builds the image of %s: the workflow's jobs were the first Unit's", r.tag)
	}
	if got, want := w.Jobs["image"].If, "${{ needs.plan.outputs.image == 'true' }}"; got != want {
		t.Errorf("job image runs if %q, want %q", got, want)
	}
	step := func(job, name string) string {
		for _, s := range w.Jobs[job].Steps {
			if s.Name == name {
				return s.Run
			}
		}
		t.Fatalf("job %s has no step %q", job, name)
		return ""
	}
	env := []string{"TAG=" + r.tag, "TOKEN=" + rand.Text(), "API=https://host.test/api/repos/Webshop/Shop",
		"REPOSITORY=Webshop/Shop", "SERVER_URL=https://host.test", "SOURCE=https://host.test/Webshop/Shop"}
	r.run(t, "plan", step("plan", "Does the release build an image"), env...)
	planned := output(r.log("output"), "image")
	if planned == "true" {
		r.run(t, "image", step("image", "Build the image"), env...)
		env = append(env, "DIGEST="+output(r.log("output"), "digest"), "ARCHIVE="+output(r.log("output"), "archive"))
		write(t, filepath.Join(r.dir, "temp"), filepath.Base(output(r.log("output"), "archive")), "oci")
		r.run(t, "attaching the image", step("image", "Attach the image to the release"), env...)
	}
	env = append(env, "IMAGE="+planned)
	r.run(t, "make dist", step("release", "make dist"), env...)
	r.run(t, "attaching", step("release", "Attach dist/ to the release"), env...)
}

// jobNeed is a need as the Git host hands it to a job's if.
type jobNeed struct{ result, image string }

// jobRuns evaluates a job's if as the Git host does, for the expressions the
// release workflow uses: always(), a need's result, the plan's image output,
// comparisons with a text, &&, || and parentheses.
func jobRuns(t *testing.T, condition string, needs map[string]jobNeed) bool {
	t.Helper()
	expr := strings.TrimSuffix(strings.TrimPrefix(condition, "${{"), "}}")
	pairs := make([]string, 0, 4+4*len(needs))
	pairs = append(pairs, "always()", "true", "'", `"`)
	for name, need := range needs {
		pairs = append(pairs, "needs."+name+".result", strconv.Quote(need.result),
			"needs."+name+".outputs.image", strconv.Quote(need.image))
	}
	value, err := types.Eval(token.NewFileSet(), nil, token.NoPos, strings.NewReplacer(pairs...).Replace(expr))
	if err != nil || value.Value == nil || value.Value.Kind() != constant.Bool {
		t.Fatalf("can't evaluate the if %q: %v", condition, err)
	}
	return constant.BoolVal(value.Value)
}

// TestReleaseRunsWithoutAnImage904 covers #904: the built-in Git host 1.27
// evaluates a job's if on the server, and in the pass that skips the image job
// it still reads that job's result as blocked. The release Deployment's
// v1.18.0 and v1.19.0 asked for skipped, so a Unit without an image released
// nothing, in a run that ended in success. The release job runs whichever of the two the host says, waits
// for an image the plan asks for, and never runs after a plan or an image
// that failed.
func TestReleaseRunsWithoutAnImage904(t *testing.T) {
	t.Parallel()
	for _, system := range []string{defaultCI, model.CIGitHubActions} {
		files, workflow := sharedRepository(t, system, []folderUnit{{"tools/cli", "cli", "go-cli", "go-standard", false}})
		var w releaseWorkflow
		if err := yaml.Unmarshal(files[workflow].Data, &w); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			name        string
			plan, image jobNeed
			want        bool
		}{
			{"no image, skipped but read as blocked", jobNeed{"success", "false"}, jobNeed{result: "blocked"}, true},
			{"no image, read as skipped", jobNeed{"success", "false"}, jobNeed{result: "skipped"}, true},
			{"an image that was built", jobNeed{"success", "true"}, jobNeed{result: "success"}, true},
			{"an image that failed", jobNeed{"success", "true"}, jobNeed{result: "failure"}, false},
			{"an image that was cancelled", jobNeed{"success", "true"}, jobNeed{result: "cancelled"}, false},
			{"a plan that failed, its image read as blocked", jobNeed{result: "failure"}, jobNeed{result: "blocked"}, false},
			{"a plan that failed", jobNeed{result: "failure"}, jobNeed{result: "skipped"}, false},
			{"a plan that failed after its output", jobNeed{"failure", "false"}, jobNeed{result: "skipped"}, false},
			{"a plan that was cancelled", jobNeed{result: "cancelled"}, jobNeed{result: "skipped"}, false},
		} {
			t.Run(system+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				needs := map[string]jobNeed{"plan": c.plan, "image": c.image}
				if got := jobRuns(t, w.Jobs["release"].If, needs); got != c.want {
					t.Errorf("the release job runs = %v, want %v, by its if %q", got, c.want, w.Jobs["release"].If)
				}
			})
		}
	}
}

// TestNoWorkflowAsksWhetherAJobWasSkipped904 keeps #904's fault out of every
// template's workflow for the built-in Git host and GitHub Actions: the first
// may answer an if on a skipped need with blocked, so a job asks why the need
// was skipped instead.
func TestNoWorkflowAsksWhetherAJobWasSkipped904(t *testing.T) {
	t.Parallel()
	read := 0
	found, err := filepath.Glob(filepath.Join(templatesDir, "*", ".thopus", "ci", "*Actions", ".*", "workflows", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range found {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		read++
		for line := range strings.Lines(string(data)) {
			if strings.Contains(line, ".result") && strings.Contains(line, "'skipped'") {
				t.Errorf("%s asks whether a need was skipped: %s", path, strings.TrimSpace(line))
			}
		}
	}
	if read < 20 {
		t.Errorf("read %d workflows, want every template's for both hosts", read)
	}
}

// gitlab runs the workflow as GitLab CI does: build-image, whose dotenv report
// the release job takes.
func (r *folderRelease) gitlab(t *testing.T, data []byte) {
	t.Helper()
	var doc map[string]gitlabJob
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	env := []string{"CI_COMMIT_TAG=" + r.tag, "CI_API_V4_URL=https://gitlab.test/api/v4", "CI_PROJECT_ID=7",
		"CI_JOB_TOKEN=" + rand.Text(), "CI_SERVER_HOST=gitlab.test", "CI_PROJECT_NAMESPACE=webshop",
		"CI_PROJECT_ROOT_NAMESPACE=webshop", "CI_PROJECT_URL=https://gitlab.test/webshop/shop",
		"CI_REGISTRY=registry.gitlab.test", "CI_REGISTRY_IMAGE=registry.gitlab.test/webshop/shop",
		"DOCKER_TLS_VERIFY=1", "CI_REGISTRY_USER=ci", "CI_REGISTRY_PASSWORD=" + rand.Text()}
	for _, name := range []string{"build-image", "release"} {
		job, ok := doc[name]
		if !ok {
			t.Fatalf("the workflow has no job %s for %s: its jobs were the first Unit's", name, r.tag)
		}
		if want := `$CI_COMMIT_TAG =~ /(^|\/)v/`; len(job.Rules) != 1 || job.Rules[0].If != want {
			t.Errorf("job %s runs on %v, want %s", name, job.Rules, want)
		}
		r.run(t, name, strings.Join(job.Script, "\n"), env...)
		if report, err := os.ReadFile(filepath.Join(r.work, "image.env")); err == nil && name == "build-image" {
			env = append(env, strings.Fields(string(report))...)
		}
	}
}

// check compares what the release of u did with what its folder's should.
func (r *folderRelease) check(t *testing.T, system string, u folderUnit) {
	t.Helper()
	image := map[string]string{defaultCI: "host.test/webshop/shop/",
		model.CIGitHubActions: "containers.host.test/webshop/shop/",
		model.CIGitLabCI:      "registry.gitlab.test/webshop/shop/"}[system] + u.path
	wantMake := "-C\n" + u.path + "\n-f\n" + r.work + "/" + u.path + "/Makefile\ndist\nVERSION=v1.2.3\n"
	if u.image {
		wantMake += "IMG=" + image + "@" + builtDigest + "\n"
	}
	if got := r.log("make"); got != wantMake {
		t.Errorf("make received:\n%s\nwant:\n%s", got, wantMake)
	}
	attached := r.log("attached")
	if !strings.Contains(attached, u.path+"/dist/app ") {
		t.Errorf("the release attached\n%s\nwant %s/dist/app", attached, u.path)
	}
	escaped := strings.ReplaceAll(u.path, "/", "%2F") + "%2Fv1.2.3"
	for asked := range strings.Lines(r.log("release")) {
		if !strings.HasSuffix(strings.TrimSpace(asked), "/"+escaped) {
			t.Errorf("a step asked for the release %s, want %s", strings.TrimSpace(asked), escaped)
		}
	}
	build := r.log("build")
	if !u.image {
		if build != "" || strings.Contains(attached, ".oci.tar") {
			t.Errorf("a Unit without an image built one:\n%s\n%s", build, attached)
		}
		return
	}
	archive := "Shop-" + strings.ReplaceAll(r.tag, "/", "-") + model.ImageArchiveSuffix
	switch system {
	case defaultCI:
		assertContains(t, "buildctl's arguments", build, []string{"context=" + u.path + "\n", "dockerfile=" + u.path + "\n"})
	case model.CIGitLabCI:
		assertContains(t, "docker's arguments", build, []string{"\n" + image + ":v1.2.3\n", "\n--push\n" + u.path + "\n"})
		return
	default:
		if !strings.HasSuffix(build, "\n"+u.path+"\n") {
			t.Errorf("docker built another context than %s:\n%s", u.path, build)
		}
	}
	if !strings.Contains(attached, archive+" ") {
		t.Errorf("the release attached\n%s\nwant the image archive %s", attached, archive)
	}
	if want := "/v2/webshop/shop/" + u.path + "/manifests/v1.2.3\n"; !strings.HasSuffix(r.log("registry"), want) {
		t.Errorf("the registry was asked %q, want %s", r.log("registry"), want)
	}
}

// TestReleasingGuideOnGitLab369 checks that RELEASING.md sends a reader on
// GitLab to what is there: its pipelines, not an Actions tab, and the
// build-image job, which pushes the image itself, also when a tag moves.
func TestReleasingGuideOnGitLab369(t *testing.T) {
	t.Parallel()
	for _, u := range []folderUnit{
		{"operator", "operator", "go-kubebuilder", "go-operator-standard", true},
		{"orders", "service", model.FrameworkAWSFargate, "aws-standard", true},
		{"tools/cli", "cli", "go-cli", "go-standard", false},
	} {
		t.Run(u.framework, func(t *testing.T) {
			t.Parallel()
			files, _ := sharedRepository(t, model.CIGitLabCI, []folderUnit{u})
			guide := string(files[u.path+"/RELEASING.md"].Data)
			want := []string{"re-run the job from **Build > Pipelines**"}
			if u.image {
				want = append(want, "- **The `build-image` job failed**", "Moving the tag pushes the image again")
			}
			assertContains(t, "RELEASING.md", guide, want)
			for _, never := range []string{"**Actions**", "`image` job", ".oci.tar", "image archive", "does not re-push"} {
				if strings.Contains(guide, never) {
					t.Errorf("RELEASING.md on GitLab contains %q:\n%s", never, guide)
				}
			}
		})
	}
}

// TestIdentitySaysWhetherAReleaseBuildsAnImage753 checks the line the release
// workflow reads against the rule the operator pushes images by, for every
// combo.
func TestIdentitySaysWhetherAReleaseBuildsAnImage753(t *testing.T) {
	t.Parallel()
	for _, c := range templateCombos {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in, layers := loadCombo(t, c.typ, c.layers, "")
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			want := model.BuildsImage(in.Deployment, in.Framework, in.Type, result.ScaffoldedFrom)
			if got := strings.Contains(string(result.Files[IdentityPath].Data), "\nimage: true\n"); got != want {
				t.Errorf("%s says the release builds an image: %v, want %v", IdentityPath, got, want)
			}
		})
	}
}
