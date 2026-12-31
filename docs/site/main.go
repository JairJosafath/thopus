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

// The docs site of thopus: every published version's guides, as a website.
// README.md beside this file says how to use it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/commands"
	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/crds"
	"github.com/JairJosafath/thopus/docs/site/internal/drawings"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/index"
	"github.com/JairJosafath/thopus/docs/site/internal/kubernetes"
	"github.com/JairJosafath/thopus/docs/site/internal/logo"
	"github.com/JairJosafath/thopus/docs/site/internal/manifests"
	"github.com/JairJosafath/thopus/docs/site/internal/noform"
	notes "github.com/JairJosafath/thopus/docs/site/internal/releases"
	"github.com/JairJosafath/thopus/docs/site/internal/repo"
	"github.com/JairJosafath/thopus/docs/site/internal/settings"
	"github.com/JairJosafath/thopus/docs/site/internal/shape"
	"github.com/JairJosafath/thopus/docs/site/internal/site"
	"github.com/JairJosafath/thopus/docs/site/internal/templates"
	"github.com/JairJosafath/thopus/docs/site/internal/values"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

// generators make the pages that nobody writes by hand. A navigation file
// gives each one its place.
var generators = []generate.Generator{
	crds.Generator{}, crds.Limits{}, values.Generator{}, templates.Generator{}, notes.Generator{},
}

// checks look at every page of next.
var checks = []generate.Check{manifests.Check}

const usage = `The docs site of thopus.

  go run . serve    preview this checkout's docs, built again after an edit
  go run . check    build this checkout's docs, and fail on a broken link,
                    a bad anchor, raw HTML, a diagram without a title, a
                    manifest that no schema takes, a guide without a place
                    a page without the parts that each one has, a drawing
                    that is not what its source says, or kubectl or "no form"
                    on a page for users. It prints warnings too, and passes with them
  go run . build    build every published version, next and the root's files
  go run . draw     draw docs/drawings/NAME.yaml, or all of them, and fail on
                    a bad drawing. It needs Node
  go run . commands write docs/reference/commands from what each command
                    prints for -h
  go run . index    write docs/README.md, the list of the guides, from nav/
  go run . logo     write every file with thopus's logo from
                    docs/images/logo/logo.yaml

go run . COMMAND -h lists a command's flags.
`

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal("docs/site: ", err)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("no command given\n\n%s", usage)
	}
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		return errors.New("built without file names; run it with go run")
	}
	dir := filepath.Dir(self)
	o := site.Options{Repo: filepath.Join(dir, "..", ".."), Dir: dir,
		Generators: generators, Checks: checks, Shape: shapes(dir, filepath.Join(dir, "..", "..")), Log: os.Stderr}

	flags := flag.NewFlagSet(args[0], flag.ExitOnError)
	switch args[0] {
	case "serve":
		addr := flags.String("addr", "localhost:1313", "the address to listen on")
		_ = flags.Parse(args[1:])
		return serve(o, *addr)
	case "check":
		_ = flags.Parse(args[1:])
		return check(o)
	case "draw":
		_ = flags.Parse(args[1:])
		return draw(dir, o.Repo, flags.Args())
	case "commands":
		_ = flags.Parse(args[1:])
		return commands.Write(o.Repo)
	case "index":
		_ = flags.Parse(args[1:])
		return index.Write(o.Repo)
	case "logo":
		_ = flags.Parse(args[1:])
		return logo.Write(o.Repo)
	case "build":
		flags.StringVar(&o.Out, "out", "public", "the folder to write; an earlier build in it is replaced")
		flags.StringVar(&o.BaseURL, "base-url", "http://localhost:1313/thopus/", "the address of the site's root")
		only := flags.String("only", "",
			"the versions to build, by folder and with commas: next, latest, v0.33 (default: all)")
		releases := flags.String("releases", "",
			"a file with the tags of the published releases, one a line and at least one;\n"+
				"- reads them from standard input\n"+
				"(default: every tag vX.Y.Z of the clone)")
		_ = flags.Parse(args[1:])
		if *only != "" {
			o.Only = strings.Split(*only, ",")
		}
		var err error
		if o.Releases, err = readReleases(*releases, o.Repo); err != nil {
			return err
		}
		return site.Build(o)
	case "help", "-h", "-help", "--help":
		fmt.Print(usage)
		return nil
	}
	return fmt.Errorf("no command %q\n\n%s", args[0], usage)
}

// shapes looks at the pages, at the drawings on them, at what takes Kubernetes
// and at what the UI is said to lack: last, because the check prints many warnings about length.
func shapes(dir, repository string) func([]*content.Page) []content.Problem {
	return func(pages []*content.Page) []content.Problem {
		problems, err := drawings.Check(repository)
		if err != nil {
			problems = append(problems, content.Problem{Where: drawings.Dir, What: err.Error()})
		}
		problems = append(shape.Check(pages), problems...)
		s, err := settings.Read(filepath.Join(dir, "site.yaml"))
		if err != nil {
			return append(problems, content.Problem{Where: kubernetes.File, What: err.Error()})
		}
		problems = append(problems, kubernetes.Check(pages, s.Kubernetes)...)
		return append(problems, noform.Check(pages, s.NoForm)...)
	}
}

// draw runs the drawing kit. The first time, and after a change of its
// packages, it installs them and the browser that they draw with.
func draw(dir, repository string, names []string) error {
	run := func(name string, args ...string) error {
		cmd := exec.Command(name, args...) //nolint:gosec // npm and node, with the author's own words
		cmd.Dir, cmd.Stdout, cmd.Stderr = filepath.Join(dir, "browser"), os.Stdout, os.Stderr
		err := cmd.Run()
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("drawing needs Node 22 or newer: %w", err)
		}
		return err
	}
	locked, err := os.Stat(filepath.Join(dir, "browser", "package-lock.json"))
	if err != nil {
		return err
	}
	// npm writes this file last.
	installed, err := os.Stat(filepath.Join(dir, "browser", "node_modules", ".package-lock.json"))
	if err != nil || installed.ModTime().Before(locked.ModTime()) {
		if err := run("npm", "ci", "--no-audit", "--no-fund"); err != nil {
			return err
		}
		// Either names a browser that is there already.
		if os.Getenv("CHROMIUM") == "" && os.Getenv("PLAYWRIGHT_BROWSERS_PATH") == "" {
			if err := run("npx", "playwright", "install", "chromium-headless-shell"); err != nil {
				return err
			}
		}
	}
	return run("node", append([]string{drawings.Script(repository)}, names...)...)
}

// readReleases reads the tags of the published releases. A tag alone may be
// that of a release that failed, so the publishing workflow says which count.
// A list without any is that of a command that failed, and would take every
// version off the site.
func readReleases(file, repository string) ([]string, error) {
	var b []byte
	var err error
	switch file {
	case "":
		return repo.Tags(repository)
	case "-":
		b, err = io.ReadAll(os.Stdin)
	default:
		b, err = os.ReadFile(file) //nolint:gosec // the file the caller names
	}
	if err != nil {
		return nil, err
	}
	tags := strings.Fields(string(b))
	if !slices.ContainsFunc(tags, versions.IsRelease) {
		return nil, errors.New("-releases names no release (vX.Y.Z)")
	}
	return tags, nil
}

func check(o site.Options) error {
	out, err := os.MkdirTemp("", "docs-check-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(out) }()
	o.Warnings = true
	o.Out, o.BaseURL, o.Only = out, "http://localhost/thopus/", []string{versions.Next}
	return site.Build(o)
}
