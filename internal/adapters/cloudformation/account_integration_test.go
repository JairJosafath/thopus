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
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Deployer against a real development account (#361), as
// docs/guides/aws.md takes a person there. hack/manual/aws.sh makes what the
// account needs, runs these one at a time and removes it all; without
// THOPUS_AWS_ACCOUNT each skips. TestAccountHarness361 runs them on the fake
// AWS. Agents never hold an AWS credential.
//
//	THOPUS_AWS_ACCOUNT, THOPUS_AWS_REGION   the target
//	THOPUS_AWS_ACCESS_KEY_ID, THOPUS_AWS_SECRET_ACCESS_KEY,
//	THOPUS_AWS_SESSION_TOKEN                the credential
//	THOPUS_AWS_DIST                         the folder of a release's files: make dist of a rendered Unit
//	THOPUS_AWS_VERSION, THOPUS_AWS_TIER     v0.0.1 and development without them
//	THOPUS_AWS_COPY_REGION                  where a production release's backups are copied to (#757)

// accountClients are the clients the tests ship with: AWS's own when nil.
// accountWait passes the time between two looks. The harness sets both.
var (
	accountClients NewClients
	accountWait    = func(d time.Duration) { time.Sleep(d) }
)

// accountEnv is the account, a target of it and the release to ship there.
type accountEnv struct {
	d       *Deployer
	target  ports.Target
	release ports.Shipment
}

func newAccountEnv(t *testing.T) accountEnv {
	t.Helper()
	account := os.Getenv("THOPUS_AWS_ACCOUNT")
	if account == "" {
		t.Skip("THOPUS_AWS_ACCOUNT not set: hack/manual.sh run aws runs this against a development account")
	}
	tier := cmp.Or(os.Getenv("THOPUS_AWS_TIER"), "development")
	e := accountEnv{d: New(accountClients), target: ports.Target{Name: "webshop/aws-" + tier, Member: "cloudFormation",
		Tier: tier, Settings: map[string]string{model.CloudFormationSettingRegion: os.Getenv("THOPUS_AWS_REGION"),
			model.CloudFormationSettingAccount: account},
		Secret: map[string][]byte{accessKeyIDKey: []byte(os.Getenv("THOPUS_AWS_ACCESS_KEY_ID")),
			secretAccessKeyKey: []byte(os.Getenv("THOPUS_AWS_SECRET_ACCESS_KEY")),
			sessionTokenKey:    []byte(os.Getenv("THOPUS_AWS_SESSION_TOKEN"))}}}
	e.release = ports.Shipment{App: "webshop/thopus-manual-app", DisplayName: "thopus-manual-app",
		Version: cmp.Or(os.Getenv("THOPUS_AWS_VERSION"), "v0.0.1"), Files: distFiles(t, os.Getenv("THOPUS_AWS_DIST"))}
	// A key made a moment ago takes IAM a while to know.
	e.eventually(t, 3*time.Minute, "AWS takes the key", func(ctx context.Context) (bool, error) {
		err := e.d.Check(ctx, e.target)
		if errors.Is(err, ports.ErrCredentialRefused) {
			t.Logf("not yet: %v", err)
			return false, nil
		}
		return err == nil, err
	})
	return e
}

// distFiles are the files of folder dir, as the release holds them.
func distFiles(t *testing.T, dir string) []ports.File {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "[^.]*"))
	if err != nil || dir == "" || len(paths) == 0 {
		t.Fatalf("THOPUS_AWS_DIST %q holds no release files: %v", dir, err)
	}
	out := make([]ports.File, 0, len(paths))
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ports.File{Name: filepath.Base(p), Size: info.Size(),
			Open: func(context.Context) (io.ReadCloser, int64, error) {
				f, err := os.Open(p)
				return f, info.Size(), err
			}})
	}
	return out
}

