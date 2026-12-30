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

package model

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Adopting a repository the factory never scaffolded starts with reading it
// (docs/plans/done/adopt-existing.md, step 3; #96). DetectRepository says, from a
// repository's file list and the few files it asks for, what the repository
// is and how it is checked; AdoptionProposal writes that as the model a
// person applies. The detector guesses nothing it can't read: what it can't
// tell is a note, and the proposal says where a person must look.

// Languages the detector tells, by the file at the repository's root that
// names each.
const (
	LanguageGo         = "Go"
	LanguageRust       = "Rust"
	LanguageTypeScript = "TypeScript"
	LanguageJavaScript = "JavaScript"
	LanguagePython     = "Python"
)

// Files the detector reads.
const (
	adoptMakefile    = "Makefile"
	adoptGoMod       = "go.mod"
	adoptCargo       = "Cargo.toml"
	adoptPackageJSON = "package.json"
	adoptPyproject   = "pyproject.toml"
	adoptDockerfile  = "Dockerfile"
)

// maxAdoptContexts is how many check contexts a Unit names at most, as
// its CRD says.
const maxAdoptContexts = 8

// RepoFinding is what DetectRepository found in a repository.
type RepoFinding struct {
	// Language is the repository's language, one of the Language constants;
	// empty when no file at its root names one.
	Language string
	// Type is the Unit type the repository looks like (service, cli,
	// static-site); empty when nothing says.
	Type string
	// CheckCommand is the command that checks the repository; empty when
	// its Makefile has a check target, which is the factory's default.
	// NoCheck means none was found at all.
	CheckCommand string
	NoCheck      bool
	// CheckContexts are the status checks its workflows report on a pull
	// request, as patterns a Unit's checkContexts takes; empty when it
	// has no workflow that runs on one.
	CheckContexts []string
	// Notes say what the detector could not tell, and what a person should
	// look at before applying the proposal.
	Notes []string
}

// AdoptionReads returns the files among paths, a repository's files, that
// DetectRepository reads: its build files at the root and its workflows.
func AdoptionReads(paths []string) []string {
	root := []string{adoptMakefile, adoptGoMod, adoptCargo, adoptPackageJSON, adoptPyproject}
	var out []string
	for _, p := range paths {
		if slices.Contains(root, p) || adoptWorkflow(p) != "" {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// adoptWorkflow returns the workflow directory p is a workflow file of, or
// "" when it is none.
func adoptWorkflow(p string) string {
	for _, dir := range WorkflowDirs() {
		if rest, ok := strings.CutPrefix(p, dir); ok && !strings.Contains(rest, "/") &&
			(strings.HasSuffix(rest, ".yml") || strings.HasSuffix(rest, ".yaml")) {
			return dir
		}
	}
	return ""
}

// makeCheckTarget matches a Makefile's check target.
var makeCheckTarget = regexp.MustCompile(`(?m)^check\s*:`)

// AdoptionHosts are the Git hosts whose workflows and names for a check the
// detector knows, sorted: those whose CI system reads each workflow file of a
// folder. The first is the host the chart brings, whose names a proposal has
// when nobody told the host.
func AdoptionHosts() []string {
	return slices.DeleteFunc(Hosts(), func(host string) bool {
		ci, err := HostCI(host)
		return err != nil || ci.Entry != ""
	})
}

// githubRemote matches a Git remote on github.com: a URL of any scheme, or
// Git's short form of ssh, git@github.com:owner/repository.
var githubRemote = regexp.MustCompile(`(?i)^([a-z+]+://([^/@]*@)?github\.com(:\d+)?/|([^/@:]+@)?github\.com:)`)

// AdoptionHost says which Git host the factory will find a repository on:
// the one its GitProvider is named after, since a clone's origin may be where
// the repository comes from, or else GitHub when remote, its origin, is
// there. "" when neither tells, or the GitProvider is named after a host the
// detector doesn't know.
func AdoptionHost(provider, remote string) string {
	switch {
	case slices.Contains(AdoptionHosts(), provider):
		return provider
	case slices.Contains(Hosts(), provider):
		return ""
	case githubRemote.MatchString(remote):
		return ProviderGitHub
	}
	return ""
}

// DetectRepository reads a repository: host is the Git host it is on, one of
// AdoptionHosts or "" when nobody told, paths are all its files, and read the
// contents of those AdoptionReads named.
func DetectRepository(host string, paths []string, read map[string]string) RepoFinding {
	has := func(p string) bool { return slices.Contains(paths, p) }
	under := func(dir string) bool {
		return slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, dir) })
	}
	var f RepoFinding
	var also []string
	for _, lang := range []struct{ file, name string }{{adoptGoMod, LanguageGo}, {adoptCargo, LanguageRust},
		{adoptPackageJSON, LanguageJavaScript}, {adoptPyproject, LanguagePython}, {"setup.py", LanguagePython},
		{"requirements.txt", LanguagePython}} {
		name := lang.name
		if !has(lang.file) {
			continue
		}
		if name == LanguageJavaScript && has("tsconfig.json") {
			name = LanguageTypeScript
		}
		switch {
		case f.Language == "":
			f.Language = name
		case name != f.Language && !slices.Contains(also, name):
			also = append(also, name)
		}
	}
	if f.Language == "" {
		f.Notes = append(f.Notes, "No go.mod, Cargo.toml, package.json or pyproject.toml at the root: the "+
			"language is not told, and nothing depends on it.")
	}
	if len(also) > 0 {
		f.Notes = append(f.Notes, fmt.Sprintf("It also has %s at its root; the check below is %s's.",
			joinAnd(also), f.Language))
	}

	f.Type = adoptType(f.Language, has, under, read)
	if f.Type == "" {
		f.Notes = append(f.Notes, "Nothing says what kind of application this is (no Dockerfile, no command it "+
			"installs): the proposal says service; change spec.type to what it is.")
	}

	switch {
	case makeCheckTarget.MatchString(read[adoptMakefile]):
		// make check, the factory's default: nothing to name.
	default:
		f.CheckCommand = adoptCheck(f.Language, has, under, read)
		if f.CheckCommand == "" {
			f.NoCheck = true
			f.Notes = append(f.Notes, "No check was found (no Makefile with a check target, and no test command "+
				"the language's files name): name the command that checks a change in spec.checkCommand.")
		}
	}

	contexts, notes := adoptContexts(host, paths, read)
	f.CheckContexts = contexts
	f.Notes = append(f.Notes, notes...)
	return f
}

