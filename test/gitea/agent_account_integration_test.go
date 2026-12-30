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

package gitea

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	giteaadapter "github.com/JairJosafath/thopus/internal/adapters/gitea"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// TestGiteaAgentAccountsIntegration holds, on a real Gitea, what tells the
// accounts the operator made from any other: a person who signs in through
// OpenID Connect, as the chart's gitea.auth.oidc has it, keeps the account
// that has an agent's name, and the operator stops there; an account as every
// release's operator made it goes on being used, whatever its agent did.
func TestGiteaAgentAccountsIntegration(t *testing.T) {
	t.Parallel()
	base := strings.TrimSuffix(os.Getenv("THOPUS_GITEA_URL"), "/")
	if base == "" || os.Getenv("THOPUS_GITEA_LOCAL") != "1" {
		t.Skip("THOPUS_GITEA_URL and THOPUS_GITEA_LOCAL=1 not set: make test-gitea sets them for the local Gitea")
	}
	admin := giteaAdmin{base: base, username: os.Getenv("THOPUS_GITEA_USERNAME"),
		password: os.Getenv("THOPUS_GITEA_PASSWORD"), token: os.Getenv("THOPUS_GITEA_TOKEN")}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel) // the subtests run in parallel, after this function returns

	n := time.Now().UnixNano()
	org := fmt.Sprintf("it-acc-%d", n)
	newOrg := fmt.Sprintf(`{"username":%q}`, org)
	if code := admin.call(ctx, t, http.MethodPost, "/orgs", newOrg, nil); code != http.StatusCreated {
		t.Fatalf("creating organization %s: HTTP %d", org, code)
	}
	p, err := giteaadapter.Client{}.Provider(ports.Config{URL: base, Owner: org,
		Credentials: ports.Credentials{Username: admin.username, Token: admin.token}})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := p.EnsureRepository(ctx, "api", "whose account an agent gets")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("a person's account with an agent's name stays the person's", func(t *testing.T) {
		t.Parallel()
		person := fmt.Sprintf("ada-%d-agent", n)
		signIn(ctx, t, base, person)
		before := accountOf(ctx, t, admin, person)
		_, err := p.EnsureAgentAccess(ctx, repo, person)
		refusedAccount(t, "EnsureAgentAccess()", err)
		refusedAccount(t, "RevokeOldAgentTokens()", p.RevokeOldAgentTokens(ctx, person))
		refusedAccount(t, "RemoveAgentAccess()", p.RemoveAgentAccess(ctx, repo, person))
		if after := accountOf(ctx, t, admin, person); after != before {
			t.Errorf("the account changed from %+v to %+v", before, after)
		}
		collaborator := "/repos/" + org + "/api/collaborators/" + person
		if code := admin.call(ctx, t, http.MethodGet, collaborator, "", nil); code != http.StatusNotFound {
			t.Errorf("%s as a collaborator: HTTP %d, want 404", person, code)
		}

		// It stays theirs with an agent's settings too.
		settings := fmt.Sprintf(`{"login_name":%q,"source_id":0,"restricted":true,"visibility":"private"}`, person)
		if code := admin.call(ctx, t, http.MethodPatch, "/admin/users/"+person, settings, nil); code != http.StatusOK {
			t.Fatalf("changing %s: HTTP %d", person, code)
		}
		_, err = p.EnsureAgentAccess(ctx, repo, person)
		refusedAccount(t, "EnsureAgentAccess() of one with an agent's settings", err)

		// Renamed, as the message says, it leaves the name to the operator.
		if code := admin.call(ctx, t, http.MethodPost, "/admin/users/"+person+"/rename",
			fmt.Sprintf(`{"new_username":%q}`, person+"-1"), nil); code != http.StatusNoContent {
			t.Fatalf("renaming %s: HTTP %d", person, code)
		}
		if _, err := p.EnsureAgentAccess(ctx, repo, person); err != nil {
			t.Fatalf("EnsureAgentAccess() once the person's account has another name = %v", err)
		}
		if made := accountOf(ctx, t, admin, person); made.ID == before.ID {
			t.Error("the agent works as the person's account")
		}
	})

	accounts, ok := p.(ports.AgentAccounts)
	if !ok {
		t.Fatal("Gitea's adapter is no ports.AgentAccounts")
	}
	if !signedIn(ctx, t, base, ports.Credentials{Username: admin.username, Token: admin.password}) {
		t.Fatal("the sign-in page refuses the admin's password, so it tells nothing of a token")
	}
	// An agent's work must leave its account the operator's: an account taken
	// for another's after a run would stop its Unit.
	for _, tc := range []struct {
		name, prefix string

		mint func(t *testing.T, repo ports.Repository, user string) ports.Credentials
	}{
		{"an account the operator makes", "new", func(t *testing.T, repo ports.Repository, user string) ports.Credentials {
			creds, err := p.EnsureAgentAccess(ctx, repo, user)
			if err != nil {
				t.Fatalf("EnsureAgentAccess() = %v", err)
			}
			return creds
		}},
		{"an account that an earlier release made", "old", func(t *testing.T, repo ports.Repository,
			user string) ports.Credentials {
			return earlierRelease(ctx, t, admin, repo, user)
		}},
	} {
		t.Run(tc.name+" stays the agent's through its work", func(t *testing.T) {
			t.Parallel()
			user := fmt.Sprintf("%s-%d-agent", tc.prefix, n)
			repo, err := p.EnsureRepository(ctx, user, "an agent's work")
			if err != nil {
				t.Fatal(err)
			}
			if code := admin.call(ctx, t, http.MethodPost, "/repos/"+org+"/"+user+"/contents/a.txt",
				`{"content":"YQo=","message":"start","branch":"main"}`, nil); code != http.StatusCreated {
				t.Fatalf("filling %s: HTTP %d", user, code)
			}
			creds := tc.mint(t, repo, user)
			made := accountOf(ctx, t, admin, user)
			for round := 1; round <= 2; round++ {
				agentWorks(ctx, t, base, repo, creds, fmt.Sprintf("task-%d", round))
				if ours, err := accounts.HasAgentAccount(ctx, user); err != nil || !ours {
					t.Fatalf("after round %d HasAgentAccount() = %v, %v; want true", round, ours, err)
				}
				if creds, err = p.EnsureAgentAccess(ctx, repo, user); err != nil {
					t.Fatalf("after round %d EnsureAgentAccess() = %v", round, err)
				}
				if err := p.RevokeOldAgentTokens(ctx, user); err != nil {
					t.Fatalf("after round %d RevokeOldAgentTokens() = %v", round, err)
				}
				if now := accountOf(ctx, t, admin, user); now != made {
					t.Errorf("after round %d the account is %+v, want %+v still", round, now, made)
				}
			}
			if got, err := p.RepositoryDescription(ctx, repo); err != nil || got != "an agent's work" {
				t.Errorf("after its work RepositoryDescription() = %q, %v; want it as it was made", got, err)
			}
			makesNoRepository(ctx, t, admin, user)
			losesItsAccess(ctx, t, p, admin, repo, creds, user)
		})
	}
}

