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
package templatelist

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
)

// Before an agent drafts a template for a part, the list is asked for one
// (docs/plans/share-templates.md, step 6). The list's own words decide which
// fit, so no agent reads a stranger's text before a person did.

// Look is what the list has for one part: a template, and the version to
// install or why it isn't for this part.
type Look struct {
	Template Template
	// Version is its newest usable version, when it fits.
	Version Version
	// Why is why it doesn't fit, "" when it does.
	Why string
	// matched are the words of Template.About the part was asked for in.
	matched []string
}

// Fits reports whether the template is for the part.
func (l Look) Fits() bool { return l.Why == "" }

// String is the look in one line, for a person.
func (l Look) String() string {
	if !l.Fits() {
		return fmt.Sprintf("%s: no: %s", l.Template.Name, l.Why)
	}
	line := fmt.Sprintf("%s@%s: yes: a %s about %s, proven on %s", l.Template.Name, l.Version.Ref,
		strings.Join(l.Template.Types, " or "), strings.Join(l.matched, ", "), l.Version.Proof.Date)
	if len(l.Template.Needs) > 0 {
		line += "; it needs " + Printable(strings.Join(l.Template.Needs, ", "))
	}
	return line
}

// For says of each template of the list whether it is for a part of the type
// unitType that is asked for in words, such as "a browser game about a fox".
// Those that fit come first, the best one before the others: the one with the
// most of its words in the text, then the one that needs less, then the
// list's own order.
func (l List) For(unitType, words string) []Look {
	asked := tokens(words)
	looks := make([]Look, 0, len(l.Templates))
	for _, t := range l.Templates {
		look := Look{Template: t}
		for _, about := range t.About {
			if says(asked, tokens(about)) {
				look.matched = append(look.matched, about)
			}
		}
		_, v, err := l.Pick(t.Name)
		switch {
		case !slices.Contains(t.Types, unitType):
			look.Why = "it makes no " + unitType
		case len(look.matched) == 0:
			look.Why = "it is about " + strings.Join(t.About, ", ") + ", which the part isn't"
		case err != nil:
			look.Why = err.Error()
		default:
			look.Version = v
		}
		looks = append(looks, look)
	}
	slices.SortStableFunc(looks, func(a, b Look) int {
		switch {
		case a.Fits() != b.Fits():
			if a.Fits() {
				return -1
			}
			return 1
		case len(a.matched) != len(b.matched):
			return len(b.matched) - len(a.matched)
		}
		return len(a.Template.Needs) - len(b.Template.Needs)
	})
	return looks
}

// tokens are the words of text in small letters, a plural as its singular.
func tokens(text string) []string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, w := range words {
		if len(w) > 3 && !strings.HasSuffix(w, "ss") {
			words[i] = strings.TrimSuffix(w, "s")
		}
	}
	return words
}

// says reports whether text has the words of phrase, one after the other.
func says(text, phrase []string) bool {
	if len(phrase) == 0 {
		return false
	}
	for i := 0; i+len(phrase) <= len(text); i++ {
		if slices.Equal(text[i:i+len(phrase)], phrase) {
			return true
		}
	}
	return false
}

// Fill gives part the templates that entries, a chosen version's, bring for
// it: the Framework and the Standard of an app of its type. The rest of the
// part stays as it is, and model.CheckParts says what it still lacks. The
// error is why the entries can't serve the part in a project that has what
// have says.
func Fill(part model.Part, have model.Installed, entries []Entry) (model.Part, model.Installed, error) {
	with := have
	with.Catalog = slices.Clone(have.Catalog)
	var frameworks []string
	for _, e := range entries {
		if e.Kind == kindBundle {
			continue
		}
		c := modelfacts.CatalogEntry(e.Kind, e.Object)
		if slices.ContainsFunc(have.Catalog, func(h model.CatalogEntry) bool { return h.Side == c.Side && h.Name == c.Name }) {
			return part, have, fmt.Errorf("the project has a %s already", e.Name())
		}
		with.Catalog = append(with.Catalog, c)
		if c.Side == model.SideFramework && c.Supports(part.Type) {
			frameworks = append(frameworks, c.Name)
		}
	}
	if len(frameworks) == 0 {
		return part, have, errors.New("it brings no Framework for a " + part.Type)
	}
	for _, c := range with.Catalog[len(have.Catalog):] {
		if c.Side == model.SideStandard && c.Supports(part.Type) && model.CheckStandard(frameworks[0], &c) == nil {
			part.Bundle, part.Framework, part.Standard = "", frameworks[0], c.Name
			return part, with, nil
		}
	}
	return part, have, fmt.Errorf("it brings no Standard for %s", frameworks[0])
}

