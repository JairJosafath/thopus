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
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/JairJosafath/thopus/internal/model"
)

// Pages opens a source on the web and returns its text, as model.PlainText
// has it. An error means that nobody could read it from here.
type Pages interface {
	Open(ctx context.Context, address string) (string, error)
}

const schemeHTTPS = "https"

const (
	pageTimeout   = 30 * time.Second
	pageRedirects = 5
	maxPageBytes  = 8 << 20
)

// webPages opens public pages over HTTPS. The sandbox's fence decides what can
// be reached at all (docs/design.md, "The fence"). This asks for less: an
// address comes from an agent that read the web, so it never goes to the Git
// host, the model proxy or anything else on a private network, which the
// fence leaves open for others.
type webPages struct{ client *http.Client }

// WebPages opens pages with a client, or with its own when nil.
func WebPages(client *http.Client) Pages {
	if client == nil {
		dialer := &net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}
		// No proxy from the environment: the check is on the address dialled.
		client = &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext,
			TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true}}
	}
	own := *client
	own.Timeout = pageTimeout
	own.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= pageRedirects {
			return errors.New("too many redirects")
		}
		return publicAddress(req.URL)
	}
	return webPages{&own}
}

func publicAddress(u *url.URL) error {
	if u.Scheme != schemeHTTPS || u.Port() != "" && u.Port() != "443" || u.User != nil {
		return fmt.Errorf("%s is no public https address", u.Redacted())
	}
	return nil
}

var privateRanges = func() []netip.Prefix {
	ranges := model.PrivateRanges()
	out := make([]netip.Prefix, 0, len(ranges))
	for _, r := range ranges {
		out = append(out, netip.MustParsePrefix(r))
	}
	return out
}()

// publicOnly refuses to dial an address that isn't on the internet, whatever
// name led to it.
func publicOnly(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := at.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() ||
		slices.ContainsFunc(privateRanges, func(r netip.Prefix) bool { return r.Contains(ip) }) {
		return fmt.Errorf("%s is not a public address", ip)
	}
	return nil
}

func (w webPages) Open(ctx context.Context, address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	if err := publicAddress(u); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html, application/xhtml+xml, text/plain;q=0.9")
	req.Header.Set("Accept-Language", "en, *;q=0.5")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; source-reader/1.0)")
	resp, err := w.client.Do(req) //nolint:gosec // G704: a public https address, checked here and when it is dialled
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the page answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxPageBytes {
		return "", fmt.Errorf("the page is over %d MiB", maxPageBytes>>20)
	}
	kind, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return "", fmt.Errorf("the page doesn't say what it is: %w", err)
	}
	text := asUTF8(body, params["charset"])
	switch kind {
	case "text/html", "application/xhtml+xml":
		text = pageText(text)
	case "text/plain", "text/markdown":
	default:
		return "", fmt.Errorf("the page is %s, which can't be read here", kind)
	}
	if text = model.PlainText(text); text == "" {
		return "", errors.New("the page has no text without its scripts")
	}
	return text, nil
}

// asUTF8 reads the one other encoding still common on old pages, Latin-1.
func asUTF8(body []byte, charset string) string {
	if utf8.Valid(body) && !strings.HasPrefix(strings.ToLower(charset), "iso-8859") {
		return string(body)
	}
	var b strings.Builder
	for _, c := range body {
		b.WriteRune(rune(c))
	}
	return b.String()
}

// unseen are the elements whose content isn't the page's text.
var unseen = []string{"script", "style", "template", "svg", "noscript", "iframe", "textarea", "select"}

// maxNoteMark is how long the mark of a note may be, such as "[F12]".
const maxNoteMark = 6

// inline are the elements that don't end a word.
var inline = []string{"a", "abbr", "b", "bdi", "bdo", "cite", "code", "data", "del", "dfn", "em", "font", "i", "ins", "kbd", "mark",
	"q", "s", "samp", "small", "span", "strong", "sub", "sup", "time", "u", "var", "wbr"}

// pageText is what an HTML page says. It takes any page, however broken: at
// worst some markup stays, and a quote isn't found.
func pageText(page string) string {
	var b strings.Builder
	lower := asciiLower(page)
	mark := false
	for i := 0; i < len(page); {
		open := strings.IndexByte(page[i:], '<')
		if open < 0 {
			b.WriteString(page[i:])
			break
		}
		b.WriteString(page[i : i+open])
		i += open
		if strings.HasPrefix(page[i:], "<!--") {
			end := strings.Index(page[i:], "-->")
			if end < 0 {
				break
			}
			i += end + len("-->")
			continue
		}
		name, closing := tagName(lower[i+1:])
		if name == "" && !strings.HasPrefix(page[i:], "<!") && !strings.HasPrefix(page[i:], "<?") {
			// A "<" that opens no tag, as in "a < b".
			b.WriteByte('<')
			i++
			continue
		}
		end := tagEnd(page[i:])
		if end < 0 {
			break
		}
		tag := lower[i : i+end]
		i += end
		// The mark of a note, or a power, never runs into the number beside it.
		if name == "a" && !closing {
			mark = noteMark(tag, lower[i:])
		}
		if name == "sup" || name == "a" && mark {
			b.WriteByte(' ')
		}
		if !closing && slices.Contains(unseen, name) {
			stop := strings.Index(lower[i:], "</"+name)
			if stop < 0 {
				break
			}
			i += stop
			continue
		}
		if !slices.Contains(inline, name) {
			b.WriteByte('\n')
		}
	}
	return html.UnescapeString(b.String())
}

// noteMark says whether a link is the mark of a note: it leads within the
// page, and is a few characters with a digit. rest is what follows its tag.
func noteMark(tag, rest string) bool {
	text, _, _ := strings.Cut(rest, "</a")
	return strings.Contains(tag, `href="#`) && len(text) <= maxNoteMark && strings.ContainsAny(text, "0123456789")
}

// asciiLower keeps every byte in its place, which strings.ToLower doesn't.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// tagName is the name of the tag that starts after a "<", "" when none does.
func tagName(s string) (name string, closing bool) {
	s, closing = strings.CutPrefix(s, "/")
	n := 0
	for n < len(s) && (s[n] >= 'a' && s[n] <= 'z' || n > 0 && (s[n] >= '0' && s[n] <= '9' || s[n] == '-' || s[n] == ':')) {
		n++
	}
	return s[:n], closing
}

// tagEnd is just past a tag's ">", which a quoted value may have too.
func tagEnd(s string) int {
	var quote byte
	for i := range len(s) {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && i > 0 && s[i-1] == '=':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return -1
}
