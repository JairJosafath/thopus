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
// Package templatelist is a list of templates people share (#816,
// docs/plans/done/share-templates.md): what an entry says and what is refused in
// one, what of it has to be proven again, what a person reads before it is
// installed, and what a project's installed entries say against the list.
// It reaches nothing itself: cmd/thopus and shared-templates fetch.
package templatelist

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Tree are a template's files, as an adapter fetched them.
type Tree = scaffold.Tree

// Public is the list a project reads that names no other.
const Public = "https://raw.githubusercontent.com/JairJosafath/thopus/main/shared-templates/list.yaml"

// None is the setting of a project that reads no list.
const None = "none"

// List is a list.yaml.
type List struct {
	Templates []Template `yaml:"templates"`
}

// Template is one entry: a set of catalog entries in somebody's repository.
type Template struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Repository is its Git repository, and Path the folder there that holds
	// its proof.yaml and catalog.yaml, empty for the root.
	Repository string `yaml:"repository"`
	Path       string `yaml:"path,omitempty"`
	// License is the SPDX id of the template's own files.
	License string `yaml:"license"`
	// Needs is what a project has to have for it, such as an account or a
	// tool that thopus's images lack. An empty list says: nothing.
	Needs []string `yaml:"needs"`
	// Types are the types of app its Framework makes, such as static-site; an
	// empty list says: none, it brings rules or a guide alone.
	Types []string `yaml:"types"`
	// About are words a plan uses for such an app, such as "game". A round
	// takes the template for a part whose text has one of them.
	About []string `yaml:"about,omitempty"`
	// Versions are its versions, the newest last.
	Versions []Version `yaml:"versions"`
	// Withdrawn says why nobody should use any version of it.
	Withdrawn string `yaml:"withdrawn,omitempty"`
}

// Version is one version of a Template.
type Version struct {
	// Ref is a tag or a full commit, never a branch.
	Ref string `yaml:"ref"`
	// Proof is how its proof ended; nil when none ran.
	Proof *Proof `yaml:"proof,omitempty"`
	// Withdrawn says why nobody should use this version.
	Withdrawn string `yaml:"withdrawn,omitempty"`
}

// Proof is what hack/prove said of a version.
type Proof struct {
	Proven bool `yaml:"proven"`
	// Date is the day it ran, as 2026-12-25.
	Date string `yaml:"date"`
	// Commit is what the ref was then. An install takes this commit, so a tag
	// that moves later brings nothing that was not proven.
	Commit string `yaml:"commit"`
	// Release is the thopus release it was proven with.
	Release string `yaml:"release"`
	// Failed are the steps that failed, when it isn't proven.
	Failed []string `yaml:"failed,omitempty"`
}

// Parse reads a list and refuses one that isn't whole, naming every problem.
func Parse(data []byte) (List, error) {
	var list List
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&list); err != nil && !errors.Is(err, io.EOF) {
		return List{}, fmt.Errorf("the list of templates: %w", err)
	}
	var problems []string
	names := map[string]bool{}
	for i, t := range list.Templates {
		at := t.Name
		if at == "" {
			at = fmt.Sprintf("template %d", i+1)
		}
		if names[t.Name] {
			problems = append(problems, at+": the list has it twice")
		}
		names[t.Name] = true
		for _, p := range t.problems() {
			problems = append(problems, at+": "+p)
		}
	}
	if len(problems) > 0 {
		return List{}, fmt.Errorf("the list of templates: %s", strings.Join(problems, "; "))
	}
	return list, nil
}

var (
	fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)
	refName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/+-]{0,254}$`)
	spdxID     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]*( (AND|OR|WITH) [A-Za-z0-9][A-Za-z0-9.+-]*)*$`)
)