// Offer is a proven draft as an entry for a list, and what a person does to
// share it. Nothing here sends it anywhere.
type Offer struct {
	Name, Description string
	// Folder is where the draft is now, as a person finds it.
	Folder string
	// License is the SPDX id of its files, "" when nobody chose one.
	License string
	Needs   []string
	Types   []string
	About   []string
	// Ref is the tag its proven commit has.
	Ref string
	// List is the list the project reads.
	List string
}

// offerRepository stands for the address only a person can choose.
const offerRepository = "https://git.example.com/you/templates"

// Text is the offer as a page for a person, or "" for a project that reads no
// list.
func (o Offer) Text() (string, error) {
	if o.List == None {
		return "", nil
	}
	license := o.License
	if license == "" {
		license = "Apache-2.0"
	}
	entry := List{Templates: []Template{{Name: o.Name, Description: strings.Join(strings.Fields(o.Description), " "),
		Repository: offerRepository, License: license, Needs: append([]string{}, o.Needs...), Types: o.Types,
		About: o.About, Versions: []Version{{Ref: o.Ref}}}}}
	var data bytes.Buffer
	enc := yaml.NewEncoder(&data)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(entry), enc.Close()); err != nil {
		return "", err
	}
	if _, err := Parse(data.Bytes()); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Share %s\n\n", o.Name)
	b.WriteString("This template was drafted for your project and is proven. Others can use it when you put it on the\n" +
		"list. thopus sends it nowhere: each step below is yours, and leaving it here is fine.\n\n")
	fmt.Fprintf(&b, "1. Read the files in %s. Take out what is about your project only: names, addresses, private rules.\n",
		o.Folder)
	fmt.Fprintf(&b, "2. Put the folder in a repository that everybody can read, and tag it `%s`. Never move the tag.\n", o.Ref)
	b.WriteString("3. Choose its licence. ")
	if o.License == "" {
		b.WriteString("The entry says Apache-2.0 because nobody chose one: change it if you want another.\n")
	} else {
		fmt.Fprintf(&b, "The entry says %s, as its files do.\n", o.License)
	}
	if o.List == Public {
		b.WriteString("4. In a clone of thopus, add this entry to `shared-templates/list.yaml`, with your repository's address:\n")
	} else {
		fmt.Fprintf(&b, "4. Add this entry to your project's list, %s, with your repository's address:\n", o.List)
	}
	fmt.Fprintf(&b, "\n```yaml\n%s```\n\n", strings.TrimPrefix(data.String(), "templates:\n"))
	run := "go run ./shared-templates "
	if o.List != Public {
		run += "-list FILE "
	}
	fmt.Fprintf(&b, "5. Prove it from a clone of thopus, with Docker: `%s%s@%s`. Paste the `proof:` block it prints.\n",
		run, o.Name, o.Ref)
	if o.List == Public {
		b.WriteString("6. Open a pull request. The proof runs again there, and a person reads the template's instructions.\n")
	}
	return b.String(), nil
}

// frameworkTypes are the types of app the Frameworks of entries make.
func frameworkTypes(entries []Entry) []string {
	types := map[string]bool{}
	for _, e := range entries {
		if e.Kind == model.SideFramework {
			for _, t := range modelfacts.CatalogEntry(e.Kind, e.Object).SupportedTypes {
				types[t] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(types))
}
