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
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	giteaadapter "github.com/JairJosafath/thopus/internal/adapters/gitea"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// outsideWorld is an organization on the local Gitea with the repository an
// AI is given, a private one and a public one that it isn't.
type outsideWorld struct {
	admin    giteaAdmin
	p        ports.Provider
	accounts ports.OutsideAccounts
	org      string
	given    ports.Repository
}

// TestGiteaOutsideAccountsIntegration holds, on a real Gitea, what the account
// of a person's own AI is and isn't (#962): what its code, its token and its
// mark do, asked with the code and the token themselves. The contract
// (internal/ports/contract) has what every host must do; here is what is Gitea's.
func TestGiteaOutsideAccountsIntegration(t *testing.T) {
	t.Parallel()
	w := outsideWorld{admin: localAdmin(t)}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	w.org = fmt.Sprintf("it-out-%d", time.Now().UnixNano())
	w.must(ctx, t, http.MethodPost, "/orgs", fmt.Sprintf(`{"username":%q}`, w.org), http.StatusCreated)
	var err error
	if w.p, err = (giteaadapter.Client{}).Provider(ports.Config{URL: w.admin.base, Owner: w.org,
		Credentials: ports.Credentials{Username: w.admin.username, Token: w.admin.token}}); err != nil {
		t.Fatal(err)
	}
	w.accounts = w.p.(ports.OutsideAccounts)
	for _, name := range []string{"given", "secret", "public"} {
		repo, err := w.p.EnsureRepository(ctx, name, "for a person's AI")
		if err != nil {
			t.Fatal(err)
		}
		w.must(ctx, t, http.MethodPost, "/repos/"+w.org+"/"+name+"/contents/a.txt",
			`{"content":"YQo=","message":"start","branch":"main"}`, http.StatusCreated)
		w.must(ctx, t, http.MethodPatch, "/repos/"+w.org+"/"+name, fmt.Sprintf(`{"private":%t}`, name != "public"),
			http.StatusOK)
		if name == "given" {
			w.given = repo
		}
	}
	for name, run := range map[string]func(outsideWorld, context.Context, *testing.T){
		"a token does what the account was given and no more": outsideWorld.tokenReach,
		"the code can't leave a way in":                       outsideWorld.codeReach,
		"a new code and a close end the token everywhere":     outsideWorld.tokenEnds,
		"an account without the mark is untouched":            outsideWorld.unmarked,
		"an agent's account and an AI's are never one":        outsideWorld.agents,
		"a restored Gitea is put right":                       outsideWorld.restored,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(w, ctx, t)
		})
	}
}

func (w outsideWorld) must(ctx context.Context, t *testing.T, method, path, body string, want int) {
	t.Helper()
	if code := w.admin.call(ctx, t, method, path, body, nil); code != want {
		t.Fatalf("%s %s: HTTP %d, want %d", method, path, code, want)
	}
}

func outsideCode() string { return rand.Text() + rand.Text() }

// open is a fresh Agent's account that may write w.given, waiting for code.
func (w outsideWorld) open(ctx context.Context, t *testing.T) (uid, name, code string) {
	t.Helper()
	uid, name, code = strings.ToLower(rand.Text()), fmt.Sprintf("ai-%d", time.Now().UnixNano()), outsideCode()
	if err := w.accounts.OpenOutsideAccount(ctx, uid, name, code); err != nil {
		t.Fatal(err)
	}
	if err := w.p.GiveWriteAccess(ctx, w.given, name); err != nil {
		t.Fatal(err)
	}
	return uid, name, code
}

func (w outsideWorld) connect(ctx context.Context, name, code string) (ports.Credentials, error) {
	exchange, err := giteaadapter.Client{}.CodeExchange(ports.Config{URL: w.admin.base})
	if err != nil {
		return ports.Credentials{}, err
	}
	return exchange.ConnectWithCode(ctx, name, code)
}

// connected is open, connected and sealed.
func (w outsideWorld) connected(ctx context.Context, t *testing.T) (string, ports.Credentials) {
	t.Helper()
	uid, name, code := w.open(ctx, t)
	creds, err := w.connect(ctx, name, code)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := w.accounts.SealOutsideAccount(ctx, uid); err != nil || !ok {
		t.Fatalf("SealOutsideAccount() = %v, %v", ok, err)
	}
	return uid, creds
}

