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

package prover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// draft copies testdata/shell, a small draft that is proven, and applies
// edits: a file of it, a text in there, and what takes its place.
func draft(t *testing.T, edits ...[3]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "draft")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "shell"))); err != nil {
		t.Fatal(err)
	}
	for _, e := range edits {
		p := filepath.Join(dir, filepath.FromSlash(e[0]))
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), e[1]) {
			t.Fatalf("%s has no %q", e[0], e[1])
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(data), e[1], e[2], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// errNotProven is a proof that ran and says no.
var errNotProven = errors.New("not proven")

// prove proves dir. The tests run on the host: their drafts are this
// repository's own.
func prove(t *testing.T, dir, templates string) (string, error) {
	t.Helper()
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	record, err := Prove(t.Context(), Options{Draft: dir, Templates: templates, CI: ci,
		Runner: Runner{OnHost: true, Timeout: time.Minute}}, &out)
	if err == nil && !record.Proven {
		err = errNotProven
	}
	return out.String() + Summary(record), err
}

func readRecord(t *testing.T, dir string) scaffold.ProofRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, scaffold.ProofDir, scaffold.ProofRecordFile))
	if err != nil {
		t.Fatal(err)
	}
	var r scaffold.ProofRecord
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// TestProve814 proves the sample draft twice, the second time over the first
// proof, and reads what the draft keeps.
func TestProve814(t *testing.T) {
	t.Parallel()
	dir := draft(t)
	for range 2 {
		if out, err := prove(t, dir, ""); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	r := readRecord(t, dir)
	if !r.Proven || r.RanIn != "host" || r.Image != "" {
		t.Errorf("proven %t in %q, image %q", r.Proven, r.RanIn, r.Image)
	}
	var steps []string
	for _, s := range r.Steps {
		steps = append(steps, s.Name)
		if s.Log == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, scaffold.ProofDir, s.Log)); err != nil {
			t.Errorf("step %s: %v", s.Name, err)
		}
	}
	if want := []string{"render", "prepare", "check", "build", "check in a folder of a shared repository",
		"mistake: a wrong greeting", "mistake: a script that doesn't parse"}; !slices.Equal(steps, want) {
		t.Errorf("steps = %q, want %q", steps, want)
	}
	if !slices.Equal(r.AgentGuides, []string{"AGENTS.md"}) {
		t.Errorf("guides = %v", r.AgentGuides)
	}
	if len(r.ForAPerson) != 4 {
		t.Errorf("for a person: %+v, want CI, what prepare.sh installs, the guides and the draft's own", r.ForAPerson)
	}
	log, err := os.ReadFile(filepath.Join(dir, scaffold.ProofDir, "mistake-1.log"))
	if err != nil || !strings.Contains(string(log), "FAIL greets the name") {
		t.Errorf("the first mistake's log: %v\n%s", err, log)
	}
}

// TestNotProven814 is each way a draft isn't proven: the step that says so,
// and why.
func TestNotProven814(t *testing.T) {
	t.Parallel()
	test, makefile := "shell-cli/tests/greets.sh", "shell-standard/Makefile"
	cases := []struct {
		name      string
		edits     [][3]string
		step, why string
	}{
		{"it doesn't render", [][3]string{{"shell-cli/main.sh.tmpl", ".Unit", ".Unti"}}, "render", "Unti"},
		{"prepare fails", [][3]string{{"prepare.sh", "echo hello", "false; exit 3; echo"}}, "prepare", "exited with 3"},
		{"the check fails", [][3]string{{test, "hello, Sam", "hi, Sam"}}, "check", "exited with 2"},
		{"it doesn't build", [][3]string{{makefile, "cp main.sh dist/", "true"}}, "build", "didn't leave dist/main.sh"},
		{"it builds an empty file", [][3]string{{makefile, "cp main.sh dist/", ": > dist/main.sh"}}, "build",
			"didn't leave dist/main.sh"},
		{"the build is a link out of the app",
			[][3]string{{makefile, "cp main.sh dist/", "ln -s /etc/hostname dist/main.sh"}},
			"build", "didn't leave dist/main.sh"},
		{"the check misses a mistake", [][3]string{{test, `grep -q "hello, Sam"`, `grep -q "Sam"`}},
			"mistake: a wrong greeting", "passed with the mistake"},
		{"the check fails for another reason", [][3]string{{"proof.yaml", `with: "goodbye,"`, `with: "hello,\"; exit 1; \""`},
			{test, "FAIL greets the name", "broken"}}, "mistake: a wrong greeting", "may have failed for another reason"},
		{"the check only works at the root", [][3]string{{makefile, "sh -n main.sh", "test ! -e ../GNUmakefile"}},
			"check in a folder of a shared repository", "exited with 2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := draft(t, c.edits...)
			out, err := prove(t, dir, "")
			if !errors.Is(err, errNotProven) {
				t.Fatalf("error %v, want %v\n%s", err, errNotProven, out)
			}
			r := readRecord(t, dir)
			if r.Proven {
				t.Error("the record says proven")
			}
			i := slices.IndexFunc(r.Steps, func(s scaffold.ProofStepRecord) bool { return !s.OK })
			if i < 0 || r.Steps[i].Name != c.step || !strings.Contains(r.Steps[i].Why, c.why) {
				t.Errorf("steps %+v, want %q to fail with %q", r.Steps, c.step, c.why)
			}
			if !strings.Contains(out, "Not proven") {
				t.Errorf("the output doesn't say so:\n%s", out)
			}
		})
	}
}