// AdoptionFallbackType is the type of a Unit that adopts a repository which
// doesn't say what kind of application it is, or which may not be read yet.
const AdoptionFallbackType = TypeService

// adoptType says what kind of application the repository looks like.
func adoptType(language string, has func(string) bool, under func(string) bool, read map[string]string) string {
	docker := has(adoptDockerfile)
	switch language {
	case LanguageGo:
		if has("main.go") || under("cmd/") {
			return serviceOr(docker, TypeCLI)
		}
	case LanguageRust:
		if has("src/main.rs") || under("src/bin/") {
			return serviceOr(docker, TypeCLI)
		}
	case LanguageJavaScript, LanguageTypeScript:
		pkg := read[adoptPackageJSON]
		switch {
		case docker:
			return TypeService
		case strings.Contains(pkg, `"bin"`):
			return TypeCLI
		case strings.Contains(pkg, `"vite"`) || strings.Contains(pkg, `"react-scripts"`) ||
			strings.Contains(pkg, `"astro"`):
			return TypeStaticSite
		}
	case LanguagePython:
		py := read[adoptPyproject]
		switch {
		case docker:
			return TypeService
		case strings.Contains(py, "[project.scripts]"):
			return TypeCLI
		}
	}
	if docker {
		return TypeService
	}
	return ""
}

func serviceOr(docker bool, other string) string {
	if docker {
		return TypeService
	}
	return other
}

// adoptCheck is the check command the language's own files name, for a
// repository whose Makefile has no check target; "" when they name none.
func adoptCheck(language string, has func(string) bool, under func(string) bool, read map[string]string) string {
	switch language {
	case LanguageGo:
		return "go test ./..."
	case LanguageRust:
		return "cargo test"
	case LanguageJavaScript, LanguageTypeScript:
		var pkg struct {
			Scripts map[string]string `yaml:"scripts"`
		}
		// JSON is YAML: one parser for both.
		if yaml.Unmarshal([]byte(read[adoptPackageJSON]), &pkg) == nil && pkg.Scripts["test"] != "" {
			return "npm test"
		}
	case LanguagePython:
		if strings.Contains(read[adoptPyproject], "pytest") || under("tests/") || has("pytest.ini") {
			return "pytest"
		}
	}
	return ""
}

