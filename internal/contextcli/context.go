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

// Package contextcli is the subcommand context of the programs that agents run:
// it asks a Problem's context a question, in text, with the calls of
// internal/ontology (docs/dev/ontology.md). thopus-agent offers it in a sandbox
// (#807); thopus is to offer the same to an agent outside the cluster (#962).
// It reads files and prints; it writes nothing.
package contextcli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// Command is the subcommand's name.
const Command = "context"

// CLI is the subcommand as one program offers it.
type CLI struct {
	// Program is what the texts tell an agent to type before context.
	Program string
	// Dir is the folder a relative path starts from, that of context/ and
	// plan/. Empty, it is the one the process runs in, as in a sandbox.
	Dir string
}

// at is where a path that an agent names, or a default, lies on the disk. The
// texts say the path as it was named.
func (c CLI) at(path string) string {
	if c.Dir == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(c.Dir, path)
}

// contextUsage is the help; its two %[1]s are the program.
const contextUsage = `%[1]s context asks a Problem's context a question.

  %[1]s context [-in FOLDER] [-units UNIT,...] COMMAND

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
  tasks                          a way to cut the work into small tasks, in the order it needs, and
                                 what no task is about: of the context as plan/ leaves it, and its issues
  task UNIT NAME...              what an issue of UNIT with about: [NAME, ...] tells its builder
  gaps [-all]                    what is missing; -all also what is asked or from outside
  seen [-from FOLDER]            which links a check saw work, which fail now and which nobody saw yet,
                                 from what the operator wrote in FOLDER (default: seen, beside the context)
  choices                        how it is built: what was chosen, over what, and what each choice rests on
  route [-aws] [-people N] TYPE  where a Unit of this type, such as service, best runs, by what the
                                 questions with tells: say; -aws when the project ships to an AWS account,
                                 N how many people at once the cluster is good for (problem.md says both)
  draw [-easy] [-svg] [-aws-icons FOLDER] [NAME]
                                 a diagram as text, or as a picture; without NAME, which there are
  compare OLDER                  what is different from the context in another folder
  plan [-changes FILE] [-files FOLDER]
                                 what a round's changes to it would do, and why they can't be made:
                                 the lines, the gaps and what else they reach. FILE is by default
                                 plan/changes.yaml and FOLDER, of new and rewritten files, plan/context

What is wrong in one file doesn't stop the rest: the answer then leaves it out,
and a line on standard error says so. It exits 0 with an answer, 2 when the
question is wrong, and check exits 1 when the context is.
`

// errQuestion is a question that has no answer; any other error is the context's.
type errQuestion struct{ error }

func ask(format string, args ...any) error { return errQuestion{fmt.Errorf(format, args...)} }

// errFlags is a question whose flags are wrong; Main says how to see them.
type errFlags struct{ error }

// Main answers the question in args and returns the exit code.
func (c CLI) Main(args []string, out, errOut io.Writer) int {
	text, err := c.answer(args, errOut)
	if errors.Is(err, flag.ErrHelp) {
		text, err = fmt.Sprintf(contextUsage, c.Program), nil
	}
	if errors.As(err, new(errFlags)) {
		err = ask("%w; %s context -h shows its flags", err, c.Program)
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
			return nil, errFlags{fmt.Errorf("%s: %w", name, err)}
		}
		if fs.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
}

func (c CLI) answer(args []string, warnings io.Writer) (string, error) {
	in, named := "context", ""
	top := flag.NewFlagSet(Command, flag.ContinueOnError)
	top.SetOutput(io.Discard)
	top.StringVar(&in, "in", in, "")
	top.StringVar(&named, "units", "", "")
	if err := top.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", err
		}
		return "", errFlags{err}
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
	switch command {
	case "compare":
		return c.compare(in, units, args, warnings)
	case "plan":
		return c.plan(in, units, args)
	case "seen":
		return c.seenWorking(in, units, args, warnings)
	case "tasks", taskCommand:
		return c.tasks(in, units, command, args, warnings)
	}
	commands := c.commands()
	do, ok := commands[command]
	if !ok {
		return "", ask("%q is no command; use one of: %s", command, strings.Join(commandNames(commands), ", "))
	}
	g, wrong, err := c.open(in, units)
	if err != nil {
		return "", err
	}
	if command == "check" && len(wrong) > 0 {
		return "", fmt.Errorf("%s:\n%w", in, wrong)
	}
	c.warn(warnings, in, wrong)
	return do(g, args)
}

type command = func(*ontology.Graph, []string) (string, error)

// commands are those that ask one graph.
func (c CLI) commands() map[string]command {
	return map[string]command{
		"check": c.check, "about": about, "list": list, "find": list, "get": get,
		"breaks": func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Breaks, a) },
		"rests":  func(g *ontology.Graph, a []string) (string, error) { return trace(g, ontology.Rests, a) },
		"slice":  slice, "gaps": gaps, "draw": c.draw, "choices": choices, "route": route,
	}
}

