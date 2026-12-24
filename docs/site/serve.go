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
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JairJosafath/thopus/docs/site/internal/repo"
	"github.com/JairJosafath/thopus/docs/site/internal/site"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

// The path the site has on GitHub Pages, so that a link that forgets it shows
// here first.
const servePath = "/thopus/"

// serve shows next, and builds it again when a page is asked for after an
// edit. There is nothing to watch, and no script in the page.
func serve(o site.Options, addr string) error {
	out, err := os.MkdirTemp("", "docs-serve-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(out) }()
	o.Out, o.BaseURL, o.Only = out, "http://"+addr+servePath, []string{versions.Next}

	p := &preview{options: o}
	if err := p.refresh(); err != nil {
		return err
	}
	http.Handle(servePath, http.StripPrefix(servePath, p))
	http.Handle("/", http.RedirectHandler(servePath, http.StatusFound))
	// Ctrl+C returns from here, so that the built site is removed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	failed := make(chan error, 1)
	server := &http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second}
	go func() { failed <- server.ListenAndServe() }()
	fmt.Printf("Serving http://%s%s and building again after an edit. Ctrl+C stops.\n", addr, servePath)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		return nil
	}
}

type preview struct {
	options site.Options
	mu      sync.Mutex
	built   string // the state of the files at the last build
}

// refresh builds when a file changed. A page with a problem is shown all the
// same; the problem is in the terminal.
func (p *preview) refresh() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	now, err := state(p.options.Repo)
	if err != nil || now == p.built {
		return err
	}
	if err := site.Build(p.options); err != nil && !errors.Is(err, site.ErrProblems) {
		return err
	}
	p.built = now
	return nil
}

func (p *preview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "" || strings.HasSuffix(r.URL.Path, "/") {
		if err := p.refresh(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	root := http.Dir(p.options.Out)
	if f, err := root.Open("/" + r.URL.Path); err == nil {
		_ = f.Close()
	} else if errors.Is(err, fs.ErrNotExist) {
		page, err := os.ReadFile(filepath.Join(p.options.Out, "404.html"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write(page)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.FileServer(root).ServeHTTP(w, r)
}

// state changes with the name, size or time of any file of the repository.
func state(repository string) (string, error) {
	tree, err := repo.Working(repository)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for name, kind := range tree.Kinds() {
		if kind != "blob" {
			continue
		}
		info, err := os.Stat(filepath.Join(repository, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintln(&b, name, info.Size(), info.ModTime().UnixNano())
	}
	lines := strings.Split(b.String(), "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n"), nil
}