// adoptContexts returns, as patterns, the checks the repository's workflows
// report on a pull request, named as host names them. For a host nobody told
// they are the first of AdoptionHosts', and a note names every host's: a
// Unit's checks must all report, so a proposal can't hold them all.
func adoptContexts(host string, paths []string, read map[string]string) (contexts, notes []string) {
	if ci, err := HostCI(host); err == nil {
		return adoptHostContexts(ci, paths, read)
	}
	var forms, flags []string
	others := false
	for i, h := range AdoptionHosts() {
		ci, err := HostCI(h)
		if err != nil {
			continue
		}
		found, said := adoptHostContexts(ci, paths, read)
		form := fmt.Sprintf("on %s %s", h, quotedPatterns(found))
		if len(found) == 0 {
			form = fmt.Sprintf("on %s none is told", h)
		}
		if i == 0 {
			contexts, notes = found, said
			form += ", as the proposal says"
		} else if len(found) > 0 {
			others = true
		}
		forms, flags = append(forms, form), append(flags, "--host "+h)
	}
	if !others {
		// Only the first host runs these workflows, or none does.
		return contexts, notes
	}
	return contexts, append([]string{fmt.Sprintf("thopus can't tell which Git host the repository is on, and each "+
		"names checks its own way: %s. Run this again with %s.", strings.Join(forms, "; "),
		strings.Join(flags, " or "))}, notes...)
}

// quotedPatterns writes patterns as a Unit's checkContexts would list them.
func quotedPatterns(patterns []string) string {
	out := make([]string, len(patterns))
	for i, p := range patterns {
		out[i] = fmt.Sprintf("%q", p)
	}
	return strings.Join(out, ", ")
}

// adoptJobContext is the pattern of the check that ci reports for a job, on
// every event and for every matrix entry: "<workflow> / <job>*", or "<job>*"
// when its contexts have no workflow. "" when the job's name has nothing
// fixed to match.
func adoptJobContext(ci CI, workflow, id, name string) string {
	fixed, _, filledIn := strings.Cut(name, "${{")
	switch {
	case ci.WorkflowInContext && (name == "" || filledIn):
		return workflow + " / " + id + "*"
	case ci.WorkflowInContext:
		return workflow + " / " + name + "*"
	case name == "":
		return id + "*"
	case fixed == "":
		return ""
	}
	// The host fills the expression in, and the id is nowhere in the check.
	return fixed + "*"
}

