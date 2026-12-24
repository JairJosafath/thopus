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

package site

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

const (
	landingFile = "landing.yaml"
	numbersFile = "numbers.yaml"
)

// landing is landing.yaml.
type landing struct {
	Title       string `yaml:"title"`
	Lead        string `yaml:"lead"`
	Drawing     shot   `yaml:"drawing"` // a source and its alt: what the lead says, drawn
	Proof       lead   `yaml:"proof"`   // what isn't proven, and the guide that says it all
	Command     string `yaml:"command"`
	CommandNote string `yaml:"command_note"`
	Cards       []lead `yaml:"cards"`
	Older       []lead `yaml:"older"` // the cards of a version that lacks the guide of one above
	Picture     shot   `yaml:"picture"`

	numbers *numbers
}

// numbers is numbers.yaml, which hack/results writes from the factory's newest
// report (#66). Without a report there is no such file, and the page says
// nothing of it.
type numbers struct {
	Report  string `yaml:"report" json:"report"` // the release
	Source  string `yaml:"source" json:"-"`      // the report's page in the repository
	Period  string `yaml:"period" json:"period"`
	Numbers []struct {
		Value string `yaml:"value" json:"value"`
		Text  string `yaml:"text" json:"text"`
	} `yaml:"numbers" json:"numbers"`
	URL string `yaml:"-" json:"url"`
}

// shot is a picture and what stands with it.
type shot struct {
	Title   string `yaml:"title" json:"title"`
	Text    string `yaml:"text" json:"text"`
	Source  string `yaml:"source" json:"-"`
	Alt     string `yaml:"alt" json:"alt"`
	Caption string `yaml:"caption" json:"caption"`
}

// lead is a card.
type lead struct {
	Title   string `yaml:"title"`
	Text    string `yaml:"text"`
	Source  string `yaml:"source"`
	Planned bool   `yaml:"planned"`
}

// card is a lead whose page the version has.
type card struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
	Key   string `json:"-"` // how the Markdown of the page links to it
}

func readLanding(siteDir string) (landing, error) {
	var l landing
	b, err := os.ReadFile(filepath.Join(siteDir, landingFile)) //nolint:gosec // this module's own file
	if err != nil {
		return l, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&l); err != nil {
		return l, fmt.Errorf("%s: %w", landingFile, err)
	}
	l.numbers, err = readNumbers(siteDir)
	return l, err
}

func readNumbers(siteDir string) (*numbers, error) {
	b, err := os.ReadFile(filepath.Join(siteDir, numbersFile)) //nolint:gosec // this module's own file
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var n numbers
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&n); err != nil {
		return nil, fmt.Errorf("%s: %w", numbersFile, err)
	}
	return &n, nil
}

// forVersion is the landing page's data for the version whose pages are set,
// and the same as Markdown. Release is the address of the version's files, and
// drawn and shown are the drawing and the picture, nil when there is none. What
// it wants and the version lacks is a problem of the set.
func (l landing) forVersion(set *content.Set, release string, drawn, shown *picture) (data map[string]any, body string) {
	where := "docs/site/" + landingFile
	leads := func(items []lead) (out []card) {
		for _, item := range items {
			page := set.Links[item.Source]
			if page == nil {
				if !item.Planned {
					set.Problems = append(set.Problems, content.Problem{Where: where, What: item.Source + " is not published"})
				}
				continue
			}
			out = append(out, card{Title: item.Title, Text: item.Text, URL: page.URL, Key: page.Key()})
		}
		return out
	}
	cards, proof := leads(l.Cards), leads([]lead{l.Proof})
	// A released version from before one of the cards' guides: its own set,
	// not what is left of main's.
	if slices.ContainsFunc(l.Cards, func(c lead) bool { return !c.Planned && set.Links[c.Source] == nil }) {
		cards = leads(l.Older)
	}
	command := strings.ReplaceAll(l.Command, "RELEASE", release)
	data = map[string]any{
		"title": l.Title, "lead": l.Lead, "proof": l.Proof.Text, "proven": proof, "command": command, "note": l.CommandNote, "cards": cards,
	}
	if l.numbers != nil {
		data["numbers"] = l.numbers
	}
	// put is what the page shows of p, and says so when its file is missing.
	put := func(key string, p shot, file *picture) bool {
		if file == nil {
			set.Problems = append(set.Problems, content.Problem{Where: where, What: p.Source + " does not exist"})
			return false
		}
		data[key] = struct {
			shot
			picture
		}{p, *file}
		return true
	}
	var md strings.Builder
	fmt.Fprintf(&md, "\n\n%s\n", l.Lead)
	if put("drawing", l.Drawing, drawn) {
		fmt.Fprintf(&md, "\n%s\n", l.Drawing.Alt)
	}
	fmt.Fprintf(&md, "\n```sh\n%s```\n\n%s\n\n%s", command, l.CommandNote, l.Proof.Text)
	for _, p := range proof {
		fmt.Fprintf(&md, " [%s](/%s).", p.Title, p.Key)
	}
	md.WriteString("\n")
	if n := l.numbers; n != nil {
		fmt.Fprintf(&md, "\nThe factory's numbers, %s, from [the report of %s](%s):\n\n", n.Period, n.Report, n.URL)
		for _, one := range n.Numbers {
			fmt.Fprintf(&md, "- %s %s\n", one.Value, one.Text)
		}
	}
	if len(cards) > 0 {
		md.WriteString("\n## Start here\n\n")
	}
	for _, item := range cards {
		fmt.Fprintf(&md, "- [%s](/%s): %s\n", item.Title, item.Key, item.Text)
	}
	if p := l.Picture; put("picture", p, shown) {
		fmt.Fprintf(&md, "\n## %s\n\n%s\n\n%s\n", p.Title, p.Text, p.Alt)
		if p.Caption != "" {
			fmt.Fprintf(&md, "\n%s\n", p.Caption)
		}
	}
	return data, md.String()
}
