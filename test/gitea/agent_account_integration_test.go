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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	giteaadapter "github.com/JairJosafath/thopus/internal/adapters/gitea"
	"github.com/JairJosafath/thopus/internal/ports"
)

// TestGiteaAgentAccountsIntegration holds, on a real Gitea, what tells the
// accounts the operator made from any other: a person who signs in through
// OpenID Connect, as the chart's gitea.auth.oidc has it, keeps the account
// that has an agent's name, and the operator stops there; an account as every
// release's operator made it goes on being used.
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

	t.Run("an account that an earlier release made goes on", func(t *testing.T) {
		t.Parallel()
		// Word for word what the operators of v0.32.0 to v0.34.1 sent.
		user := fmt.Sprintf("old-%d-agent", n)
		if code := admin.call(ctx, t, http.MethodPost, "/admin/users", fmt.Sprintf(`{"username":%q,"login_name":%q,
			"source_id":0,"email":%q,"password":%q,"must_change_password":false,"restricted":true,"visibility":"private"}`,
			user, user, user+"@agents.test", rand.Text()), nil); code != http.StatusCreated {
			t.Fatalf("creating %s: HTTP %d", user, code)
		}
		id := accountOf(ctx, t, admin, user).ID
		for range 2 {
			if _, err := p.EnsureAgentAccess(ctx, repo, user); err != nil {
				t.Fatalf("EnsureAgentAccess() = %v", err)
			}
		}
		if err := p.RevokeOldAgentTokens(ctx, user); err != nil {
			t.Errorf("RevokeOldAgentTokens() = %v", err)
		}
		if now := accountOf(ctx, t, admin, user).ID; now != id {
			t.Errorf("the account's ID = %d, want %d still", now, id)
		}
	})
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
