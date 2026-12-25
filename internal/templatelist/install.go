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
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"unicode"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// CatalogFile is the file of a shared template that says which catalog
// entries it brings: each one's kind, metadata.name and spec, whose
// template.path names the folder beside it. An install fills in the rest.
const CatalogFile = scaffold.CatalogFile

// Entry is one catalog entry a template brings, as it will be applied.
type Entry struct {
	Kind   string
	Object metav1.Object
	// Guides are the files that agents follow, by where they land in a
	// repository.
	Guides map[string]string
	guides string // their digest; "" without any
}

// Name is the entry as people say it, such as Framework shell-cli.
func (e Entry) Name() string { return e.Kind + " " + e.Object.GetName() }

const kindBundle = "Bundle"

// newObject is an empty object of a kind an install may bring, or nil. A
// shared template brings catalog entries and nothing else of a cluster.
func newObject(kind string) metav1.Object {
	switch kind {
	case model.SideFramework:
		return &factoryv1beta1.Framework{}
	case model.SideStandard:
		return &factoryv1beta1.Standard{}
	case model.SideCompute:
		return &factoryv1beta1.Compute{}
	case model.SideDeployment:
		return &factoryv1beta1.Deployment{}
	case model.SideConnector:
		return &factoryv1beta1.Connector{}
	case model.SideDomain:
		return &factoryv1beta1.Domain{}
	case kindBundle:
		return &factoryv1beta1.Bundle{}
	}
	return nil
}

// source is where the template of a catalog entry is, nil for a Bundle.
func source(obj metav1.Object) *factoryv1beta1.TemplateSource {
	switch o := obj.(type) {
	case *factoryv1beta1.Framework:
		return &o.Spec.Template
	case *factoryv1beta1.Standard:
		return &o.Spec.Template
	case *factoryv1beta1.Compute:
		return &o.Spec.Template
	case *factoryv1beta1.Deployment:
		return &o.Spec.Template
	case *factoryv1beta1.Connector:
		return &o.Spec.Template
	case *factoryv1beta1.Domain:
		return &o.Spec.Template
	}
	return nil
}

// Entries reads what version v of t brings from tree, its folder at the
// proven commit, for the project in namespace. listURL is the list it came
// from.
func Entries(t Template, v Version, tree Tree, namespace, listURL string) ([]Entry, error) {
	if v.Proof == nil {
		return nil, errors.New(v.Ref + " has no proof")
	}
	proof, err := scaffold.ParseProofSpec(tree[scaffold.ProofFile].Data)
	if err != nil {
		return nil, err
	}
	out, err := readEntries(proof, tree, func(folder string) factoryv1beta1.TemplateSource {
		return factoryv1beta1.TemplateSource{URL: t.Repository, Ref: v.Proof.Commit, Path: path.Join(t.Path, folder)}
	})
	if err != nil {
		return nil, err
	}
	for _, e := range out {
		e.Object.SetNamespace(namespace)
		annotations := map[string]string{
			factoryv1beta1.AnnotationSharedTemplate: t.Name + "@" + v.Ref,
			factoryv1beta1.AnnotationSharedList:     listURL,
		}
		if e.guides != "" {
			annotations[factoryv1beta1.AnnotationGuidesAccepted] = e.guides
		}
		e.Object.SetAnnotations(annotations)
	}
	made := frameworkTypes(out)
	for _, u := range t.Types {
		if !slices.Contains(made, u) {
			return nil, fmt.Errorf("the list says %s makes a %s, and no Framework in %s does", t.Name, u, CatalogFile)
		}
	}
	return out, nil
}

// readEntries reads catalog.yaml in tree: entries whose templates proof
// renders. place says where the template in a folder of tree is installed from.
func readEntries(proof scaffold.ProofSpec, tree Tree, place func(folder string) factoryv1beta1.TemplateSource) ([]Entry, error) {
	docs, err := outside.ReadDocuments(tree[CatalogFile].Data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", CatalogFile, err)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("%s is missing or names no entry", CatalogFile)
	}
	var out []Entry
	seen := map[string]bool{}
	for i, doc := range docs {
		e, err := readEntry(doc)
		if err != nil {
			return nil, fmt.Errorf("%s, entry %d: %w", CatalogFile, i+1, err)
		}
		if seen[e.Name()] {
			return nil, fmt.Errorf("%s has %s twice", CatalogFile, e.Name())
		}
		seen[e.Name()] = true
		if src := source(e.Object); src != nil {
			layer, err := provenLayer(e, src.Path, proof, tree)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", CatalogFile, e.Name(), err)
			}
			*src = place(src.Path)
			e.Guides, e.guides = scaffold.GuideTexts(layer), scaffold.GuidesDigest(layer)
		}
		out = append(out, e)
	}
	return out, nil
}

func readEntry(doc []byte) (Entry, error) {
	var head metav1.TypeMeta
	if err := yaml.Unmarshal(doc, &head); err != nil {
		return Entry{}, err
	}
	obj := newObject(head.Kind)
	if obj == nil || head.APIVersion != factoryv1beta1.GroupVersion.String() {
		return Entry{}, fmt.Errorf("%q %q is no catalog entry; a template brings nothing else",
			head.APIVersion, head.Kind)
	}
	if err := yaml.UnmarshalStrict(doc, obj); err != nil {
		return Entry{}, err
	}
	if reason := model.CheckDNSLabel(obj.GetName()); reason != "" {
		return Entry{}, errors.New(reason)
	}
	meta := reflect.ValueOf(obj).Elem().FieldByName("ObjectMeta").Interface()
	if !reflect.DeepEqual(meta, metav1.ObjectMeta{Name: obj.GetName()}) {
		return Entry{}, fmt.Errorf("%s: metadata holds more than a name", obj.GetName())
	}
	return Entry{Kind: head.Kind, Object: obj}, nil
}

