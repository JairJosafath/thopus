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
	"slices"
	"strings"
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/outside"
)

// runner records the commands it runs, with their stdin, and gives out.
type runner struct {
	out   string
	calls []string
}

func (r *runner) Run(_ context.Context, stdin, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, strings.Join(append([]string{name}, args...), " ")+"\n"+stdin)
	return []byte(r.out), nil
}

// vars is an environment holding m only.
func vars(m map[string]string) func(string) string { return func(key string) string { return m[key] } }

// #268: hosts compare after normalising: lower case, no trailing dot, the
// scheme's default port left out. A scheme, userinfo or port never makes
// another host the same one.
func TestHost268(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"git.example.com":                            "git.example.com",
		"https://git.example.com":                    "git.example.com",
		"HTTPS://Git.Example.COM:443/acme":           "git.example.com",
		"http://git.example.com:80":                  "git.example.com",
		"https://git.example.com./":                  "git.example.com",
		"git.example.com:443":                        "git.example.com",
		"https://git.example.com:3000":               "git.example.com:3000",
		"http://git.example.com:443":                 "git.example.com:443",
		"ssh://git.example.com:22/acme/x":            "git.example.com",
		"https://user:secret@git.example.com/acme":   "git.example.com",
		"https://git.example.com@other.example/acme": "other.example",
		"https://other.example#@git.example.com":     "other.example",
		"https://other.example?@git.example.com":     "other.example",
		"https://git.example.com.other.example":      "git.example.com.other.example",
		"http://[::1]:80":                            "::1",
		"http://[::1]:3000":                          "[::1]:3000",
	} {
		if got, err := outside.Host(raw); err != nil || got != want {
			t.Errorf("#268 Host(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "/srv/git/x.git", "https://", "https://other.example\\@git.example.com",
		"https://git.example.com\n.other.example", "http:/git.example.com", "HTTPS:/git.example.com:443"} {
		if got, err := outside.Host(raw); err == nil {
			t.Errorf("#268 Host(%q) = %q, want no host", raw, got)
		}
	}
}

// #268: a host outside ASCII is refused, as written or percent-encoded:
// its lower case and the name a resolver dials can differ. Its xn-- form
// is a host like any other.
func TestHostOutsideASCII268(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"https://GİT.example.com", "https://Kitchen.example",
		"https://G%C4%B0T.example.com", "https://ｇit.example.com", "https://git.example.com。",
		"gİt.example.com"} {
		if got, err := outside.Host(raw); err == nil {
			t.Errorf("#268 Host(%q) = %q, want a refusal", raw, got)
		}
	}
	if got, err := outside.Host("https://xn--git-qyd.example.com"); err != nil || got != "xn--git-qyd.example.com" {
		t.Errorf("#268 an xn-- host: %q, %v", got, err)
	}
}

// #268: the credential's host is THOPUS_GIT_HOST, which must be set; one
// holding a user or naming no host is refused, quoting no secret.
func TestCredentialHost268(t *testing.T) {
	t.Parallel()
	secret := rand.Text()
	want := outside.Bound{Host: "git.example.com"}
	if b, err := outside.CredentialHost(vars(map[string]string{outside.HostVar: "Git.Example.com:443"})); err != nil ||
		b != want {
		t.Errorf("#268 with %s set: %+v, %v", outside.HostVar, b, err)
	}
	want.HTTP = true
	if b, err := outside.CredentialHost(vars(map[string]string{outside.HostVar: "HTTP://git.example.com"})); err != nil ||
		b != want {
		t.Errorf("#268 with %s set on http: %+v, %v", outside.HostVar, b, err)
	}
	for name, host := range map[string]string{
		"#268 no THOPUS_GIT_HOST":              "",
		"#268 THOPUS_GIT_HOST with a password": "https://deploy:" + secret + "@git.example.com",
		"#268 THOPUS_GIT_HOST naming no host":  "https:///" + secret,
		// A scheme with one slash is a URL misspelt, not a host named http.
		"#268 THOPUS_GIT_HOST with a scheme of one slash": "http:/git.example.com",
	} {
		_, err := outside.CredentialHost(vars(map[string]string{outside.HostVar: host, outside.TokenVar: secret}))
		if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), outside.HostVar) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// #268: the credential goes over https unless THOPUS_GIT_HOST says http, or
