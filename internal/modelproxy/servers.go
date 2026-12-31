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
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Limits of an entry of the list of model servers.
const (
	// maxServer is the most bytes an entry may have.
	maxServer = 16 << 10
	// maxAddress is the longest address an entry may name.
	maxAddress = 2048
	// maxPrice is the highest price in US dollars per million tokens: past
	// any vendor's, and far under what would overflow a cost.
	maxPrice = 1_000_000
)

// Server is a model server somebody added to the install's list, the
// ConfigMap thopus-models (docs/design.md, "Model servers"): one key of its
// data each, named for the server, whose value is JSON:
//
//	{"url": "https://llm.example.com/v1", "auth": "bearer",
//	 "price": {"input": 1.25, "output": 10, "cacheRead": 0.125, "cacheWrite": 1.25}}
//
// An entry names no key file, so it can't ask for another server's key: the
// proxy works out the file's name (KeyFile).
type Server struct {
	// Name is what an Agent's upstream says, and the path segment after
	// NamedPrefix.
	Name string
	URL  *url.URL
	// Auth is how the server takes its key, as an Upstream's: AuthNone when
	// the entry doesn't say.
	Auth string
	// Price is what its tokens cost; nil when the entry has none, which is
	// not a price of 0.
	Price *Price

	address string // the url as the entry writes it
}

// Price is what a server's tokens cost, in US dollars per million tokens of
// each kind.
type Price struct {
	Input, Output, CacheRead, CacheWrite float64
}

// KeyFile is the key's file in the credentials directory, and its key in the
// Secret: server.<name>.<the first 20 hex digits of the address's SHA-256>.
// The address is in the name, so a key is only ever for the address it was
// stored for: an entry that moves to another has no key until somebody sets
// one for it.
func (s Server) KeyFile() string {
	sum := sha256.Sum256([]byte(s.address))
	return "server." + s.Name + "." + hex.EncodeToString(sum[:])[:20]
}

// upstream is s as the proxy forwards to it.
func (s Server) upstream() Upstream {
	up := Upstream{Name: s.Name, URL: s.URL, Auth: s.Auth, listed: true}
	if up.Auth != AuthNone {
		up.Key = s.KeyFile()
	}
	return up
}

// serverEntry is an entry's JSON.
type serverEntry struct {
	URL   string       `json:"url"`
	Auth  string       `json:"auth"`
	Price *serverPrice `json:"price"`
}

type serverPrice struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cacheRead"`
	CacheWrite *float64 `json:"cacheWrite"`
}

// ParseServer reads the entry of the server called name. It refuses a field
// it doesn't know. An error never quotes the entry: somebody may have pasted
// a key into it.
func ParseServer(name string, data []byte) (Server, error) {
	if !upstreamName.MatchString(name) {
		return Server{}, errors.New("a server's name is at most 32 lower-case letters, digits and dashes")
	}
	if len(data) > maxServer {
		return Server{}, fmt.Errorf("the entry is longer than %d bytes", maxServer)
	}
	var entry serverEntry
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entry); err != nil {
		return Server{}, errors.New("the entry is not a JSON object of url, auth and price")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Server{}, errors.New("something follows the entry's JSON object")
	}
	u, err := url.Parse(entry.URL)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "":
		return Server{}, errors.New("its url is not an http or https URL")
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.User != nil:
		return Server{}, errors.New("its url carries a query, a fragment or a user, and takes none")
	case len(entry.URL) > maxAddress:
		return Server{}, fmt.Errorf("its url is longer than %d bytes", maxAddress)
	}
	s := Server{Name: name, URL: u, Auth: entry.Auth, address: entry.URL}
	if s.Auth == "" {
		s.Auth = AuthNone
	}
	if !knownAuth(s.Auth) {
		return Server{}, fmt.Errorf("its auth is not %s, %s<Header> or %s", AuthBearer, AuthHeaderPrefix, AuthNone)
	}
	if entry.Price != nil {
		if s.Price, err = entry.Price.price(); err != nil {
			return Server{}, err
		}
	}
	return s, nil
}

