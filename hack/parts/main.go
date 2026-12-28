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

// Command parts says, for each part of a plan, what is installed to build,
// check, test, release and feed it, what is missing, and what would have to
// be made (docs/guides/template-authoring.md):
//
//	go run ./hack/parts ~/src/problem-shop
//
// The argument is a clone of a Problem's repository, where the operator keeps
// the catalog and the planner its plan. -parts FILE reads the parts from a
// YAML list instead of the plan (model.Part).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"text/tabwriter"

	"github.com/JairJosafath/thopus/internal/model"
)

func main() {
	err := run(os.Args[0], os.Args[1:], os.Stdout, os.Stderr)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errFlags):
		os.Exit(2)
	default:
		_, _ = fmt.Fprintln(os.Stderr, "parts:", err)
		os.Exit(1)
	}
}

var errFlags = errors.New("bad flags")

func run(name string, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "usage: %s [flags] WORKSPACE\n", name)
		flags.PrintDefaults()
	}
	list := flags.String("parts", "", "a YAML list of parts to check, in place of the plan's")
	asJSON := flags.Bool("json", false, "write the report as JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errFlags
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return errFlags
	}
	files, err := readWorkspace(flags.Arg(0))
	if err != nil {
		return err
	}
	parts, have, err := read(files, *list)
	if err != nil {
		return err
	}
	reports := model.CheckParts(parts, have)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(reports)
	}
	return write(stdout, reports)
}

func read(files map[string]string, list string) ([]model.Part, model.Installed, error) {
	if list == "" {
		return model.ReadPlanWorkspace(files)
	}
	have, err := model.ReadInstalled(files)
	if err != nil {
		return nil, have, err
	}
	data, err := os.ReadFile(list) //nolint:gosec // the caller's own -parts
	if err != nil {
		return nil, have, err
	}
	parts, err := model.ParseParts(data)
	if err != nil {
		return nil, have, fmt.Errorf("%s: %w", list, err)
	}
	return parts, have, nil
}

// readWorkspace reads the files the check uses, those that are there. A plan
// is an agent's, so a link in it reads nothing outside the workspace.
func readWorkspace(dir string) (map[string]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	files := map[string]string{}
	for _, name := range []string{model.PlanModelFile, model.PlanDomainsFile, model.ProblemFile, model.WorkspaceModelFile,
		model.WorkspaceCatalogFile, model.WorkspaceEnvironmentsFile} {
		data, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files[name] = string(data)
	}
	return files, nil
}

func write(stdout io.Writer, reports []model.PartReport) error {
	missing := 0
	for _, r := range reports {
		_, _ = fmt.Fprintf(stdout, "%s (%s)\n", r.Part, r.Type)
		w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		for _, n := range r.Needs {
			_, _ = fmt.Fprintf(w, "  %s\t%s\t%s\n", n.For, n.Status, n.What)
			if n.Status == model.NeedMissing {
				missing++
				_, _ = fmt.Fprintf(w, "  \t\tto make: %s\n", n.Make)
			}
		}
		if err := w.Flush(); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(stdout, "%d missing\n", missing)
	return err
}