func commandNames(commands map[string]command) []string {
	names := append(make([]string, 0, 6+len(commands)), "words", "compare", "plan", "seen", "tasks", "task")
	for name := range commands {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// seenWorking says how each link stands with what was seen. Without a folder of
// it nothing was seen yet, which is an answer too.
func (c CLI) seenWorking(in string, units []ontology.Unit, args []string, warnings io.Writer) (string, error) {
	from := filepath.Join(filepath.Dir(filepath.Clean(in)), model.SeenDir)
	words, err := flags("seen", args, func(fs *flag.FlagSet) { fs.StringVar(&from, "from", from, "") })
	if err != nil {
		return "", err
	}
	if err := none("seen", words); err != nil {
		return "", err
	}
	g, wrong, err := c.open(in, units)
	if err != nil {
		return "", err
	}
	c.warn(warnings, in, wrong)
	files := ontology.Files{}
	folder, err := os.OpenRoot(c.at(from))
	if errors.Is(err, os.ErrNotExist) {
		return g.SeenText(), nil
	} else if err != nil {
		return "", errQuestion{err}
	}
	defer func() { _ = folder.Close() }()
	entries, err := os.ReadDir(c.at(from))
	if err != nil {
		return "", errQuestion{err}
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		text, err := folder.ReadFile(e.Name())
		if err != nil {
			return "", errQuestion{err}
		}
		files[filepath.Join(from, e.Name())] = string(text)
	}
	seen, bad := ontology.ReadSeen(files)
	c.warn(warnings, from, bad)
	return g.WithSeen(seen).SeenText(), nil
}

func (c CLI) warn(to io.Writer, folder string, wrong ontology.Errors) {
	if len(wrong) > 0 {
		_, _ = fmt.Fprintf(to, "%d things are wrong in %s and left out here: %s context check\n",
			len(wrong), folder, c.Program)
	}
}

func (c CLI) open(folder string, units []ontology.Unit) (*ontology.Graph, ontology.Errors, error) {
	folder = c.at(folder)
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

func (c CLI) check(_ *ontology.Graph, args []string) (string, error) {
	return "Nothing is wrong with its form. What is missing: " + c.Program + " context gaps\n", none("check", args)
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

func choices(g *ontology.Graph, args []string) (string, error) {
	var b strings.Builder
	for _, c := range g.Choices() {
		b.WriteString(c.String())
	}
	if b.Len() == 0 {
		b.WriteString("It has no choices.\n")
	}
	return b.String(), none("choices", args)
}

func route(g *ontology.Graph, args []string) (string, error) {
	account, people := false, model.DefaultClusterPeople
	words, err := flags("route", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&account, "aws", false, "")
		fs.IntVar(&people, "people", people, "")
	})
	if err != nil {
		return "", err
	}
	if len(words) != 1 || !slices.Contains(model.UnitTypes(), words[0]) {
		return "", ask("route of what? Give one of: %s", strings.Join(model.UnitTypes(), ", "))
	}
	if people < 1 {
		return "", ask("route: -people is 1 or more")
	}
	return model.AdviseRoute(words[0], g.Told(), account, people).String(), nil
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

func (c CLI) compare(in string, units []ontology.Unit, args []string, warnings io.Writer) (string, error) {
	if len(args) != 1 {
		return "", ask("compare needs one folder: that of the older context")
	}
	older, wrong, err := c.open(args[0], units)
	if err != nil {
		return "", err
	}
	c.warn(warnings, args[0], wrong)
	newer, wrong, err := c.open(in, units)
	if err != nil {
		return "", err
	}
	c.warn(warnings, in, wrong)
	var b strings.Builder
	for _, c := range newer.Compare(older) {
		b.WriteString(c.String() + "\n")
	}
	if b.Len() == 0 {
		return "No difference.\n", nil
	}
	return b.String(), nil
}

// plan works out what a round's changes would do, as the operator does before
// it takes them. It writes nothing.
func (c CLI) plan(in string, units []ontology.Unit, args []string) (string, error) {
	changes, fresh := "plan/changes.yaml", "plan/context"
	words, err := flags("plan", args, func(fs *flag.FlagSet) {
		fs.StringVar(&changes, "changes", changes, "")
		fs.StringVar(&fresh, "files", fresh, "")
	})
	if err != nil {
		return "", err
	}
	if err := none("plan", words); err != nil {
		return "", err
	}
	now, noContext := contextFiles(c.at(in))
	text, noChanges := os.ReadFile(c.at(changes)) //nolint:gosec // G304: reading the file the agent names is the command's job
	files, noFiles := contextFiles(c.at(fresh))
	// A first round has no context yet, and a round needn't have both others.
	for _, err := range []error{noContext, noChanges, noFiles} {
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", errQuestion{err}
		}
	}
	if noChanges != nil && noFiles != nil {
		return "", ask("there is nothing to plan: neither %s nor %s is there", changes, fresh)
	}
	asked := ontology.Ask{Files: files}
	if asked.Proposals, err = ontology.ParseProposals(changes, string(text)); err != nil {
		return "", err
	}
	if len(units) == 0 {
		units = ontology.UnitsNamedIn(now, files)
	}
	o := ontology.Plan(now, units, asked)
	if len(o.Broken) > 0 {
		return "", errors.New(strings.TrimSuffix(o.String(), "\n"))
	}
	return o.String(), nil
}

// contextFiles are the files of a folder as they stand in context/.
func contextFiles(folder string) (ontology.Files, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	out := ontology.Files{}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		text, err := os.ReadFile(filepath.Join(folder, e.Name())) //nolint:gosec // G304: a file of the folder the agent names
		if err != nil {
			return nil, err
		}
		out["context/"+e.Name()] = string(text)
	}
	return out, nil
}