// eventually looks every ten seconds until done, and fails t after long, or
// when done errs.
func (e accountEnv) eventually(t *testing.T, long time.Duration, what string,
	done func(ctx context.Context) (bool, error)) {
	t.Helper()
	const pause = 10 * time.Second
	for waited := time.Duration(0); ; waited += pause {
		ok, err := done(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if ok {
			return
		}
		if waited >= long {
			t.Fatalf("%s: not within %s", what, long)
		}
		accountWait(pause)
	}
}

// ship ships the release as the operator does, a step a poll, until State
// says it is Deployed.
func (e accountEnv) ship(t *testing.T) ports.DeployState {
	t.Helper()
	var st ports.DeployState
	said := ""
	e.eventually(t, 40*time.Minute, "shipping "+e.release.Version, func(ctx context.Context) (bool, error) {
		if err := e.d.Ship(ctx, e.target, e.release); err != nil {
			return false, err
		}
		var err error
		if st, err = e.d.State(ctx, e.target, e.release.App, e.release.Version); err != nil {
			return false, err
		}
		if now := fmt.Sprintf("%s %s %s %s", st.Version, st.Phase, st.Reason, st.Message); now != said {
			said = now
			t.Logf("state: %s", now)
		}
		if st.Phase == ports.PhaseFailed {
			return false, fmt.Errorf("the deploy failed: %s: %s", st.Reason, st.Message)
		}
		return st.Phase == ports.PhaseDeployed && st.Version == e.release.Version, nil
	})
	return st
}

// refused ships once and returns the ErrPrerequisiteMissing it must give.
func (e accountEnv) refused(t *testing.T) error {
	t.Helper()
	var refusal error
	e.eventually(t, 3*time.Minute, "AWS takes the key's policy", func(ctx context.Context) (bool, error) {
		err := e.d.Ship(ctx, e.target, e.release)
		switch {
		case errors.Is(err, ports.ErrPrerequisiteMissing):
			refusal = err
			return true, nil
		case errors.Is(err, ports.ErrCredentialRefused):
			t.Logf("not yet: %v", err)
			return false, nil
		case err == nil:
			return false, errors.New("Ship() went on, want ErrPrerequisiteMissing")
		}
		return false, err
	})
	return refusal
}

// TestAccountRefusalsIntegration: a key of another account, and an account
// without the bootstrap, are refused in words that name them.
//
//nolint:paralleltest // it reads the environment and the harness's clients
func TestAccountRefusalsIntegration(t *testing.T) {
	e := newAccountEnv(t)
	other := e.target
	other.Settings = map[string]string{model.CloudFormationSettingRegion: e.target.Settings[model.CloudFormationSettingRegion],
		model.CloudFormationSettingAccount: "000000000000"}
	err := e.d.Check(t.Context(), other)
	if !errors.Is(err, ports.ErrCredentialRefused) || !strings.Contains(err.Error(), "000000000000") {
		t.Errorf("Check() of another account = %v, want ErrCredentialRefused naming it", err)
	}
	t.Logf("another account: %v", err)

	err = e.refused(t)
	for _, want := range []string{"cdk bootstrap aws://", e.target.Settings[model.CloudFormationSettingAccount],
		e.target.Settings[model.CloudFormationSettingRegion]} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q lacks %q", err, want)
		}
	}
	t.Logf("before the bootstrap: %v", err)
	st, err := e.d.State(t.Context(), e.target, e.release.App, e.release.Version)
	if err != nil || st != (ports.DeployState{}) {
		t.Errorf("State() = %+v, %v; want nothing deployed", st, err)
	}
}

// TestAccountShipIntegration ships the release until it runs, and shipping
// it again starts nothing.
//
//nolint:paralleltest // it reads the environment and the harness's clients
func TestAccountShipIntegration(t *testing.T) {
	e := newAccountEnv(t)
	st := e.ship(t)
	if st.URL == "" {
		t.Error("State() has no address")
	}
	t.Logf("%s runs at %s", st.Version, st.URL)
	last := func() string {
		t.Helper()
		ses, err := e.d.session(e.target)
		if err != nil {
			t.Fatal(err)
		}
		stacks, err := appStacks(t.Context(), ses.clients.CloudFormation, e.release.App, e.target.Tier)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, s := range stacks {
			fmt.Fprintf(&b, "%s %s, last change set %s; ", aws.ToString(s.StackName), s.StackStatus, aws.ToString(s.ChangeSetId))
		}
		return b.String()
	}
	before := last()
	for range 2 {
		if err := e.d.Ship(t.Context(), e.target, e.release); err != nil {
			t.Fatal(err)
		}
	}
	if after := last(); after != before {
		t.Errorf("shipping %s again changed the stacks from %q to %q", st.Version, before, after)
	}
	t.Logf("shipped again, nothing new: %s", before)
}