// losesItsAccess checks that user is out once its access is removed, both while
// its account can't be deleted and after.
func losesItsAccess(ctx context.Context, t *testing.T, p ports.AgentAccess, admin giteaAdmin,
	repo ports.Repository, creds ports.Credentials, user string) {
	t.Helper()
	// The account of an agent that owns something there can't be deleted.
	if code := admin.call(ctx, t, http.MethodPost, "/admin/users/"+user+"/repos", `{"name":"kept"}`,
		nil); code != http.StatusCreated {
		t.Fatalf("making a repository of %s: HTTP %d", user, code)
	}
	if err := p.RemoveAgentAccess(ctx, repo, user); err != nil {
		t.Errorf("RemoveAgentAccess() = %v", err)
	}
	agentIsOut(ctx, t, admin.base, repo, creds)
	if code := admin.call(ctx, t, http.MethodDelete, "/repos/"+user+"/kept", "", nil); code != http.StatusNoContent {
		t.Fatalf("deleting the repository of %s: HTTP %d", user, code)
	}
	if err := p.RemoveAgentAccess(ctx, repo, user); err != nil {
		t.Errorf("RemoveAgentAccess() once it can be deleted = %v", err)
	}
	if code := admin.call(ctx, t, http.MethodGet, "/users/"+user, "", nil); code != http.StatusNotFound {
		t.Errorf("the account once it can be deleted: HTTP %d, want 404", code)
	}
}