// ask is one call to the API as creds, a token or a password.
type ask struct {
	what, method, path, body string
	want                     int
}

func (w outsideWorld) asks(ctx context.Context, t *testing.T, creds ports.Credentials, asks []ask) {
	t.Helper()
	for _, a := range asks {
		if code, _ := as(ctx, t, creds, a.method, w.admin.base+"/api/v1"+a.path, a.body); code != a.want {
			t.Errorf("%s: HTTP %d, want %d", a.what, code, a.want)
		}
	}
}

func (w outsideWorld) tokenReach(ctx context.Context, t *testing.T) {
	_, creds := w.connected(ctx, t)
	given, secret, public := "/repos/"+w.org+"/given", "/repos/"+w.org+"/secret", "/repos/"+w.org+"/public"
	issue := `{"title":"Plan round 1","body":"x"}`
	w.asks(ctx, t, creds, []ask{
		{"reads what it was given", http.MethodGet, given, "", http.StatusOK},
		{"writes an issue there", http.MethodPost, given + "/issues", issue, http.StatusCreated},
		{"pushes a branch there", http.MethodPost, given + "/branches", `{"new_branch_name":"plan/1"}`, http.StatusCreated},
		{"doesn't see a private repository", http.MethodGet, secret, "", http.StatusNotFound},
		{"writes no issue in it", http.MethodPost, secret + "/issues", issue, http.StatusNotFound},
		{"doesn't administer what it was given", http.MethodPatch, given, `{"private":false}`, http.StatusForbidden},
		{"lets nobody in", http.MethodPut, given + "/collaborators/" + w.admin.username, `{}`, http.StatusForbidden},
		{"makes no repository", http.MethodPost, "/user/repos", `{"name":"mine"}`, http.StatusForbidden},
		{"makes no organization", http.MethodPost, "/orgs", `{"username":"` + creds.Username + `-org"}`,
			http.StatusForbidden},
		{"adds no key", http.MethodPost, "/user/keys", `{"title":"k","key":"ssh-ed25519 AAAA"}`, http.StatusForbidden},
		{"adds no address", http.MethodPost, "/user/emails", `{"emails":["x@example.com"]}`, http.StatusForbidden},
		{"administers nothing", http.MethodGet, "/admin/users", "", http.StatusForbidden},
		// What it can still do: what anybody on this Gitea can, and a copy of
		// what it reads, below its own name.
		{"reads a public repository, as a visitor does", http.MethodGet, public, "", http.StatusOK},
		{"doesn't push to it", http.MethodPost, public + "/branches", `{"new_branch_name":"x"}`, http.StatusForbidden},
		{"forks what it reads", http.MethodPost, given + "/forks", `{}`, http.StatusAccepted},
	})
	// The token makes no other token, as itself or as a password.
	token := `{"name":"more","scopes":["all"]}`
	path := "/api/v1/users/" + creds.Username + "/tokens"
	if code, _ := as(ctx, t, creds, http.MethodPost, w.admin.base+path, token); code/100 != 4 {
		t.Errorf("a token made with the token as a password: HTTP %d, want it refused", code)
	}
	mine := w.admin
	mine.token = creds.Token
	if code := mine.call(ctx, t, http.MethodPost, "/users/"+creds.Username+"/tokens", token, nil); code/100 != 4 {
		t.Errorf("a token made with the token: HTTP %d, want it refused", code)
	}
	if signedIn(ctx, t, w.admin.base, creds) {
		t.Error("the token signs in to the web")
	}
	// A fork keeps nobody from closing the account.
	uidOf, forked := w.connected(ctx, t)
	w.asks(ctx, t, forked, []ask{{"forks", http.MethodPost, given + "/forks", `{"name":"copy"}`, http.StatusAccepted}})
	if err := w.accounts.CloseOutsideAccount(ctx, uidOf); err != nil {
		t.Errorf("CloseOutsideAccount() of an account with a fork = %v", err)
	}
}