// TestProveStaysInTheDraft814: a link in a draft reads and writes nothing
// outside it, and a folder that is no proof is left alone.
func TestProveStaysInTheDraft814(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	secret := filepath.Join(outside, "id_rsa")
	if err := os.WriteFile(secret, []byte("a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		make func(dir string) error
	}{
		{"a file of a layer", func(dir string) error { return os.Symlink(secret, filepath.Join(dir, "shell-cli", "key")) }},
		{"a layer", func(dir string) error {
			return errors.Join(os.Rename(filepath.Join(dir, "shell-cli"), filepath.Join(dir, "old")),
				os.Symlink(outside, filepath.Join(dir, "shell-cli")))
		}},
		{"the prepare script", func(dir string) error {
			return errors.Join(os.Remove(filepath.Join(dir, "prepare.sh")), os.Symlink(secret, filepath.Join(dir, "prepare.sh")))
		}},
		{"the proof", func(dir string) error { return os.Symlink(outside, filepath.Join(dir, scaffold.ProofDir)) }},
		{"a folder of somebody's", func(dir string) error { return os.Mkdir(filepath.Join(dir, scaffold.ProofDir), 0o755) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := draft(t)
			if err := c.make(dir); err != nil {
				t.Fatal(err)
			}
			if out, err := prove(t, dir, ""); err == nil || errors.Is(err, errNotProven) {
				t.Errorf("error %v, want a refusal\n%s", err, out)
			}
		})
	}
	t.Cleanup(func() {
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 1 {
			t.Errorf("outside the draft: %v, %v", entries, err)
		}
	})
}

// TestCatalogLayer814: a layer the draft lacks comes from the catalog's
// templates, and one that is nowhere, or a draft of nothing, is refused.
func TestCatalogLayer814(t *testing.T) {
	t.Parallel()
	dir, templates := draft(t), t.TempDir()
	if err := os.Rename(filepath.Join(dir, "shell-standard"), filepath.Join(templates, "shell-standard")); err != nil {
		t.Fatal(err)
	}
	if out, err := prove(t, dir, ""); err == nil || errors.Is(err, errNotProven) {
		t.Errorf("a Standard that is nowhere: error %v\n%s", err, out)
	}
	if out, err := prove(t, dir, templates); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r := readRecord(t, dir)
	if r.Layers[0].From != scaffold.ProofFromDraft || r.Layers[1].From != scaffold.ProofFromCatalog || len(r.AgentGuides) != 0 {
		t.Errorf("layers %+v, guides %v: want the Standard, and so its guide, from the catalog", r.Layers, r.AgentGuides)
	}
	if err := os.Rename(filepath.Join(dir, "shell-cli"), filepath.Join(templates, "shell-cli")); err != nil {
		t.Fatal(err)
	}
	if _, err := prove(t, dir, templates); err == nil || !strings.Contains(err.Error(), "nothing to prove") {
		t.Errorf("a draft with no layer: error %v", err)
	}
}

// TestContainerGetsNothing814: the container sees one folder of ours and no
// variable of the caller's.
func TestContainerGetsNothing814(t *testing.T) {
	t.Parallel()
	r := Runner{Tool: "docker", image: "example.com/base:1", Timeout: time.Minute}
	args := r.command(t.Context(), "/tmp/prove-1/run", "make check").Args
	var volumes, variables []string
	for i, a := range args {
		switch a {
		case "--volume":
			volumes = append(volumes, args[i+1])
		case "--env":
			variables = append(variables, args[i+1])
		case "--privileged", "--env-file", "--mount", "--network", "--cap-add", "--pid":
			t.Errorf("the container runs with %s", a)
		}
	}
	if !slices.Equal(volumes, []string{"/tmp/prove-1/run:/proof"}) {
		t.Errorf("volumes = %v", volumes)
	}
	if !slices.Equal(variables, []string{"HOME=/proof/home", "LANG=C.UTF-8"}) {
		t.Errorf("variables = %v", variables)
	}
	if !slices.Equal(args[len(args)-3:], []string{"example.com/base:1", "-c", "make check"}) {
		t.Errorf("args end with %v", args[len(args)-3:])
	}
	for _, want := range []string{"--cap-drop ALL", "--security-opt no-new-privileges", "--rm", "--user "} {
		if !strings.Contains(strings.Join(args, " "), want) {
			t.Errorf("args %v lack %s", args, want)
		}
	}
}

// TestHostCommandsGetNoVariables814 looks at the environment a command on the
// host really has.
func TestHostCommandsGetNoVariables814(t *testing.T) {
	t.Setenv("PROVE_TEST_TOKEN", "x") // so the test runs alone
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := Runner{OnHost: true, Timeout: time.Minute}.run(t.Context(), dir, "env")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Output, "PROVE_TEST_TOKEN") || !strings.Contains(result.Output, "HOME="+dir+"/home\n") {
		t.Errorf("the command's environment:\n%s", result.Output)
	}
}

