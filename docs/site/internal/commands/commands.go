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
// Package commands writes the reference of the commands from what each one
// prints for -h. The pages are committed, in Dir, so that they read on GitHub
// and a build of the site needs no build of the commands; a test fails when
// one no longer says what its command does.
package commands

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/prose"
)

// Dir is where the pages are, from the repository's root.
const Dir = "docs/reference/commands"

type command struct {
	name   string // the page's too
	source string // its package, or its script
	about  string // Markdown above what it prints
	// parts are the ways to call it that print flags, each under a heading:
	// its own flags have none.
	parts []part
	// example is a command with one of a script's variables.
	example string
}

type part struct {
	heading string
	args    []string
	note    string
}

var all = []command{
	{
		name: "thopus", source: "cmd/thopus",
		about: "Runs outside the cluster: an agent on your own machine takes the Tasks of a Crew with it.\n" +
			"[Agents outside the cluster](../../guides/external-agents.md) is the guide.\n\n" +
			"`thopus connect` stores an account of yours for the AI. Without it, `THOPUS_GIT_HOST` and\n" +
			"`THOPUS_OPERATOR` must both be set for the commands that take work. `thopus context`, `thopus check`\n" +
			"and `thopus templates` need neither; [Shared templates](../../guides/shared-templates.md) is the\n" +
			"guide of the last.",
		parts: []part{
			{heading: "Flags", args: []string{"next", "-h"}, note: "The subcommands that take work, `mcp` and `check` take these. The text of a flag names those that use it."},
			{heading: "thopus connect and disconnect", args: []string{"connect", "-h"}},
			{heading: "thopus templates", args: []string{"templates", "-h"}},
		},
	},
	{
		name: "thopus-session", source: "cmd/thopus-session",
		about: "`run` and `start` are for a devcontainer. `adopt` and `report` run wherever you are:\n" +
			"[Adopt a repository](../../guides/adopt.md) and [Control cost](../../operate/cost.md) use them.\n" +
			"`THOPUS_SESSION_ACTOR` and `THOPUS_SESSION_SUMMARY` in the environment are the defaults of\n" +
			"`-actor` and `-summary`.",
		parts: []part{
			{heading: "Flags of run and start", args: []string{"run", "-h"}},
			{heading: "thopus-session adopt", args: []string{"adopt", "-h"}},
			{heading: "thopus-session report", args: []string{"report", "-h"}},
		},
	},
	{
		name: "thopus-env", source: "cmd/thopus-env",
		about: "Runs in an agent's sandbox, which has it on its path, and in the test environment that the run\n" +
			"leased. `run` and `test` are for the agent; the factory itself calls `serve` and `install`. For how\n" +
			"to give a project an environment, see\n[Give agents a browser, a GPU, a Mac or a phone](../../guides/test-environments.md).\n\n" +
			"The environment has what each needs, and the factory sets it:\n\n" +
			"- `run` and `test`: `THOPUS_ENV_<NAME>_URL` and `THOPUS_ENV_<NAME>_TOKEN`, and\n" +
			"  `THOPUS_ENV_<NAME>_CA` for an environment over public HTTPS\n" +
			"- `serve`: `THOPUS_ENV_TOKEN`, the lease's token\n\n" +
			"`run` ends with the exit code of its command, or with 125 when it couldn't run it. A command\n" +
			"line that `thopus-env` doesn't take ends with 2.",
		parts: []part{
			{heading: "Flags of test", args: []string{"test", "<name>", "-h"}, note: "`-type`, `-app` and `-tests` are required."},
			{heading: "Flags of serve", args: []string{"serve", "-h"}},
		},
	},
	{
		name: "operator", source: "cmd",
		about: "The controller manager, which the chart runs. Most of its flags have a\n" +
			"[chart value](../../../dist/chart/values.yaml) that names them; give any other with\n" +
			"[`manager.args`](../../../dist/chart/values.yaml#manager-args). Prefer the value where there is one:\n" +
			"the chart puts some of its own flags after yours, and the last one wins. A list of your own replaces\n" +
			"the default list, so keep `--leader-elect` in it.",
		parts: []part{{heading: "Flags", args: []string{"-h"}}},
	},
	{
		name: "quickstart.sh", source: "hack/quickstart.sh",
		about: "Puts thopus on your machine, in a cluster of its own, and lets it build a first app.\n" +
			"[The quickstart](../../getting-started/quickstart.md) is the guide. On a cluster you have,\n" +
			"[install with Helm](../../getting-started.md) instead. [The script](../../../hack/quickstart.sh)\n" +
			"names the versions that it downloads.",
		example: "THOPUS_UI_PORT=8090 bash quickstart.sh",
	},
}

