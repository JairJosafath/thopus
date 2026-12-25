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
	"fmt"
	"slices"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// DraftEntries are the two catalog entries a drafted template brings, in the
// form its catalog.yaml shares with a listed one: the Framework the plan lacks
// and a Standard for it. src says where the operator keeps the template; its
// path is the folder a draft's folders are in.
func DraftEntries(d scaffold.Draft, need model.TemplateNeed, src factoryv1beta1.TemplateSource, namespace string) (
	framework, standard Entry, err error) {
	entries, err := readEntries(d.Spec, d.Files(), func(folder string) factoryv1beta1.TemplateSource {
		return factoryv1beta1.TemplateSource{URL: src.URL, Ref: src.Ref, Path: folder}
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
