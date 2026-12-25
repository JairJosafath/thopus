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

// Package register draws the record of processing activities that Article
// 30(1) of the GDPR asks of a controller, as a table. Its rules, with their
// source, are in docs/notations/register.md.
package register

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/table"
)

// The rules that several checks speak of, and the kinds of cells.
const (
	ruleData       = "30(1)(c)"
	ruleController = "30(1)(a)"
	heading        = "heading"
	entry          = "entry"
)

// None is the word for a field that is empty on purpose.
const None = "none"

// An Activity is one use of personal data.
type Activity struct {
	Name       string
	Purpose    string   // 30(1)(b)
	Basis      string   // Article 6(1); the record needn't have it
	People     []string // 30(1)(c), whose data it is
	Data       []string // 30(1)(c)
	Recipients []string // 30(1)(d)
	Transfers  string   // 30(1)(e), with the safeguards
	Erased     string   // 30(1)(f)
	Security   string   // 30(1)(g)
}

// A Register is the record of one controller.
type Register struct {
	Law                 string   // which GDPR: "UK GDPR", or "" for that of the EU
	Controller, Contact string   // 30(1)(a)
	Joint               []string // other controllers, if there are any
	Representative      string   // if there is one
	Officer             string   // the data protection officer, if there is one
	Activities          []Activity
}

// vague are the answers that say nothing.
var vague = []string{"as long as necessary", "as long as needed", "as long as required", "tbd", "todo", "unknown", "various", "etc", "?"}

// Check says what of Article 30(1) the record lacks.
func Check(r Register) []drawing.Broken {
	var out []drawing.Broken
	add := func(rule, at, format string, args ...any) {
		out = append(out, drawing.Broken{Rule: rule, At: at, Says: fmt.Sprintf(format, args...)})
	}
	if r.Controller == "" || r.Contact == "" {
		add(ruleController, "controller", "the record has the name and the contact details of the controller")
	}
	if len(r.Activities) == 0 {
		add("30(1)", "", "no use of personal data is named")
	}
	seen := map[string]bool{}
	bases := 0
	for _, a := range r.Activities {
		if a.Name == "" || seen[a.Name] {
			add("30(1)", a.Name, "an activity has no name, or one that another has")
		}
		seen[a.Name] = true
		if a.Basis != "" {
			bases++
		}
		for _, f := range a.fields() {
			if f.article == basisArticle {
				continue
			}
			if strings.TrimSpace(f.says) == "" {
				add(f.article, a.Name, "%s: nothing is said; when there is none, say %q", f.name, None)
			}
			for _, v := range vague {
				if low := strings.ToLower(f.says); low == v || len(v) > 5 && strings.Contains(low, v) {
					add(f.article, a.Name, "%s: %q says nothing that can be checked", f.name, f.says)
				}
			}
		}
		for _, must := range []struct{ article, name, says string }{
			{"30(1)(b)", "the purpose", a.Purpose}, {ruleData, "whose data it is", strings.Join(a.People, "")}, {ruleData, "which data", strings.Join(a.Data, "")},
		} {
			if must.says == None {
				add(must.article, a.Name, "%s can't be %q", must.name, None)
			}
		}
	}
	if bases > 0 && bases < len(r.Activities) {
		add(basisArticle, "", "%d of %d activities have a lawful basis; give all or none", bases, len(r.Activities))
	}
	return out
}

const basisArticle = "6(1)"

type field struct{ name, article, says string }

func (a Activity) fields() []field {
	return []field{
		{"Purpose", "30(1)(b)", a.Purpose},
		{"Lawful basis", basisArticle, a.Basis},
		{"Whose data", ruleData, strings.Join(a.People, ", ")},
		{"Which data", ruleData, strings.Join(a.Data, ", ")},
		{"Who receives it", "30(1)(d)", strings.Join(a.Recipients, ", ")},
		{"Transfers to third countries", "30(1)(e)", a.Transfers},
		{"Erased", "30(1)(f)", a.Erased},
		{"Security", "30(1)(g)", a.Security},
	}
}

// Title is the drawing's title.
func Title(Register) string { return "Record of processing activities" }