// adoptHostContexts reads the workflows ci runs, those of the first folder it
// looks in that has any, and returns the checks the ones that run on a pull
// request report.
func adoptHostContexts(ci CI, paths []string, read map[string]string) (contexts, notes []string) {
	dirs := append([]string{ci.Dir() + "workflows/"}, ci.FallbackPaths...)
	var files []string
	for _, dir := range dirs {
		for _, p := range paths {
			if adoptWorkflow(p) == dir {
				files = append(files, p)
			}
		}
		if len(files) > 0 {
			break
		}
	}
	slices.Sort(files)
	if len(files) == 0 {
		return nil, []string{fmt.Sprintf("It has no workflow under %s: nothing checks a change, and no agent "+
			"works on a repository whose main requires no check. Add one first.",
			strings.Join(dirs, " or "))}
	}
	ran := false
	for _, file := range files {
		var wf struct {
			Name string    `yaml:"name"`
			On   yaml.Node `yaml:"on"`
			Jobs map[string]struct {
				Name string `yaml:"name"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal([]byte(read[file]), &wf); err != nil {
			notes = append(notes, fmt.Sprintf("%s could not be read as YAML: its checks are not in the proposal.", file))
			continue
		}
		if !runsOnPullRequest(&wf.On) {
			continue
		}
		ran = true
		if wf.Name == "" && ci.WorkflowInContext {
			notes = append(notes, fmt.Sprintf("%s has no name, so its checks are called after its file as the Git "+
				"host shows it: they are not in the proposal.", file))
			continue
		}
		ids := make([]string, 0, len(wf.Jobs))
		for id := range wf.Jobs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			context := adoptJobContext(ci, wf.Name, id, wf.Jobs[id].Name)
			switch {
			case context == "":
				notes = append(notes, fmt.Sprintf("The name of %s's job %s is an expression only a run fills in: "+
					"its checks are not in the proposal.", file, id))
			case !slices.Contains(contexts, context):
				contexts = append(contexts, context)
			}
		}
	}
	if !ran {
		notes = append(notes, fmt.Sprintf("None of the workflows under %s runs on a pull request: nothing checks "+
			"a change before it merges. Add \"pull_request\" to the one that tests.", path.Dir(files[0])+"/"))
	}
	if len(contexts) > maxAdoptContexts {
		notes = append(notes, fmt.Sprintf("Its workflows report %d checks on a pull request and a Unit names "+
			"at most %d: the proposal has the first %d; keep the ones a change must pass.", len(contexts),
			maxAdoptContexts, maxAdoptContexts))
		contexts = contexts[:maxAdoptContexts]
	}
	return contexts, notes
}

// runsOnPullRequest reports whether a workflow's "on" names pull_request: as
// a word, in a list, or as a key.
func runsOnPullRequest(on *yaml.Node) bool {
	const event = "pull_request"
	switch on.Kind {
	case yaml.ScalarNode:
		return on.Value == event
	case yaml.SequenceNode:
		return slices.ContainsFunc(on.Content, func(n *yaml.Node) bool { return n.Value == event })
	case yaml.MappingNode:
		for i := 0; i+1 < len(on.Content); i += 2 {
			if on.Content[i].Value == event {
				return true
			}
		}
	}
	return false
}

// AdoptionInput is what a person says of the repository they bring.
type AdoptionInput struct {
	// Project is the project's namespace, Problem the Problem the Unit is
	// part of and Unit the Unit's name, which is the repository's.
	Project, Problem, Unit string
	// GitProvider names the project's GitProvider.
	GitProvider string
}

// AdoptionProposal writes what DetectRepository found as the model a person
// applies: manifests, a hand-written Problem, the Unit adopting the
// repository and its Crew, as YAML; and identity, the .thopus.yaml to commit
// to the repository's main first, which is how its owner says the project
// may work there. The finding's notes are comments at the top.
func AdoptionProposal(in AdoptionInput, f RepoFinding) (manifests, identity string) {
	typ := f.Type
	if typ == "" {
		typ = AdoptionFallbackType
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s, a repository the factory adopts as it is: nothing is scaffolded or rewritten.\n",
		in.Unit)
	if f.Language != "" {
		fmt.Fprintf(&b, "# Read from the repository: %s.\n", f.Language)
	}
	for _, note := range f.Notes {
		fmt.Fprintf(&b, "# Look at this: %s\n", note)
	}
	fmt.Fprintf(&b, `apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata:
  name: %[1]s
  namespace: %[2]s
spec:
  displayName: %[1]s
---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: %[3]s
  namespace: %[2]s
spec:
  problemRef:
    name: %[1]s
  displayName: %[3]s
  type: %[4]s
  gitProviderRef:
    name: %[5]s
  adopt: true
`, in.Problem, in.Project, in.Unit, typ, in.GitProvider)
	if f.CheckCommand != "" {
		fmt.Fprintf(&b, "  checkCommand: %s\n", f.CheckCommand)
	}
	if len(f.CheckContexts) > 0 {
		b.WriteString("  checkContexts:\n")
		for _, c := range f.CheckContexts {
			fmt.Fprintf(&b, "  - %q\n", c)
		}
	}
	fmt.Fprintf(&b, `---
# Start small: the Crew holds every change for a person. Loosen it rule by
# rule (docs/guides/approvals.md).
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: %[1]s
  namespace: %[2]s
spec:
  unitRef:
    name: %[1]s
  implementer:
    name: implementer
  reviewer:
    name: reviewer
  approval:
  - require: Person
`, in.Unit, in.Project)
	return b.String(), AdoptionIdentity(in, typ)
}

// AdoptionIdentity is the .thopus.yaml with which a repository's people say
// that in's project may work there as in's Unit, of the Unit type typ.
func AdoptionIdentity(in AdoptionInput, typ string) string {
	return fmt.Sprintf("project: %s\nproblem: %s\nunit: %s\ntype: %s\nscaffoldedFrom: []\n",
		in.Project, in.Problem, in.Unit, typ)
}

// maxCheckContext is how long a check context a Unit names is at most, as
// its CRD says.
const maxCheckContext = 255

// CheckReads are the paths ProposeChecks reads of a repository whose CI
// system is ci: the folders its workflows are in.
func CheckReads(ci CI) []string {
	if ci.Entry != "" {
		return nil
	}
	return append([]string{ci.Dir() + "workflows/"}, ci.FallbackPaths...)
}

// ProposeChecks returns the check contexts to propose for an adopted
// repository: those its workflows run on a pull request, so requiring one
// blocks no merge for good, and that main's head reports, so main can be
// protected with them. files are CheckReads' files by path, and reported the
// state of each check of the head. message says what they are, or why there
// are none.
func ProposeChecks(ci CI, files, reported map[string]string) (contexts []string, message string) {
	if ci.Entry != "" {
		return nil, "thopus can't tell this Git host's checks from the repository's files: name them in the " +
			"Unit's spec.checkContexts"
	}
	found, notes := adoptHostContexts(ci, slices.Sorted(maps.Keys(files)), files)
	for _, c := range found {
		if len(c) <= maxCheckContext && len(RequiredChecks([]string{c}, reported)) > 0 {
			contexts = append(contexts, c)
		}
	}
	switch {
	case len(contexts) > 0:
		return contexts, fmt.Sprintf("main reports %s, which also run on a pull request: take them, or the ones "+
			"a change must pass, in the Unit's spec.checkContexts", joinAnd(contexts))
	case len(found) > 0:
		return nil, fmt.Sprintf("Its workflows run %s on a pull request, and main's head reports none of them: "+
			"let them run on a push to main too", joinAnd(found))
	}
	return nil, strings.Join(notes, " ")
}