// the host is the machine itself; a url on another host, another scheme,
// or holding a user is refused, quoting no secret, and naming
// THOPUS_GIT_HOST as the way.
func TestCheck268(t *testing.T) {
	t.Parallel()
	secret := rand.Text()
	for b, urls := range map[outside.Bound][]string{
		{Host: "git.example.com"}:             {"https://git.example.com", "HTTPS://GIT.example.com:443/x"},
		{Host: "git.example.com", HTTP: true}: {"http://git.example.com", "https://git.example.com"},
		{Host: "localhost:3000"}:              {"http://localhost:3000"},
		{Host: "127.0.0.1:3000"}:              {"http://127.0.0.1:3000"},
		{Host: "[::1]:3000"}:                  {"http://[::1]:3000"},
	} {
		for _, url := range urls {
			if err := b.Check(url); err != nil {
				t.Errorf("#268 %+v refused %s: %v", b, url, err)
			}
		}
	}
	b := outside.Bound{Host: "git.example.com"}
	for url, says := range map[string]string{
		"http://git.example.com":                        outside.HostVar + "=http://",
		"https://git.example.org":                       outside.HostVar + "=git.example.org",
		"ssh://git.example.com":                         "scheme",
		"https://deploy:" + secret + "@git.example.com": "user or password",
	} {
		err := b.Check(url)
		if err == nil || !strings.Contains(err.Error(), says) || strings.Contains(err.Error(), secret) {
			t.Errorf("#268 Check(%q) = %v, want refused saying %q", url, err, says)
		}
	}
	other := factoryv1beta1.GitProvider{}
	other.Name, other.Spec.Provider, other.Spec.URL = "elsewhere", "github", "https://git.example.org"
	if err := outside.CheckHosts(b, []factoryv1beta1.GitProvider{other}); err == nil ||
		!strings.Contains(err.Error(), "GitProvider elsewhere") {
		t.Errorf("#268 CheckHosts with a GitProvider on another host: %v", err)
	}
}

// #268: THOPUS_GIT_TOKEN is the credential where it may go; without it git
// credential fill is asked for the credential's host only, and a url on
// another host gets no credential at all.
func TestCredential268(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	secret := rand.Text()
	b := outside.Bound{Host: "git.example.com"}
	r := &runner{out: "password=" + secret + "\n"}
	for _, url := range []string{"https://git.example.org", "http://git.example.com", "https://GİT.example.com",
		"https://u:" + secret + "@git.example.com"} {
		if _, err := outside.Credential(ctx, vars(nil), r, b, url); err == nil || len(r.calls) != 0 ||
			strings.Contains(err.Error(), secret) {
			t.Errorf("#268 a credential where it may not go: %v, ran %q", err, r.calls)
		}
	}
	creds, err := outside.Credential(ctx, vars(nil), r, b, "HTTPS://GIT.example.com:443")
	if want := []string{"git credential fill\nprotocol=https\nhost=git.example.com\n\n"}; err != nil ||
		creds.Token != secret || !slices.Equal(r.calls, want) {
		t.Errorf("#268 asked %q (%v), want %q", r.calls, err, want)
	}
	token := rand.Text()
	creds, err = outside.Credential(ctx, vars(map[string]string{outside.TokenVar: token}), r, b,
		"https://git.example.com")
	if err != nil || creds.Token != token || len(r.calls) != 1 {
		t.Errorf("#268 with %s: %+v, %v, ran %q", outside.TokenVar, creds, err, r.calls)
	}
}

// ReadObjects keeps the Crews, Units and GitProviders of a List or a
// stream as kubectl get -o yaml prints them, and skips any other object.
func TestReadObjects(t *testing.T) {
	t.Parallel()
	list := `apiVersion: v1
kind: List
items:
- {apiVersion: v1, kind: ConfigMap, metadata: {name: x}}
- {apiVersion: factory.thopus.io/v1beta1, kind: Problem, metadata: {name: p}}
- {apiVersion: other.example/v1, kind: Crew, metadata: {name: not-ours}}
- {apiVersion: factory.thopus.io/v1beta1, kind: Crew, metadata: {name: c}, spec: {unitRef: {name: u}}}
`
	stream := `# kubectl get -o yaml of one kind at a time
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: u}
spec: {gitProviderRef: {name: forge}}
---
apiVersion: factory.thopus.io/v1beta1
kind: GitProviderList
items:
- {apiVersion: factory.thopus.io/v1beta1, kind: GitProvider, metadata: {name: forge}, spec: {url: "http://localhost:3000"}}
`
	objs, err := outside.ReadObjects([]byte(list + "---\n" + stream))
	if err != nil {
		t.Fatal(err)
	}
	if len(objs.Crews) != 1 || objs.Crews[0].Name != "c" || objs.Crews[0].Spec.UnitRef.Name != "u" ||
		len(objs.Units) != 1 || objs.Units[0].Spec.GitProviderRef.Name != "forge" ||
		len(objs.GitProviders) != 1 || objs.GitProviders[0].Spec.URL != "http://localhost:3000" {
		t.Errorf("ReadObjects = %+v", objs)
	}
	if _, err := outside.ReadObjects([]byte(stream)); err == nil || !strings.Contains(err.Error(), "no Crew") {
		t.Errorf("ReadObjects with no Crew: %v", err)
	}
	bad := "apiVersion: factory.thopus.io/v1beta1\nkind: Crew\nmetadata: {name: c}\nspec: {parallel: many}\n"
	if _, err := outside.ReadObjects([]byte(bad)); err == nil || !strings.Contains(err.Error(), "Crew c") {
		t.Errorf("ReadObjects with a Crew that does not decode: %v", err)
	}
}