// Pages runs each command of the repository in dir and returns its page by its
// file's name.
func Pages(dir string) (map[string]string, error) {
	bin, err := os.MkdirTemp("", "docs-commands-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(bin) }()
	pages := map[string]string{}
	for _, c := range all {
		program := filepath.Join(dir, c.source)
		if !strings.HasSuffix(c.source, ".sh") {
			program = filepath.Join(bin, c.name)
			build := exec.Command("go", "build", "-o", program, "./"+c.source) //nolint:gosec // the list above
			build.Dir = dir
			if out, err := build.CombinedOutput(); err != nil {
				return nil, fmt.Errorf("go build ./%s: %w\n%s", c.source, err, out)
			}
		}
		page, err := c.page(program)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", c.name, err)
		}
		pages[strings.TrimSuffix(c.name, ".sh")+".md"] = page
	}
	return pages, nil
}

// Write writes the pages into the repository in dir.
func Write(dir string) error {
	pages, err := Pages(dir)
	if err != nil {
		return err
	}
	to := filepath.Join(dir, Dir)
	if err := os.MkdirAll(to, 0o755); err != nil { //nolint:gosec // documents
		return err
	}
	for name, page := range pages {
		if err := os.WriteFile(filepath.Join(to, name), []byte(page), 0o644); err != nil { //nolint:gosec // a document
			return err
		}
	}
	return nil
}

// Stale names the committed pages that differ from what the commands say now,
// and those that no command has.
func Stale(dir string) ([]string, error) {
	pages, err := Pages(dir)
	if err != nil {
		return nil, err
	}
	var stale []string
	for name, page := range pages {
		b, err := os.ReadFile(filepath.Join(dir, Dir, name)) //nolint:gosec // the list above
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if string(b) != page {
			stale = append(stale, name)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, Dir))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if _, ok := pages[e.Name()]; !ok {
			stale = append(stale, e.Name())
		}
	}
	return stale, nil
}

func (c command) page(program string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->\n\n%s\n", c.name, c.about)
	if len(c.parts) == 0 {
		out, err := run(program, "--help")
		if err != nil {
			return "", err
		}
		b.WriteString(c.script(out))
		return b.String(), nil
	}
	out, err := run(program, "-h")
	if err != nil {
		return "", err
	}
	usage, _ := parse(out)
	if usage != "" {
		fmt.Fprintf(&b, "\n```text\n%s\n```\n", usage)
	}
	b.WriteString("\nA flag takes one dash or two: `-name` and `--name` are the same.\n")
	for _, p := range c.parts {
		out, err := run(program, p.args...)
		if err != nil {
			return "", err
		}
		own, flags := parse(out)
		if len(flags) == 0 {
			return "", fmt.Errorf("%s prints no flags", strings.Join(p.args, " "))
		}
		fmt.Fprintf(&b, "\n## %s\n", p.heading)
		if p.note != "" {
			b.WriteString("\n" + p.note + "\n")
		}
		if own != "" && own != usage {
			fmt.Fprintf(&b, "\n```text\n%s\n```\n", own)
		}
		for _, f := range flags {
			fmt.Fprintf(&b, "\n### `%s`\n\n%s\n", f.name, f.kind())
			if f.usage != "" {
				b.WriteString("\n" + words(f.usage) + "\n")
			}
		}
	}
	return b.String(), nil
}

var (
	// call is a line of a script's help with one of its options, which may take a word.
	call = regexp.MustCompile(`^  (\S+\.sh(?: --?[a-z][\w-]*(?: [a-z]+)?)*) {2,}(\S.*)$`)
	// setting is one with a variable, or with some that go together.
	setting = regexp.MustCompile(`^  ([A-Z][A-Z0-9_]*(?:, [A-Z][A-Z0-9_]*)*) {2,}(\S.*)$`)
	// rest is a line that goes on with the one above it.
	rest = regexp.MustCompile(`^ {6,}(\S.*)$`)
	// otherwise is a default, with or without a colon.
	otherwise = regexp.MustCompile(` \(default:? ([^()]*)\)`)
	// below is what the script's own comment has below it, and a page hasn't.
	below = regexp.MustCompile(`\bat the versions below\b`)
)

