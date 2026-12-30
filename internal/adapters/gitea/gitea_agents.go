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
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// agentTokenName is the name of the access token made for an agent bot user
// with AgentTokenScopes. The name carries the scopes, so a token made with
// other ones, by an operator before an upgrade, keeps its own name: making the
// new one doesn't revoke the old one a running sandbox may still use.
// RevokeOldAgentTokens does, once none does.
var agentTokenName = func() string {
	sum := sha256.Sum256([]byte(ports.AgentTokenScopes))
	return agentTokenPrefix + "-" + hex.EncodeToString(sum[:4])
}()

// agentTokenPrefix starts the name of every token the operator made for an
// agent bot, with whatever scopes.
const agentTokenPrefix = "thopus-agent"

// ProtectBranch makes branch accept changes only through pull requests whose
// status checks matching statusContexts (glob patterns) pass and that change
// no protected path, merged by the token's account alone. Gitea's settings,
// as its documentation names them: the merge allowlist and protected file
// patterns.
func (g *gitea) ProtectBranch(ctx context.Context, repo ports.Repository, branch string, rule ports.BranchRule) error {
	login, err := g.Login(ctx)
	if err != nil {
		return err
	}
	patterns := make([]string, 0, len(rule.ProtectedPaths))
	for _, p := range rule.ProtectedPaths {
		if strings.HasSuffix(p, "/") {
			p += "**"
		}
		patterns = append(patterns, p)
	}
	body, _ := json.Marshal(map[string]any{
		"rule_name":                 branch,
		"enable_push":               rule.OperatorPushes,
		"enable_push_whitelist":     rule.OperatorPushes,
		"push_whitelist_usernames":  pushers(rule, login),
		"enable_status_check":       len(rule.StatusContexts) > 0,
		"status_check_contexts":     rule.StatusContexts,
		"block_on_outdated_branch":  false,
		"enable_merge_whitelist":    true,
		"merge_whitelist_usernames": []string{login},
		"protected_file_patterns":   strings.Join(patterns, ";"),
	})
	base := "/api/v1/repos/" + repoPath(repo) + "/branch_protections"
	status, data, err := g.do(ctx, http.MethodPost, base, body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated:
		return nil
	case http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
		// The rule exists already: bring it up to date.
		status, data, err = g.do(ctx, http.MethodPatch, base+"/"+url.PathEscape(branch), body)
		if err != nil {
			return err
		}
		if status == http.StatusOK {
			return nil
		}
	}
	return fmt.Errorf("gitea: protecting %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
}

// pushers are the users that may push to a branch under rule.
func pushers(rule ports.BranchRule, operator string) []string {
	if rule.OperatorPushes {
		return []string{operator}
	}
	return []string{}
}

// Login is the Secret's username, or, when it names none, the login of the
// account the token is of, as /api/v1/user reports it (#268).
func (g *gitea) Login(ctx context.Context) (string, error) {
	if g.creds.Username != "" {
		return g.creds.Username, nil
	}
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/user", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("gitea: reading the token's account failed (HTTP %d): %s", status, apiMessage(data))
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(data, &user); err != nil || user.Login == "" {
		return "", errors.New("gitea: reading the token's account: no login in the answer")
	}
	return user.Login, nil
}

// ProtectTags lets only the provider's user push tags matching pattern.
func (g *gitea) ProtectTags(ctx context.Context, repo ports.Repository, pattern string) error {
	login, err := g.Login(ctx)
	if err != nil {
		return err
	}
	base := "/api/v1/repos/" + repoPath(repo) + "/tag_protections"
	status, data, err := g.do(ctx, http.MethodGet, base, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: listing tag protections of %s failed (HTTP %d): %s", repoPath(repo), status, apiMessage(data))
	}
	var rules []struct {
		ID          int64  `json:"id"`
		NamePattern string `json:"name_pattern"`
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("gitea: reading tag protections of %s: %w", repoPath(repo), err)
	}
	body, _ := json.Marshal(map[string]any{"name_pattern": pattern, "whitelist_usernames": []string{login}})
	method, path, want := http.MethodPost, base, http.StatusCreated
	for _, r := range rules {
		if r.NamePattern == pattern {
			method, path, want = http.MethodPatch, base+"/"+strconv.FormatInt(r.ID, 10), http.StatusOK
		}
	}
	status, data, err = g.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	if status != want {
		return fmt.Errorf("gitea: protecting tags %s of %s failed (HTTP %d): %s", pattern, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

// CombinedStatus returns the combined state of the checks on ref, and the latest
// state of each check by its context.
func (g *gitea) CombinedStatus(ctx context.Context, repo ports.Repository, ref string) (ports.CheckStatus, error) {
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/commits/"+url.PathEscape(ref)+"/status", nil)
	if err != nil {
		return ports.CheckStatus{}, err
	}
	if status != http.StatusOK {
		return ports.CheckStatus{}, fmt.Errorf("gitea: reading checks of %s at %s failed (HTTP %d): %s",
			repoPath(repo), ref, status, apiMessage(data))
	}
	var combined struct {
		State      string `json:"state"`
		SHA        string `json:"sha"`
		TotalCount int    `json:"total_count"`
		Statuses   []struct {
			Status    string `json:"status"`
			TargetURL string `json:"target_url"`
			Context   string `json:"context"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(data, &combined); err != nil {
		return ports.CheckStatus{}, fmt.Errorf("gitea: reading checks of %s: %w", repoPath(repo), err)
	}
	out := ports.CheckStatus{Commit: combined.SHA}
	if combined.TotalCount == 0 || len(combined.Statuses) == 0 {
		return out, nil
	}
	out.State = combined.State
	out.Contexts = make(map[string]string, len(combined.Statuses))
	for _, s := range combined.Statuses {
		out.Contexts[s.Context] = s.Status
	}
	// Point at the check that decided the state, else the first one.
	out.URL = combined.Statuses[0].TargetURL
	for _, s := range combined.Statuses {
		if s.Status == combined.State && s.TargetURL != "" {
			out.URL = s.TargetURL
			break
		}
	}
	return out, nil
}

// ReasonAgentAccountNotOurs is the reason of the AgentAccessUnavailable for an
// account that has an agent's name and that the operator didn't make.
const ReasonAgentAccountNotOurs = "AgentAccountNotOurs"

// HasAgentAccount reports whether Gitea has the account user, made by the
// operator. The name alone doesn't tell: where people sign in to Gitea, any
// of them may have it. What tells is in Gitea's own record of the account, in
// what only a site administrator or Gitea itself writes, never its holder:
//
//   - EnsureAgentAccess makes it a local account (source_id 0), restricted,
//     with its own name as login_name. Every release did. An account that a
//     person signed up has its source's ID, or no login_name.
//   - Nobody ever signed in to it: Gitea sets last_login at each sign-in and
//     never clears it. The password is random and kept nowhere, so nobody
//     signs in to an agent's account: one that somebody signs in to is theirs,
//     whatever else Gitea says of it.
//   - It has no SSH key, which the operator never adds.
//
// So the record goes with the account into a backup of Gitea and out of it,
// and a restored cluster has none to be wrong about. Any other account is
// refused, with what to do. It needs an admin token, as the rest does.
func (g *gitea) HasAgentAccount(ctx context.Context, user string) (bool, error) {
	account, err := g.agentAccount(ctx, user)
	return account.there, err
}

// agentRecord is what Gitea says of an agent's account.
type agentRecord struct {
	there bool
	id    int64
	// holder is whose it is by its description (agentHolderNote), "" for one
	// that doesn't say.
	holder string
	// ended says that the operator ended the account's access, or began to
	// (agentEndedNote). locked says that Gitea lets it in with nothing: one that
	// is locked and not ended is so by an administrator, and is left so.
	ended, locked bool
}

// note is the description that says what the record does.
func (a agentRecord) note() string {
	holder := ""
	if a.holder != "" {
		holder = agentHolderNote + a.holder
	}
	switch {
	case !a.ended:
		return holder
	case holder == "":
		return agentEndedNote
	}
	return agentEndedNote + "; " + holder
}

// agentAccount is HasAgentAccount, with what else Gitea says of the account.
func (g *gitea) agentAccount(ctx context.Context, user string) (agentRecord, error) {
	path := "/api/v1/users/" + url.PathEscape(user)
	status, data, err := g.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return agentRecord{}, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return agentRecord{}, nil
	default:
		return agentRecord{}, fmt.Errorf("gitea: reading user %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	var account struct {
		ID            int64     `json:"id"`
		Login         string    `json:"login"`
		LoginName     string    `json:"login_name"`
		SourceID      int64     `json:"source_id"`
		Restricted    bool      `json:"restricted"`
		LastLogin     time.Time `json:"last_login"`
		ProhibitLogin bool      `json:"prohibit_login"`
		Description   string    `json:"description"`
	}
	if err := json.Unmarshal(data, &account); err != nil || account.Login == "" {
		return agentRecord{}, fmt.Errorf("gitea: reading user %s: no account in the answer", user)
	}
	if !strings.EqualFold(account.Login, user) {
		// Gitea led from the old name of a renamed account to that account:
		// the name is free.
		return agentRecord{}, nil
	}
	if account.SourceID != 0 || !account.Restricted || !strings.EqualFold(account.LoginName, user) {
		return agentRecord{}, notOurs(user, "that the operator didn't make")
	}
	if account.LastLogin.Unix() > 0 {
		return agentRecord{}, notOurs(user, "that somebody has signed in to")
	}
	status, data, err = g.do(ctx, http.MethodGet, path+"/keys?limit=1", nil)
	if err != nil {
		return agentRecord{}, err
	}
	var keys []json.RawMessage
	if status != http.StatusOK || json.Unmarshal(data, &keys) != nil {
		return agentRecord{}, fmt.Errorf("gitea: listing the SSH keys of %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	if len(keys) > 0 {
		return agentRecord{}, notOurs(user, "that has an SSH key")
	}
	out := agentRecord{there: true, id: account.ID, locked: account.ProhibitLogin}
	note, ended := strings.CutPrefix(account.Description, agentEndedNote)
	out.ended = ended
	if holder, noted := strings.CutPrefix(strings.TrimPrefix(note, "; "), agentHolderNote); noted {
		out.holder = holder
	}
	return out, nil
}

// agentHolderNote starts the description of an agent's account, before its
// holder's name. An administrator writes it, and the account's holder with a
// sign-in or a token of write:user, which no agent has: nobody signs in to the
// account, and AgentTokenScopes has no such scope.
const agentHolderNote = "thopus agents of "

// agentEndedNote starts the description of an agent's account from the moment
// the operator begins to end its access until it gives it access again, so a
// call that broke off is gone on with, and the operator's lock is told from an
// administrator's.
const agentEndedNote = "thopus ended the access"

// agentClaims has a lock for each first name of a holder, by the host and the
// name, so two holders that have it in common don't both take an account that
// says nothing of its holder. Gitea makes no two accounts of a name.
var agentClaims sync.Map

// FindAgentAccount returns the account of holder: the one whose description
// says so, else one from before the operator wrote that, by where it works
// (worksHere). It needs an admin token.
func (g *gitea) FindAgentAccount(ctx context.Context, repo ports.Repository, holder ports.AgentHolder) (string, error) {
	accounts, user, err := g.agentAccounts(ctx, holder)
	if err != nil || user != "" {
		return user, err
	}
	for i, a := range accounts {
		if a.err != nil {
			return "", a.err
		}
		if mine, err := g.worksHere(ctx, repo, a, i); err != nil || mine {
			return a.user, err
		}
	}
	return "", nil
}

// ClaimAgentAccount finds holder's account as FindAgentAccount does, else takes
// the first name that is free, and writes in its description whose it is. A
// name another holder has is left to them, and loses its right to repo, which
// both worked on as the same account before. It needs an admin token.
func (g *gitea) ClaimAgentAccount(ctx context.Context, repo ports.Repository, holder ports.AgentHolder,
	current ports.Credentials) (string, bool, error) {
	if len(holder.Users) == 0 || holder.Name == "" {
		return "", false, errors.New("gitea: an agent's account needs a holder and a name")
	}
	lock, _ := agentClaims.LoadOrStore(g.base.String()+" "+strings.ToLower(holder.Users[0]), &sync.Mutex{})
	mu, _ := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	accounts, user, err := g.agentAccounts(ctx, holder)
	if err != nil {
		return "", false, err
	}
	if user != "" {
		// One from before the operator set the limits gets them here.
		if err := g.changeAgent(ctx, user, "limiting", agentLimits()); err != nil {
			return "", false, err
		}
	}
	for i := 0; user == "" && i < len(accounts); i++ {
		if user, err = g.takeAccount(ctx, repo, holder, accounts[i], i); err != nil {
			return "", false, err
		}
	}
	if user == "" {
		return "", false, &ports.AgentAccessUnavailable{Reason: ReasonAgentAccountNotOurs, Message: fmt.Sprintf(
			"Gitea's accounts %s are of other agents than %s's. In Gitea's site administration, delete the last of them; "+
				"the operator then makes it again for %s", strings.Join(holder.Users, " and "), holder.Name, holder.Name)}
	}
	if current.Token == "" || !strings.EqualFold(current.Username, user) {
		return user, false, nil
	}
	live, err := g.tokenWrites(ctx, repo, current)
	return user, live, err
}

// namedAccount is what Gitea has of one of a holder's names.
type namedAccount struct {
	agentRecord
	user string
	// err is HasAgentAccount's, for an account the operator didn't make.
	err error
}

// agentAccounts reads the accounts of holder's names, up to the one that says
// it is holder's, which it returns as user: a holder keeps its account, also
// when a better name gets free.
func (g *gitea) agentAccounts(ctx context.Context, holder ports.AgentHolder) (accounts []namedAccount, user string,
	err error) {
	for _, name := range holder.Users {
		a := namedAccount{user: name}
		a.agentRecord, a.err = g.agentAccount(ctx, name)
		if a.err != nil {
			if _, ok := errors.AsType[*ports.AgentAccessUnavailable](a.err); !ok {
				return nil, "", a.err
			}
		}
		if a.there && a.holder == holder.Name {
			return nil, name, nil
		}
		accounts = append(accounts, a)
	}
	return accounts, "", nil
}

// worksHere reports whether a, the i-th name of a holder, is that holder's
// account though it doesn't say whose it is: every release until v0.34.1 gave
// a Unit's account a right to the Unit's repository and to no other Unit's.
// The names after the first are the holder's alone. One whose access has ended
// has nothing of anybody's left, so it is whose name comes first.
func (g *gitea) worksHere(ctx context.Context, repo ports.Repository, a namedAccount, i int) (bool, error) {
	if !a.there || a.holder != "" {
		return false, nil
	}
	if i > 0 || a.ended {
		return true, nil
	}
	return g.collaborates(ctx, repo, a.user)
}

// takeAccount makes a, the i-th name of holder, holder's account, and returns
// its name, or "" for one that another holder has.
func (g *gitea) takeAccount(ctx context.Context, repo ports.Repository, holder ports.AgentHolder, a namedAccount,
	i int) (string, error) {
	if a.err != nil {
		return "", a.err
	}
	if !a.there {
		password, err := randomSecret()
		if err != nil {
			return "", err
		}
		if err := g.writeAgentAccount(ctx, a.user, password, a.agentRecord); err != nil {
			return "", err
		}
		return a.user, g.noteHolder(ctx, a, holder.Name)
	}
	mine, err := g.worksHere(ctx, repo, a, i)
	if err != nil {
		return "", err
	}
	if mine {
		return a.user, g.noteHolder(ctx, a, holder.Name)
	}
	if a.holder == "" {
		return "", nil
	}
	both, err := g.collaborates(ctx, repo, a.user)
	if err != nil || !both {
		return "", err
	}
	return "", g.takeOff(ctx, repo, a.user)
}

// takeOff takes user's right to repo away.
func (g *gitea) takeOff(ctx context.Context, repo ports.Repository, user string) error {
	status, data, err := g.do(ctx, http.MethodDelete,
		"/api/v1/repos/"+repoPath(repo)+"/collaborators/"+url.PathEscape(user), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("gitea: taking %s off %s failed (HTTP %d): %s", user, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

// noteHolder writes in a's description whose agents work as it. One whose
// access has ended stays so until EnsureAgentAccess.
func (g *gitea) noteHolder(ctx context.Context, a namedAccount, holder string) error {
	a.holder = holder
	change := agentLimits()
	change["description"] = a.note()
	return g.changeAgent(ctx, a.user, "noting whose agent it is of", change)
}

// agentLimits are the settings that let an agent's account make no repository
// and no organization, as no agent needs one: it works in the repository it is
// given. Gitea takes them only of an account that is there, and says of none
// whether it has them, so they are written again at each look.
func agentLimits() map[string]any {
	return map[string]any{"max_repo_creation": 0, "allow_create_organization": false}
}

// changeAgent writes change to the account user, all of it at once.
func (g *gitea) changeAgent(ctx context.Context, user, doing string, change map[string]any) error {
	account := localAccount(user)
	maps.Copy(account, change)
	body, _ := json.Marshal(account)
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/admin/users/"+url.PathEscape(user), body)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: %s agent user %s failed (HTTP %d): %s", doing, user, status, apiMessage(data))
	}
	return nil
}

// collaborates reports whether user is a collaborator of repo.
func (g *gitea) collaborates(ctx context.Context, repo ports.Repository, user string) (bool, error) {
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/collaborators/"+url.PathEscape(user), nil)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("gitea: reading whether %s works on %s failed (HTTP %d): %s", user, repoPath(repo), status,
		apiMessage(data))
}

// tokenWrites reports whether creds' token is still one of Gitea's and writes
// to repo.
func (g *gitea) tokenWrites(ctx context.Context, repo ports.Repository, creds ports.Credentials) (bool, error) {
	as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &creds}
	status, data, err := as.do(ctx, http.MethodGet, "/api/v1/repos/"+repoPath(repo), nil)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("gitea: trying the token of %s on %s failed (HTTP %d): %s", creds.Username, repoPath(repo),
			status, apiMessage(data))
	}
	var seen struct {
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(data, &seen); err != nil {
		return false, fmt.Errorf("gitea: reading %s: %w", repoPath(repo), err)
	}
	return seen.Permissions.Push, nil
}

// notOurs is the error for the account user, which is there as what says.
func notOurs(user, what string) error {
	return &ports.AgentAccessUnavailable{Reason: ReasonAgentAccountNotOurs, Message: fmt.Sprintf(
		"Gitea has an account %s %s, and agents work only as accounts the operator made. In Gitea's site "+
			"administration, rename the account if somebody uses it, else delete it; the operator then makes its own",
		user, what)}
}

// EnsureAgentAccess makes user a restricted bot account that can write to repo
// and nothing else, and returns a fresh access token for it. It needs an admin
// token. Calling it again rotates the token of these scopes and leaves
// tokens made with other scopes alone (see agentTokenName). It uses only an
// account the operator made (HasAgentAccount). One whose access has ended is
// opened again once nothing it had is left.
func (g *gitea) EnsureAgentAccess(ctx context.Context, repo ports.Repository, user string) (ports.Credentials, error) {
	account, err := g.agentAccount(ctx, user)
	if err != nil {
		return ports.Credentials{}, err
	}
	if account.ended {
		if err := g.endAgentAccess(ctx, user, account); err != nil {
			return ports.Credentials{}, err
		}
	}
	password, err := randomSecret()
	if err != nil {
		return ports.Credentials{}, err
	}
	// On one that is there it sets a password we know, so we can make its token.
	if err := g.writeAgentAccount(ctx, user, password, account); err != nil {
		return ports.Credentials{}, err
	}

	body, _ := json.Marshal(map[string]string{"permission": "write"})
	status, data, err := g.do(ctx, http.MethodPut,
		"/api/v1/repos/"+repoPath(repo)+"/collaborators/"+url.PathEscape(user), body)
	if err != nil {
		return ports.Credentials{}, err
	}
	if status != http.StatusNoContent {
		return ports.Credentials{}, fmt.Errorf("gitea: adding %s to %s failed (HTTP %d): %s", user, repoPath(repo), status, apiMessage(data))
	}

	// Tokens are made by the user itself, with basic auth.
	as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &ports.Credentials{Username: user, Token: password}}
	tokens := "/api/v1/users/" + url.PathEscape(user) + "/tokens"
	if _, _, err := as.do(ctx, http.MethodDelete, tokens+"/"+agentTokenName, nil); err != nil {
		return ports.Credentials{}, err
	}
	body, _ = json.Marshal(map[string]any{"name": agentTokenName, "scopes": strings.Split(ports.AgentTokenScopes, ",")})
	status, data, err = as.do(ctx, http.MethodPost, tokens, body)
	if err != nil {
		return ports.Credentials{}, err
	}
	if status != http.StatusCreated {
		return ports.Credentials{}, fmt.Errorf("gitea: making a token for %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if err := json.Unmarshal(data, &token); err != nil || token.SHA1 == "" {
		return ports.Credentials{}, fmt.Errorf("gitea: reading the token for %s: %v", user, err)
	}
	return ports.Credentials{Username: user, Token: token.SHA1}, nil
}

// localAccount are the settings Gitea wants in every change of user, by which
// it is a local account (HasAgentAccount).
func localAccount(user string) map[string]any {
	return map[string]any{"login_name": user, "source_id": 0}
}

// writeAgentAccount makes the bot account user, or sets its settings again on
// one that is there, was says as what. It opens one whose access has ended, and
// leaves an administrator's lock.
func (g *gitea) writeAgentAccount(ctx context.Context, user, password string, was agentRecord) error {
	settings := map[string]any{
		"email":                model.AgentEmail(user),
		"password":             password,
		"must_change_password": false,
		"restricted":           true,
		"visibility":           visibilityPrivate,
	}
	if was.there {
		maps.Copy(settings, agentLimits())
		if was.ended {
			was.ended = false
			settings["prohibit_login"], settings["description"] = false, was.note()
		}
		return g.changeAgent(ctx, user, "updating", settings)
	}
	account := localAccount(user)
	maps.Copy(account, settings)
	account["username"] = user
	body, _ := json.Marshal(account)
	// A name taken since is refused here: Gitea makes no account over another.
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/admin/users", body)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("gitea: creating agent user %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	return g.changeAgent(ctx, user, "limiting", agentLimits())
}

// RevokeOldAgentTokens deletes the tokens the operator made for user with
// other scopes than AgentTokenScopes, before an upgrade, and keeps the current
// one. A user that doesn't exist is no error; an account the operator didn't
// make is (HasAgentAccount). One whose access has ended keeps none. It needs an
// admin token.
func (g *gitea) RevokeOldAgentTokens(ctx context.Context, user string) error {
	was, err := g.agentAccount(ctx, user)
	if err != nil || !was.there {
		return err
	}
	if was.ended {
		return g.endAgentAccess(ctx, user, was)
	}
	password, err := randomSecret()
	if err != nil {
		return err
	}
	// Tokens are listed and deleted by the user itself, with basic auth: set a
	// password we know.
	account := localAccount(user)
	account["password"], account["must_change_password"] = password, false
	body, _ := json.Marshal(account)
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/admin/users/"+url.PathEscape(user), body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil
	default:
		return fmt.Errorf("gitea: updating agent user %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &ports.Credentials{Username: user, Token: password}}
	tokens := "/api/v1/users/" + url.PathEscape(user) + "/tokens"
	status, data, err = as.do(ctx, http.MethodGet, tokens+"?limit=50", nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: listing the tokens of %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("gitea: reading the tokens of %s: %w", user, err)
	}
	for _, t := range list {
		if t.Name == agentTokenName || !strings.HasPrefix(t.Name, agentTokenPrefix) {
			continue
		}
		status, data, err := as.do(ctx, http.MethodDelete, tokens+"/"+url.PathEscape(t.Name), nil)
		if err != nil {
			return err
		}
		if status != http.StatusNoContent && status != http.StatusNotFound {
			return fmt.Errorf("gitea: revoking token %s of %s failed (HTTP %d): %s", t.Name, user, status, apiMessage(data))
		}
	}
	return nil
}

// RemoveAgentAccess deletes the bot user EnsureAgentAccess made, which drops its
// collaborator rights and tokens. It does not purge: what the bot wrote stays,
// shown as Gitea's ghost user. Gitea deletes no account that something there
// belongs to: that one loses the same, is locked and stays the operator's
// (endAgentAccess). An account the operator didn't make is an error
// (HasAgentAccount). It needs an admin token.
func (g *gitea) RemoveAgentAccess(ctx context.Context, repo ports.Repository, user string) error {
	was, err := g.agentAccount(ctx, user)
	if err != nil || !was.there {
		return err
	}
	status, data, err := g.do(ctx, http.MethodDelete, "/api/v1/admin/users/"+url.PathEscape(user), nil)
	if err != nil {
		return err
	}
	var failed error
	switch status {
	case http.StatusNoContent, http.StatusNotFound:
		return nil
	case http.StatusUnprocessableEntity:
	default:
		// The access ends now, and the account may still go at the next try.
		failed = fmt.Errorf("gitea: deleting agent user %s of %s failed (HTTP %d): %s", user, repoPath(repo), status,
			apiMessage(data))
	}
	return errors.Join(failed, g.endAgentAccess(ctx, user, was))
}

// endAgentAccess deletes the tokens of the account user, locks it, which ends
// at once whatever else would let somebody in, and takes it off every
// repository. It goes by what Gitea says is left, not by what an earlier call
// did, so one that broke off anywhere is done again, and a step that fails
// doesn't keep it from the lock.
//
// The repositories come last the first time: until the note is written with the
// lock, an earlier release's account is known by them (worksHere). They come
// first after that, before a locked account is opened to delete its tokens.
func (g *gitea) endAgentAccess(ctx context.Context, user string, was agentRecord) error {
	noted := was
	noted.ended = true
	var left error
	if was.ended {
		left = g.takeOffAll(ctx, user, was.id)
	}
	var tokens []outsideToken
	if left == nil || !was.locked {
		var err error
		tokens, err = g.tokensOf(ctx, user)
		left = errors.Join(left, err)
	}
	if len(tokens) > 0 {
		// Tokens are deleted by the account itself, which can't while it is locked.
		password, err := g.setAgentLock(ctx, user, noted, false)
		if err == nil {
			err = g.deleteTokens(ctx, user, password, tokens)
		}
		left = errors.Join(left, err)
	}
	if len(tokens) > 0 || !was.locked || !was.ended {
		if _, err := g.setAgentLock(ctx, user, noted, true); err != nil {
			return errors.Join(left, err)
		}
	}
	if !was.ended {
		left = errors.Join(left, g.takeOffAll(ctx, user, was.id))
	}
	return left
}

// takeOffAll takes the account user, whose ID is id, off every repository.
func (g *gitea) takeOffAll(ctx context.Context, user string, id int64) error {
	repos, err := g.worksOn(ctx, user, id)
	for _, repo := range repos {
		err = errors.Join(err, g.takeOff(ctx, repo, user))
	}
	return err
}

// setAgentLock locks the account user or opens it, with the note of as and a
// new password, which it returns: Gitea writes the three at once.
func (g *gitea) setAgentLock(ctx context.Context, user string, as agentRecord, locked bool) (string, error) {
	password, err := randomSecret()
	if err != nil {
		return "", err
	}
	return password, g.changeAgent(ctx, user, "ending the access of", map[string]any{"password": password,
		"must_change_password": false, "prohibit_login": locked, "description": as.note()})
}

// worksOn lists the repositories that the account user, whose ID is id, was
// given a right to, archived ones too.
func (g *gitea) worksOn(ctx context.Context, user string, id int64) ([]ports.Repository, error) {
	doing := "looking for the repositories of agent user " + user
	if id <= 0 {
		// Gitea would answer everybody's.
		return nil, errors.New("gitea: " + doing + ": the account has no ID")
	}
	var out []ports.Repository
	for page := 1; page <= maxOwnPages; page++ {
		var found struct {
			Data []struct {
				Name  string `json:"name"`
				Owner struct {
					Login string `json:"login"`
				} `json:"owner"`
			} `json:"data"`
		}
		if err := g.read(ctx, fmt.Sprintf("/api/v1/repos/search?uid=%d&mode=collaborative&limit=50&page=%d", id, page),
			doing, &found); err != nil {
			return nil, err
		}
		if len(found.Data) == 0 {
			return out, nil
		}
		for _, r := range found.Data {
			out = append(out, ports.Repository{Owner: r.Owner.Login, Name: r.Name})
		}
	}
	return nil, fmt.Errorf("gitea: %s: more than %d pages", doing, maxOwnPages)
}

type giteaPull struct {
	Number    int    `json:"number"`
	HTMLURL   string `json:"html_url"`
	State     string `json:"state"`
	Merged    bool   `json:"merged"`
	Mergeable bool   `json:"mergeable"`
	// MergeCommit is merge_commit_sha, set once the pull request is merged.
	MergeCommit *string `json:"merge_commit_sha"`
	// MergeBase is where the branch last took in its base.
	MergeBase string `json:"merge_base"`
	Head      struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	// Base.SHA is the base branch's head now, while the pull request is open.
	Base struct {
		SHA string `json:"sha"`
	} `json:"base"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
	ChangedFiles int `json:"changed_files"`
}

func (p giteaPull) pullRequest() ports.PullRequest {
	out := ports.PullRequest{Number: p.Number, URL: p.HTMLURL, Head: p.Head.Ref, HeadSHA: p.Head.SHA, State: p.State,
		Merged: p.Merged, Mergeable: p.Mergeable, Additions: p.Additions, Deletions: p.Deletions,
		ChangedFiles: p.ChangedFiles,
		Behind:       p.State == "open" && !p.Merged && p.MergeBase != "" && p.Base.SHA != "" && p.MergeBase != p.Base.SHA}
	if p.MergeCommit != nil {
		out.MergeCommit = *p.MergeCommit
	}
	return out
}

// OpenPullRequest opens a pull request from head into base, or returns the open
// one that already exists for head.
func (g *gitea) OpenPullRequest(ctx context.Context, repo ports.Repository, head, base, title, body string) (ports.PullRequest, error) {
	payload, _ := json.Marshal(map[string]string{"head": head, "base": base, "title": title, fieldBody: body})
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/repos/"+repoPath(repo)+"/pulls", payload)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if status == http.StatusCreated {
		var pull giteaPull
		if err := json.Unmarshal(data, &pull); err != nil {
			return ports.PullRequest{}, fmt.Errorf("gitea: reading the new pull request: %w", err)
		}
		return pull.pullRequest(), nil
	}
	if status != http.StatusConflict && status != http.StatusUnprocessableEntity {
		return ports.PullRequest{}, fmt.Errorf("gitea: opening a pull request from %s failed (HTTP %d): %s", head, status, apiMessage(data))
	}
	// One is open already.
	status, data, err = g.do(ctx, http.MethodGet, "/api/v1/repos/"+repoPath(repo)+"/pulls?state=open&limit=50", nil)
	if err != nil {
		return ports.PullRequest{}, err
	}
	var pulls []giteaPull
	if status != http.StatusOK || json.Unmarshal(data, &pulls) != nil {
		return ports.PullRequest{}, fmt.Errorf("gitea: listing pull requests of %s failed (HTTP %d): %s", repoPath(repo), status, apiMessage(data))
	}
	for _, p := range pulls {
		if p.Head.Ref == head {
			return p.pullRequest(), nil
		}
	}
	return ports.PullRequest{}, fmt.Errorf("gitea: opening a pull request from %s was refused and none is open", head)
}

// GetPullRequest reads a pull request.
func (g *gitea) GetPullRequest(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest, error) {
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number), nil)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if status == http.StatusNotFound {
		return ports.PullRequest{}, fmt.Errorf("gitea: pull request %d of %s: %w", number, repoPath(repo), ports.ErrPullRequestNotFound)
	}
	var pull giteaPull
	if status != http.StatusOK || json.Unmarshal(data, &pull) != nil {
		return ports.PullRequest{}, fmt.Errorf("gitea: reading pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status, apiMessage(data))
	}
	return pull.pullRequest(), nil
}

// CommentPullRequest adds a comment to a pull request.
func (g *gitea) CommentPullRequest(ctx context.Context, repo ports.Repository, number int, body string) error {
	return g.CommentIssue(ctx, repo, number, body)
}

// MergePullRequest squashes a pull request into its base and deletes its branch.
func (g *gitea) MergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	return g.merge(ctx, repo, number, headSHA, title, message, false)
}

// ForceMergePullRequest is MergePullRequest overriding the branch protection,
// which the admin user may do.
func (g *gitea) ForceMergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	return g.merge(ctx, repo, number, headSHA, title, message, true)
}

func (g *gitea) merge(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string, force bool) error {
	body := map[string]any{
		"Do":                        "squash",
		"head_commit_id":            headSHA,
		"merge_title_field":         title,
		"merge_message_field":       message,
		"delete_branch_after_merge": true,
	}
	if force {
		body["force_merge"] = true
	}
	payload, _ := json.Marshal(body)
	// While Gitea checks the pull request again, as it does after a refused
	// merge, it answers HTTP 405 "Please try again later": try again, for up
	// to branchSettleTimeout. It answers the same for a conflicted pull
	// request, which fails once the time is up, with Gitea's message.
	deadline := time.Now().Add(branchSettleTimeout)
	var failed error
	for {
		status, data, err := g.do(ctx, http.MethodPost,
			"/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number)+"/merge", payload)
		if err != nil {
			// A context that ends during a retry keeps Gitea's last answer in
			// the error, as one that ends during the pause does.
			if failed != nil && ctx.Err() != nil {
				return fmt.Errorf("%w (%w)", failed, err)
			}
			return err
		}
		if status == http.StatusOK {
			return nil
		}
		failed = fmt.Errorf("gitea: merging pull request %d failed (HTTP %d): %s", number, status, apiMessage(data))
		if status != http.StatusMethodNotAllowed || apiMessage(data) != "Please try again later" ||
			time.Now().After(deadline) {
			return failed
		}
		if err := pause(ctx); err != nil {
			return fmt.Errorf("%w (%w)", failed, err)
		}
	}
}

// UpdatePullRequest merges the base into the pull request's branch, as Gitea's
// "Update branch" button does.
func (g *gitea) UpdatePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	status, data, err := g.do(ctx, http.MethodPost,
		"/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number)+"/update?style=merge", nil)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("gitea: updating pull request %d of %s: %w", number, repoPath(repo), ports.ErrConflict)
	}
	return fmt.Errorf("gitea: updating pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status,
		apiMessage(data))
}

// PullRequestFiles returns the paths a pull request changes, both the old and the
// new path of a renamed file. A list that fills all maxIssuePages pages is
// ErrTooManyFiles, not cut short: the caller may be checking every path.
func (g *gitea) PullRequestFiles(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	var out []string
	for page := 1; ; page++ {
		if page > maxIssuePages {
			return nil, fmt.Errorf("gitea: pull request %d of %s changes %d files or more: %w",
				number, repoPath(repo), maxIssuePages*issuePageSize, ports.ErrTooManyFiles)
		}
		status, data, err := g.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/pulls/%d/files?page=%d&limit=%d",
			repoPath(repo), number, page, issuePageSize), nil)
		if err != nil {
			return nil, err
		}
		var files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
		}
		if status != http.StatusOK || json.Unmarshal(data, &files) != nil {
			return nil, fmt.Errorf("gitea: listing the files of pull request %d of %s failed (HTTP %d): %s",
				number, repoPath(repo), status, apiMessage(data))
		}
		for _, f := range files {
			out = append(out, f.Filename)
			if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
				out = append(out, f.PreviousFilename) // a rename deletes its old path
			}
		}
		if len(files) < issuePageSize {
			return out, nil
		}
	}
}