// earlierRelease makes user and its token word for word as the operators of
// v0.32.0 to v0.34.1 did.
func earlierRelease(ctx context.Context, t *testing.T, admin giteaAdmin, repo ports.Repository,
	user string) ports.Credentials {
	t.Helper()
	password := rand.Text()
	if code := admin.call(ctx, t, http.MethodPost, "/admin/users", fmt.Sprintf(`{"username":%q,"login_name":%q,
		"source_id":0,"email":%q,"password":%q,"must_change_password":false,"restricted":true,"visibility":"private"}`,
		user, user, model.AgentEmail(user), password), nil); code != http.StatusCreated {
		t.Fatalf("creating %s: HTTP %d", user, code)
	}
	if code := admin.call(ctx, t, http.MethodPut, "/repos/"+repo.Owner+"/"+repo.Name+"/collaborators/"+user,
		`{"permission":"write"}`, nil); code != http.StatusNoContent {
		t.Fatalf("adding %s to %s: HTTP %d", user, repo.Name, code)
	}
	code, data := as(ctx, t, ports.Credentials{Username: user, Token: password}, http.MethodPost,
		admin.base+"/api/v1/users/"+user+"/tokens",
		`{"name":"thopus-agent-of-an-earlier-release","scopes":["write:repository","read:package"]}`)
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if err := json.Unmarshal(data, &token); code != http.StatusCreated || err != nil || token.SHA1 == "" {
		t.Fatalf("making a token for %s: HTTP %d, %v", user, code, err)
	}
	return ports.Credentials{Username: user, Token: token.SHA1}
}

// agentWorks uses creds as a sandbox does, and in the other ways its token
// may be used: git as the runner drives it (internal/agentrunner), the package
// registries, the pull request the operator opens as the bot, the API and
// the web's own pages.
func agentWorks(ctx context.Context, t *testing.T, base string, repo ports.Repository, creds ports.Credentials,
	branch string) {
	t.Helper()
	home, dir := t.TempDir(), filepath.Join(t.TempDir(), "clone")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // the test's own arguments
		cmd.Env = append(os.Environ(), "HOME="+home, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", args[len(args)-1], err, strings.ReplaceAll(string(out), creds.Token, "***"))
		}
	}
	remote, err := url.Parse(repo.CloneURL)
	if err != nil {
		t.Fatal(err)
	}
	remote.User = url.UserPassword(creds.Username, creds.Token)
	git("clone", "--quiet", remote.String(), dir)
	if err := agentrunner.WriteNetrc(home, agentrunner.Job{RepoURL: repo.CloneURL, Username: creds.Username,
		Token: creds.Token}); err != nil {
		t.Fatal(err)
	}
	git("-C", dir, "remote", "set-url", "origin", repo.CloneURL)
	git("-C", dir, "checkout", "--quiet", "-b", branch)
	git("-C", dir, "-c", "user.name="+creds.Username, "-c", "user.email="+model.AgentEmail(creds.Username),
		"commit", "--quiet", "--allow-empty", "-m", "work")
	git("-C", dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
	git("-C", dir, "fetch", "--quiet", "origin")

	bot, err := giteaadapter.Client{}.Provider(ports.Config{URL: base, Owner: repo.Owner, Credentials: creds})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := bot.OpenPullRequest(ctx, bot.Repository(repo.Name), branch, "main", "Work", "An agent's work")
	if err != nil {
		t.Fatalf("OpenPullRequest() as the bot = %v", err)
	}
	inRepo := base + "/api/v1/repos/" + repo.Owner + "/" + repo.Name
	page := base + "/" + repo.Owner + "/" + repo.Name
	for _, use := range []struct {
		method, url, body string
		want              int
	}{
		{http.MethodGet, inRepo, "", http.StatusOK},
		{http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", inRepo, pr.Number), `{"event":"COMMENT","body":"Done"}`,
			http.StatusOK},
		// Its token may not do these: what a repository was made as stays (docs/design.md,
		// "A planner Agent plans each round").
		{http.MethodPatch, inRepo, `{"description":"Another's"}`, http.StatusForbidden},
		{http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", inRepo, pr.Number), `{"body":"Done"}`,
			http.StatusForbidden},
		{http.MethodPost, base + "/api/v1/user/keys", `{"title":"k","key":"ssh-ed25519 AAAA"}`, http.StatusForbidden},
		// The registries go, npm, uv and docker ask.
		{http.MethodGet, base + "/api/packages/" + repo.Owner + "/go/example.test/none/@v/list", "", http.StatusNotFound},
		{http.MethodGet, base + "/api/packages/" + repo.Owner + "/npm/none", "", http.StatusNotFound},
		{http.MethodGet, base + "/api/packages/" + repo.Owner + "/pypi/simple/none", "", http.StatusNotFound},
		{http.MethodGet, base + "/v2/token", "", http.StatusOK},
		// The web's pages that take a token.
		{http.MethodGet, page + "/raw/branch/main/a.txt", "", http.StatusOK},
		{http.MethodGet, page + "/archive/main.tar.gz", "", http.StatusOK},
	} {
		if code, data := as(ctx, t, creds, use.method, use.url, use.body); code != use.want {
			t.Errorf("%s %s as the bot: HTTP %d, want %d: %.200s", use.method, use.url, code, use.want, data)
		}
	}

	// The token is no password: the sign-in page refuses it.
	if signedIn(ctx, t, base, creds) {
		t.Error("the bot's token signs in to the web")
	}
}

