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

package gitlab

import (
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/oci/ocitest"
)

// fakeCI plays GitLab CI on the fake GitLab: each time an integration test
// waits, it ends the pipelines of what was pushed since.
type fakeCI struct {
	gl *gitlabtest.Host
	e  groupEnv
}

func (c *fakeCI) run(t *testing.T) {
	t.Helper()
	for _, p := range c.gl.TakePushes() {
		if p.Tag == "" {
			c.gl.SetStatus(p.Project, p.SHA, "check", "success")
			c.gl.StartPipeline(p.Project, p.SHA, p.Branch, false, "push", gitlabtest.Job{Name: "check", Status: "pending"})
			continue
		}
		namespace, name := p.Project[:strings.LastIndex(p.Project, "/")], p.Project[strings.LastIndex(p.Project, "/")+1:]
		repo := c.e.hostOf(t, namespace).Repository(name)
		job := gitlabtest.Job{Name: "release", Status: "success"}
		if name == manualName+"-service" {
			job.Name = "build-image"
			archive, _ := ocitest.TwoPlatforms(t)
			c.e.release(t, repo, p.Tag, p.SHA, "", "image.oci.tar", string(archive))
			if got, err := c.e.hostOf(t, namespace).PublishImage(t.Context(), repo, p.Tag); err != nil || got.Digest == "" {
				t.Fatalf("PublishImage() = %+v, %v", got, err)
			}
		} else {
			unit := name
			if strings.Contains(p.Tag, "/") {
				unit = manualName + "-orders"
			}
			c.release(t, p, unit)
		}
		c.gl.StartPipeline(p.Project, p.SHA, p.Tag, true, "push", job)
	}
}

// release makes the release a scaffolded release job makes: a binary and
// SHA256SUMS.
func (c *fakeCI) release(t *testing.T, p gitlabtest.Push, unit string) {
	t.Helper()
	file := unit + "_linux_amd64"
	if err := c.gl.AddRelease(p.Project, p.Tag, p.SHA, "", file, "binary"); err != nil {
		t.Fatal(err)
	}
	if err := c.gl.LinkAsset(p.Project, p.Tag, "SHA256SUMS", "0  "+file+"\n"); err != nil {
		t.Fatal(err)
	}
}

// TestGroupHarness369 covers #369: make test-gitlab's own code, run against
// the fake GitLab as if it were a test group. Agents never reach a real
// one, so this is where a mistake in making and removing the subgroups, or
// in what the tests expect, shows before a person spends a run on it.
//
//nolint:paralleltest // t.Setenv names the fake group; its last subtests check what the suites before them left
func TestGroupHarness369(t *testing.T) {
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	gl.AddGroup("thopus-test")
	gl.AddUser("grace", "token-of-grace")
	reg := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(reg.Close)
	gl.SetRegistry(strings.TrimPrefix(reg.URL, "http://"))
	t.Setenv("THOPUS_GITLAB_GROUP", "thopus-test")
	t.Setenv("THOPUS_GITLAB_TOKEN", hostToken)
	t.Setenv("THOPUS_GITLAB_URL", gl.URL())
	t.Setenv("THOPUS_GITLAB_OUTSIDE_LOGIN", "grace")
	// The fake delivers to the hook's URL itself, so two local names of one
	// free port stand in for the two public bases.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	t.Setenv("THOPUS_GITLAB_HOOK_BASES", "http://127.0.0.1:"+port+" http://localhost:"+port)
	t.Setenv("THOPUS_GITLAB_HOOK_PORT", port)
	ci := &fakeCI{gl: gl, e: newGroupEnv(t)}
	wait := integrationWait
	t.Cleanup(func() { integrationWait = wait })
	integrationWait = func(time.Duration) { ci.run(t) }

	suites := []struct {
		name string
		run  func(*testing.T)
	}{
		{"GitHost", TestGitHostContractIntegration}, {"Issues", TestIssuesContractIntegration},
		{"CI", TestCIContractIntegration}, {"Registry", TestRegistryContractIntegration},
		{"AgentAccess", TestAgentAccessContractIntegration}, {"Events", TestEventsContractIntegration},
	}
	for _, s := range suites {
		t.Run(s.name, s.run)
	}
	t.Run("the suites leave no subgroup", func(t *testing.T) {
		var left []map[string]any
		ci.e.call(t, http.MethodGet, "/groups/thopus-test/subgroups", nil, &left, http.StatusOK)
		if len(left) != 0 {
			t.Errorf("the suites left %v", left)
		}
	})

	// The rendered repositories, kept from one test to the next, then again.
	t.Setenv("THOPUS_GITLAB_KEEP", manualName+"-units")
	for _, again := range []string{"", ", again"} {
		t.Run("Gate"+again, TestUnitGateIntegration)
		t.Run("Release"+again, TestUnitReleaseIntegration)
	}
	t.Run("FolderRelease", TestUnitFolderReleaseIntegration)
	t.Run("Image", TestUnitImageIntegration)

	// As on the free tier.
	gl.NoGroupHooks()
	gl.NoProjectTokens()
	t.Run("Events without group hooks", TestEventsContractIntegration)
	t.Run("AgentTokenRefusal", TestAgentTokenRefusalIntegration)
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("make test-gitlab made calls the fake GitLab doesn't serve: %q", calls)
	}
}
