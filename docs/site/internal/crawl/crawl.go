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

// Package crawl checks the built site the way a browser meets it: every
// address on every page must be there, whoever wrote it.
package crawl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

type page struct {
	links    []string
	ids      map[string]bool
	headings int // of the first level
}

// Check reads every page under dir, whose root is served at the path base. It
// returns the links that lead to no file or to no anchor of it, and the pages
// without exactly one h1. Links to other sites are not followed.
func Check(dir, base string) ([]content.Problem, error) {
	pages := map[string]page{}
	files := map[string]bool{}
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		files[name] = true
		if path.Ext(name) != ".html" {
			return nil
		}
		b, err := os.ReadFile(file) //nolint:gosec // a file of the site just built
		if err != nil {
			return err
		}
		pages[name], err = parse(b)
		return err
	})
	if err != nil {
		return nil, err
	}

	var problems []content.Problem
	for name, p := range pages {
		if p.headings != 1 && strings.Contains(name, "/") { // the root only redirects
			problems = append(problems, content.Problem{Where: name, What: fmt.Sprintf("%d h1 headings", p.headings)})
		}
		self := &url.URL{Path: base + strings.TrimSuffix(name, "index.html")}
		for _, link := range p.links {
			if what := follow(self, link, base, pages, files); what != "" {
				problems = append(problems, content.Problem{Where: name, What: strings.TrimSuffix(what+": "+link, ": ")})
			}
		}
	}
	slices.SortFunc(problems, func(a, b content.Problem) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(problems), nil
}

// follow says what is wrong with a link of the page self, or "".
func follow(self *url.URL, link, base string, pages map[string]page, files map[string]bool) string {
	if link == "" {
		return "empty link"
	}
	u, err := self.Parse(link)
	if err != nil {
		return "bad link"
	}
	if u.Host != "" || u.Scheme != "" {
		return ""
	}
	name, inside := strings.CutPrefix(u.Path, base)
	if !inside {
		return "link out of the site"
	}
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	if !files[name] {
		return "dead link"
	}
	// Every page has a #top: a browser goes to its start.
	if p, ok := pages[name]; ok && u.Fragment != "" && u.Fragment != "top" && !p.ids[u.Fragment] {
		return "bad anchor"
	}
	return ""
}

func parse(b []byte) (page, error) {
	p := page{ids: map[string]bool{}}
	for tokens := html.NewTokenizer(bytes.NewReader(b)); ; {
		switch tokens.Next() {
		case html.ErrorToken:
			if err := tokens.Err(); !errors.Is(err, io.EOF) {
				return p, err
			}
			return p, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokens.Token()
			if token.Data == "h1" {
				p.headings++
			}
			for _, a := range token.Attr {
				switch a.Key {
				case "id":
					p.ids[a.Val] = true
				case "href", "src":
					p.links = append(p.links, a.Val)
				}
			}
		}
	}
}