// makesNoRepository fails t if user could make a repository or an organization
// with all that its password allows.
func makesNoRepository(ctx context.Context, t *testing.T, admin giteaAdmin, user string) {
	t.Helper()
	password := rand.Text()
	if code := admin.call(ctx, t, http.MethodPatch, "/admin/users/"+user, fmt.Sprintf(`{"login_name":%q,"source_id":0,
		"password":%q,"must_change_password":false}`, user, password), nil); code != http.StatusOK {
		t.Fatalf("setting the password of %s: HTTP %d", user, code)
	}
	bot := ports.Credentials{Username: user, Token: password}
	for path, body := range map[string]string{
		"/user/repos": `{"name":"mine"}`,
		"/orgs":       `{"username":"` + user + `-org"}`,
	} {
		if code, data := as(ctx, t, bot, http.MethodPost, admin.base+"/api/v1"+path, body); code != http.StatusForbidden {
			t.Errorf("POST %s as %s: HTTP %d, want 403: %.200s", path, user, code, data)
		}
	}
}

// agentIsOut fails t if creds still opens anything an agent uses.
func agentIsOut(ctx context.Context, t *testing.T, base string, repo ports.Repository, creds ports.Credentials) {
	t.Helper()
	for _, page := range []string{
		base + "/api/v1/repos/" + repo.Owner + "/" + repo.Name,
		repo.CloneURL + "/info/refs?service=git-receive-pack",
		base + "/api/packages/" + repo.Owner + "/npm/none",
		base + "/v2/token",
	} {
		if code, data := as(ctx, t, creds, http.MethodGet, page, ""); code != http.StatusUnauthorized &&
			code != http.StatusForbidden {
			t.Errorf("GET %s once the access ended: HTTP %d, want 401 or 403: %.200s", page, code, data)
		}
	}
}

// signedIn reports whether the sign-in page takes creds' token as the password.
func signedIn(ctx context.Context, t *testing.T, base string, creds ports.Credentials) bool {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/user/login",
		strings.NewReader(url.Values{"user_name": {creds.Username}, "password": {creds.Token}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Jar: jar}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.Request.URL.Path != "/user/login"
}

// as makes one request with creds as basic auth, as git, npm and pip do.
func as(ctx context.Context, t *testing.T, creds ports.Credentials, method, target, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(creds.Username, creds.Token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data
}

// refusedAccount fails t unless err says the account isn't the operator's.
func refusedAccount(t *testing.T, what string, err error) {
	t.Helper()
	refused, ok := errors.AsType[*ports.AgentAccessUnavailable](err)
	if !ok || refused.Reason != giteaadapter.ReasonAgentAccountNotOurs {
		t.Errorf("%s = %v, want %s", what, err, giteaadapter.ReasonAgentAccountNotOurs)
	}
}

// account is what an administrator reads of an account that tells whose it is.
type account struct {
	ID         int64  `json:"id"`
	LoginName  string `json:"login_name"`
	SourceID   int64  `json:"source_id"`
	Restricted bool   `json:"restricted"`
	LastLogin  string `json:"last_login"`
	Email      string `json:"email"`
}

func accountOf(ctx context.Context, t *testing.T, admin giteaAdmin, name string) account {
	t.Helper()
	var out account
	if code := admin.call(ctx, t, http.MethodGet, "/users/"+name, "", &out); code != http.StatusOK {
		t.Fatalf("reading %s: HTTP %d", name, code)
	}
	return out
}

// signIn signs person in to Gitea for the first time, through an OpenID
// Connect issuer of the test's own and the chart's sign-in step.
func signIn(ctx context.Context, t *testing.T, base, person string) {
	t.Helper()
	issuer := newFakeIssuer(t, claims{"sub": person, "email": person + "@example.com", "email_verified": true,
		"name": "Ada Lovelace"})
	source := "it-" + person
	run(ctx, t, filepath.Join("..", "..", "hack", "gitea-local.sh"), []string{"GITEA=" + os.Getenv("GITEA"),
		"OIDC_NAME=" + source, "OIDC_ISSUER_URL=" + issuer.url, "OIDC_CLIENT_ID=gitea",
		"OIDC_CLIENT_SECRET=" + issuer.secret, "OIDC_SCOPES=openid email profile groups", "OIDC_GROUPS_CLAIM=groups",
		"OIDC_GROUP_TEAM_MAP="})
	jar, _ := cookiejar.New(nil)
	get(ctx, t, &http.Client{Jar: jar}, base+"/user/oauth2/"+source)
}
