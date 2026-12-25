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

// Command onto asks an ontology a question, in text: the calls of
// internal/ontology for an agent with a shell. It reads files and prints; it
// writes nothing (docs/dev/ontology.md).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

const usage = `onto asks an ontology a question.

  onto [-in PATH] COMMAND

PATH is a file, or a folder whose .yaml, .yml and .json files are one ontology
(default: the current folder). A NAME is an id, a box's name, or part of it.

  check                          say what is wrong with the files, or that nothing is
  about                          the title, the idea, the scopes and the version
  words                          every plane, kind, field and gap a file may name
  list [-class C] [-kind K] [-scope S] [-standing S] [WORD...]
                                 the items that match; C is box, link or pin, K a plane or a kind
  find WORD...                   the same as list WORD...
  get NAME                       one item, its links, rules and questions
  breaks [-depth N] NAME         what a change to it may break, and what to look at again
  rests [-depth N] NAME          what it depends on
  slice [-budget BYTES] NAME     what the builder of one part needs, and what was left out
  gaps [-all] [-where PLACE [-until WHEN]]
                                 what is missing; -all also what is asked or from outside;
                                 with a place, also what was seen to differ from the plan there
  compare OLDER                  what is different from the ontology at another path

It exits 0 with an answer, 1 when the ontology is wrong, 2 when the question is.
`

// errQuestion is a question onto can't answer; any other error is the ontology's.
type errQuestion struct{ error }

func ask(format string, args ...any) error { return errQuestion{fmt.Errorf(format, args...)} }

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errOut io.Writer) int {
	text, err := answer(args)
	if errors.Is(err, flag.ErrHelp) {
		text, err = usage, nil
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
			return nil, ask("%s: %v; onto -h shows its flags", name, err)
		}
		if fs.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
}

func answer(args []string) (string, error) {
	in := "."
	if len(args) > 1 && (args[0] == "-in" || args[0] == "--in") {
		in, args = args[1], args[2:]
	}
	if len(args) == 0 || slices.Contains([]string{"-h", "-help", "--help", "help"}, args[0]) {
		return "", flag.ErrHelp
	}
	command, args := args[0], args[1:]
	if command == "words" {
		return ontology.Vocabulary(), nil
	}
	do, ok := commands[command]
	if !ok {
		return "", ask("%q is no command; use one of: %s", command, strings.Join(commandNames(), ", "))
	}
	g, err := open(in)
	if err != nil {
		return "", err
	}
	return do(g, args)
}

var commands = map[string]func(*ontology.Graph, []string) (string, error){
	"check": check, "about": about, "list": list, "find": list, "get": get,
	"breaks":  func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Breaks, a) },
	"rests":   func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Rests, a) },
	"slice":   slice,
	"gaps":    gaps,
	"compare": compare,
}

func commandNames() []string {
	names := append(make([]string, 0, 1+len(commands)), "words")
	for name := range commands {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func open(path string) (*ontology.Graph, error) {
	info, err := os.Stat(path) //nolint:gosec // G703: reading the path the person or agent gives is the command's job
	if err != nil {
		return nil, errQuestion{err}
	}
	var g *ontology.Graph
	if info.IsDir() {
		g, err = ontology.Open(os.DirFS(path))
	} else {
		g, err = ontology.OpenFiles(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	}
	if err != nil {
		return nil, fmt.Errorf("%s:\n%w", path, err)
	}
	return g, nil
}

func none(name string, args []string) error {
	if len(args) > 0 {
		return ask("%s takes no %q", name, args[0])
	}
	return nil
}

func check(g *ontology.Graph, args []string) (string, error) {
	return "Nothing is wrong with its form. What is missing: onto gaps\n", none("check", args)
}

func about(g *ontology.Graph, args []string) (string, error) {
	o := g.Ontology()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\nversion %s\n", o.Title, o.Idea, g.Version())
	for _, s := range o.Scopes {
		fmt.Fprintf(&b, "scope %s %s\n", s.ID, s.Name)
	}
	count := map[ontology.Class]int{}
	for _, it := range o.Items {
		count[it.Class]++
	}
	fmt.Fprintf(&b, "%d boxes, %d links, %d rules and questions, %d facts\n",
		count[ontology.Box], count[ontology.Link], count[ontology.Pin], len(o.Facts))
	return b.String(), none("about", args)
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
	var facts strings.Builder
	for _, f := range g.Ontology().Facts {
		if f.About == id {
			facts.WriteString("seen " + f.String() + "\n")
		}
	}
	return lines(g, slices.Concat([]ontology.Item{it}, g.Links(id), g.Pins(id))) + facts.String(), nil
}

func trace(g *ontology.Graph, d ontology.Direction, args []string) (string, error) {
	depth := 0
	words, err := flags(string(d), args, func(fs *flag.FlagSet) { fs.IntVar(&depth, "depth", 0, "") })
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
	if len(steps) == 0 {
		return fmt.Sprintf("Nothing: no link carries it on from %s.\n", g.Name(id)), nil
	}
	return g.TraceText(steps), nil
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
	var where, until string
	words, err := flags("gaps", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&all, "all", false, "")
		fs.StringVar(&where, "where", "", "")
		fs.StringVar(&until, "until", "", "")
	})
	if err != nil {
		return "", err
	}
	if err := none("gaps", words); err != nil {
		return "", err
	}
	if until != "" && where == "" {
		return "", ask("-until needs a -where: the place it was seen in")
	}
	var v ontology.View
	if where != "" {
		if v, err = g.View(where, until); err != nil {
			return "", errQuestion{err}
		}
	}
	found := g.Gaps(v)
	closed := len(found)
	if !all {
		found = g.OpenGaps(v)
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
		fmt.Fprintf(&b, "%d more asked or from outside: onto gaps -all\n", closed)
	}
	return b.String(), nil
}

func compare(g *ontology.Graph, args []string) (string, error) {
	if len(args) != 1 {
		return "", ask("compare needs one path: that of the older ontology")
	}
	older, err := open(args[0])
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range g.Compare(older) {
		b.WriteString(c.String() + "\n")
	}
	if b.Len() == 0 {
		return "No difference.\n", nil
	}
	return b.String(), nil
}
