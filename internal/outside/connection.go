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

package outside

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// Connection is a Git host that a person connected this machine to, as one
// account: what `thopus connect` stores, and all that thopus needs to find the
// account's work there (#962; docs/plans/done/plan-with-your-own-ai.md).
type Connection struct {
	// URL is the host's, as the person gave it.
	URL string `json:"url"`
	// Provider is model.ProviderGitHub, model.ProviderGitLab, or "" for the kind
	// of host that the chart brings.
	Provider string `json:"provider,omitempty"`
	Account  string `json:"account"`
	// Operator is the operator's login there: an offer counts from it alone.
	Operator string `json:"operator"`
	// Token is the account's. Nothing prints it: String and GoString leave it out.
	Token string `json:"token"`
}

// String names the connection without its token.
func (c Connection) String() string { return c.Account + " on " + c.URL }

// GoString is String, so that no %#v prints the token either.
func (c Connection) GoString() string { return c.String() }

// Hosts that say their provider by their name.
var providerHosts = map[string]string{"github.com": model.ProviderGitHub, "gitlab.com": model.ProviderGitLab}

// NewConnection is a connection without its token, of what a person typed. No
// error quotes any of it, as a code may have been typed in the wrong place.
func NewConnection(hostURL, account, operator, provider string) (Connection, error) {
	c := Connection{URL: strings.TrimRight(strings.TrimSpace(hostURL), "/"), Account: account, Operator: operator,
		Provider: provider}
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" || u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS {
		return Connection{}, errors.New("the first word is the address of the Git host, such as http://localhost:3000")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return Connection{}, errors.New("the address of the Git host holds a user, a ? or a #; give it without")
	}
	host, err := Host(c.URL)
	if err != nil {
		return Connection{}, fmt.Errorf("the address of the Git host %w", err)
	}
	if !isLogin(account) {
		return Connection{}, errors.New("the second word is the account's name on the Git host")
	}
	if !isLogin(operator) {
		return Connection{}, errors.New("-operator is missing or no login: it is the operator's name on the Git host, " +
			"which Account settings shows with the command")
	}
	if c.Provider == "" {
		c.Provider = providerHosts[host]
	}
	if c.Provider != "" && c.Provider != model.ProviderGitHub && c.Provider != model.ProviderGitLab {
		return Connection{}, fmt.Errorf("-provider is %s or %s; leave it out for any other host", model.ProviderGitHub,
			model.ProviderGitLab)
	}
	return c, nil
}

// isLogin reports whether s can be a login: one word, which no program takes
// for a flag.
func isLogin(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, func(r rune) bool {
		return r <= ' ' || r == 0x7f || strings.ContainsRune(`/\'"@:`, r)
	})
}

// HasCodes reports whether the host may give a one-time code for the account:
// only one where the operator makes the accounts does.
func (c Connection) HasCodes() bool { return c.Provider == "" }

// Exposed reports whether what is sent to the host can be read on the way: it is
// on http, and on another machine.
func (c Connection) Exposed() bool {
	b := c.bound()
	return b.HTTP && !Bound{Host: b.Host}.overHTTP()
}

// bound is the one place the token may go.
func (c Connection) bound() Bound {
	host, _ := Host(c.URL)
	u, err := url.Parse(c.URL)
	return Bound{Host: host, HTTP: err == nil && u.Scheme == schemeHTTP}
}

// config is how the host is reached as the account, for owner's repositories.
func (c Connection) config(owner string) ports.Config {
	return ports.Config{Kind: c.Provider, URL: c.URL, Owner: owner, Credentials: ports.Credentials{Token: c.Token}}
}

func (c Connection) same(o Connection) bool {
	return c.URL == o.URL && strings.EqualFold(c.Account, o.Account)
}

// Store is the file of the person's connections, tokens included: only its owner
// can read it, and thopus reads no other.
type Store struct {
	// Dir is thopus's folder in the person's own configuration folder.
	Dir string
}

// Path is the file.
func (s Store) Path() string { return filepath.Join(s.Dir, "connections.json") }

type storedConnections struct {
	Connections []Connection `json:"connections"`
}

// ownerOnly is the file's mode, and the folder's with the x of a folder.
const ownerOnly fs.FileMode = 0o600

// Load reads the connections, none when there is no file. A file that others can
// read is an error: its tokens are to be made anew.
func (s Store) Load() ([]Connection, error) {
	info, err := os.Stat(s.Path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Windows has no such modes: there the folder is what keeps others out.
	if open := info.Mode().Perm() &^ ownerOnly; open != 0 && runtime.GOOS != "windows" {
		return nil, fmt.Errorf("%s can be read or changed by others (mode %04o), and it holds tokens: chmod 600 it, "+
			"and make a new code for each account in it if somebody may have read it", s.Path(), info.Mode().Perm())
	}
	data, err := os.ReadFile(s.Path())
	if err != nil {
		return nil, err
	}
	var stored storedConnections
	if json.Unmarshal(data, &stored) != nil {
		// The decoder's error may quote the file.
		return nil, fmt.Errorf("%s isn't as thopus wrote it: remove it and connect again", s.Path())
	}
	return stored.Connections, nil
}

// Check says why the store can't take a connection. A code works once, so this
// comes before it is used.
func (s Store) Check() error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	return s.save(list, true)
}

// Put stores c, in place of the one with the same account there.
func (s Store) Put(c Connection) error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	return s.save(append(slices.DeleteFunc(list, c.same), c), false)
}

// Remove takes c away.
func (s Store) Remove(c Connection) error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	return s.save(slices.DeleteFunc(list, c.same), false)
}

// save writes list beside the file and then puts it in the file's place, so that
// one is there whole or not at all; a trial stops before that.
func (s Store) save(list []Connection, trial bool) (err error) {
	if err := os.MkdirAll(s.Dir, ownerOnly|0o100); err != nil {
		return err
	}
	// CreateTemp makes a file only its owner can read.
	f, err := os.CreateTemp(s.Dir, ".connections-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil || trial {
			_ = os.Remove(f.Name())
		}
	}()
	data, err := json.MarshalIndent(storedConnections{list}, "", "  ") //nolint:gosec // G117: the tokens' own file
	if err == nil {
		_, err = f.Write(append(data, '\n'))
	}
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil || trial {
		return err
	}
	return os.Rename(f.Name(), s.Path())
}

// For reports whether the token is for host over protocol, as git asks: the
// connection's own host and scheme, and no other.
func (c Connection) For(protocol, host string) bool {
	u, err := url.Parse(c.URL)
	if err != nil || !strings.EqualFold(u.Scheme, protocol) {
		return false
	}
	asked, err := Host(protocol + "://" + host)
	return err == nil && asked == c.bound().Host
}