// price is p with every kind of token priced. A price without its input or
// output is refused, since a guess of 0 would make a run free. Cached tokens
// without a price cost what the input does: at least as much as a vendor
// asks for reading them.
func (p serverPrice) price() (*Price, error) {
	if p.Input == nil || p.Output == nil {
		return nil, errors.New("its price needs both input and output, in US dollars per million tokens")
	}
	out := &Price{Input: *p.Input, Output: *p.Output, CacheRead: *p.Input, CacheWrite: *p.Input}
	if p.CacheRead != nil {
		out.CacheRead = *p.CacheRead
	}
	if p.CacheWrite != nil {
		out.CacheWrite = *p.CacheWrite
	}
	for _, v := range []float64{out.Input, out.Output, out.CacheRead, out.CacheWrite} {
		if v < 0 || v > maxPrice || math.IsNaN(v) {
			return nil, fmt.Errorf("its price is not from 0 to %d US dollars per million tokens", maxPrice)
		}
	}
	return out, nil
}

// ServerList reads the list of model servers from the directory its
// ConfigMap is mounted in, a file per entry, again whenever a file changes.
// The proxy and the operator both read it with this, so what one takes for an
// entry the other does too.
//
// An entry that can't be read keeps the last one that could, so a slip of the
// pen stops no agent; the log says so once per change. The others follow
// what is written. An entry that is gone is gone at once.
type ServerList struct {
	dir   string
	taken []string
	log   *slog.Logger

	mu     sync.Mutex
	files  map[string]serverFile
	unread bool // whether the directory couldn't be read, to say so once
}

// serverFile is an entry's file when it was last read.
type serverFile struct {
	info   os.FileInfo
	good   *Server // the last entry that could be read; nil when none could
	failed bool    // whether the read failed, to read it again
}

// NewServerList returns the list in dir. taken are the names of the install's
// own upstreams, which win over an entry of the same name. A nil log is
// slog.Default().
func NewServerList(dir string, taken []string, log *slog.Logger) *ServerList {
	if log == nil {
		log = slog.Default()
	}
	return &ServerList{dir: dir, taken: taken, log: log, files: map[string]serverFile{}}
}

// Get returns the server called name, and whether the list has one. A server
// that is listed and nil has an entry that never could be read. A nil list
// has none.
func (l *ServerList) Get(name string) (server *Server, listed bool) {
	if l == nil || slices.Contains(l.taken, name) {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.scan()
	f, listed := l.files[name]
	return f.good, listed
}

// Refresh reads what changed, so that the log says it, and the last good
// entry is known, before somebody asks for one.
func (l *ServerList) Refresh() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.scan()
}

// scan reads the files that changed. l.mu is held.
func (l *ServerList) scan() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		if !l.unread {
			l.log.Error("Can't read the list of model servers; the last one that could be read stays", "dir", l.dir,
				"error", err)
		}
		l.unread = true
		return
	}
	l.unread = false
	there := map[string]bool{}
	for _, e := range entries {
		// The kubelet's own: ..data and the directory it points to.
		if name := e.Name(); !strings.HasPrefix(name, "..") && l.scanFile(name) {
			there[name] = true
		}
	}
	for name := range l.files {
		if !there[name] {
			delete(l.files, name)
			l.log.Info("A model server is off the list", "server", name)
		}
	}
}

// scanFile reads the entry in file name when it changed, and reports whether
// it is there. l.mu is held.
func (l *ServerList) scanFile(name string) bool {
	path := filepath.Join(l.dir, name)
	was, known := l.files[name]
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil && known && !was.failed && sameFile(was.info, info) {
		return true
	}
	var data []byte
	if err == nil {
		data, err = os.ReadFile(path) //nolint:gosec // a file of the list's own directory
	}
	if err != nil {
		if !was.failed {
			l.keep(name, was.good, err)
		}
		l.files[name] = serverFile{info: info, good: was.good, failed: true}
		return true
	}
	s, err := ParseServer(name, data)
	if err != nil {
		l.keep(name, was.good, err)
		l.files[name] = serverFile{info: info, good: was.good}
		return true
	}
	l.files[name] = serverFile{info: info, good: &s}
	if slices.Contains(l.taken, name) {
		l.log.Warn("A model server has the name of an upstream of the install, which is used instead", "server", name)
		return true
	}
	l.log.Info("Using the model server", "server", name, "url", s.URL.String(), "auth", s.Auth, "priced", s.Price != nil)
	return true
}

// keep says that an entry can't be read, and what is used instead.
func (l *ServerList) keep(name string, good *Server, err error) {
	if good == nil {
		l.log.Error("Can't read the entry of a model server, and there is none from before to use", "server", name,
			"error", err)
		return
	}
	l.log.Error("Can't read the entry of a model server; the last one that could be read stays", "server", name,
		"url", good.URL.String(), "error", err)
}

// sameFile reports whether a and b are one file with the same contents, as
// far as its modification time and size tell.
func sameFile(a, b os.FileInfo) bool {
	return a != nil && os.SameFile(a, b) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}
