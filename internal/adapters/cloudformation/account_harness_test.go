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

package cloudformation

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAccountHarness361 runs what the AWS sitting runs against a
// development account (#361) on the fake AWS: the refusals before the
// bootstrap, the ship, the app's address, which a server here plays, and
// the stack in a second region (#757).
//
//nolint:paralleltest // it sets the environment and the tests' clients
func TestAccountHarness361(t *testing.T) {
	w := newWorld(t)
	a, _ := w.account("AKIAUSER", "development", false)
	accountClients = w.aws.clients
	wait := accountWait
	accountWait = func(time.Duration) {}
	t.Cleanup(func() { accountClients, accountWait = nil, wait })

	t.Setenv("THOPUS_AWS_ACCOUNT", a.id)
	t.Setenv("THOPUS_AWS_REGION", testRegion)
	t.Setenv("THOPUS_AWS_ACCESS_KEY_ID", "AKIAUSER")
	t.Setenv("THOPUS_AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("THOPUS_AWS_DIST", distFolder(t, "aws-lambda-ts"))
	run := func(name string, test func(*testing.T)) {
		t.Helper()
		if !t.Run(name, test) {
			t.FailNow()
		}
	}

	run("refusals", TestAccountRefusalsIntegration)
	if len(a.executions) != 0 {
		t.Fatalf("the refusals ran %d change sets", len(a.executions))
	}
	w.aws.bootstrap(a, w.aws.bootstrapVersion, map[string]string{})
	run("ship", TestAccountShipIntegration)

	app := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "/"+testRegion+"/execute-api/aws4_request") {
			http.Error(rw, `{"message":"Forbidden"}`, http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(rw, `{"id":"manual","name":"receipt","quantity":3}`)
	}))
	t.Cleanup(app.Close)
	for name, st := range a.stacks {
		if name != toolkitStack {
			st.outputs["EntryPoint"] = app.URL
		}
	}
	run("app", TestAccountAppIntegration)

	t.Setenv("THOPUS_AWS_VERSION", "v0.0.2")
	run("next version", TestAccountShipIntegration)
	if got := a.appExecutions("webshop/thopus-manual-app"); got != 2 {
		t.Errorf("two versions, each shipped again, ran %d change sets, want 2", got)
	}

	// #757: production, with its backups in a second region.
	t.Setenv("THOPUS_AWS_VERSION", "")
	t.Setenv("THOPUS_AWS_TIER", "production")
	t.Setenv("THOPUS_AWS_COPY_REGION", copyRegion)
	t.Setenv("THOPUS_AWS_DIST", distFolder(t, copyFramework))
	run("copy refusal", TestAccountCopyRefusalIntegration)
	if a.stacks[mainStack] != nil {
		t.Fatal("the app shipped before the second region's bootstrap")
	}
	w.aws.bootstrap(a.in(copyRegion), w.aws.bootstrapVersion, nil)
	run("copy", TestAccountCopyIntegration)
	if a.stacks[mainStack] == nil || a.in(copyRegion).stacks[copyStack] == nil {
		t.Error("a stack isn't in its region")
	}
}

// distFolder is a folder with the release files of a fixture.
func distFolder(t *testing.T, framework string) string {
	t.Helper()
	dist := t.TempDir()
	for _, f := range fixtureFiles(t, framework) {
		body, _, err := f.Open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dist, f.Name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dist
}