// PullRequestCommits returns a pull request's commits, oldest first, with
// their authors' emails and parent counts, without their files.
func (g *gitea) PullRequestCommits(ctx context.Context, repo ports.Repository, number int) ([]ports.PullCommit, error) {
	var out []ports.PullCommit
	for page := 1; ; page++ {
		if page > maxIssuePages {
			return nil, fmt.Errorf("gitea: pull request %d of %s has %d commits or more", number, repoPath(repo),
				maxIssuePages*issuePageSize)
		}
		status, data, err := g.do(ctx, http.MethodGet, fmt.Sprintf(
			"/api/v1/repos/%s/pulls/%d/commits?page=%d&limit=%d&verification=false&files=false",
			repoPath(repo), number, page, issuePageSize), nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("gitea: pull request %d of %s: %w", number, repoPath(repo), ports.ErrPullRequestNotFound)
		}
		var commits []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Author struct {
					Email string `json:"email"`
				} `json:"author"`
			} `json:"commit"`
			Parents []struct {
				SHA string `json:"sha"`
			} `json:"parents"`
		}
		if status != http.StatusOK || json.Unmarshal(data, &commits) != nil {
			return nil, fmt.Errorf("gitea: listing the commits of pull request %d of %s failed (HTTP %d): %s",
				number, repoPath(repo), status, apiMessage(data))
		}
		for _, c := range commits {
			out = append(out, ports.PullCommit{SHA: c.SHA, AuthorEmail: c.Commit.Author.Email, Parents: len(c.Parents)})
		}
		if len(commits) < issuePageSize {
			return out, nil
		}
	}
}