func (w outsideWorld) codeReach(ctx context.Context, t *testing.T) {
	password := func(name, code string) ports.Credentials { return ports.Credentials{Username: name, Token: code} }
	uid, name, code := w.open(ctx, t)
	w.asks(ctx, t, password(name, code), []ask{
		{"the code makes no repository", http.MethodPost, "/user/repos", `{"name":"mine"}`, http.StatusForbidden},
		{"the code makes no organization", http.MethodPost, "/orgs", `{"username":"` + name + `-org"}`, http.StatusForbidden},
		{"the code doesn't administer", http.MethodGet, "/admin/users", "", http.StatusForbidden},
		{"the code reads no mark", http.MethodGet, "/admin/users/" + name, "", http.StatusMethodNotAllowed},
	})
	before := accountOf(ctx, t, w.admin, name)
	if _, err := w.connect(ctx, name, code); err != nil {
		t.Fatal(err)
	}
	if after := accountOf(ctx, t, w.admin, name); after != before {
		t.Errorf("connecting changed the account from %+v to %+v", before, after)
	}
	if ok, err := w.accounts.SealOutsideAccount(ctx, uid); err != nil || !ok {
		t.Fatalf("SealOutsideAccount() = %v, %v", ok, err)
	}
	w.asks(ctx, t, password(name, code), []ask{{"the code is over", http.MethodGet, "/user", "", http.StatusUnauthorized}})
	if signedIn(ctx, t, w.admin.base, password(name, code)) {
		t.Error("the code signs in once it is over")
	}

	// What would outlive the code is seen, and ends the account.
	for what, misuse := range map[string]func(t *testing.T, name, code string){
		"a sign-in in a browser": func(t *testing.T, name, code string) {
			if !signedIn(ctx, t, w.admin.base, password(name, code)) {
				t.Fatal("the code doesn't sign in")
			}
		},
		"an e-mail address": func(t *testing.T, name, code string) {
			w.asks(ctx, t, password(name, code), []ask{{"adding an address", http.MethodPost, "/user/emails",
				`{"emails":["` + name + `@example.com"]}`, http.StatusCreated}})
		},
	} {
		uid, name, code := w.open(ctx, t)
		creds, err := w.connect(ctx, name, code)
		if err != nil {
			t.Fatal(err)
		}
		misuse(t, name, code)
		ok, err := w.accounts.SealOutsideAccount(ctx, uid)
		refusedOutside(t, "SealOutsideAccount() after "+what, err)
		if ok {
			t.Errorf("connected after %s", what)
		}
		w.over(ctx, t, creds, "after "+what)
		refusedOutside(t, "OpenOutsideAccount() after "+what,
			w.accounts.OpenOutsideAccount(ctx, uid, name, outsideCode()))
	}

	// A browser that is signed in keeps its session through a new password,
	// and can give the account another name: the mark finds it still.
	uid, name, code = w.open(ctx, t)
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	page := func(path string, form url.Values) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, w.admin.base+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	page("/user/login", url.Values{"user_name": {name}, "password": {code}})
	page("/user/settings", url.Values{"name": {name + "-x"}, "visibility": {"0"}})
	if got := accountOf(ctx, t, w.admin, name+"-x"); got.LoginName == "" {
		t.Fatalf("the holder's rename: %+v", got)
	}
	if err := w.accounts.CloseOutsideAccount(ctx, uid); err != nil {
		t.Fatal(err)
	}
	// Gitea answers the session with a page that says the account is locked.
	page("/user/settings", url.Values{"name": {name + "-y"}, "visibility": {"0"}})
	if code := w.admin.call(ctx, t, http.MethodGet, "/users/"+name+"-y", "", nil); code != http.StatusNotFound {
		t.Errorf("the closed account was renamed: HTTP %d", code)
	}
}

// refusedOutside fails t unless err says that the account isn't the Agent's.
func refusedOutside(t *testing.T, what string, err error) {
	t.Helper()
	if _, ok := errors.AsType[*ports.OutsideAccountRefused](err); !ok {
		t.Errorf("%s = %v, want an OutsideAccountRefused", what, err)
	}
}

