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

// Package gitea holds the tests of the chart's Gitea that need a real Gitea
// but no cluster: make test-gitea runs them against the local Gitea
// (hack/gitea-local.sh).
package gitea

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestGiteaOIDCSignInIntegration is #613, Gitea's half of single sign-on
// (docs/plans/hosted-dedicated.md, decision 4), against a fake OpenID
// Connect issuer on localhost (discovery, keys, token and userinfo
// endpoints, as ui/test/decide.e2e.mjs fakes one for the UI):
//   - the seed makes the team groupTeamMap names;
//   - the chart's sign-in step adds Gitea's sign-in for the issuer, and a
//     second run finds the same source and adds none;
//   - a person of the issuer signs in, Gitea signs them up, and their group
//     puts them in the team;
//   - password sign-up is refused.
//
// It needs the local Gitea's CLI, so it runs only under make test-gitea
// with the local Gitea (THOPUS_GITEA_LOCAL=1), which also sets sign-up as
// the chart does with gitea.auth.oidc.
//
//nolint:paralleltest // a sequence: the team, then the source, then a sign-in through both
func TestGiteaOIDCSignInIntegration(t *testing.T) {
	t.Parallel()
	admin := localAdmin(t)
	base := admin.base
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	n := time.Now().UnixNano()
	org := fmt.Sprintf("it-sso-%d", n)
	// A source of its own: a running Gitea keeps each source's provider by
	// name until it restarts, so it would not see an update of a source it
	// already used (in the chart the step runs before Gitea starts).
	sourceName := fmt.Sprintf("it-sso-%d", n)
	person := fmt.Sprintf("ada-%d", n)
	issuer := newFakeIssuer(t, claims{
		"sub":            person,
		"email":          person + "@example.com",
		"email_verified": true,
		"name":           "Ada Lovelace",
		"groups":         []string{"builders-group"},
	})
	teamMap := fmt.Sprintf(`{"builders-group":{%q:["builders"]}}`, org)

	newOrg := fmt.Sprintf(`{"username":%q}`, org)
	if code := admin.call(ctx, t, http.MethodPost, "/orgs", newOrg, nil); code != http.StatusCreated {
		t.Fatalf("creating organization %s: HTTP %d", org, code)
	}

	root := filepath.Join("..", "..")
	t.Run("the seed makes the team the map names", func(t *testing.T) {
		for range 2 {
			run(ctx, t, filepath.Join(root, "hack", "seed", "seed.sh"), append(admin.seedEnv(),
				"TEMPLATES_DIR="+filepath.Join(root, "templates"), "PROJECTS=", "RUNNER_SECRET=",
				"TEAM_MAP="+teamMap))
		}
		if admin.teamID(ctx, t, org, "builders") == 0 {
			t.Fatalf("no team builders in %s after the seed", org)
		}
	})

	var ids []string
	t.Run("the sign-in step adds the source once", func(t *testing.T) {
		env := make([]string, 0, 8)
		env = append(env,
			"OIDC_NAME="+sourceName, "OIDC_ISSUER_URL="+issuer.url, "OIDC_CLIENT_ID=gitea",
			"OIDC_CLIENT_SECRET="+issuer.secret, "OIDC_SCOPES=openid email profile groups",
			"OIDC_GROUPS_CLAIM=groups", "OIDC_GROUP_TEAM_MAP="+teamMap,
		)
		source := regexp.MustCompile(`(?i)sign-in ` + sourceName + ` \(source (\d+)\)`)
		for range 2 {
			out := run(ctx, t, filepath.Join(root, "hack", "gitea-local.sh"), append(env, "GITEA="+os.Getenv("GITEA")))
			m := source.FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("the sign-in step named no source:\n%s", out)
			}
			ids = append(ids, m[1])
		}
		if ids[0] != ids[1] {
			t.Fatalf("the second run used source %s, the first %s: want one source", ids[1], ids[0])
		}
		page := get(ctx, t, http.DefaultClient, base+"/user/login")
		if got := strings.Count(page, "/user/oauth2/"+sourceName+`"`); got != 1 {
			t.Fatalf("the sign-in page links %d times to /user/oauth2/%s, want once", got, sourceName)
		}
	})
	if len(ids) != 2 {
		t.FailNow()
	}

	t.Run("a person signs in, is signed up and joins their group's team", func(t *testing.T) {
		jar, _ := cookiejar.New(nil)
		browser := &http.Client{Jar: jar}
		get(ctx, t, browser, base+"/user/oauth2/"+sourceName)
		if !issuer.signedIn() {
			t.Fatal("Gitea never fetched a token from the issuer")
		}
		if code := admin.call(ctx, t, http.MethodGet, "/users/"+person, "", nil); code != http.StatusOK {
			t.Fatalf("user %s after signing in: HTTP %d, want 200", person, code)
		}
		team := admin.teamID(ctx, t, org, "builders")
		member := fmt.Sprintf("/teams/%d/members/%s", team, person)
		if code := admin.call(ctx, t, http.MethodGet, member, "", nil); code != http.StatusOK {
			t.Fatalf("%s in team %s/builders: HTTP %d, want 200 (groupTeamMap)", person, org, code)
		}
		// Signed in: the home page names the person.
		if home := get(ctx, t, browser, base+"/"); !strings.Contains(home, person) {
			t.Fatalf("the home page after signing in doesn't name %s", person)
		}
	})

	t.Run("password sign-up is refused", func(t *testing.T) {
		page := get(ctx, t, http.DefaultClient, base+"/user/sign_up")
		if !strings.Contains(page, "Registration is disabled") {
			t.Fatal("the sign-up page offers to register")
		}
		name := fmt.Sprintf("mallory-%d", n)
		form := url.Values{"user_name": {name}, "email": {name + "@example.com"},
			"password": {"Correct-Horse-9"}, "retype": {"Correct-Horse-9"}}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/user/sign_up", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("POST /user/sign_up: HTTP %d, want 403", resp.StatusCode)
		}
		if code := admin.call(ctx, t, http.MethodGet, "/users/"+name, "", nil); code != http.StatusNotFound {
			t.Fatalf("user %s after a password sign-up: HTTP %d, want 404", name, code)
		}
	})
}

