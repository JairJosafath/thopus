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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The account of a person's own AI (ports.OutsideAccounts). Its mark is
// Gitea's login_name of a local account, which only a site administrator
// writes and nobody else reads: Gitea has no API and no page where an account
// changes its own, and a local account that signs up has none. It holds the
// Agent's uid and how far the account is, in one field with the password's own
// write, so neither is ever there without the other.
//
// An agent's account has its own name there (HasAgentAccount), and no name can
// hold the mark's colons, so neither is ever taken for the other.

const outsideMark = "thopus:agent:"

// The ends of a mark: the code is the password; the code is over and the
// token is the way in; the account is locked, and can be opened again; it is
// locked, and was used for something else, so it never is.
const (
	markCode      = ":code"
	markConnected = ""
	markClosed    = ":closed"
	markSpent     = ":spent"
)

var _ ports.OutsideAccounts = (*gitea)(nil)

// outsideUID is what a mark may hold as a uid: nothing that ends it.
var outsideUID = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// outsideUser is an account as a site administrator reads it.
type outsideUser struct {
	Login         string    `json:"login"`
	LoginName     string    `json:"login_name"`
	SourceID      int64     `json:"source_id"`
	Admin         bool      `json:"is_admin"`
	Restricted    bool      `json:"restricted"`
	ProhibitLogin bool      `json:"prohibit_login"`
	LastLogin     time.Time `json:"last_login"`
}

func (u outsideUser) path() string { return "/api/v1/admin/users/" + url.PathEscape(u.Login) }

// signedIn reports whether somebody ever signed in to the account's pages:
// Gitea sets last_login then and never clears it. Making a token with the code
// doesn't. A session outlives a new password, and can do what no token
// of the account may, so such an account is never opened again.
func (u outsideUser) signedIn() bool { return u.LastLogin.Unix() > 0 }