// reach is the statuses of the API, git and the registry for creds.
func (w outsideWorld) reach(ctx context.Context, t *testing.T, creds ports.Credentials) (api, git, registry bool) {
	t.Helper()
	ok := func(path string) bool {
		code, data := as(ctx, t, creds, http.MethodGet, w.admin.base+path, "")
		// Gitea answers git of a locked account with a page.
		return code == http.StatusOK && !strings.Contains(string(data), "<html")
	}
	return ok("/api/v1/user"), ok("/" + w.org + "/given.git/info/refs?service=git-upload-pack"), ok("/v2/token")
}

func (w outsideWorld) over(ctx context.Context, t *testing.T, creds ports.Credentials, when string) {
	t.Helper()
	if api, git, registry := w.reach(ctx, t, creds); api || git || registry {
		t.Errorf("%s the token works: the API %v, git %v, the registry %v", when, api, git, registry)
	}
}

func (w outsideWorld) tokenEnds(ctx context.Context, t *testing.T) {
	uid, creds := w.connected(ctx, t)
	// Its scopes name no packages, so the registry never takes it.
	if api, git, registry := w.reach(ctx, t, creds); !api || !git || registry {
		t.Fatalf("the token works: the API %v, git %v, the registry %v; want the first two", api, git, registry)
	}
	code := outsideCode()
	if err := w.accounts.OpenOutsideAccount(ctx, uid, creds.Username, code); err != nil {
		t.Fatal(err)
	}
	w.over(ctx, t, creds, "after a new code")
	next, err := w.connect(ctx, creds.Username, code)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.accounts.CloseOutsideAccount(ctx, uid); err != nil {
		t.Fatal(err)
	}
	w.over(ctx, t, next, "once closed")
	// Unlocked by hand, the account has no way in all the same.
	mark := accountOf(ctx, t, w.admin, creds.Username).LoginName
	w.must(ctx, t, http.MethodPatch, "/admin/users/"+creds.Username,
		fmt.Sprintf(`{"login_name":%q,"source_id":0,"prohibit_login":false}`, mark), http.StatusOK)
	w.over(ctx, t, next, "closed and unlocked by hand")
}

func (w outsideWorld) unmarked(ctx context.Context, t *testing.T) {
	uid := strings.ToLower(rand.Text())
	// As near as somebody can come: a restricted local account with an agent's
	// e-mail address, and the mark as its full name, which its holder writes.
	name, password := fmt.Sprintf("grace-%d", time.Now().UnixNano()), rand.Text()
	mark := "thopus:agent:" + uid
	w.must(ctx, t, http.MethodPost, "/admin/users", fmt.Sprintf(`{"username":%q,"email":%q,"full_name":%q,
		"password":%q,"must_change_password":false,"restricted":true}`, name, model.AgentEmail(name), mark, password),
		http.StatusCreated)
	person := ports.Credentials{Username: name, Token: password}
	code, _ := as(ctx, t, person, http.MethodPatch, w.admin.base+"/api/v1/user/settings",
		fmt.Sprintf(`{"full_name":%q,"login_name":%q}`, mark, mark))
	if code != http.StatusOK {
		t.Fatalf("the holder's settings: HTTP %d", code)
	}
	before := accountOf(ctx, t, w.admin, name)
	if before.LoginName == mark {
		t.Fatal("the holder wrote the mark")
	}

	refusedOutside(t, "OpenOutsideAccount()", w.accounts.OpenOutsideAccount(ctx, uid, name, outsideCode()))
	if got, err := w.accounts.OutsideAccount(ctx, uid); err != nil || got != (ports.OutsideAccount{}) {
		t.Errorf("OutsideAccount() = %+v, %v; want none", got, err)
	}
	if ok, err := w.accounts.SealOutsideAccount(ctx, uid); err != nil || ok {
		t.Errorf("SealOutsideAccount() = %v, %v", ok, err)
	}
	if err := w.accounts.CloseOutsideAccount(ctx, uid); err != nil {
		t.Errorf("CloseOutsideAccount() = %v", err)
	}
	if after := accountOf(ctx, t, w.admin, name); after != before {
		t.Errorf("the account changed from %+v to %+v", before, after)
	}
	w.asks(ctx, t, person, []ask{{"its password works still", http.MethodGet, "/user", "", http.StatusOK}})
	// An organization's name is taken too.
	refusedOutside(t, "OpenOutsideAccount() of an organization",
		w.accounts.OpenOutsideAccount(ctx, uid, w.org, outsideCode()))
}

