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

// Package logos has the official logos of the products that a drawing names.
// Whose they are and what their licences allow is in files/README.md.
package logos

import (
	"cmp"
	"embed"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

//go:embed files/*.svg
var files embed.FS

// products are the names as people write them, and the logo's file. dark says
// that a second file is made for a dark page.
var products = []struct {
	name, file string
	dark       bool
}{
	{"GitHub", "github", true},
	{"GitLab", "gitlab", false},
	{"Gitea", "gitea", false},
	{"AWS", "aws", true},
	{"Kubernetes", "kubernetes", false},
	{"Docker", "docker", false},
	{"Python", "python", false},
	{"TypeScript", "typescript", false},
	{"React", "react", false},
	{"Go", "go", true},
	{"FastAPI", "fastapi", false},
	{"PostgreSQL", "postgresql", false},
	{"SQLite", "sqlite", false},
	{"Stripe", "stripe", false},
	{"Slack", "slack", false},
	{"Apache Kafka", "kafka", true},
	{"Kafka", "kafka", true},
	{"Vite", "vite", false},
}

// In gives the logos of the products that a text names, in its order, each
// once. A product without a logo here stands with its name alone.
func In(text string) []*drawing.Icon {
	type found struct {
		at   int
		icon *drawing.Icon
	}
	var all []found
	for _, p := range products {
		at := word(text, p.name)
		if at < 0 || slices.ContainsFunc(all, func(f found) bool { return f.icon.Name == p.file }) {
			continue
		}
		icon := &drawing.Icon{Name: p.file, SVG: read(p.file)}
		if p.dark {
			icon.Dark = read(p.file + "-dark")
		}
		all = append(all, found{at, icon})
	}
	slices.SortStableFunc(all, func(a, b found) int { return cmp.Compare(a.at, b.at) })
	out := make([]*drawing.Icon, 0, len(all))
	for _, f := range all {
		out = append(out, f.icon)
	}
	return out
}

func read(name string) []byte {
	b, err := files.ReadFile("files/" + name + ".svg")
	if err != nil {
		panic(err) // the file is embedded: a test reads each
	}
	return b
}

// word is where name stands in text as a word of its own, or -1.
func word(text, name string) int {
	for from := 0; ; {
		at := strings.Index(text[from:], name)
		if at < 0 {
			return -1
		}
		at += from
		end := at + len(name)
		if (at == 0 || !letter(text[at-1])) && (end == len(text) || !letter(text[end])) {
			return at
		}
		from = end
	}
}

func letter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}
