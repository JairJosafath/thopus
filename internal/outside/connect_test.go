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

package outside_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

const (
	gitURL   = "http://localhost:3000"
	operator = "thopus-operator"
	account  = "webshop-my-ai"
)

// fakeHosts builds views of the fake host. repeats makes the code exchange fail
// with an error that repeats the code, as a careless host's might.
type fakeHosts struct {
	*fake.Git
	repeats bool
}

func (h fakeHosts) GitHost(cfg ports.Config) (ports.GitHost, error) { return h.For(cfg), nil }

func (h fakeHosts) Account(cfg ports.Config) (ports.OwnAccount, error) { return h.For(cfg), nil }

func (h fakeHosts) CodeExchange(cfg ports.Config) (ports.CodeExchange, error) {
	if h.repeats {
		return repeating{}, nil
	}
	return h.For(cfg), nil
}

type repeating struct{}

func (repeating) ConnectWithCode(_ context.Context, _, code string) (ports.Credentials, error) {
	return ports.Credentials{}, fmt.Errorf("no such password %s", code)
}

func newConnection(t *testing.T, provider string) outside.Connection {
	t.Helper()
	c, err := outside.NewConnection(gitURL, account, operator, provider)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// codeFor opens the account on g, as the operator does, and returns its code.
func codeFor(t *testing.T, g *fake.Git) string {
	t.Helper()
	code := rand.Text() + rand.Text()
	if err := g.OpenOutsideAccount(t.Context(), "uid-1", account, code); err != nil {
		t.Fatal(err)
	}
	return code
}

// #962: a code becomes the account's token, in one file that only its owner can
// read. Nothing prints the token, and the code is nowhere.
func TestConnect962(t *testing.T) {
	t.Parallel()
	g := fake.New()
	code, store := codeFor(t, g), outside.Store{Dir: filepath.Join(t.TempDir(), "thopus")}
	// As it comes from a terminal, or a paste.
	if err := outside.Connect(t.Context(), fakeHosts{Git: g}, store, newConnection(t, ""), " "+code+"\r\n", true); err != nil {
		t.Fatal(err)
	}
	all, err := store.Load()
	if err != nil || len(all) != 1 {
		t.Fatalf("#962 %d connections are stored, %v", len(all), err)
	}
	if login, err := g.For(ports.Config{Credentials: ports.Credentials{Token: all[0].Token}}).Login(t.Context()); err != nil ||
		login != account {
		t.Errorf("#962 the stored token is of %q, %v", login, err)
	}
	for path, want := range map[string]os.FileMode{store.Path(): 0o600, store.Dir: 0o700} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("#962 %s has mode %v, %v; want %v", path, info.Mode().Perm(), err, want)
		}
	}
	text, err := os.ReadFile(store.Path())
	if err != nil || strings.Contains(string(text), code) {
		t.Errorf("#962 the file holds the code, %v", err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if said := fmt.Sprintf(verb, all) + fmt.Sprintf(verb, &all[0]); strings.Contains(said, all[0].Token) {
			t.Errorf("#962 %s prints the token", verb)
		}
	}
	// A code works once, and what was stored stays.
	err = outside.Connect(t.Context(), fakeHosts{Git: g}, store, newConnection(t, ""), code, true)
	if !errors.Is(err, ports.ErrCodeRefused) || strings.Contains(err.Error(), code) {
		t.Errorf("#962 the code a second time: %v", err)
	}
	// A new code replaces the connection.
	if err := outside.Connect(t.Context(), fakeHosts{Git: g}, store, newConnection(t, ""), codeFor(t, g), true); err != nil {
		t.Fatal(err)
	}
	again, err := store.Load()
	if err != nil || len(again) != 1 || again[0].Token == all[0].Token {
		t.Errorf("#962 %d connections after a new code, %v", len(again), err)
	}
	if err := store.Remove(again[0]); err != nil {
		t.Fatal(err)
	}
	if left, err := store.Load(); err != nil || len(left) != 0 {
		t.Errorf("#962 %d connections are left, %v", len(left), err)
	}
	if entries, err := os.ReadDir(store.Dir); err != nil || len(entries) != 1 {
		t.Errorf("#962 %d files are left in the folder, %v; want the one", len(entries), err)
	}
}

