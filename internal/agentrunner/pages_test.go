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

package agentrunner

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

func TestPageText(t *testing.T) {
	t.Parallel()
	page := `<!DOCTYPE html><html><head><title>Housing Act</title><style>p{color:red}</style>
<script>var x = "<p>never shown</p>";</script></head><body data-x="a > b">
<!-- <p>not this</p> --><p>A deposit must be pro<b>tec</b>ted within 30&nbsp;days &amp; no later.</p><p>Next</p>
<IMG src="x.png" alt="1 > 0">if a < b then<SCRIPT>no</SCRIPT> é ends</body></html>`
	got := strings.Join(strings.Fields(pageText(page)), " ")
	want := `Housing Act A deposit must be protected within 30 days & no later. Next if a < b then é ends`
	if got != want {
		t.Errorf("pageText() =\n%s\nwant\n%s", got, want)
	}
	// legislation.gov.uk marks a changed number so, and it isn't 330 days.
	law := `within [<a class="x" href="#key-3">F3</a><span>30</span><span>]</span> days, up to 10<sup>6</sup> pounds, see <a href="#s">sections</a>.`
	if got, want := model.PlainText(pageText(law)), "within [ F3 30] days, up to 10 6 pounds, see sections."; got != want {
		t.Errorf("pageText() = %q, want %q", got, want)
	}
	for _, broken := range []string{"", "<", "<p", "<!--", "<script>", `<a href="`, "</", "a<"} {
		_ = pageText(broken)
	}
}

func TestPagesOpen(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	serve := func(at, kind, body string) {
		mux.HandleFunc(at, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write([]byte(body))
		})
	}
	serve("/law", "text/html; charset=utf-8", "<h1>Law</h1><p>“Within 30 days”</p>")
	serve("/old", "text/html; charset=ISO-8859-1", "<p>caf\xe9</p>")
	serve("/pdf", "application/pdf", "%PDF")
	serve("/empty", "text/html", "<script>render()</script>")
	serve("/big", "text/plain", strings.Repeat("a", maxPageBytes+1))
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1/", http.StatusFound)
	})
	// Straight to the handler: a test server's port isn't the public one.
	pages := WebPages(&http.Client{Transport: handlerTransport{mux}})
	for at, want := range map[string]string{
		"https://law.example/law": `Law "Within 30 days"`,
		"https://law.example/old": "café",
	} {
		if got, err := pages.Open(t.Context(), at); err != nil || got != want {
			t.Errorf("Open(%s) = %q, %v, want %q", at, got, err, want)
		}
	}
	for at, want := range map[string]string{
		"https://law.example/none":     "404",
		"https://law.example/pdf":      "application/pdf",
		"https://law.example/empty":    "no text without its scripts",
		"https://law.example/big":      "over 8 MiB",
		"https://law.example/away":     "no public https address",
		"http://law.example/law":       "no public https address",
		"https://law.example:3000/":    "no public https address",
		"https://me:pw@law.example/":   "no public https address",
		"file:///etc/thopus-agent/git": "no public https address",
	} {
		if got, err := pages.Open(t.Context(), at); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Open(%s) = %.40q, %v, want an error with %q", at, got, err, want)
		}
	}
}

type handlerTransport struct{ handler http.Handler }

func (h handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

// An address an agent took from the web never leads thopus-agent to the Git host,
// the model proxy or another service the fence leaves open for others.
func TestPagesStayOffPrivateNetworks(t *testing.T) {
	t.Parallel()
	for address, public := range map[string]bool{
		"93.184.216.34:443": true, "[2606:2800:220:1::1]:443": true,
		"127.0.0.1:443": false, "10.1.2.3:443": false, "172.16.0.1:443": false, "192.168.1.1:443": false,
		"169.254.169.254:443": false, "[::1]:443": false, "[fd00::1]:443": false, "[fe80::1]:443": false,
		"[::ffff:10.0.0.1]:443": false, "0.0.0.0:443": false, "nowhere": false,
	} {
		if err := publicOnly("tcp", address, nil); (err == nil) != public {
			t.Errorf("publicOnly(%s) = %v, want public %v", address, err, public)
		}
	}
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	client, ok := WebPages(nil).(webPages)
	if !ok {
		t.Fatal("WebPages() is another type")
	}
	if resp, err := client.client.Get(server.URL); err == nil || !strings.Contains(err.Error(), "not a public address") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a page on loopback: %v, want it refused", err)
	}
}