func (t Template) problems() []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if reason := model.CheckDNSLabel(t.Name); reason != "" {
		add("%s", reason)
	}
	if strings.TrimSpace(t.Description) == "" {
		add("description says nothing")
	}
	if u, err := url.Parse(t.Repository); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		// The address isn't quoted: it may hold a credential.
		add("repository is not the plain http(s) address of a Git repository")
	}
	if t.Path != "" && (!fs.ValidPath(t.Path) || t.Path == "." || strings.Contains(t.Path, `\`)) {
		add("path %q is not a folder in the repository", t.Path)
	}
	if !spdxID.MatchString(t.License) {
		add("license %q is not an SPDX id, such as Apache-2.0", t.License)
	}
	if t.Needs == nil {
		add("needs is missing; write needs: [] when it needs nothing more than thopus")
	}
	if t.Types == nil {
		add("types is missing; write types: [] when it makes no app")
	}
	for _, u := range t.Types {
		if !slices.Contains(model.UnitTypes(), u) {
			add("type %q is not one of %s", u, strings.Join(model.UnitTypes(), ", "))
		}
	}
	if len(t.Types) > 0 && len(t.About) == 0 {
		add("about is missing: the words a plan uses for such an app, such as [game]")
	}
	for _, a := range t.About {
		if len(tokens(a)) == 0 {
			add("about has %q, which is no word", a)
		}
	}
	if len(t.Versions) == 0 {
		add("versions lists none")
	}
	refs := map[string]bool{}
	for _, v := range t.Versions {
		if refs[v.Ref] {
			add("%s is there twice", v.Ref)
		}
		refs[v.Ref] = true
		for _, p := range v.problems() {
			add("%q: %s", v.Ref, p)
		}
	}
	return out
}

func (v Version) problems() []string {
	var out []string
	if !refName.MatchString(v.Ref) || strings.HasPrefix(v.Ref, "refs/") {
		out = append(out, "ref is not a tag or a full commit")
	}
	p := v.Proof
	if p == nil {
		return out
	}
	if _, err := time.Parse(time.DateOnly, p.Date); err != nil {
		out = append(out, fmt.Sprintf("proof.date %q is not a day, such as 2026-12-25", p.Date))
	}
	if !fullCommit.MatchString(p.Commit) {
		out = append(out, "proof.commit is not a full commit")
	} else if fullCommit.MatchString(v.Ref) && v.Ref != p.Commit {
		out = append(out, "proof.commit is another commit than ref")
	}
	if p.Release == "" {
		out = append(out, "proof.release is missing")
	}
	if p.Proven == (len(p.Failed) > 0) {
		out = append(out, "proof.failed names what failed, and only when proven is false")
	}
	return out
}

// Pick finds what names: a template's newest usable version, or, as
// name@ref, that version. The error says why nothing can be installed.
func (l List) Pick(what string) (Template, Version, error) {
	name, ref, pinned := strings.Cut(what, "@")
	i := slices.IndexFunc(l.Templates, func(t Template) bool { return t.Name == name })
	if i < 0 {
		return Template{}, Version{}, fmt.Errorf("the list has no template %q", name)
	}
	t := l.Templates[i]
	if t.Withdrawn != "" {
		return t, Version{}, fmt.Errorf("%s is withdrawn: %s", name, Printable(t.Withdrawn))
	}
	if pinned {
		v, ok := t.version(ref)
		if !ok {
			return t, Version{}, fmt.Errorf("%s has no version %q", name, ref)
		}
		return t, v, v.unusable()
	}
	var err error
	for _, v := range slices.Backward(t.Versions) {
		why := v.unusable()
		if why == nil {
			return t, v, nil
		}
		err = errors.Join(err, why)
	}
	return t, Version{}, fmt.Errorf("%s has no version to install: %w", name, err)
}

func (t Template) version(ref string) (Version, bool) {
	i := slices.IndexFunc(t.Versions, func(v Version) bool { return v.Ref == ref })
	if i < 0 {
		return Version{}, false
	}
	return t.Versions[i], true
}

// unusable says why the version can't be installed, or nil.
func (v Version) unusable() error {
	switch {
	case v.Withdrawn != "":
		return fmt.Errorf("%s is withdrawn: %s", v.Ref, Printable(v.Withdrawn))
	case v.Proof == nil:
		return fmt.Errorf("%s has no proof", v.Ref)
	case !v.Proof.Proven:
		return fmt.Errorf("the proof of %s failed: %s", v.Ref, Printable(strings.Join(v.Proof.Failed, ", ")))
	}
	return nil
}

// Result is the version's proof in a few words, for a table.
func (v Version) Result() string {
	switch {
	case v.Withdrawn != "":
		return "WITHDRAWN: " + Printable(v.Withdrawn)
	case v.Proof == nil:
		return "no proof"
	case !v.Proof.Proven:
		return "FAILED: " + Printable(strings.Join(v.Proof.Failed, ", "))
	}
	return "proven"
}

// Choice is one version of one template.
type Choice struct {
	Template Template
	Version  Version
}

// ToProve are the versions of next that need a proof run: every one that
// base doesn't have as it is, or, without a base, every one that isn't
// withdrawn. A version that left the list is an error: the projects that use
// it would never hear why, so it is marked withdrawn instead.
func ToProve(base *List, next List) ([]Choice, error) {
	var out []Choice
	for _, t := range next.Templates {
		for _, v := range t.Versions {
			if t.Withdrawn != "" || v.Withdrawn != "" || base != nil && base.has(t, v) {
				continue
			}
			out = append(out, Choice{t, v})
		}
	}
	if base == nil {
		return out, nil
	}
	var gone []string
	for _, t := range base.Templates {
		i := slices.IndexFunc(next.Templates, func(n Template) bool { return n.Name == t.Name })
		for _, v := range t.Versions {
			if i >= 0 {
				if _, ok := next.Templates[i].version(v.Ref); ok {
					continue
				}
			}
			gone = append(gone, t.Name+"@"+v.Ref)
		}
	}
	if len(gone) > 0 {
		return nil, fmt.Errorf("%s left the list: mark it withdrawn, with the reason, so that projects that use it "+
			"can see that", strings.Join(gone, ", "))
	}
	return out, nil
}

// has reports whether the list has version v of t, with the same source and
// the same proof. A version that was withdrawn has no standing proof.
func (l List) has(t Template, v Version) bool {
	return slices.ContainsFunc(l.Templates, func(o Template) bool {
		if o.Name != t.Name || o.Repository != t.Repository || o.Path != t.Path || o.Withdrawn != "" {
			return false
		}
		was, ok := o.version(v.Ref)
		return ok && was.Withdrawn == "" && was.Proof != nil && v.Proof != nil &&
			was.Proof.Proven == v.Proof.Proven && was.Proof.Commit == v.Proof.Commit && was.Proof.Date == v.Proof.Date &&
			was.Proof.Release == v.Proof.Release && slices.Equal(was.Proof.Failed, v.Proof.Failed)
	})
}
