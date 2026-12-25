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

package templatelist

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// DraftEntries are the two catalog entries a drafted template brings, in the
// form its catalog.yaml shares with a listed one: the Framework the plan lacks
// and a Standard for it. src says where the template is kept; its path is the
// folder a draft's folders are in, "" for the root.
func DraftEntries(d scaffold.Draft, need model.TemplateNeed, src factoryv1beta1.TemplateSource, namespace string) (
	framework, standard Entry, err error) {
	entries, err := readEntries(d.Spec, d.Files(), func(folder string) factoryv1beta1.TemplateSource {
		return factoryv1beta1.TemplateSource{URL: src.URL, Ref: src.Ref, Path: path.Join(src.Path, folder)}
	})
	if err != nil {
		return Entry{}, Entry{}, err
	}
	fail := func(format string, args ...any) (Entry, Entry, error) {
		return Entry{}, Entry{}, fmt.Errorf(CatalogFile+": "+format, args...)
	}
	for _, e := range entries {
		e.Object.SetNamespace(namespace)
		if e.guides != "" {
			e.Object.SetAnnotations(map[string]string{factoryv1beta1.AnnotationGuidesAccepted: e.guides})
		}
		switch e.Kind {
		case model.SideFramework:
			framework = e
		case model.SideStandard:
			standard = e
		}
	}
	if len(entries) != 2 || framework.Object == nil || standard.Object == nil {
		return fail("a draft brings one Framework and one Standard")
	}
	part, _ := need.Part()
	f, s := framework.Object.(*factoryv1beta1.Framework), standard.Object.(*factoryv1beta1.Standard)
	switch {
	case f.Name != need.Template.Name:
		return fail("the Framework is %s, and the plan needs %s", f.Name, need.Template.Name)
	case !slices.Contains(f.Spec.SupportedTypes, factoryv1beta1.UnitType(part.Type)):
		return fail("Framework %s doesn't support the type %s", f.Name, part.Type)
	case !slices.Contains(s.Spec.SupportedTypes, factoryv1beta1.UnitType(part.Type)):
		return fail("Standard %s doesn't support the type %s", s.Name, part.Type)
	case !slices.Equal(s.Spec.SupportedFrameworks, []string{f.Name}):
		return fail("Standard %s is for the Framework %s alone: name it, and no other, under supportedFrameworks", s.Name, f.Name)
	}
	return framework, standard, nil
}

// ListedDraft is a listed template, as tree has it at its proven commit, in the
// form of a draft: what its proof renders and nothing beside it. framework is
// the name of the Framework it brings.
func ListedDraft(tree Tree) (draft scaffold.Draft, framework string, err error) {
	spec, err := scaffold.ParseProofSpec(tree[scaffold.ProofFile].Data)
	if err != nil {
		return scaffold.Draft{}, "", err
	}
	files := Tree{}
	for p, f := range tree {
		top, _, nested := strings.Cut(p, "/")
		if p == scaffold.ProofFile || p == CatalogFile || p == spec.Prepare ||
			nested && slices.ContainsFunc(spec.Layers, func(l scaffold.ProofLayer) bool { return l.Template == top }) {
			files[p] = f
		}
	}
	if draft, err = scaffold.ReadDraft(files); err != nil {
		return scaffold.Draft{}, "", err
	}
	entries, err := readEntries(spec, files, func(folder string) factoryv1beta1.TemplateSource {
		return factoryv1beta1.TemplateSource{Path: folder}
	})
	if err != nil {
		return scaffold.Draft{}, "", err
	}
	for _, e := range entries {
		if e.Kind == model.SideFramework {
			return draft, e.Object.GetName(), nil
		}
	}
	return scaffold.Draft{}, "", errors.New(CatalogFile + " brings no Framework")
}

// DraftOffer is an accepted draft as an entry for the project's list: its
// Framework says what it is. folder is where a person finds it, and ref its tag.
func DraftOffer(framework Entry, folder, ref, list string) (Offer, error) {
	f, ok := framework.Object.(*factoryv1beta1.Framework)
	if !ok {
		return Offer{}, fmt.Errorf("%s is no Framework", framework.Name())
	}
	o := Offer{Name: f.Name, Description: cmp.Or(f.Spec.Description, f.Spec.DisplayName, f.Name), Folder: folder,
		About: []string{f.Name}, Ref: ref, List: list}
	for _, t := range f.Spec.SupportedTypes {
		o.Types = append(o.Types, string(t))
	}
	return o, nil
}

// Origin says which entry of which list a proven draft is, when no agent
// drafted it.
type Origin struct {
	// Template is its name and version on List.
	Template, List string
	// Repository, Path and Commit are where its files are from.
	Repository, Path, Commit string
}

// DraftReview is all a person has to read of a proven draft before a yes: where
// it is from, what the catalog says of it, every line agents will follow, and
// what the proof can't show. The rest of the files are beside it. from is nil for
// one that an agent of the project drafted.
func DraftReview(d scaffold.Draft, entries []Entry, checks []scaffold.PersonCheck, from *Origin) (string, error) {
	var b strings.Builder
	author := "The agent"
	if from == nil {
		fmt.Fprintf(&b, "A template that an agent drafted, %s\n\n", d.Digest())
	} else {
		author = "Its author"
		fmt.Fprintf(&b, "The shared template %s, %s\n\n"+
			"No agent of this project wrote it. It is from the list %s:\n"+
			"commit %s of %s, folder %q.\n"+
			"The list says it is proven, and it was proven again here.\n\n",
			Printable(from.Template), d.Digest(), Printable(from.List), from.Commit, Printable(from.Repository), Printable(from.Path))
	}
	fmt.Fprintf(&b, "Its proof holds: it renders, builds, passes its own check, and fails it for %d planted mistakes. Each command's\n"+
		"output is in proof/. %s wrote the check and the mistakes too: look whether they test what matters.\n\n"+
		"Other agents will follow the texts below, so read them as you would read a stranger's instructions.\n\n",
		len(d.Spec.Mistakes), author)
	for _, e := range entries {
		r, err := Compare(e, nil, nil)
		if err != nil {
			return "", err
		}
		b.WriteString(r.String() + "\n")
	}
	b.WriteString("== What no command could show, for you to check\n\n")
	for _, c := range checks {
		fmt.Fprintf(&b, "- %s: %s\n", Printable(c.Needs), Printable(c.What))
	}
	return b.String(), nil
}