func (w outsideWorld) agents(ctx context.Context, t *testing.T) {
	bot := fmt.Sprintf("shop-%d-agent", time.Now().UnixNano())
	creds, err := w.p.EnsureAgentAccess(ctx, w.given, bot)
	if err != nil {
		t.Fatal(err)
	}
	refusedOutside(t, "OpenOutsideAccount() of an agent's account",
		w.accounts.OpenOutsideAccount(ctx, strings.ToLower(rand.Text()), bot, outsideCode()))
	if api, git, _ := w.reach(ctx, t, creds); api || !git {
		t.Errorf("the agent's token after it: the API %v, git %v; want git alone", api, git)
	}
	if ours, err := w.p.(ports.AgentAccounts).HasAgentAccount(ctx, bot); err != nil || !ours {
		t.Errorf("HasAgentAccount() = %v, %v", ours, err)
	}

	// While its code works, an AI's account can call itself anything.
	uid, name, code := w.open(ctx, t)
	as := ports.Credentials{Username: name, Token: code}
	claim := fmt.Sprintf(`{"description":"thopus agents of %s","full_name":%q}`, w.org, bot)
	w.asks(ctx, t, as, []ask{{"the code writes a description", http.MethodPatch, "/user/settings", claim, http.StatusOK}})
	ai, err := w.connect(ctx, name, code)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := w.accounts.SealOutsideAccount(ctx, uid); err != nil || !ok {
		t.Fatalf("SealOutsideAccount() = %v, %v", ok, err)
	}
	w.asks(ctx, t, ai, []ask{{"the token writes none", http.MethodPatch, "/user/settings", claim, http.StatusForbidden}})
	_, err = w.p.EnsureAgentAccess(ctx, w.given, ai.Username)
	refusedAccount(t, "EnsureAgentAccess() of an AI's account", err)
	refusedAccount(t, "RevokeOldAgentTokens() of it", w.p.RevokeOldAgentTokens(ctx, ai.Username))
	refusedAccount(t, "RemoveAgentAccess() of it", w.p.RemoveAgentAccess(ctx, w.given, ai.Username))
	if api, _, _ := w.reach(ctx, t, ai); !api {
		t.Error("the AI's token no longer works")
	}
	if got, err := w.accounts.OutsideAccount(ctx, uid); err != nil || got.State != ports.OutsideAccountConnected {
		t.Errorf("OutsideAccount() = %+v, %v", got, err)
	}
}

// restored gives a Gitea back what an older backup of it holds: an account
// whose code worked then. The mark says whose it is still, and the caller's
// next look ends the code.
func (w outsideWorld) restored(ctx context.Context, t *testing.T) {
	uid, name, code := w.open(ctx, t)
	mark := accountOf(ctx, t, w.admin, name).LoginName
	if err := w.accounts.CloseOutsideAccount(ctx, uid); err != nil {
		t.Fatal(err)
	}
	w.must(ctx, t, http.MethodPatch, "/admin/users/"+name, fmt.Sprintf(
		`{"login_name":%q,"source_id":0,"password":%q,"must_change_password":false,"prohibit_login":false}`, mark, code),
		http.StatusOK)
	if got, err := w.accounts.OutsideAccount(ctx, uid); err != nil || got.State != ports.OutsideAccountWaiting {
		t.Fatalf("OutsideAccount() = %+v, %v; want it waiting for its code", got, err)
	}
	if ok, err := w.accounts.SealOutsideAccount(ctx, uid); err != nil || ok {
		t.Fatalf("SealOutsideAccount() = %v, %v", ok, err)
	}
	if _, err := w.connect(ctx, name, code); !errors.Is(err, ports.ErrCodeRefused) {
		t.Errorf("the old code: %v, want ErrCodeRefused", err)
	}
}