// row is a line of one of the page's tables.
type row struct{ name, about string }

// script is the page of a script's help: a table of its options, one of the
// variables it reads, and then the text around them.
func (c command) script(out string) string {
	var text []string
	var options, variables []*row
	var last *row // the one that a line may go on with
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if m := call.FindStringSubmatch(line); m != nil {
			last = &row{prose.Code("bash " + path.Base(m[1])), m[2]}
			options = append(options, last)
		} else if m := setting.FindStringSubmatch(line); m != nil {
			last = &row{"`" + strings.ReplaceAll(m[1], ", ", "`, `") + "`", m[2]}
			variables = append(variables, last)
		} else if m := rest.FindStringSubmatch(line); m != nil && last != nil {
			last.about += " " + m[1]
		} else {
			text, last = append(text, line), nil
		}
	}
	var b strings.Builder
	b.WriteString("\n## Options\n\n| Command | What it does |\n| --- | --- |\n")
	for _, r := range options {
		fmt.Fprintf(&b, "| %s | %s |\n", r.name, words(r.about))
	}
	b.WriteString("\n## Variables\n\nSet one before the command, as in `" + c.example + "`.\n\n| Variable | What it is | Default |\n| --- | --- | --- |\n")
	for _, r := range variables {
		about, preset := r.about, ""
		if m := otherwise.FindStringSubmatch(about); m != nil {
			about, preset = strings.Replace(about, m[0], "", 1), words(m[1])
			if !strings.Contains(m[1], " ") {
				preset = prose.Code(m[1])
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", r.name, words(about), preset)
	}
	prosaic := below.ReplaceAllString(strings.Join(text, "\n"), "at the versions that the script names")
	fmt.Fprintf(&b, "\n## What it does\n\n%s\n", words(prosaic))
	return b.String()
}

// run is what a command prints for help, whatever its exit code: two of them
// take -h for a wrong flag. Its environment is empty, since a variable can be
// a flag's default.
func run(program string, args ...string) (string, error) {
	cmd := exec.Command(program, args...) //nolint:gosec // the list above
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent"}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		return "", err
	}
	if strings.TrimSpace(out.String()) == "" {
		return "", fmt.Errorf("%s prints nothing", strings.Join(args, " "))
	}
	return prose.ForReaders(out.String()), nil
}

type option struct{ name, typ, usage, preset string }

func (f option) kind() string {
	kind := cmp.Or(f.typ, "boolean")
	if f.preset != "" {
		kind += ", default " + prose.Code(f.preset)
	}
	return kind
}

var (
	flagLine  = regexp.MustCompile(`^  (-[\w-]+)(?: (\S+))?(?:\t(.*))?$`)
	flagUsage = regexp.MustCompile(`^    \t(.*)$`)
	preset    = regexp.MustCompile(`(?s)^(.*?)\s*\(default ("(?:[^"\\]|\\.)*"|[^()]*)\)$`)
	release   = regexp.MustCompile(`\brelease \d+\.\d+\.\d+ on\b`)
	// noise is a title over the flags, or what thopus says of a flag alone.
	noise = regexp.MustCompile(`^(?:(?:Usage of .*|Flags):|thopus: unknown command "-h")$`)
)

// parse splits what the flag package printed into the command's own text and
// the flags.
func parse(out string) (string, []option) {
	var text []string
	var flags []option
	for line := range strings.SplitSeq(out, "\n") {
		if m := flagLine.FindStringSubmatch(line); m != nil {
			flags = append(flags, option{name: m[1], typ: m[2], usage: m[3]})
		} else if m := flagUsage.FindStringSubmatch(line); m != nil && len(flags) > 0 {
			f := &flags[len(flags)-1]
			f.usage = strings.TrimSpace(f.usage + "\n" + m[1])
		} else if !noise.MatchString(line) {
			text = append(text, line)
		}
	}
	for i := range flags {
		f := &flags[i]
		if m := preset.FindStringSubmatch(f.usage); m != nil {
			f.usage, f.preset = m[1], strings.Trim(m[2], `"`)
		}
		// The page is of a version, and stays right when the version is raised.
		f.usage = release.ReplaceAllString(f.usage, "the operator's own release on")
	}
	return strings.Trim(strings.Join(text, "\n"), "\n"), flags
}

// words is a flag's text as Markdown, without links: a page's are relative.
func words(usage string) string {
	return (&prose.Writer{Files: os.DirFS(os.DevNull)}).Markdown(usage)
}