// TestSeedUsesItsOwnOrganizationsIntegration: what the seed goes by to know the
// organizations it made (docs/design.md, "The seed uses only the organizations it made") is
// what the real server says. The seed's shell test has every case, on a stand-in.
//
//nolint:paralleltest // a sequence: what is refused is then adopted
func TestSeedUsesItsOwnOrganizationsIntegration(t *testing.T) {
	t.Parallel()
	admin := localAdmin(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// No templates: the seed pushes none, and is done in a second.
	templates, creds := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(templates, "versions.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	seed := func(projects ...string) (string, error) {
		cmd := exec.CommandContext(ctx, filepath.Join("..", "..", "hack", "seed", "seed.sh"))
		cmd.Env = append(append(os.Environ(), admin.seedEnv()...), "TEMPLATES_DIR="+templates,
			"CREDENTIALS_DIR="+creds, "PROJECTS="+strings.Join(projects, " "))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	seeded := func(project string) bool {
		_, err := os.Stat(filepath.Join(creds, project+".env"))
		return err == nil
	}
	want := func(t *testing.T, code int, method, path, body string, out any) {
		t.Helper()
		if got := admin.call(ctx, t, method, path, body, out); got != code {
			t.Fatalf("%s %s: HTTP %d, want %d", method, path, got, code)
		}
	}

	n := time.Now().UnixNano()
	person, theirs, ours := fmt.Sprintf("it-ada-%d", n), fmt.Sprintf("it-hers-%d", n), fmt.Sprintf("it-ours-%d", n)
	want(t, http.StatusCreated, http.MethodPost, "/admin/users", fmt.Sprintf(
		`{"username":%q,"email":%q,"password":%q,"must_change_password":false}`,
		person, person+"@example.com", rand.Text()), nil)

	// Ada makes one, makes the admin an owner too, and leaves it.
	var made struct{ ID int64 }
	want(t, http.StatusCreated, http.MethodPost, "/admin/users/"+person+"/orgs",
		fmt.Sprintf(`{"username":%q,"description":%q}`, theirs, "Unit repositories of project "+theirs), &made)
	owners := fmt.Sprintf("/teams/%d/members/", admin.teamID(ctx, t, theirs, "Owners"))
	want(t, http.StatusNoContent, http.MethodPut, owners+admin.username, "", nil)
	want(t, http.StatusNoContent, http.MethodDelete, owners+person, "", nil)

	variable := "THOPUS_ORG_" + strings.ToUpper(strings.ReplaceAll(theirs, "-", "_"))
	t.Run("another's stops its project alone", func(t *testing.T) {
		out, err := seed(theirs, ours)
		if err == nil || !strings.Contains(out, fmt.Sprintf("add a variable %s with the value %d", variable, made.ID)) {
			t.Fatalf("the seed: %v, want it to fail and say how to use %s:\n%s", err, theirs, out)
		}
		if seeded(theirs) || !seeded(ours) {
			t.Fatalf("credentials for %s: %t, for %s: %t, want only the second", theirs, seeded(theirs), ours, seeded(ours))
		}
	})
	asAdmin := func(t *testing.T, method, name, body string) {
		t.Helper()
		// The variables of the admin's own account take the password: the token has no scope for them.
		req, err := http.NewRequestWithContext(ctx, method,
			admin.base+"/api/v1/user/actions/variables/"+name, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(admin.username, admin.password)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s variable %s: HTTP %d", method, name, resp.StatusCode)
		}
	}
	t.Run("the admin's word adopts it", func(t *testing.T) {
		asAdmin(t, http.MethodPost, variable, fmt.Sprintf(`{"value":"%d"}`, made.ID))
		if out, err := seed(theirs, ours); err != nil || !seeded(theirs) {
			t.Fatalf("the seed: %v, credentials %t, want both projects set up:\n%s", err, seeded(theirs), out)
		}
	})
	t.Run("one of a release that noted nothing is known", func(t *testing.T) {
		note := "THOPUS_ORG_" + strings.ToUpper(strings.ReplaceAll(ours, "-", "_"))
		asAdmin(t, http.MethodDelete, note, "")
		if out, err := seed(ours); err != nil {
			t.Fatalf("the seed: %v\n%s", err, out)
		}
		asAdmin(t, http.MethodGet, note, "")
	})
}

// run runs script with env added and "oidc" when it is gitea-local.sh, and
// returns its output; it fails the test when the script fails.
func run(ctx context.Context, t *testing.T, script string, env []string) string {
	t.Helper()
	var args []string
	if filepath.Base(script) == "gitea-local.sh" {
		args = []string{"oidc"}
	}
	cmd := exec.CommandContext(ctx, script, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
	return string(out)
}

// get fetches target with client, following redirects, and returns the body
// of a 200; anything else fails the test.
func get(ctx context.Context, t *testing.T, client *http.Client, target string) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: HTTP %d at %s:\n%.2000s", target, resp.StatusCode, resp.Request.URL, body)
	}
	return string(body)
}

// giteaAdmin calls the Gitea API as the admin.
type giteaAdmin struct{ base, username, password, token string }

// localAdmin is the one of the local server; without it the test skips.
func localAdmin(t *testing.T) (a giteaAdmin) {
	t.Helper()
	base := strings.TrimSuffix(os.Getenv("THOPUS_GITEA_URL"), "/")
	if base == "" || os.Getenv("THOPUS_GITEA_LOCAL") != "1" {
		t.Skip("THOPUS_GITEA_URL and THOPUS_GITEA_LOCAL=1 not set: make test-gitea sets them")
	}
	a.base, a.token = base, os.Getenv("THOPUS_GITEA_TOKEN")
	a.username, a.password = os.Getenv("THOPUS_GITEA_USERNAME"), os.Getenv("THOPUS_GITEA_PASSWORD")
	return a
}

// seedEnv is how hack/seed/seed.sh signs in as the admin.
func (a giteaAdmin) seedEnv() []string {
	return []string{"GITEA_URL=" + a.base, "GITEA_USERNAME=" + a.username, "GITEA_PASSWORD=" + a.password}
}

// call makes one API call; out, when not nil, takes a 2xx's JSON.
func (a giteaAdmin) call(ctx context.Context, t *testing.T, method, path, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, method, a.base+"/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "token "+a.token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil && resp.StatusCode/100 == 2 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

// teamID is the ID of team in org, 0 if it has none.
func (a giteaAdmin) teamID(ctx context.Context, t *testing.T, org, team string) int64 {
	t.Helper()
	var found struct {
		Data []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	search := "/orgs/" + org + "/teams/search?q=" + url.QueryEscape(team)
	if code := a.call(ctx, t, http.MethodGet, search, "", &found); code != http.StatusOK {
		t.Fatalf("searching the teams of %s: HTTP %d", org, code)
	}
	for _, d := range found.Data {
		if d.Name == team {
			return d.ID
		}
	}
	return 0
}

type claims map[string]any

// fakeIssuer is an OpenID Connect issuer with one person, who is signed in
// at once: its authorization endpoint sends the browser straight back with
// a code, which its token endpoint takes once.
type fakeIssuer struct {
	url    string
	key    *rsa.PrivateKey
	person claims
	// secret is what Gitea's client signs in with.
	secret string

	mu     sync.Mutex
	codes  map[string]bool
	tokens int
}

func newFakeIssuer(t *testing.T, person claims) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIssuer{key: key, person: person, secret: rand.Text(), codes: map[string]bool{}}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	f.url = server.URL
	return f
}

func (f *fakeIssuer) signedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokens > 0
}

func (f *fakeIssuer) serve(w http.ResponseWriter, r *http.Request) {
	writeJSON := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		writeJSON(map[string]any{
			"issuer":                                f.url,
			"authorization_endpoint":                f.url + "/authorize",
			"token_endpoint":                        f.url + "/token",
			"userinfo_endpoint":                     f.url + "/userinfo",
			"jwks_uri":                              f.url + "/keys",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"scopes_supported":                      []string{"openid", "email", "profile", "groups"},
			"claims_supported":                      []string{"sub", "email", "name", "groups"},
		})
	case "/keys":
		writeJSON(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256",
			"n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	case "/authorize":
		q := r.URL.Query()
		if q.Get("client_id") != "gitea" || q.Get("response_type") != "code" {
			http.Error(w, "unknown client or response type", http.StatusBadRequest)
			return
		}
		if !strings.Contains(" "+q.Get("scope")+" ", " groups ") {
			http.Error(w, "the groups scope was not asked for", http.StatusBadRequest)
			return
		}
		code := b64([]byte(fmt.Sprint(time.Now().UnixNano())))
		f.mu.Lock()
		f.codes[code] = true
		f.mu.Unlock()
		back, err := url.Parse(q.Get("redirect_uri"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		bq := back.Query()
		bq.Set("code", code)
		bq.Set("state", q.Get("state"))
		back.RawQuery = bq.Encode()
		http.Redirect(w, r, back.String(), http.StatusFound)
	case "/token":
		_ = r.ParseForm()
		id, secret, ok := r.BasicAuth()
		if !ok {
			id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		}
		code := r.PostForm.Get("code")
		f.mu.Lock()
		valid := f.codes[code]
		delete(f.codes, code)
		if valid {
			f.tokens++
		}
		f.mu.Unlock()
		if id != "gitea" || secret != f.secret || !valid {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		writeJSON(map[string]any{
			"access_token": "access-" + code, "token_type": "Bearer", "expires_in": 300,
			"id_token": f.idToken(),
		})
	case "/userinfo":
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer access-") {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		writeJSON(f.person)
	default:
		http.NotFound(w, r)
	}
}

// idToken is the person's ID token, signed RS256 with the issuer's key.
func (f *fakeIssuer) idToken() string {
	now := time.Now()
	c := claims{"iss": f.url, "aud": "gitea", "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}
	maps.Copy(c, f.person)
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	payload, _ := json.Marshal(c)
	signed := b64(header) + "." + b64(payload)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return signed + "." + b64(sig)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