type outsideToken struct {
	ID     int64    `json:"id,omitempty"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

// marked returns the local accounts whose login_name is exactly the mark of uid
// that ends in end.
func (g *gitea) marked(ctx context.Context, uid, end string) ([]outsideUser, error) {
	if !outsideUID.MatchString(uid) {
		return nil, errors.New("gitea: the Agent's uid can't be in an account's mark")
	}
	mark := outsideMark + uid + end
	var out []outsideUser
	for page := 1; ; page++ {
		var users []outsideUser
		path := fmt.Sprintf("/api/v1/admin/users?login_name=%s&limit=50&page=%d", url.QueryEscape(mark), page)
		if err := g.read(ctx, path, "looking for the account of Agent "+uid, &users); err != nil {
			return nil, err
		}
		if len(users) == 0 {
			return out, nil
		}
		for _, u := range users {
			if u.LoginName == mark && u.SourceID == 0 && u.Login != "" {
				out = append(out, u)
			}
		}
		if page == maxOwnPages {
			// A server that knows no login_name to look for answers every account.
			return nil, errors.New("gitea: looking for the account of Agent " + uid + ": the listing doesn't end")
		}
	}
}

// live returns the Agent's accounts that aren't closed. There is one at most,
// unless an administrator wrote a mark.
func (g *gitea) live(ctx context.Context, uid string) ([]outsideUser, error) {
	waiting, err := g.marked(ctx, uid, markCode)
	if err != nil {
		return nil, err
	}
	connected, err := g.marked(ctx, uid, markConnected)
	return append(waiting, connected...), err
}

// closed returns the Agent's locked accounts, those that can be opened again
// first.
func (g *gitea) closed(ctx context.Context, uid string) ([]outsideUser, error) {
	closed, err := g.marked(ctx, uid, markClosed)
	if err != nil {
		return nil, err
	}
	spent, err := g.marked(ctx, uid, markSpent)
	return append(closed, spent...), err
}

// read decodes the 200 of a GET into out.
func (g *gitea) read(ctx context.Context, path, doing string, out any) error {
	status, data, err := g.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: %s failed (HTTP %d): %s", doing, status, apiMessage(data))
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("gitea: %s: %w", doing, err)
	}
	return nil
}

// as is Gitea as user, signed in with password.
func (g *gitea) as(user, password string) *gitea {
	out := *g
	out.basic = &ports.Credentials{Username: user, Token: password}
	return &out
}

// tokensOf lists the tokens of an account, names and scopes. Gitea serves them
// to basic auth alone, which takes the operator's token as the password.
func (g *gitea) tokensOf(ctx context.Context, account string) ([]outsideToken, error) {
	reader := g
	if g.basic == nil {
		login, err := g.Login(ctx)
		if err != nil {
			return nil, err
		}
		reader = g.as(login, g.creds.Token)
	}
	var out []outsideToken
	for page := 1; page <= maxOwnPages; page++ {
		var tokens []outsideToken
		if err := reader.read(ctx, fmt.Sprintf("%s?limit=50&page=%d", tokensPath(account), page),
			"listing the tokens of "+account, &tokens); err != nil {
			return nil, err
		}
		if len(tokens) == 0 {
			return out, nil
		}
		out = append(out, tokens...)
	}
	return nil, fmt.Errorf("gitea: %s has more than %d pages of tokens", account, maxOwnPages)
}

// connectToken reports whether t is the token ConnectWithCode makes.
func connectToken(t outsideToken) bool {
	want := strings.Split(ports.ConnectTokenScopes, ",")
	got := slices.Clone(t.Scopes)
	slices.Sort(want)
	slices.Sort(got)
	return t.Name == ports.ConnectTokenName && slices.Equal(got, want)
}

// setOutside writes an account's password and mark, and whether it is locked:
// Gitea writes the three at once.
func (g *gitea) setOutside(ctx context.Context, u outsideUser, mark, password string, locked bool) error {
	return g.patchOutside(ctx, u, outsideChange{LoginName: mark, Password: password, MustChange: new(bool),
		ProhibitLogin: &locked})
}

// outsideChange is what the admin API takes to make or change an account; what
// is left out stays as it is. Gitea wants login_name and source_id each time.
type outsideChange struct {
	Username      string `json:"username,omitempty"`
	LoginName     string `json:"login_name"`
	SourceID      int64  `json:"source_id"`
	Email         string `json:"email,omitempty"`
	Password      string `json:"password,omitempty"`
	MustChange    *bool  `json:"must_change_password,omitempty"`
	ProhibitLogin *bool  `json:"prohibit_login,omitempty"`
	outsideLimits
}

func (c outsideChange) body() []byte {
	data, _ := json.Marshal(c) //nolint:gosec // the password is what the call sets, and goes to Gitea alone
	return data
}

// outsideLimits hold the account to what it is given.
type outsideLimits struct {
	Restricted   bool   `json:"restricted,omitempty"`
	Visibility   string `json:"visibility,omitempty"`
	Description  string `json:"description,omitempty"`
	Repositories *int   `json:"max_repo_creation,omitempty"`
	MakesOrgs    *bool  `json:"allow_create_organization,omitempty"`
}

var limited = outsideLimits{Restricted: true, Visibility: visibilityPrivate, Description: outsideNote,
	Repositories: new(int), MakesOrgs: new(bool)}

// outsideNote tells who looks at the account in Gitea what it is. It proves
// nothing: the code's holder can change it.
const outsideNote = "thopus: a person's own AI"

const visibilityPrivate = "private"

func (g *gitea) patchOutside(ctx context.Context, u outsideUser, change outsideChange) error {
	status, data, err := g.do(ctx, http.MethodPatch, u.path(), change.body())
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: changing the account %s failed (HTTP %d): %s", u.Login, status, apiMessage(data))
	}
	return nil
}

// usedOtherwise says what was done with the account that `thopus connect`
// doesn't do, as far as a site administrator sees it, "" for nothing.
func (g *gitea) usedOtherwise(ctx context.Context, u outsideUser, tokens []outsideToken) (string, error) {
	switch {
	case u.Admin:
		return "administers the Git host", nil
	case u.signedIn():
		return "was signed in to in a browser", nil
	case len(tokens) > 1 || len(tokens) == 1 && !connectToken(tokens[0]):
		return "has a token that `thopus connect` didn't make", nil
	}
	hasKeys, err := g.hasSSHKeys(ctx, u.Login)
	if hasKeys {
		return "has an SSH key", nil
	}
	return "", err
}

// usedOtherwiseAs is usedOtherwise with the account's password, which shows
// its e-mail addresses too: one that the code added could ask for a new password.
func (g *gitea) usedOtherwiseAs(ctx context.Context, u outsideUser, password string,
	tokens []outsideToken) (string, error) {
	if used, err := g.usedOtherwise(ctx, u, tokens); used != "" || err != nil {
		return used, err
	}
	var emails []json.RawMessage
	err := g.as(u.Login, password).read(ctx, "/api/v1/user/emails", "reading the e-mail addresses of "+u.Login, &emails)
	if err == nil && len(emails) != 1 {
		return "has another e-mail address", nil
	}
	return "", err
}

func (g *gitea) hasSSHKeys(ctx context.Context, account string) (bool, error) {
	var keys []json.RawMessage
	err := g.read(ctx, "/api/v1/users/"+url.PathEscape(account)+"/keys?limit=1", "listing the SSH keys of "+account, &keys)
	return len(keys) > 0, err
}

func misused(account, trouble string) error {
	return &ports.OutsideAccountRefused{Message: fmt.Sprintf(
		"The Git host's account %s %s, so it isn't as the operator left it. Connect the AI again, with a new code", account,
		trouble)}
}

func taken(account, why string) error {
	return &ports.OutsideAccountRefused{Message: fmt.Sprintf(
		"The Git host can't give this AI the account %s: %s. Nothing was changed there; choose another name", account, why)}
}

// OutsideAccount implements ports.OutsideAccounts.
func (g *gitea) OutsideAccount(ctx context.Context, uid string) (ports.OutsideAccount, error) {
	live, err := g.live(ctx, uid)
	if err != nil {
		return ports.OutsideAccount{}, err
	}
	if len(live) == 0 {
		closed, err := g.closed(ctx, uid)
		if err != nil || len(closed) == 0 {
			return ports.OutsideAccount{}, err
		}
		return ports.OutsideAccount{Name: closed[0].Login, State: ports.OutsideAccountClosed}, nil
	}
	u := live[0]
	out := ports.OutsideAccount{Name: u.Login, State: ports.OutsideAccountConnected}
	tokens, err := g.tokensOf(ctx, u.Login)
	if err != nil {
		return ports.OutsideAccount{}, err
	}
	if strings.HasSuffix(u.LoginName, markCode) {
		out.State = ports.OutsideAccountWaiting
		if len(tokens) > 0 {
			out.State = ports.OutsideAccountCodeUsed
		}
	}
	if len(live) > 1 {
		return out, misused(u.Login, "isn't the only one with its Agent's mark")
	}
	trouble, err := g.usedOtherwise(ctx, u, tokens)
	switch {
	case err != nil || trouble != "":
	case !u.Restricted:
		trouble = "is no longer restricted"
	case u.ProhibitLogin:
		trouble = "was locked by an administrator"
	case len(tokens) == 0 && out.State == ports.OutsideAccountConnected:
		trouble = "has no token any more"
	}
	if err == nil && trouble != "" {
		err = misused(u.Login, trouble)
	}
	return out, err
}

// OpenOutsideAccount implements ports.OutsideAccounts. The code is the last
// thing it writes, on an account that is restricted and can make no
// repository or organization by then, so a call that breaks off leaves one that
// nobody can sign in to, and the next call goes on with it.
func (g *gitea) OpenOutsideAccount(ctx context.Context, uid, name, code string) error {
	if len(code) < ports.MinCodeLength {
		return fmt.Errorf("gitea: a one-time code has at least %d characters", ports.MinCodeLength)
	}
	if err := g.CloseOutsideAccount(ctx, uid); err != nil {
		return err
	}
	u, err := g.closedAccount(ctx, uid, name)
	if err != nil {
		return err
	}
	if u.Login == "" {
		if u, err = g.makeOutside(ctx, uid, name); err != nil {
			return err
		}
	}
	if err := g.patchOutside(ctx, u, outsideChange{LoginName: outsideMark + uid + markClosed,
		outsideLimits: limited}); err != nil {
		return err
	}
	return g.setOutside(ctx, u, outsideMark+uid+markCode, code, false)
}

// closedAccount returns the account name when it is the Agent's own, closed and
// never used but as it was made for, and none when the name is free. Any other
// is refused.
func (g *gitea) closedAccount(ctx context.Context, uid, name string) (outsideUser, error) {
	var u outsideUser
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/users/"+url.PathEscape(name), nil)
	if err != nil {
		return u, err
	}
	if status == http.StatusNotFound {
		return u, nil
	}
	if status != http.StatusOK {
		return u, fmt.Errorf("gitea: reading the account %s failed (HTTP %d): %s", name, status, apiMessage(data))
	}
	if err := json.Unmarshal(data, &u); err != nil || u.Login == "" {
		return outsideUser{}, fmt.Errorf("gitea: reading the account %s: no account in the answer", name)
	}
	if !strings.EqualFold(u.Login, name) {
		// Gitea leads from the old name of a renamed account to that account.
		return outsideUser{}, nil
	}
	if u.SourceID != 0 || u.LoginName != outsideMark+uid+markClosed && u.LoginName != outsideMark+uid+markSpent {
		return outsideUser{}, taken(name, "the name is somebody else's")
	}
	// Unlocked, a token that is left would work again.
	tokens, err := g.tokensOf(ctx, u.Login)
	if err != nil {
		return outsideUser{}, err
	}
	used, err := g.usedOtherwise(ctx, u, tokens)
	if err != nil {
		return outsideUser{}, err
	}
	if used != "" || len(tokens) > 0 || u.LoginName != outsideMark+uid+markClosed {
		return outsideUser{}, taken(name, "it was used for something else")
	}
	return u, nil
}

// makeOutside makes the account, marked as closed and with a password nobody
// knows.
func (g *gitea) makeOutside(ctx context.Context, uid, name string) (outsideUser, error) {
	password, err := randomSecret()
	if err != nil {
		return outsideUser{}, err
	}
	// Gitea takes the limits on repositories and organizations only of an
	// account that is there: OpenOutsideAccount writes them next.
	account := outsideChange{Username: name, LoginName: outsideMark + uid + markClosed,
		Email: model.AgentEmail(name), Password: password, MustChange: new(bool), outsideLimits: limited}
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/admin/users", account.body())
	if err != nil {
		return outsideUser{}, err
	}
	switch status {
	case http.StatusCreated:
		return outsideUser{Login: name}, nil
	case http.StatusUnprocessableEntity:
		// Taken since, a name Gitea keeps for itself, or one it can't have.
		return outsideUser{}, taken(name, apiMessage(data))
	default:
		return outsideUser{}, fmt.Errorf("gitea: making the account %s failed (HTTP %d): %s", name, status,
			apiMessage(data))
	}
}

// SealOutsideAccount implements ports.OutsideAccounts. The password changes
// first, so what is read after it is all that the code ever did. The mark
// changes last: a call that breaks off is done again.
func (g *gitea) SealOutsideAccount(ctx context.Context, uid string) (bool, error) {
	found, err := g.OutsideAccount(ctx, uid)
	if _, refused := errors.AsType[*ports.OutsideAccountRefused](err); refused {
		return false, errors.Join(err, g.CloseOutsideAccount(ctx, uid))
	}
	if err != nil || found.State == ports.OutsideAccountNone || found.State == ports.OutsideAccountClosed {
		return false, err
	}
	if found.State == ports.OutsideAccountConnected {
		return true, nil
	}
	password, err := randomSecret()
	if err != nil {
		return false, err
	}
	u := outsideUser{Login: found.Name, LoginName: outsideMark + uid + markCode}
	if err := g.setOutside(ctx, u, u.LoginName, password, false); err != nil {
		return false, err
	}
	// As the account is now: a sign-in with the code may have come just before.
	if err := g.read(ctx, "/api/v1/users/"+url.PathEscape(u.Login), "reading the account "+u.Login, &u); err != nil {
		return false, err
	}
	tokens, err := g.tokensOf(ctx, u.Login)
	if err != nil {
		return false, err
	}
	used, err := g.usedOtherwiseAs(ctx, u, password, tokens)
	if err != nil {
		return false, err
	}
	if used != "" {
		return false, errors.Join(misused(u.Login, used), g.CloseOutsideAccount(ctx, uid))
	}
	if len(tokens) == 0 {
		return false, g.CloseOutsideAccount(ctx, uid)
	}
	if password, err = randomSecret(); err != nil {
		return false, err
	}
	if err := g.setOutside(ctx, u, outsideMark+uid+markConnected, password, false); err != nil {
		return false, err
	}
	return true, nil
}

// CloseOutsideAccount implements ports.OutsideAccounts. It deletes no account:
// Gitea shows what a deleted one wrote as nobody's, and refuses to delete one
// that forked a repository.
func (g *gitea) CloseOutsideAccount(ctx context.Context, uid string) error {
	open, err := g.live(ctx, uid)
	if err != nil {
		return err
	}
	closed, err := g.closed(ctx, uid)
	if err != nil {
		return err
	}
	for _, u := range closed {
		if !u.ProhibitLogin {
			open = append(open, u) // unlocked by hand, or made and not yet given its code
		}
	}
	for _, u := range open {
		if err := g.closeOutside(ctx, uid, u); err != nil {
			return err
		}
	}
	return nil
}

// closeOutside deletes the account's tokens and locks it. The lock is what ends
// every token, session and key at once; without the tokens, the account can be
// opened again.
func (g *gitea) closeOutside(ctx context.Context, uid string, u outsideUser) error {
	password, err := randomSecret()
	if err != nil {
		return err
	}
	// Tokens are deleted by the account itself, which can't while it is locked.
	if err := g.setOutside(ctx, u, u.LoginName, password, false); err != nil {
		return err
	}
	mark, left := g.emptyOutside(ctx, u, password)
	if left != nil {
		mark = u.LoginName // locked all the same, and tried again
	} else {
		mark = outsideMark + uid + mark
	}
	if password, err = randomSecret(); err != nil {
		return errors.Join(left, err)
	}
	return errors.Join(left, g.setOutside(ctx, u, mark, password, true))
}

// emptyOutside deletes the tokens of u, and returns the end of the mark that
// it then gets.
func (g *gitea) emptyOutside(ctx context.Context, u outsideUser, password string) (string, error) {
	tokens, err := g.tokensOf(ctx, u.Login)
	if err != nil {
		return "", err
	}
	used, err := g.usedOtherwiseAs(ctx, u, password, tokens)
	if err != nil {
		return "", err
	}
	err = g.deleteTokens(ctx, u.Login, password, tokens)
	switch {
	case u.signedIn():
		// A second factor that somebody set refuses the password; the lock
		// ends the tokens, and the account is never unlocked.
		return markSpent, nil
	case used != "" || strings.HasSuffix(u.LoginName, markSpent):
		return markSpent, err
	}
	return markClosed, err
}

// deleteTokens deletes tokens of the account, as the account.
func (g *gitea) deleteTokens(ctx context.Context, account, password string, tokens []outsideToken) error {
	as := g.as(account, password)
	for _, t := range tokens {
		status, data, err := as.do(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", tokensPath(account), t.ID), nil)
		if err != nil {
			return err
		}
		if status != http.StatusNoContent && status != http.StatusNotFound {
			return fmt.Errorf("gitea: deleting a token of %s failed (HTTP %d): %s", account, status, apiMessage(data))
		}
	}
	return nil
}
