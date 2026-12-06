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
	"slices"
)

// A Problem's planner picks its Domains (docs/plans/done/domains.md, decision
// 9, #1760): plan/domains.yaml names the installed Domains the idea is
// about, from model/catalog.yaml's `domains`. A round sets them only while
// the Problem has none, from its spec or an earlier round, and every Unit of
// the Problem is scaffolded with them; a later Domain is a person's edit.

// installedDomains are the names of the catalog's Domains.
func installedDomains(catalog []CatalogEntry) []string {
	var out []string
	for _, e := range catalog {
		if e.Side == SideDomain {
			out = append(out, e.Name)
		}
	}
	slices.Sort(out)
	return out
}

// sortedDomains is domains sorted, for a compare that ignores the order.
func sortedDomains(domains []string) []string {
	out := slices.Clone(domains)
	slices.Sort(out)
	return out
}

// checkDomains checks plan/domains.yaml: installed Domains, each once, and
// only while the Problem has none.
func checkDomains(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	if len(plan.Domains) == 0 {
		return
	}
	if len(current.Domains) > 0 {
		if !slices.Equal(sortedDomains(current.Domains), sortedDomains(plan.Domains)) {
			refuse(PlanDomainsFile, "names %v, but the Problem is about %v already: its Domains are picked once; "+
				"a later Domain is a person's edit, so leave the file out", plan.Domains, current.Domains)
		}
		return
	}
	installed := installedDomains(current.Catalog)
	if n := len(plan.Domains); n > 5 {
		refuse(PlanDomainsFile, "names %d Domains; a Problem is about at most 5", n)
	}
	seen := map[string]bool{}
	for _, name := range plan.Domains {
		if seen[name] {
			refuse(PlanDomainsFile, "names %q twice; name each Domain once", name)
			continue
		}
		seen[name] = true
		if !slices.Contains(installed, name) {
			refuse(PlanDomainsFile, "names %q, which is not an installed Domain of %s; name only its "+
				"`domains`, or none", name, WorkspaceCatalogFile)
		}
	}
}