func (r Register) who() []field {
	out := []field{{"Controller", ruleController, r.Controller + ", " + r.Contact}}
	if len(r.Joint) > 0 {
		out = append(out, field{"Joint controllers", ruleController, strings.Join(r.Joint, "; ")})
	}
	for _, f := range []field{{"Representative", ruleController, r.Representative}, {"Data protection officer", ruleController, r.Officer}} {
		if f.says == "" {
			f.says = None
		}
		out = append(out, f)
	}
	return out
}

// Text is the record for who reads text.
func Text(r Register, version string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %s Article 30(1)\nDrawn from the ontology at %s.\n\n", Title(r), r.law(), version)
	for _, f := range r.who() {
		fmt.Fprintf(&b, "%s (%s): %s\n", f.name, f.article, f.says)
	}
	for _, a := range r.Activities {
		fmt.Fprintf(&b, "\n%s\n", a.Name)
		for _, f := range a.fields() {
			if f.says != "" {
				fmt.Fprintf(&b, "- %s (%s): %s\n", f.name, f.article, f.says)
			}
		}
	}
	return b.String()
}

var shade = drawing.Ink{Name: "shade", Light: "#e8ebf0", Dark: "#2b3442"}

// Sheet is how the record looks. The law asks for the words and not for a look.
var Sheet = drawing.Sheet{
	Shapes: map[string]drawing.Look{
		table.Edge: {Form: drawing.Box, Fill: drawing.Canvas, Stroke: drawing.Black, Width: 15},
		table.Rule: {Form: drawing.Rule, Stroke: drawing.Black, Width: 10},
		heading:    {Form: drawing.Box, Fill: shade},
		entry:      {Form: drawing.Box, Fill: drawing.Canvas},
	},
}

// Draw checks the record and makes its file. With anything broken there is no
// file.
func Draw(r Register, version string, theme drawing.Theme) (*drawing.File, []drawing.Broken, error) {
	if broken := Check(r); len(broken) > 0 {
		return nil, broken, nil
	}
	file, broken := drawing.Finish(Lay(r, version), Sheet, theme, Text(r, version))
	return file, broken, nil
}

// Lay puts the record on a page, checked by nobody yet.
func Lay(r Register, version string) *drawing.Page {
	b := drawing.Builder{Sheet: Sheet, Page: &drawing.Page{
		Notation: "gdpr-register", Title: Title(r), Version: version,
		Summary: fmt.Sprintf("%d activities; the text form has each.", len(r.Activities)),
	}}
	who := table.Table{Widths: []int{170, 90, 560}}
	for _, f := range r.who() {
		who.Rows = append(who.Rows, []table.Cell{{Kind: heading, Says: f.name, Bold: true}, {Kind: heading, Says: f.article}, {Kind: entry, Says: f.says}})
	}
	top := who.Draw(b, "controller", 0, 0)
	uses := table.Table{Widths: []int{100}}
	names, articles := []table.Cell{{Kind: heading, Says: "Activity", Bold: true}}, []table.Cell{{Kind: heading}}
	skip := func(f field) bool { return f.article == basisArticle && r.Activities[0].Basis == "" }
	if len(r.Activities) > 0 {
		for _, f := range r.Activities[0].fields() {
			if skip(f) {
				continue
			}
			uses.Widths = append(uses.Widths, 135)
			names = append(names, table.Cell{Kind: heading, Says: f.name, Bold: true})
			articles = append(articles, table.Cell{Kind: heading, Says: f.article})
		}
	}
	uses.Rows = append(uses.Rows, names, articles)
	for _, a := range r.Activities {
		row := []table.Cell{{Kind: entry, Says: a.Name, Bold: true}}
		for _, f := range a.fields() {
			if !skip(f) {
				row = append(row, table.Cell{Kind: entry, Says: f.says})
			}
		}
		uses.Rows = append(uses.Rows, row)
	}
	all := uses.Draw(b, "activities", 0, top.Bottom()+20)
	b.W, b.H = max(top.W, all.W), all.Bottom()
	b.Notes = []string{"The numbers are the articles of the " + r.law() + " that ask for each field."}
	b.Dress()
	return b.Page
}

// law names the law that asks for the record. That of the UK has the same
// Article 30(1).
func (r Register) law() string { return cmp.Or(r.Law, "GDPR, Regulation (EU) 2016/679,") }