func TestRunnerEnds814(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	result, err := Runner{OnHost: true, Timeout: 200 * time.Millisecond}.run(t.Context(), dir, "sleep 60 & sleep 60")
	if err != nil || !result.TimedOut {
		t.Errorf("result %+v, error %v, want a timeout", result, err)
	}
	if took := time.Since(started); took > 8*time.Second {
		t.Errorf("it took %s, so what the command started outlived it", took)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Runner{OnHost: true, Timeout: time.Minute}).run(ctx, dir, "true"); !errors.Is(err, context.Canceled) {
		t.Errorf("an interrupted run: error %v", err)
	}
	if _, err := (Runner{Tool: filepath.Join(dir, "no-docker"), image: "x:1", Timeout: time.Minute}).run(
		t.Context(), dir, "true"); err == nil {
		t.Error("a missing container tool reads as a failed check")
	}
}

func TestEnvProblem814(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, value string
		ok          bool
	}{
		{"HTTPS_PROXY", "http://proxy.example.com:3128", true},
		{"HTTPS_PROXY", "http://sam:hunter2@proxy.example.com:3128", false},
		{"GH_TOKEN", "x", false},
		{"AWS_SECRET_ACCESS_KEY", "x", false},
		{"DB_PASSWORD", "x", false},
		{"NOT_SET", "", false},
		{"A=b", "x", false},
	}
	for _, c := range cases {
		if got := EnvProblem(c.name, c.value); (got == "") != c.ok {
			t.Errorf("%s=%s: %q", c.name, c.value, got)
		}
	}
}

// TestCheckProof814: the proof of the sample draft stands for exactly its files,
// as the operator reads it.
func TestCheckProof814(t *testing.T) {
	t.Parallel()
	dir := draft(t)
	if out, err := prove(t, dir, ""); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	tree, err := scaffold.ReadTree(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	files, proof := scaffold.SplitProof(tree)
	d, err := scaffold.ReadDraft(files)
	if err != nil {
		t.Fatal(err)
	}
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CheckProof(proof, ci); err != nil {
		t.Error(err)
	}
}

// TestAnotherUser814 has a draft's command look for what the prover holds, and
// leave a process and a file behind. Only root can become somebody else, so
// anyone but root is refused rather than run as themselves.
func TestAnotherUser814(t *testing.T) {
	t.Setenv("PROVE_TEST_TOKEN", "hunter2") // so the test runs alone
	const user = 64815
	dir := draft(t, [3]string{"shell-standard/Makefile", "sh -n main.sh", "sh ./probe.sh"})
	left := filepath.Join("/tmp", "prove-left-"+filepath.Base(filepath.Dir(dir)))
	secret := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secret, []byte("hunter2"), 0o600); err != nil {
		t.Fatal(err)
	}
	probe := fmt.Sprintf(`if cat %s /proc/%d/environ 2>/dev/null | grep -aq hunter2; then echo READ IT; exit 9; fi
if kill -0 %d 2>/dev/null; then echo SIGNALLED IT; exit 9; fi
if [ -e %s ]; then echo LEFT BEHIND; exit 9; fi
touch %s
setsid sleep 300 >/dev/null 2>&1 &
sh -n main.sh
`, secret, os.Getpid(), os.Getpid(), left, left)
	if err := os.WriteFile(filepath.Join(dir, "shell-standard", "probe.sh"), []byte(probe), 0o644); err != nil {
		t.Fatal(err)
	}
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	runner := Runner{OnHost: true, User: user, Timeout: time.Minute}
	var out strings.Builder
	record, err := Prove(t.Context(), Options{Draft: dir, CI: ci, Runner: runner}, &out)
	if os.Getuid() != 0 {
		if err == nil || !strings.Contains(err.Error(), "needs root") {
			t.Errorf("without root: error %v", err)
		}
		return
	}
	if err != nil || !record.Proven {
		log, _ := os.ReadFile(filepath.Join(dir, scaffold.ProofDir, "check.log"))
		t.Fatalf("error %v\n%s\n%s", err, out.String(), log)
	}
	if n, err := runner.kill(); err != nil || n != 0 {
		t.Errorf("%d processes outlived the proof, error %v", n, err)
	}
}
