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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// contextCommand asks a Problem's context a question, in text: the calls of
// internal/ontology for an agent with a shell. It reads files and prints; it
// writes nothing (docs/dev/ontology.md).
const contextCommand = "context"

const contextUsage = `thopus-agent context asks a Problem's context a question.

  thopus-agent context [-in FOLDER] [-units UNIT,...] COMMAND

FOLDER holds the context's .md files (default: context). -units are the Units
of the Problem, and shop>api is the Unit shop that uses api; without it,
whatever the files name as a Unit is one. A NAME is
a file's name without .md, a Unit, a link such as sell/changes/loaf, or part of
a name.

  check                          say what is wrong with the files, or that nothing is
  about                          how much there is, the scopes and the version
  words                          every core, link, key and gap a file may name
  list [-class C] [-kind K] [-scope S] [-standing S] [WORD...]
                                 what matches; C is box, link or pin, K a core or a link's word
  find WORD...                   the same as list WORD...
  get NAME                       one item, its links, rules, facts and questions
  breaks [-depth N] NAME         what a change to it may break, and what to look at again
  rests [-depth N] NAME          what it depends on; both go 3 links far, and 0 is any distance
  slice [-budget BYTES] NAME     what the builder of one Unit needs, and what was left out
  gaps [-all]                    what is missing; -all also what is asked or from outside
  draw [-easy] [-svg] [-aws-icons FOLDER] [NAME]
                                 a diagram as text, or as a picture; without NAME, which there are
  compare OLDER                  what is different from the context in another folder

What is wrong in one file doesn't stop the rest: the answer then leaves it out,
and a line on standard error says so. It exits 0 with an answer, 2 when the
question is wrong, and check exits 1 when the context is.
`

// errQuestion is a question that has no answer; any other error is the context's.
type errQuestion struct{ error }

func ask(format string, args ...any) error { return errQuestion{fmt.Errorf(format, args...)} }

func contextMain(args []string, out, errOut io.Writer) int {
	text, err := answer(args, errOut)
	if errors.Is(err, flag.ErrHelp) {
		text, err = contextUsage, nil
	}
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		if errors.As(err, new(errQuestion)) {
			return 2
		}
		return 1
	}
	if _, err := io.WriteString(out, text); err != nil {
		return 1
	}
	return 0
}

// flags parses a command's flags, wherever they stand between its words.
func flags(name string, args []string, define func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if define != nil {
		define(fs)
	}
	var words []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, ask("%s: %v; thopus-agent context -h shows its flags", name, err)
		}
		if fs.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
}

func answer(args []string, warnings io.Writer) (string, error) {
	in, named := "context", ""
	top := flag.NewFlagSet(contextCommand, flag.ContinueOnError)
	top.SetOutput(io.Discard)
	top.StringVar(&in, "in", in, "")
	top.StringVar(&named, "units", "", "")
	if err := top.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", err
		}
		return "", ask("%v; thopus-agent context -h shows its flags", err)
	}
	if args = top.Args(); len(args) == 0 || args[0] == "help" {
		return "", flag.ErrHelp
	}
	var units []ontology.Unit
	for name := range strings.SplitSeq(named, ",") {
		if name = strings.TrimSpace(name); name != "" {
			units = withUnit(units, name)
		}
	}
	command, args := args[0], args[1:]
	if command == "words" {
		return ontology.Vocabulary(), nil
	}
	if command == "compare" {
		return compare(in, units, args, warnings)
	}
	do, ok := commands[command]
	if !ok {
		return "", ask("%q is no command; use one of: %s", command, strings.Join(commandNames(), ", "))
	}
	g, wrong, err := open(in, units)
	if err != nil {
		return "", err
	}
	if command == "check" && len(wrong) > 0 {
		return "", fmt.Errorf("%s:\n%w", in, wrong)
	}
	warn(warnings, in, wrong)
	return do(g, args)
}

var commands = map[string]func(*ontology.Graph, []string) (string, error){
	"check": check, "about": about, "list": list, "find": list, "get": get,
	"breaks": func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Breaks, a) },
	"rests":  func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Rests, a) },
	"slice":  slice, "gaps": gaps, "draw": draw,
}

