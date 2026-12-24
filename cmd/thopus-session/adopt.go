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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

const adoptUsage = `thopus-session adopt reads a repository you already have and proposes the model
that has the factory adopt it (docs/plans/done/adopt-existing.md). It applies
nothing and talks to no cluster.

Usage:
  thopus-session adopt --project <namespace> --git-provider <name> [flags] > model.yaml

It prints the model as YAML: a hand-written Problem, the Unit that adopts the
repository with the check command and the CI checks it found, and a Crew that
holds every change for a person. On standard error it says what to do next,
what it could not tell, and the .thopus.yaml to commit to the repository's
main first: that file is how the repository's owner says the project may work
there.

Flags:
`

// adoptFlags are what a person says of the repository they bring.
type adoptFlags struct {
	dir, project, problem, name, gitProvider, host string
	writeIdentity                                  bool
}

// kubeName is a name the API server takes for a Unit: a DNS label.
var kubeName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// adoptMain runs thopus-session adopt with args, and returns its exit code.
func adoptMain(args []string, stdout, stderr io.Writer) int {
	var f adoptFlags
	set := flag.NewFlagSet("adopt", flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&f.dir, "dir", ".", "The repository's clone")
	set.StringVar(&f.project, "project", "", "The project's namespace (required)")
	set.StringVar(&f.gitProvider, "git-provider", "",
		"The project's GitProvider, as kubectl -n <project> get gitproviders names it (required)")
	set.StringVar(&f.name, "name", "", "The Unit's name, which is the repository's (default: the clone's folder)")
	set.StringVar(&f.problem, "problem", "", "The Problem it is part of (default: the project's name)")
	set.StringVar(&f.host, "host", "", "The Git host the factory finds the repository on, which names its CI checks: "+
		strings.Join(model.AdoptionHosts(), " or ")+" (default: what the GitProvider's name or the clone's origin says)")
	set.BoolVar(&f.writeIdentity, "write-identity", false,
		"Write .thopus.yaml into the clone, for you to commit and push to main")
	set.Usage = func() {
		_, _ = io.WriteString(stderr, adoptUsage)
		set.PrintDefaults()
	}
	if err := set.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := adopt(f, stdout, stderr); err != nil {
		_, _ = io.WriteString(stderr, "thopus-session adopt: "+err.Error()+"\n")
		return 1
	}
	return 0
}

// adopt reads the repository at f.dir and prints its proposal: the model on
// stdout, and what to do with it on stderr.
func adopt(f adoptFlags, stdout, stderr io.Writer) error {
	dir, err := filepath.Abs(f.dir)
	if err != nil {
		return err
	}
	if f.name == "" {
		f.name = strings.ToLower(filepath.Base(dir))
	}
	if f.problem == "" {
		f.problem = f.project
	}
	for _, named := range []struct{ flag, value string }{{"--project", f.project},
		{"--git-provider", f.gitProvider}, {"--name", f.name}, {"--problem", f.problem}} {
		switch {
		case named.value == "":
			return fmt.Errorf("%s is required", named.flag)
		case !kubeName.MatchString(named.value):
			return fmt.Errorf("%s %q is no name the cluster takes: lower-case letters, digits and -, at most 63",
				named.flag, named.value)
		}
	}
	if f.host == "" {
		f.host = model.AdoptionHost(f.gitProvider, originOf(dir))
	} else if !slices.Contains(model.AdoptionHosts(), f.host) {
		return fmt.Errorf("--host %q is none adopt knows: %s", f.host, strings.Join(model.AdoptionHosts(), " or "))
	}
	paths, err := repoFiles(dir)
	if err != nil {
		return err
	}
	read := map[string]string{}
	for _, p := range model.AdoptionReads(paths) {
		data, err := os.ReadFile(filepath.Join(dir, p)) //nolint:gosec // a path of the person's own clone
		if err != nil {
			return err
		}
		read[p] = string(data)
	}
	finding := model.DetectRepository(f.host, paths, read)
	manifests, identity := model.AdoptionProposal(model.AdoptionInput{Project: f.project, Problem: f.problem,
		Unit: f.name, GitProvider: f.gitProvider}, finding)
	if _, err := io.WriteString(stdout, manifests); err != nil {
		return err
	}

	var steps strings.Builder
	fmt.Fprintf(&steps, "Read %d files of %s.\n", len(paths), dir)
	if shown := hostNames[f.host]; shown != "" && len(finding.CheckContexts) > 0 {
		fmt.Fprintf(&steps, "The model names the CI checks as %s does; --host names another Git host.\n", shown)
	}
	for _, note := range finding.Notes {
		fmt.Fprintln(&steps, "Look at this:", note)
	}
	fmt.Fprintln(&steps, "\nNext:")
	if f.writeIdentity {
		identityPath := filepath.Join(dir, scaffold.IdentityPath)
		if err := os.WriteFile(identityPath, []byte(identity), 0o644); err != nil { //nolint:gosec // a file of the repository
			return err
		}
		fmt.Fprintf(&steps, "1. Commit %s, which this wrote, and push it to main.\n", scaffold.IdentityPath)
	} else {
		fmt.Fprintf(&steps, "1. Commit this as %s on the repository's main (or run again with --write-identity):\n\n",
			scaffold.IdentityPath)
		for line := range strings.SplitSeq(strings.TrimSuffix(identity, "\n"), "\n") {
			fmt.Fprintln(&steps, "     "+line)
		}
		fmt.Fprintln(&steps)
	}
	fmt.Fprintf(&steps, "2. Have the repository in the organization GitProvider %s names, as %s.\n", f.gitProvider,
		f.name)
	fmt.Fprintln(&steps, "3. Read the model above, change what is wrong, and apply it: kubectl apply -f model.yaml")
	fmt.Fprintf(&steps, "4. kubectl -n %s get unit %s "+
		"-o jsonpath='{.status.conditions[?(@.type==\"Protected\")].message}'\n"+
		"   says whether main reports the checks the model names, or which it reports instead. When it reports\n"+
		"   none, the repository's workflows don't run on this Git host: each job's runs-on must be a label of\n"+
		"   the project's CI runners, which GitProvider %s lists in its spec.ci.\n", f.project, f.name, f.gitProvider)
	_, err = io.WriteString(stderr, steps.String())
	return err
}

// hostNames are the Git hosts --host takes, as a person writes them.
var hostNames = map[string]string{"gitea": "Gitea", model.ProviderGitHub: "GitHub"}

// originOf is the URL of the origin of the clone at dir, or "" when it has
// none or is no clone.
func originOf(dir string) string {
	//nolint:gosec // the person's own clone
	out, err := exec.Command("git", "-C", dir, "config", "--get", "remote.origin.url").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// repoFiles lists the files of the repository at dir, relative to it: the
// ones Git tracks, or every file but Git's own when dir is no clone.
func repoFiles(dir string) ([]string, error) {
	out, err := exec.Command("git", "-C", dir, "ls-files", "-z").Output() //nolint:gosec // the person's own clone
	if err == nil && len(out) > 0 {
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
	}
	var paths []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s has no files: give the repository's clone with --dir", dir)
	}
	return paths, nil
}
