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
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// noMypyCache is where the check workflow puts mypy's cache: nowhere.
const noMypyCache = "/dev/null"

// TestPythonCheckKeepsNoMypyCache967 covers #967: on every CI system each job
// of python-standard's check runs mypy without its cache on disk, since on the
// factory's runner the checkout is in memory and no later job reads the
// cache. The files make check reads name no cache folder, so on a person's
// machine mypy keeps its own.
func TestPythonCheckKeepsNoMypyCache967(t *testing.T) {
	t.Parallel()
	const standard = "python-standard"
	typ, sides := standardCombo(t, standard)
	for _, name := range []string{model.CIGiteaActions, model.CIGitHubActions, model.CIGitLabCI} {
		ci, err := model.CIByName(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, checks := range []string{model.ChecksEveryChange, model.ChecksBeforeRelease} {
			t.Run(name+" with "+checks, func(t *testing.T) {
				t.Parallel()
				in, layers := loadCombo(t, typ, sides, checks)
				in.CI = ci
				layer := layers[slices.IndexFunc(layers, func(l Layer) bool { return l.Name == standard })]
				files, err := RenderLayer(in, layer)
				if err != nil {
					t.Fatal(err)
				}
				envs := checkJobEnvs(t, name, files[ci.Dir()+"workflows/check.yaml"].Data)
				if want := map[string]int{model.ChecksEveryChange: 1, model.ChecksBeforeRelease: 2}[checks]; len(envs) != want {
					t.Fatalf("the check has %d jobs, want %d", len(envs), want)
				}
				for id, env := range envs {
					if got := env["MYPY_CACHE_DIR"]; got != noMypyCache {
						t.Errorf("job %s has MYPY_CACHE_DIR=%q, want %s", id, got, noMypyCache)
					}
				}
				for _, path := range []string{"Makefile", "mypy.ini"} {
					data := string(files[path].Data)
					if data == "" {
						t.Errorf("%s writes no %s", standard, path)
					}
					if strings.Contains(strings.ToLower(data), "cache") {
						t.Errorf("%s names a cache: make check on a person's machine keeps mypy's own", path)
					}
				}
			})
		}
	}
}

// checkJobEnvs is the environment of each job of a check workflow, by the
// job's id. A GitLab job takes the variables of the hidden job it extends.
func checkJobEnvs(t *testing.T, ci string, data []byte) map[string]map[string]string {
	t.Helper()
	envs := map[string]map[string]string{}
	if ci != model.CIGitLabCI {
		var w workflow
		if err := yaml.Unmarshal(data, &w); err != nil {
			t.Fatal(err)
		}
		for id, job := range w.Jobs {
			envs[id] = job.Env
		}
		return envs
	}
	var jobs map[string]struct {
		Extends   string            `yaml:"extends"`
		Variables map[string]string `yaml:"variables"`
	}
	if err := yaml.Unmarshal(data, &jobs); err != nil {
		t.Fatal(err)
	}
	for id, job := range jobs {
		if !strings.HasPrefix(id, ".") {
			envs[id] = jobs[job.Extends].Variables
		}
	}
	return envs
}