// ClosePullRequest closes a pull request without merging it.
func (g *gitea) ClosePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	payload, _ := json.Marshal(struct {
		State string `json:"state"`
	}{stateClosed})
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number), payload)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return fmt.Errorf("gitea: closing pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

func (g *gitea) DeleteBranch(ctx context.Context, repo ports.Repository, branch string) error {
	status, data, err := g.do(ctx, http.MethodDelete, branchPath(repo, branch), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("gitea: deleting branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

func (g *gitea) HasBranch(ctx context.Context, repo ports.Repository, branch string) (bool, error) {
	status, data, err := g.do(ctx, http.MethodGet, branchPath(repo, branch), nil)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("gitea: reading branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
}

func (g *gitea) BranchCommit(ctx context.Context, repo ports.Repository, branch string) (string, error) {
	status, data, err := g.do(ctx, http.MethodGet, branchPath(repo, branch), nil)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", nil
	}
	var b struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &b) != nil || b.Commit.ID == "" {
		return "", fmt.Errorf("gitea: reading branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
	}
	return b.Commit.ID, nil
}

// CreateBranch creates branch at commit: Gitea takes a commit ID as the ref
// to branch from.
func (g *gitea) CreateBranch(ctx context.Context, repo ports.Repository, branch, commit string) error {
	payload, _ := json.Marshal(map[string]string{"new_branch_name": branch, "old_ref_name": commit})
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/repos/"+repoPath(repo)+"/branches", payload)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("gitea: creating branch %s at %s in %s failed (HTTP %d): %s", branch, commit, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

// branchPath is the API path of branch in repo. Gitea takes the branch's
// slashes as they are; each segment is escaped.
func branchPath(repo ports.Repository, branch string) string {
	segments := strings.Split(branch, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "/api/v1/repos/" + repoPath(repo) + "/branches/" + strings.Join(segments, "/")
}

func repoPath(repo ports.Repository) string {
	return url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name)
}

func randomSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CheckLog returns the log of the CI job a check status links to, such as
// /apps/app/actions/runs/27/jobs/27, or ErrNoCILog when the job started and
// Gitea has no log of it.
func (g *gitea) CheckLog(ctx context.Context, repo ports.Repository, checkURL string) (string, error) {
	_, job, ok := strings.Cut(checkURL, "/jobs/")
	job = strings.Trim(job, "/")
	if !ok || job == "" || strings.Contains(job, "/") {
		return "", fmt.Errorf("gitea: %q does not link to a CI job", checkURL)
	}
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/actions/jobs/"+url.PathEscape(job)+"/logs", nil)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusNotFound && strings.Contains(apiMessage(data), "logs not found"),
		status == http.StatusOK && strings.TrimSpace(string(data)) == "":
		// Gitea has no log file for a job whose runner sent no line.
		return "", fmt.Errorf("gitea: job %s: %w", job, ports.ErrNoCILog)
	case status != http.StatusOK:
		return "", fmt.Errorf("gitea: reading the log of job %s failed (HTTP %d): %s", job, status, apiMessage(data))
	}
	return string(data), nil
}