func commandNames() []string {
	names := append(make([]string, 0, 2+len(commands)), "words", "compare")
	for name := range commands {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func warn(to io.Writer, folder string, wrong ontology.Errors) {
	if len(wrong) > 0 {
		_, _ = fmt.Fprintf(to, "%d things are wrong in %s and left out here: thopus-agent context check\n",
			len(wrong), folder)
	}
}

func open(folder string, units []ontology.Unit) (*ontology.Graph, ontology.Errors, error) {
	// Stat, as a folder that isn't there is a wrong question.
	_, err := os.Stat(folder) //nolint:gosec // G703: reading the folder the agent names is the command's job
	if err != nil {
		return nil, nil, errQuestion{err}
	}
	files := os.DirFS(folder)
	if len(units) == 0 {
		if units, err = ontology.UnitsNamed(files); err != nil {
			return nil, nil, errQuestion{err}
		}
	}
	return ontology.OpenPartly(files, units...)
}

func none(name string, args []string) error {
	if len(args) > 0 {
		return ask("%s takes no %q", name, args[0])
	}
	return nil
}

func check(g *ontology.Graph, args []string) (string, error) {
	return "Nothing is wrong with its form. What is missing: thopus-agent context gaps\n", none("check", args)
}

func about(g *ontology.Graph, args []string) (string, error) {
	count := map[ontology.Class]int{}
	for _, it := range g.Ontology().Items {
		count[it.Class]++
	}
	text := fmt.Sprintf("%d boxes, %d links, %d rules, facts, questions and examples\nscopes: %s\nversion %s\n",
		count[ontology.Box], count[ontology.Link], count[ontology.Pin], strings.Join(g.Scopes(), ", "), g.Version())
	return text, none("about", args)
}

func list(g *ontology.Graph, args []string) (string, error) {
	var q ontology.Query
	words, err := flags("list", args, func(fs *flag.FlagSet) {
		fs.StringVar((*string)(&q.Class), "class", "", "")
		fs.StringVar(&q.Kind, "kind", "", "")
		fs.StringVar(&q.Scope, "scope", "", "")
		fs.StringVar(&q.Standing, "standing", "", "")
	})
	if err != nil {
		return "", err
	}
	q.Words = strings.Join(words, " ")
	found, err := g.Find(q)
	if err != nil {
		return "", errQuestion{err}
	}
	if len(found) == 0 {
		return "Nothing matches.\n", nil
	}
	return lines(g, found), nil
}

func lines(g *ontology.Graph, items []ontology.Item) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(g.Line(it.ID) + "\n")
	}
	return b.String()
}

// named finds what the words of a command call by name.
func named(g *ontology.Graph, command string, words []string) (string, error) {
	if len(words) == 0 {
		return "", ask("%s what? Give an id or a name", command)
	}
	id, err := g.Resolve(strings.Join(words, " "))
	if err != nil {
		return "", errQuestion{err}
	}
	return id, nil
}

func get(g *ontology.Graph, args []string) (string, error) {
	id, err := named(g, "get", args)
	if err != nil {
		return "", err
	}
	it, _ := g.Get(id)
	return lines(g, slices.Concat([]ontology.Item{it}, g.Links(id), g.Pins(id))), nil
}

func trace(g *ontology.Graph, d ontology.Direction, args []string) (string, error) {
	depth := ontology.DefaultDepth
	words, err := flags(string(d), args, func(fs *flag.FlagSet) { fs.IntVar(&depth, "depth", depth, "") })
	if err != nil {
		return "", err
	}
	if depth < 0 {
		return "", ask("-depth %d: give a number of links, or 0 for all", depth)
	}
	id, err := named(g, string(d), words)
	if err != nil {
		return "", err
	}
	steps := g.Trace(id, d, depth)
	beyond := ""
	if n := g.Beyond(id, d, depth); n > 0 {
		beyond = fmt.Sprintf("%d more beyond %d links: -depth 0 shows all\n", n, depth)
	}
	if len(steps) == 0 {
		return fmt.Sprintf("Nothing: no link carries it on from %s.\n", g.Name(id)), nil
	}
	return g.TraceText(steps) + beyond, nil
}

func slice(g *ontology.Graph, args []string) (string, error) {
	budget := 16 << 10
	words, err := flags("slice", args, func(fs *flag.FlagSet) { fs.IntVar(&budget, "budget", budget, "") })
	if err != nil {
		return "", err
	}
	id, err := named(g, "slice", words)
	if err != nil {
		return "", err
	}
	s, err := g.Slice(id, budget)
	if err != nil {
		return "", errQuestion{err}
	}
	return s.Text, nil
}

func gaps(g *ontology.Graph, args []string) (string, error) {
	var all bool
	words, err := flags("gaps", args, func(fs *flag.FlagSet) { fs.BoolVar(&all, "all", false, "") })
	if err != nil {
		return "", err
	}
	if err := none("gaps", words); err != nil {
		return "", err
	}
	found := g.Gaps(ontology.View{})
	closed := len(found)
	if !all {
		found = g.OpenGaps(ontology.View{})
	}
	closed -= len(found)
	var b strings.Builder
	for _, one := range found {
		b.WriteString(g.GapText(one) + "\n")
	}
	if len(found) == 0 {
		b.WriteString("Nothing is open. That says the shape is whole, not that it is right.\n")
	}
	if closed > 0 {
		fmt.Fprintf(&b, "%d more asked or from outside: gaps -all\n", closed)
	}
	return b.String(), nil
}

func compare(in string, units []ontology.Unit, args []string, warnings io.Writer) (string, error) {
	if len(args) != 1 {
		return "", ask("compare needs one folder: that of the older context")
	}
	older, wrong, err := open(args[0], units)
	if err != nil {
		return "", err
	}
	warn(warnings, args[0], wrong)
	newer, wrong, err := open(in, units)
	if err != nil {
		return "", err
	}
	warn(warnings, in, wrong)
	var b strings.Builder
	for _, c := range newer.Compare(older) {
		b.WriteString(c.String() + "\n")
	}
	if b.Len() == 0 {
		return "No difference.\n", nil
	}
	return b.String(), nil
}
