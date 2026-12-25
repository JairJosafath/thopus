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
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Installed is what a project's export says of its templates.
type Installed struct {
	// Project is the project's name, its namespace too.
	Project string
	// List is its setting: an address, a file or None; Public when unset.
	List    string
	Entries []Entry
}

// ReadInstalled reads what kubectl get -o yaml printed of a project: its
// Project and its catalog entries. Anything else is skipped.
func ReadInstalled(data []byte) (Installed, error) {
	docs, err := outside.ReadDocuments(data)
	if err != nil {
		return Installed{}, err
	}
	var out Installed
	for _, doc := range docs {
		var head metav1.TypeMeta
		if err := yaml.Unmarshal(doc, &head); err != nil {
			return Installed{}, err
		}
		if group, _, _ := strings.Cut(head.APIVersion, "/"); group != factoryv1beta1.GroupVersion.Group {
			continue
		}
		if head.Kind == "Project" {
			var p factoryv1beta1.Project
			if err := yaml.Unmarshal(doc, &p); err != nil {
				return Installed{}, fmt.Errorf("the Project: %w", err)
			}
			if out.Project != "" {
				return Installed{}, errors.New("the export has two Projects; export one project's namespace")
			}
			out.Project = p.Name
			out.List = ListOf(&p)
			continue
		}
		obj := newObject(head.Kind)
		if obj == nil {
			continue
		}
		if err := yaml.Unmarshal(doc, obj); err != nil {
			return Installed{}, fmt.Errorf("%s: %w", head.Kind, err)
		}
		out.Entries = append(out.Entries, Entry{Kind: head.Kind, Object: obj})
	}
	if out.Project == "" {
		return Installed{}, errors.New("the export has no Project")
	}
	return out, nil
}

// ListOf is the list a Project reads: an address, a file or None; Public
// when it names none.
func ListOf(p *factoryv1beta1.Project) string {
	return cmp.Or(strings.TrimSpace(p.Annotations[factoryv1beta1.AnnotationTemplateList]), Public)
}

// Find is the installed entry of that kind and name, or nil.
func (i Installed) Find(kind, name string) *Entry {
	at := slices.IndexFunc(i.Entries, func(e Entry) bool { return e.Kind == kind && e.Object.GetName() == name })
	if at < 0 {
		return nil
	}
	return &i.Entries[at]
}

// Source is where the entry's template is; the zero value for a Bundle.
func (e Entry) Source() factoryv1beta1.TemplateSource {
	if src := source(e.Object); src != nil {
		return *src
	}
	return factoryv1beta1.TemplateSource{}
}

// Accepted is the digest of the agent guides a person said yes to, or "".
func (e Entry) Accepted() string {
	return e.Object.GetAnnotations()[factoryv1beta1.AnnotationGuidesAccepted]
}

// AcceptedGuides are the agent guides a person said yes to, from files, the
// installed template at its ref; nil when those are not what the yes was to.
func (e Entry) AcceptedGuides(files Tree) map[string]string {
	layer := scaffold.Layer{Side: e.Kind, Name: e.Object.GetName(), Files: files}
	if scaffold.GuidesDigest(layer) != e.Accepted() {
		return nil
	}
	return scaffold.GuideTexts(layer)
}

// Use is what the list says of one installed entry.
type Use struct {
	// Entry is its kind and name, and From the template and version it is of.
	Entry, From string
	// Says is what a person should know, and Bad that they should act.
	Says string
	Bad  bool
}

// Uses says of each installed entry that came from a list whether its version
// still stands. listURL is the list's own address, as the project names it.
func Uses(installed Installed, list List, listURL string) []Use {
	var out []Use
	for _, e := range installed.Entries {
		annotations := e.Object.GetAnnotations()
		from := annotations[factoryv1beta1.AnnotationSharedTemplate]
		if from == "" {
			continue
		}
		u := Use{Entry: e.Name(), From: from}
		if other := annotations[factoryv1beta1.AnnotationSharedList]; other != listURL {
			u.Says, u.Bad = "came from another list, "+other+": ask that one with -list", true
		} else {
			u.Says, u.Bad = list.says(e, from)
		}
		out = append(out, u)
	}
	return out
}

func (l List) says(e Entry, from string) (string, bool) {
	name, ref, _ := strings.Cut(from, "@")
	i := slices.IndexFunc(l.Templates, func(t Template) bool { return t.Name == name })
	if i < 0 {
		return "is no longer on the list", true
	}
	t := l.Templates[i]
	if t.Withdrawn != "" {
		return "WITHDRAWN: " + Printable(t.Withdrawn), true
	}
	v, ok := t.version(ref)
	if !ok {
		return "is no longer on the list", true
	}
	if why := v.unusable(); why != nil {
		return v.Result(), true
	}
	if src := e.Source(); src.Ref != "" && src.Ref != v.Proof.Commit {
		return "its ref was changed by hand to " + src.Ref + ", which nothing proved", true
	}
	if _, newest, err := l.Pick(name); err == nil && newest.Ref != ref {
		return "proven on " + v.Proof.Date + "; " + newest.Ref + " is newer", false
	}
	return "proven on " + v.Proof.Date, false
}
