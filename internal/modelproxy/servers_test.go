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

package modelproxy

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// public is an address on the internet, which the fake network of these
// tests gives a server.
const public = "93.184.215.14"

// writeServers makes dir the list the kubelet mounts: every file anew, in a
// directory that ..data points to, swapped in one rename.
func writeServers(t *testing.T, dir string, entries map[string]string) {
	t.Helper()
	version, err := os.MkdirTemp(dir, "..")
	if err != nil {
		t.Fatal(err)
	}
	for name, entry := range entries {
		if err := os.WriteFile(filepath.Join(version, name), []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	next := filepath.Join(dir, "..data_tmp")
	if err := os.Symlink(filepath.Base(version), next); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}
	there, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range there {
		if _, keep := entries[e.Name()]; !keep && !strings.HasPrefix(e.Name(), "..") {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name := range entries {
		if err := os.Symlink(filepath.Join("..data", name), filepath.Join(dir, name)); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}
}

// network is a fake DNS and internet: the address of each name, and the
// server behind each address, which every port of it reaches.
type network struct {
	names   map[string]string
	servers map[string]*upstream
}

// reach returns the Reach of an install that allows allow, on n.
func (n network) reach(t *testing.T, allow ...string) *Reach {
	t.Helper()
	r, err := NewReach(allow, "10.96.0.1")
	if err != nil {
		t.Fatal(err)
	}
	r.lookup = func(_ context.Context, host string) ([]netip.Addr, error) {
		if addr, err := netip.ParseAddr(host); err == nil {
			return []netip.Addr{addr}, nil
		}
		var out []netip.Addr
		for a := range strings.FieldsSeq(n.names[host]) {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
	r.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(address)
		u, ok := n.servers[host]
		if !ok {
			return nil, fmt.Errorf("nothing listens at %s", address)
		}
		return (&net.Dialer{}).DialContext(ctx, network, u.Listener.Addr().String())
	}
	return r
}

// listProxy serves a Proxy with the list in servers and the keys in keys,
// on n, beside specs, the install's own upstreams.
func listProxy(t *testing.T, claude, keys, servers string, reach *Reach, log *slog.Logger, specs ...string) *httptest.Server {
	t.Helper()
	named := make([]Upstream, 0, len(specs))
	taken := make([]string, 0, len(specs))
	for _, spec := range specs {
		up, err := ParseUpstream(spec)
		if err != nil {
			t.Fatal(err)
		}
		named, taken = append(named, up), append(taken, up.Name)
	}
	p, err := NewWithUpstreams(mustURL(t, claude), named, keys, log)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(p.WithServers(NewServerList(servers, taken, log), reach))
	t.Cleanup(proxy.Close)
	return proxy
}

// keyFileOf is the key file of the entry called name.
func keyFileOf(t *testing.T, name, entry string) string {
	t.Helper()
	s, err := ParseServer(name, []byte(entry))
	if err != nil {
		t.Fatal(err)
	}
	return s.KeyFile()
}

// #994: an entry added while the proxy runs is used without a restart, on its
// own path, with its own key and nothing the client sent; so is its removal.
//
//nolint:paralleltest // a sequence: each step changes the list the next one starts from
func TestServersOfTheListComeAndGoWhileTheProxyRuns(t *testing.T) {
	t.Parallel()
	keys, servers := t.TempDir(), t.TempDir()
	claude, model := newUpstream(t), newUpstream(t)
	n := network{names: map[string]string{"llm.example.com": public}, servers: map[string]*upstream{public: model}}
	proxy := listProxy(t, claude.URL, keys, servers, n.reach(t), nil)

	if status, _ := send(t, proxy, "/upstreams/mine/v1/chat", clientKeys()); status != http.StatusNotFound {
		t.Fatalf("before the entry: status = %d; want 404", status)
	}
	entry := `{"url": "http://llm.example.com/v1", "auth": "bearer"}`
	writeServers(t, servers, map[string]string{"mine": entry, "open": `{"url": "http://llm.example.com:8000"}`})
	if status, body := send(t, proxy, "/upstreams/mine/chat", clientKeys()); status != http.StatusServiceUnavailable ||
		!strings.Contains(body, "no credential for upstream mine") {
		t.Fatalf("without its key: %d (%s); want 503 saying so", status, body)
	}
	if len(model.requests()) != 0 {
		t.Fatal("a request without a key was forwarded")
	}
	key := rand.Text()
	writeKey(t, keys, keyFileOf(t, "mine", entry), key, then)
	for path, want := range map[string][]string{
		"/upstreams/mine/chat?n=1": {"/v1/chat?n=1", "Authorization: Bearer " + key},
		"/upstreams/open/chat":     {"/chat"},
	} {
		if status, body := send(t, proxy, path, clientKeys()); status != http.StatusOK {
			t.Fatalf("%s: %d (%s); want 200", path, status, body)
		}
		r := model.last(t)
		if got := append([]string{r.URL.RequestURI()}, credentials(r)...); !slices.Equal(got, want) {
			t.Errorf("%s reached the server as %q; want %q", path, got, want)
		}
	}
	writeServers(t, servers, nil)
	if status, _ := send(t, proxy, "/upstreams/mine/chat", clientKeys()); status != http.StatusNotFound {
		t.Errorf("after the removal: status = %d; want 404", status)
	}
	if len(claude.requests()) != 0 {
		t.Error("a request for a server of the list reached Claude's upstream")
	}
}

// #994: a key goes only to the address it was stored for. An entry that moves,
// and one that tries to name another's key, get none.
//
//nolint:paralleltest // a sequence: each step changes the list the next one starts from
func TestAKeyNeverFollowsItsServerToAnotherAddress(t *testing.T) {
	t.Parallel()
	keys, servers := t.TempDir(), t.TempDir()
	const elsewhere = "93.184.215.99"
	first, second := newUpstream(t), newUpstream(t)
	n := network{names: map[string]string{"a.example.com": public, "b.example.com": elsewhere},
		servers: map[string]*upstream{public: first, elsewhere: second}}
	proxy := listProxy(t, "http://127.0.0.1:1", keys, servers, n.reach(t), nil)
	entry := func(url string) string { return `{"url": "` + url + `", "auth": "bearer"}` }
	key, claudeToken := rand.Text(), rand.Text()
	writeKey(t, keys, OAuthTokenKey, claudeToken, then)
	writeKey(t, keys, keyFileOf(t, "mine", entry("http://a.example.com/v1")), key, then)

	writeServers(t, servers, map[string]string{"mine": entry("http://a.example.com/v1")})
	if status, body := send(t, proxy, "/upstreams/mine/chat", nil); status != http.StatusOK {
		t.Fatalf("at its own address: %d (%s); want 200", status, body)
	}
	for _, url := range []string{"http://b.example.com/v1", "https://a.example.com/v1", "http://a.example.com:81/v1",
		"http://a.example.com/v2"} {
		writeServers(t, servers, map[string]string{"mine": entry(url)})
		if status, _ := send(t, proxy, "/upstreams/mine/chat", nil); status != http.StatusServiceUnavailable {
			t.Errorf("moved to %s: status = %d; want 503, no key", url, status)
		}
	}
	// Another entry at the same address has no part in the key either.
	writeServers(t, servers, map[string]string{"other": entry("http://a.example.com/v1"),
		"thief": `{"url": "http://b.example.com", "auth": "bearer", "key": "` + OAuthTokenKey + `"}`})
	for _, name := range []string{"other", "thief"} {
		if status, _ := send(t, proxy, "/upstreams/"+name+"/chat", nil); status != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d; want 503", name, status)
		}
	}
	if len(first.requests()) != 1 || len(second.requests()) != 0 {
		t.Errorf("the servers got %d and %d requests; want 1 and 0", len(first.requests()), len(second.requests()))
	}
	// Back at its address, its key is there still.
	writeServers(t, servers, map[string]string{"mine": entry("http://a.example.com/v1")})
	if status, _ := send(t, proxy, "/upstreams/mine/chat", nil); status != http.StatusOK {
		t.Errorf("back at its address: status = %d; want 200", status)
	}
}

// #994: where a server of the list may be. The machine, the metadata services
// and the cluster's API are refused whatever the install allows.
func TestReachOfTheList(t *testing.T) {
	t.Parallel()
	n := network{names: map[string]string{
		"llm.example.com":            public,
		"metadata.example.com":       "169.254.169.254",
		"both.example.com":           public + " 169.254.169.254",
		"home.example.com":           "192.168.1.20",
		"kubernetes.default.svc":     "10.96.0.7",
		"api.example.com":            "10.96.0.1",
		"localhost":                  "127.0.0.1",
		"ollama.models.svc":          "10.96.3.4",
		"registry-http.registry.svc": "10.96.3.5",
		"evilmodels.svc":             "10.96.3.6",
	}}
	everything := []string{"0.0.0.0/0", "::/0", "*.svc", "*.example.com", "localhost"}
	const ok, private, never = "", "private network", "no model server is"
	for _, tt := range []struct {
		host  string
		allow []string
		want  string
	}{
		{"llm.example.com", nil, ok},
		{"2606:2800:21f:cb07:6820:80da:af6b:8b2c", nil, ok},
		{"64:ff9b::5db8:d70e", nil, ok}, // public, through NAT64
		{"metadata.example.com", nil, never},
		{"metadata.example.com", everything, never},
		{"both.example.com", everything, never},
		{"localhost", everything, never},
		{"127.0.0.1", everything, never},
		{"::1", everything, never},
		{"::ffff:127.0.0.1", everything, never},
		{"64:ff9b::a9fe:a9fe", everything, never}, // 169.254.169.254, through NAT64
		{"0.0.0.0", everything, never},
		{"fe80::1", everything, never},
		{"fd00:ec2::254", everything, never},
		{"100.100.100.200", everything, never},
		{"api.example.com", everything, never},
		{"10.96.0.1", everything, never},
		{"kubernetes.default.svc", everything, never},
		{"home.example.com", nil, private},
		{"home.example.com", []string{"192.168.1.0/24"}, ok},
		{"home.example.com", []string{"192.168.1.20"}, ok},
		{"home.example.com", []string{"192.168.2.0/24"}, private},
		{"ollama.models.svc", nil, private},
		{"ollama.models.svc", []string{"ollama.models.svc"}, ok},
		{"ollama.models.svc", []string{"*.models.svc"}, ok},
		{"evilmodels.svc", []string{"*.models.svc"}, private},
		{"registry-http.registry.svc", []string{"*.models.svc"}, private},
		{"100.64.0.9", nil, private},
		{"fd12::1", nil, private},
		{"2002:7f00:1::", nil, private},
	} {
		t.Run(tt.host+" "+strings.Join(tt.allow, ","), func(t *testing.T) {
			t.Parallel()
			r := n.reach(t, tt.allow...)
			dialled := false
			r.dial = func(context.Context, string, string) (net.Conn, error) {
				dialled = true
				return nil, io.ErrUnexpectedEOF
			}
			_, err := r.dialContext(t.Context(), "tcp", net.JoinHostPort(tt.host, "80"))
			got := ok
			if refused, is := errors.AsType[errRefused](err); is {
				got = refused.says()
			}
			if tt.want == ok && got != ok || !strings.Contains(got, tt.want) || dialled != (tt.want == ok) {
				t.Errorf("connected %v, refused with %q (%v); want %q", dialled, got, err, tt.want)
			}
		})
	}
	for _, bad := range []string{"", "192.168.1.7/24", "10.0.0.0/99", "http://ollama", "*", "a b"} {
		if _, err := NewReach([]string{bad}, ""); err == nil {
			t.Errorf("--allow-private %q is accepted", bad)
		}
	}
}

// The proxy's answer to an address it refuses names no address, and its log
// does; the install's own upstreams are the installer's word, and go anywhere.
func TestRefusesAPrivateServerOfTheListAlone(t *testing.T) {
	t.Parallel()
	servers, own := t.TempDir(), newUpstream(t)
	var logs syncBuffer
	n := network{names: map[string]string{"registry-http.registry.svc": "10.96.3.5"}, servers: map[string]*upstream{"10.96.3.5": own}}
	proxy := listProxy(t, own.URL, t.TempDir(), servers, n.reach(t), slog.New(slog.NewTextHandler(&logs, nil)),
		"local="+own.URL)
	writeServers(t, servers, map[string]string{"repo": `{"url": "http://registry-http.registry.svc:3000"}`,
		"local": `{"url": "http://registry-http.registry.svc:3000"}`})
	status, body := send(t, proxy, "/upstreams/repo/api/v1/version", nil)
	if status != http.StatusBadGateway || !strings.Contains(body, "agents.modelProxy.privateServers") ||
		strings.Contains(body, "10.96") {
		t.Errorf("a private server: %d (%s); want 502 that says what allows it and no address", status, body)
	}
	if len(own.requests()) != 0 {
		t.Error("the private server got a request")
	}
	if !strings.Contains(logs.String(), "10.96.3.5") {
		t.Errorf("the log doesn't say which address:\n%s", logs.String())
	}
	// The install's upstream of the same name wins, and says so.
	if status, body := send(t, proxy, "/upstreams/local/", nil); status != http.StatusOK {
		t.Errorf("the install's own upstream: %d (%s); want 200", status, body)
	}
	if !strings.Contains(logs.String(), "has the name of an upstream of the install") {
		t.Errorf("the log doesn't say that the install's upstream wins:\n%s", logs.String())
	}
}

// #994: an entry that can't be read keeps the last one that could, the others
// follow the list, and the log says it once. The answer and the log quote
// nothing of the entry.
//
//nolint:paralleltest // a sequence: each step changes the list the next one starts from
func TestABrokenEntryKeepsTheLastGoodOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var logs syncBuffer
	l := NewServerList(dir, nil, slog.New(slog.NewTextHandler(&logs, nil)))
	const good = `{"url": "https://a.example.com/v1", "price": {"input": 1, "output": 2}}`
	secret := rand.Text()
	writeServers(t, dir, map[string]string{"kept": good, "gone": good, "never": `{"url": "https://a.exam`})
	l.Refresh()
	writeServers(t, dir, map[string]string{"never": "", "new": good,
		"kept": `{"url": "https://b.example.com/v1", "key": "` + secret + `"}`})
	for range 3 {
		if s, listed := l.Get("kept"); !listed || s == nil || s.URL.Host != "a.example.com" || s.Price == nil {
			t.Fatalf("the broken entry is %+v, %v; want the last good one", s, listed)
		}
	}
	if s, listed := l.Get("never"); !listed || s != nil {
		t.Errorf("an entry that never could be read is %+v, %v; want listed and unknown", s, listed)
	}
	if _, listed := l.Get("gone"); listed {
		t.Error("an entry that is gone is still listed, beside a broken one")
	}
	if s, _ := l.Get("new"); s == nil {
		t.Error("a new entry waits for a broken one")
	}
	if n := strings.Count(logs.String(), "the last one that could be read stays"); n != 1 {
		t.Errorf("the log says %d times that the last good entry stays; want once:\n%s", n, logs.String())
	}
	if strings.Contains(logs.String(), secret) {
		t.Error("the log quotes the entry")
	}

	// The whole list can't be read for a moment: all of it stays.
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}
	if s, _ := l.Get("new"); s == nil {
		t.Error("a list that can't be read lost its entries")
	}
	if err := os.Rename(dir+"-away", dir); err != nil {
		t.Fatal(err)
	}
	writeServers(t, dir, map[string]string{"kept": `{"url": "https://b.example.com/v1"}`})
	if s, _ := l.Get("kept"); s == nil || s.URL.Host != "b.example.com" || s.Price != nil {
		t.Errorf("the mended entry is %+v; want the new address and no price", s)
	}
}

// #994: what an entry may say. A price without its input or output is no
// price of 0, and cached tokens without one cost what the input does.
func TestParseServer(t *testing.T) {
	t.Parallel()
	for entry, want := range map[string]Price{
		`{"url":"https://a.example","price":{"input":2,"output":8}}`:                                  {2, 8, 2, 2},
		`{"url":"https://a.example","price":{"input":2,"output":8,"cacheRead":0.2,"cacheWrite":2.5}}`: {2, 8, 0.2, 2.5},
		`{"url":"https://a.example","price":{"input":0,"output":0}}`:                                  {},
	} {
		if s, err := ParseServer("a", []byte(entry)); err != nil || s.Price == nil || *s.Price != want {
			t.Errorf("%s has price %v (%v); want %v", entry, s.Price, err, want)
		}
	}
	s, err := ParseServer("a", []byte(`{"url":"https://a.example/v1"}`))
	if err != nil || s.Price != nil || s.Auth != AuthNone {
		t.Errorf("an entry with an address alone: %+v (%v); want no price and no key", s, err)
	}
	// What the UI has to store the key under.
	if got, want := s.KeyFile(), "server.a.280c554212585408be57"; got != want {
		t.Errorf("KeyFile = %s; want %s", got, want)
	}
	for entry, says := range map[string]string{
		`{"url":"https://a.example","price":{"input":2}}`:                       "both input and output",
		`{"url":"https://a.example","price":{"output":2}}`:                      "both input and output",
		`{"url":"https://a.example","price":{}}`:                                "both input and output",
		`{"url":"https://a.example","price":{"input":-1,"output":2}}`:           "from 0 to",
		`{"url":"https://a.example","price":{"input":1e300,"output":2}}`:        "from 0 to",
		`{"url":"https://a.example","price":{"input":2,"output":8,"cached":1}}`: "not a JSON object",
		`{"url":"https://a.example","key":"CLAUDE_CODE_OAUTH_TOKEN"}`:           "not a JSON object",
		`{"url":"https://a.example"} {"url":"https://b.example"}`:               "something follows",
		`{"url":"ftp://a.example"}`:                                             "not an http or https URL",
		`{"url":"https://:443"}`:                                                "not an http or https URL",
		`{"url":"https://user@a.example"}`:                                      "takes none",
		`{"url":"https://a.example?x=1"}`:                                       "takes none",
		`{"url":"https://a.example","auth":"basic"}`:                            "its auth is not",
		`{"url":"https://a.example","auth":"header:X Key"}`:                     "its auth is not",
		`null`: "not an http or https URL",
		``:     "not a JSON object",
		`{"url":"https://a.example/` + strings.Repeat("a", maxAddress) + `"}`: "longer than",
	} {
		if _, err := ParseServer("a", []byte(entry)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%.90s: error %v; want one saying %q", entry, err, says)
		}
	}
	for _, name := range []string{"", "Mine", "a/b", "..", strings.Repeat("a", 33)} {
		if _, err := ParseServer(name, []byte(`{"url":"https://a.example"}`)); err == nil {
			t.Errorf("a server called %q is accepted", name)
		}
	}
}

// The readiness probe reads the list, so the last good entry is known, and a
// broken one said, before a sandbox asks.
func TestTheProbeReadsTheList(t *testing.T) {
	t.Parallel()
	servers := t.TempDir()
	var logs syncBuffer
	proxy := listProxy(t, "http://127.0.0.1:1", t.TempDir(), servers, network{}.reach(t),
		slog.New(slog.NewTextHandler(&logs, nil)))
	writeServers(t, servers, map[string]string{"mine": "{"})
	if status, _ := send(t, proxy, "/readyz", nil); status != http.StatusOK {
		t.Fatalf("readyz = %d; want 200, whatever the list holds", status)
	}
	if !strings.Contains(logs.String(), "Can't read the entry of a model server") {
		t.Errorf("the log doesn't say that the entry is broken:\n%s", logs.String())
	}
}
