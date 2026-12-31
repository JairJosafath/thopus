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

package main

import (
	"context"
	"crypto/rand"
	"go/build"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
)

// #268: thopus sends the credential only to the host THOPUS_GIT_HOST
// names: with none, or with a GitProvider on another host, it refuses
// before any request, and no output carries the token.
func TestCredentialHost268(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		host, url, want string
	}{
		"no host":         {"", "http://localhost:3000", outside.HostVar},
		"another host":    {"http://localhost:3000", "https://git.example.com", "git.example.com"},
		"user in the url": {"http://localhost:3000", "http://jane@localhost:3000", "user or password"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.vars[outside.HostVar] = c.host
			w.writeObjects(t, c.url)
			code, stdout, stderr := w.thopus(t, "next")
			if code == 0 || !strings.Contains(stderr, c.want) {
				t.Errorf("#268 next exited %d: %s; want refused naming %s", code, stderr, c.want)
			}
			if w.hosts.built.Load() != 0 {
				t.Errorf("#268 %d hosts built before the refusal", w.hosts.built.Load())
			}
			if strings.Contains(stdout+stderr, w.token) {
				t.Error("#268 the output carries the credential")
			}
		})
	}
}

// The objects file is read as kubectl get -o yaml writes it: with no file,
// with no Crew in it, or with a Crew whose Unit is missing, thopus says so.
func TestObjectsFile(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := os.Remove(filepath.Join(w.dir, objectsFile)); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := w.thopus(t, "next"); code != 1 || !strings.Contains(stderr, "kubectl get -o yaml") {
		t.Errorf("next with no objects file exited %d: %s", code, stderr)
	}
	for body, want := range map[string]string{
		"apiVersion: v1\nkind: List\nitems: []\n": "no Crew",
		"apiVersion: factory.thopus.io/v1beta1\nkind: Crew\nmetadata:\n  name: c\n" +
			"spec:\n  unitRef:\n    name: gone\n": "no Unit gone",
	} {
		if err := os.WriteFile(filepath.Join(w.dir, objectsFile), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := w.thopus(t, "next"); code != 1 || !strings.Contains(stderr, want) {
			t.Errorf("next with %q exited %d: %s; want %q", body, code, stderr, want)
		}
	}
	if code, _, _ := w.thopus(t, "init"); code != 2 {
		t.Errorf("thopus init exited %d, want 2: the no-cluster commands are gone (#545)", code)
	}
}

// #268: a redirect to another host is not followed with the credential,
// whichever redirect status the host answers, on any host adapter.
func TestRedirectToAnotherHost268(t *testing.T) {
	t.Parallel()
	token := rand.Text()
	var reached, carried atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		if strings.Contains(r.Header.Get("Authorization"), token) {
			carried.Add(1)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer other.Close()
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+r.URL.Path, status)
		}))
		for _, kind := range []string{"", "github", "gitlab"} {
			reached.Store(0)
			carried.Store(0)
			h, err := hosts{}.GitHost(ports.Config{Kind: kind, URL: first.URL, Owner: "webshop",
				Credentials: ports.Credentials{Token: token}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = h.Login(context.Background())
			if reached.Load() != 0 || carried.Load() != 0 {
				t.Errorf("#268 %q, %d redirect: %d requests reached the other host, %d with the credential",
					kind, status, reached.Load(), carried.Load())
			}
			if err == nil || strings.Contains(err.Error(), token) {
				t.Errorf("#268 %q, %d redirect: %v", kind, status, err)
			}
		}
		first.Close()
	}
}

// #268: a redirect is followed only on the scheme, host and port the
// request began on; a hop to http from https on the same host, to another
// port, to another name of the machine or to a host outside ASCII is not.
func TestSameOrigin268(t *testing.T) {
	t.Parallel()
	via := func(raw string) []*http.Request {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return []*http.Request{req}
	}
	first := via("https://git.example.com/api/v1/user")
	for to, follows := range map[string]bool{
		"https://git.example.com/api/v1/users/x":     true,
		"https://GIT.example.com:443/api/v1/users/x": true,
		"http://git.example.com/api/v1/users/x":      false,
		"https://git.example.com:8443/x":             false,
		"https://api.git.example.com/x":              false,
		"https://localhost/x":                        false,
		"https://xn--gt-qja.example.com/x":           false,
		"https://g%C4%B0t.example.com/x":             false,
	} {
		err := sameOrigin(via(to)[0], first)
		if (err == nil) != follows {
			t.Errorf("#268 a redirect to %s: %v, want followed %v", to, err, follows)
		}
	}
	long := slices.Repeat(first, maxRedirects)
	if err := sameOrigin(via("https://git.example.com/x")[0], long); err == nil {
		t.Errorf("#268 a redirect after %d: followed", maxRedirects)
	}
}

// #268: cmd/thopus wires the host adapters onto internal/outside, as only
// cmd/main.go does for the operator, and links no controller-runtime and no
// client-go (docs/architecture.md).
func TestImports(t *testing.T) {
	t.Parallel()
	const module = "github.com/JairJosafath/thopus/"
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkg.Imports {
		switch rel := strings.TrimPrefix(p, module); {
		case rel == "internal/buildinfo", rel == "internal/outside", rel == "internal/ports", rel == "internal/model",
			rel == "internal/contextcli",
			rel == "internal/templatelist": // for a person, not an agent (#816)
		// The host adapters and plain Git; an adapter that needs a cluster
		// (client-go) fails the dependency check below.
		case strings.HasPrefix(rel, "internal/adapters/"):
		case strings.HasPrefix(p, module), strings.Contains(p, "k8s.io/"):
			t.Errorf("cmd/thopus imports %s", p)
		}
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for dep := range strings.FieldsSeq(string(out)) {
		if strings.HasPrefix(dep, "sigs.k8s.io/controller-runtime") || strings.HasPrefix(dep, "k8s.io/client-go") {
			t.Errorf("cmd/thopus depends on %s", dep)
		}
	}
}