// #962: what goes wrong is said without the code or the token, and keeps nothing.
func TestConnectRefuses962(t *testing.T) {
	t.Parallel()
	g := fake.New()
	code, token := codeFor(t, g), rand.Text()
	g.SetLogin(token, "somebody-else")
	store := outside.Store{Dir: filepath.Join(t.TempDir(), "thopus")}
	for _, tc := range []struct {
		name, provider, secret, want string
		coded                        bool
		hosts                        outside.Hosts
	}{
		{name: "a wrong code", secret: rand.Text(), coded: true, want: "doesn't take this code"},
		{name: "a host that repeats the code", secret: code, coded: true, hosts: fakeHosts{g, true}, want: "isn't shown"},
		{name: "nothing", secret: "\n", coded: true, want: "nothing was typed"},
		{name: "two words", secret: code + " " + code, coded: true, want: "more than one word"},
		{name: "a token of another account", provider: "github", secret: token, want: "somebody-else"},
		{name: "a token of nobody", provider: "gitlab", secret: rand.Text(), want: "whose token"},
	} {
		hosts := tc.hosts
		if hosts == nil {
			hosts = fakeHosts{Git: g}
		}
		err := outside.Connect(t.Context(), hosts, store, newConnection(t, tc.provider), tc.secret, tc.coded)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("#962 %s: %v, want %q", tc.name, err, tc.want)
		} else if s := strings.TrimSpace(tc.secret); s != "" && strings.Contains(err.Error(), s) {
			t.Errorf("#962 %s: the error repeats what was typed", tc.name)
		}
	}
	if all, err := store.Load(); err != nil || len(all) != 0 {
		t.Errorf("#962 %d connections are stored, %v", len(all), err)
	}
	// Where the connection can't be kept, the code isn't used up.
	taken := filepath.Join(t.TempDir(), "taken")
	if err := os.WriteFile(taken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := outside.Connect(t.Context(), fakeHosts{Git: g}, outside.Store{Dir: taken}, newConnection(t, ""), code,
		true); err == nil {
		t.Error("#962 connected with nowhere to keep it")
	}
	if err := outside.Connect(t.Context(), fakeHosts{Git: g}, store, newConnection(t, ""), code, true); err != nil {
		t.Errorf("#962 the code was used up: %v", err)
	}
}

// #962: a file that others can read is refused, and so is one that isn't
// thopus's, without a word of it.
func TestStoreRefuses962(t *testing.T) {
	t.Parallel()
	token := rand.Text()
	c := newConnection(t, "")
	c.Token = token
	store := outside.Store{Dir: t.TempDir()}
	if err := store.Put(c); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o640, 0o604, 0o620} {
		if err := os.Chmod(store.Path(), mode); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), "chmod 600") || strings.Contains(err.Error(), token) {
			t.Errorf("#962 a file of mode %v: %v", mode, err)
		}
	}
	if err := os.Remove(store.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), []byte(`{"connections": "`+token+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil || strings.Contains(err.Error(), token) {
		t.Errorf("#962 a file that isn't thopus's: %v", err)
	}
}

// #962: what is typed is checked, and never repeated: it may be the code.
func TestNewConnection962(t *testing.T) {
	t.Parallel()
	typed := rand.Text()
	for _, tc := range []struct{ url, account, operator, provider, want string }{
		{typed, account, operator, "", "address of the Git host"},
		{"ftp://" + typed, account, operator, "", "address of the Git host"},
		{"http://me:" + typed + "@localhost:3000", account, operator, "", "holds a user"},
		{gitURL + "?code=" + typed, account, operator, "", "holds a user, a ?"},
		{gitURL + "#" + typed, account, operator, "", "holds a user, a ?"},
		{gitURL, "-" + typed, operator, "", "the account's name"},
		{gitURL, "two " + typed, operator, "", "the account's name"},
		{gitURL, account, "", "", "-operator"},
		{gitURL, account, operator, typed, "-provider"},
	} {
		if _, err := outside.NewConnection(tc.url, tc.account, tc.operator, tc.provider); err == nil ||
			!strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), typed) {
			t.Errorf("#962 %+v: %v, want %q", tc, err, tc.want)
		}
	}
	for url, want := range map[string]struct {
		provider       string
		codes, exposed bool
	}{
		"https://github.com/":         {"github", false, false},
		"https://GitLab.com":          {"gitlab", false, false},
		"http://localhost:3000/":      {"", true, false},
		"http://127.0.0.1:3000":       {"", true, false},
		"http://git.example.com":      {"", true, true},
		"https://git.example.com/git": {"", true, false},
	} {
		c, err := outside.NewConnection(url, account, operator, "")
		if err != nil || c.Provider != want.provider || c.HasCodes() != want.codes || c.Exposed() != want.exposed {
			t.Errorf("#962 %s is %+v (%q, codes %v, exposed %v), %v", url, c, c.Provider, c.HasCodes(), c.Exposed(), err)
		}
	}
}
