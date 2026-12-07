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
	"reflect"
	"strings"
	"testing"
)

// #1760: plan/domains.yaml names the Problem's Domains, from the catalog's
// installed Domains, only while the Problem has none.
func TestCheckPlanDomains(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// file is plan/domains.yaml, "" for none.
		file string
		// before are the Problem's Domains.
		before  []string
		refused []string // what each refusal says, in order
	}{
		{name: "an installed Domain", file: "domains: [webshop]\n"},
		{name: "two installed Domains", file: "domains: [webshop, catalog]\n"},
		{name: "none"},
		{name: "not installed", file: "domains: [webshop, blog]\n",
			refused: []string{"plan/domains.yaml: names \"blog\", which is not an installed Domain of " +
				"model/catalog.yaml; name only its `domains`, or none"}},
		{name: "twice", file: "domains: [webshop, webshop]\n",
			refused: []string{"plan/domains.yaml: names \"webshop\" twice; name each Domain once"}},
		{name: "more than five", file: "domains: [webshop, catalog, a, b, c, d]\n",
			refused: []string{"plan/domains.yaml: names 6 Domains; a Problem is about at most 5"}},
		{name: "the Problem's Domains again", file: "domains: [webshop]\n", before: []string{"webshop"}},
		{name: "in any order", file: "domains: [webshop, catalog]\n", before: []string{"catalog", "webshop"}},
		{name: "none, when the Problem has some", before: []string{"webshop"}},
		{name: "others than the Problem's", file: "domains: [catalog]\n", before: []string{"webshop"},
			refused: []string{"plan/domains.yaml: names [catalog], but the Problem is about [webshop] already: its " +
				"Domains are picked once; a later Domain is a person's edit, so leave the file out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := happyFiles()
			if tc.file != "" {
				files[PlanDomainsFile] = tc.file
			}
			plan, err := ParsePlan(files)
			if err != nil {
				t.Fatal(err)
			}
			current := happyCurrent()
			current.Domains = tc.before
			current.Catalog = append(current.Catalog, CatalogEntry{Side: SideDomain, Name: "webshop"},
				CatalogEntry{Side: SideDomain, Name: "catalog"})
			var got []string
			for _, r := range CheckPlan(plan, current) {
				if r.Subject == PlanDomainsFile && !strings.Contains(r.Reason, "\"a\"") &&
					!strings.Contains(r.Reason, "\"b\"") && !strings.Contains(r.Reason, "\"c\"") &&
					!strings.Contains(r.Reason, "\"d\"") {
					got = append(got, r.String())
				}
			}
			if strings.Join(got, "\n") != strings.Join(tc.refused, "\n") {
				t.Errorf("refusals\n got %q\nwant %q", got, tc.refused)
			}
		})
	}
}

// #1760: a Domain gone between the plan check and apply is missing from the
// catalog; a Problem that has its Domains asks for none.
func TestMissingCatalogDomains(t *testing.T) {
	t.Parallel()
	files := happyFiles()
	files[PlanDomainsFile] = "domains: [webshop, catalog]\n"
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}
	current := happyCurrent()
	current.Catalog = append(current.Catalog, CatalogEntry{Side: SideDomain, Name: "webshop"})
	current.Domains = []string{"webshop"}
	if got := MissingCatalog(plan, current); got != nil {
		t.Errorf("MissingCatalog with the Problem's Domains picked = %q, want none", got)
	}
	current.Domains = nil
	if got, want := MissingCatalog(plan, current), []string{"Domain catalog"}; !reflect.DeepEqual(got, want) {
		t.Errorf("MissingCatalog with none picked = %q, want %q", got, want)
	}
}