// TestAccountAppIntegration: what State calls the app's address answers a
// request signed with AWS credentials, and no other. The credential is one
// that may call it, not the factory's.
//
//nolint:paralleltest // it reads the environment and the harness's clients
func TestAccountAppIntegration(t *testing.T) {
	e := newAccountEnv(t)
	st, err := e.d.State(t.Context(), e.target, e.release.App, e.release.Version)
	if err != nil || st.Phase != ports.PhaseDeployed {
		t.Fatalf("State() = %+v, %v; want the app Deployed", st, err)
	}
	item := strings.TrimSuffix(st.URL, "/") + "/items/manual"
	const body = `{"name":"receipt","quantity":3}`
	if status, said := e.request(t, http.MethodGet, item, "", false); status != http.StatusForbidden {
		t.Errorf("an unsigned request got HTTP %d %s, want 403", status, said)
	}
	status, said := e.request(t, http.MethodPut, item, body, true)
	if status/100 != 2 {
		t.Fatalf("a signed PUT got HTTP %d %s, want success", status, said)
	}
	status, said = e.request(t, http.MethodGet, item, "", true)
	if status != http.StatusOK || !strings.Contains(said, "receipt") {
		t.Fatalf("a signed GET got HTTP %d %s, want the item", status, said)
	}
	t.Logf("%s answers: unsigned 403, signed %s", item, said)
}

// request sends one request, signed for API Gateway when signed is set.
func (e accountEnv) request(t *testing.T, method, url, body string, signed bool) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if signed {
		cfg, err := targetConfig(e.target)
		if err != nil {
			t.Fatal(err)
		}
		creds, err := cfg.Credentials.Retrieve(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		if err := v4.NewSigner().SignHTTP(t.Context(), creds, req, hex.EncodeToString(sum[:]), "execute-api", cfg.Region,
			time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	client := http.Client{Timeout: time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	said, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(said)
}

// copyEnv is an accountEnv of a production release with a stack in the
// region THOPUS_AWS_COPY_REGION. It skips while the Deployer refuses one.
func copyEnv(t *testing.T) (e accountEnv, region string) {
	t.Helper()
	e, region = newAccountEnv(t), os.Getenv("THOPUS_AWS_COPY_REGION")
	// An address in a region AWS doesn't have: whatever the Deployer does
	// about regions, this ships nothing.
	nowhere := e.target
	nowhere.Settings = map[string]string{model.CloudFormationSettingRegion: "xx-nowhere-1"}
	files := releaseFiles(e.release.Files)
	assembly, err := model.ParseCDKAssembly(e.target.Tier, func(name string) ([]byte, error) {
		return files.read(t.Context(), name)
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range assembly.Stacks {
		found = found || region != "" && s.Region == region
	}
	if !found {
		t.Fatalf("the release has no stack in THOPUS_AWS_COPY_REGION %q", region)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := e.d.Ship(ctx, nowhere, e.release); err != nil && strings.Contains(err.Error(), "to its target's region only") {
		t.Skipf("the Deployer of this checkout ships no stack to a second region yet (#757): %v", err)
	}
	return e, region
}

// TestAccountCopyRefusalIntegration covers #757: before the second region
// has its bootstrap, the release is refused, naming that region.
//
//nolint:paralleltest // it reads the environment and the harness's clients
func TestAccountCopyRefusalIntegration(t *testing.T) {
	e, region := copyEnv(t)
	err := e.refused(t)
	if !strings.Contains(err.Error(), region) {
		t.Errorf("the refusal %q doesn't name %s", err, region)
	}
	t.Logf("before the bootstrap of %s: %v", region, err)
}

// TestAccountCopyIntegration covers #757: the stack of the second region
// ships there, and the app's own ships after it.
//
//nolint:paralleltest // it reads the environment and the harness's clients
func TestAccountCopyIntegration(t *testing.T) {
	e, region := copyEnv(t)
	st := e.ship(t)
	there := e.target
	there.Settings = map[string]string{model.CloudFormationSettingRegion: region}
	ses, err := e.d.session(there)
	if err != nil {
		t.Fatal(err)
	}
	stacks, err := appStacks(t.Context(), ses.clients.CloudFormation, e.release.App, e.target.Tier)
	if err != nil {
		t.Fatal(err)
	}
	if len(stacks) == 0 {
		t.Fatalf("%s has no stack of the app", region)
	}
	for _, s := range stacks {
		t.Logf("%s in %s is %s", aws.ToString(s.StackName), region, s.StackStatus)
	}
	t.Logf("%s runs at %s", st.Version, st.URL)
}