// provenLayer is the folder an entry names, which has to be one the proof
// rendered as that side.
func provenLayer(e Entry, folder string, proof scaffold.ProofSpec, tree Tree) (scaffold.Layer, error) {
	if src := source(e.Object); src.URL != "" || src.Ref != "" {
		return scaffold.Layer{}, errors.New("template names a url or a ref; those are filled in")
	}
	if !slices.Contains(proof.Layers, scaffold.ProofLayer{Side: e.Kind, Template: folder}) {
		return scaffold.Layer{}, fmt.Errorf("template.path %q is not a %s that %s renders, so nothing proved it",
			folder, e.Kind, scaffold.ProofFile)
	}
	files, ok := tree.Sub(folder)
	if !ok {
		return scaffold.Layer{}, fmt.Errorf("there is no folder %q beside %s", folder, CatalogFile)
	}
	return scaffold.Layer{Side: e.Kind, Name: e.Object.GetName(), Files: files}, nil
}

// Manifest is the entry as kubectl apply takes it.
func (e Entry) Manifest() ([]byte, error) { return yaml.Marshal(e.Object) }

// said is what the entry itself tells people and agents: its spec, without
// where the template is, such as a Standard's schedules and the descriptions
// a planner reads.
func (e Entry) said() (string, error) {
	data, err := yaml.Marshal(e.Object)
	if err != nil {
		return "", err
	}
	var obj struct {
		Spec map[string]any `json:"spec"`
	}
	if err := yaml.Unmarshal(data, &obj); err != nil {
		return "", err
	}
	delete(obj.Spec, "template")
	out, err := yaml.Marshal(obj.Spec)
	return string(out), err
}

// Review is what a person has to read before entries are installed.
type Review struct {
	Entry Entry
	// Known is set when a person said yes to exactly this before.
	Known bool
	// Said is what the entry says in the catalog, when that needs a look.
	Said string
	// Guides are the files that need one, by path; Gone are those the
	// installed version had and this one doesn't.
	Guides map[string]string
	Gone   []string
}

// Compare says what a person has to read of entry: all of it the first
// time, and later what changed. was is the installed entry of that name, or
// nil, and before what its guides are. The error is an entry of the project
// that this one would overwrite.
func Compare(entry Entry, was *Entry, before map[string]string) (Review, error) {
	said, err := entry.said()
	if err != nil {
		return Review{}, err
	}
	r := Review{Entry: entry, Said: said, Guides: entry.Guides}
	if was == nil {
		return r, nil
	}
	old := was.Object.GetAnnotations()
	name, _, _ := strings.Cut(entry.Object.GetAnnotations()[factoryv1beta1.AnnotationSharedTemplate], "@")
	if from, _, _ := strings.Cut(old[factoryv1beta1.AnnotationSharedTemplate], "@"); from != name {
		return Review{}, fmt.Errorf("the project has a %s that isn't from %s; rename or remove one of them",
			entry.Name(), name)
	}
	sameGuides := was.Accepted() == entry.Accepted()
	saidBefore, err := was.said()
	if err != nil {
		return Review{}, err
	}
	if saidBefore == said {
		r.Said = ""
	}
	if sameGuides {
		r.Guides, r.Known = nil, r.Said == ""
		return r, nil
	}
	if before == nil {
		// What was accepted can't be read, so all of it is new.
		return r, nil
	}
	r.Guides = map[string]string{}
	for p, text := range entry.Guides {
		if old, ok := before[p]; !ok || old != text {
			r.Guides[p] = text
		}
	}
	for _, p := range slices.Sorted(maps.Keys(before)) {
		if _, ok := entry.Guides[p]; !ok {
			r.Gone = append(r.Gone, p)
		}
	}
	return r, nil
}

// String is the review as a person reads it in a terminal.
func (r Review) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "== %s\n", r.Entry.Name())
	if r.Known {
		b.WriteString("Nothing agents read has changed since the yes it has.\n")
		return b.String()
	}
	if r.Said != "" {
		b.WriteString("\n-- what the catalog, and so the planner, reads\n" + Printable(r.Said))
	}
	for _, p := range slices.Sorted(maps.Keys(r.Guides)) {
		fmt.Fprintf(&b, "\n-- %s\n%s\n", Printable(p), Printable(strings.TrimSuffix(r.Guides[p], "\n")))
	}
	for _, p := range r.Gone {
		fmt.Fprintf(&b, "\n-- %s: gone in this version\n", Printable(p))
	}
	if len(r.Entry.Guides) == 0 {
		b.WriteString("\nIt brings no agent instructions.\n")
	}
	return b.String()
}

// Printable shows somebody else's text as it is: what a terminal would act on
// or hide, such as an escape sequence or a zero-width or reversing character,
// is written out.
func Printable(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n', r == '\t', unicode.IsPrint(r) && r != unicode.ReplacementChar:
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "<U+%04X>", r)
		}
	}
	return b.String()
}
