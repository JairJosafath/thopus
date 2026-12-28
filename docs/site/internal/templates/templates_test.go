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

package templates

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

const (
	list = "# The versions.\nfast v1.2.0\ncloud v2.0.0\nstrict v1.0.0\nsmall v1.1.0\npostgres v1.5.0\ntable v1.6.0\nshop-domain v1.3.0\nhello v0.1.0\n"
	src  = `catalog:
  entries:
    - {kind: Framework, name: fast, ref: v1.2.0, spec: {supportedTypes: [service, worker]}}
    - {kind: Framework, name: cloud, ref: v2.0.0, spec: {supportedTypes: [function], deploysItself: true}}
    - {kind: Standard, name: strict, ref: v1.0.0, spec: {supportedTypes: [service], supportedFrameworks: [fast]}}
    - {kind: Compute, name: small, ref: v1.1.0, spec: {supportedTypes: [service]}}
    - {kind: Connector, name: postgres, ref: v1.5.0, spec: {supportedTypes: [service]}}
    - {kind: Connector, name: table, ref: v1.6.0, spec: {supportedTypes: [function], wiredBy: [cloud]}}
    - {kind: Domain, name: shop, template: shop-domain, ref: v1.3.0, spec: {}}
`
)

func files(list, src string) generate.Version {
	return generate.Version{Files: fstest.MapFS{Versions: {Data: []byte(list)}, Catalog: {Data: []byte(src)}, guides[1]: {}}}
}

// #694: the table is the program's, from the versions and the catalog.
func TestPage(t *testing.T) {
	t.Parallel()
	pages, err := Generator{}.Pages(files(list, src))
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages = %v, %v", pages, err)
	}
	for _, want := range []string{
		"[Templates](/docs/templates.md)",
		"\n## Frameworks\n\n| Framework | Version | `type` | Standard |\n| --- | --- | --- | --- |\n" +
			"| `fast` | v1.2.0 | `service`, `worker` | `strict` |\n| `cloud` | v2.0.0 | `function` | none |\n",
		"take no Compute: `cloud`.\n",
		"| `strict` | v1.0.0 | `service` | `fast` |\n",
		"\n## Computes\n\n| Compute | Version | `type` |\n| --- | --- | --- |\n| `small` | v1.1.0 | `service` |\n",
		"| `postgres` | v1.5.0 | `service` | any of these types |\n",
		"| `table` | v1.6.0 | `function` | `cloud` |\n",
		"\n## Domains\n\n| Domain | Version |\n| --- | --- |\n| `shop` | v1.3.0 |\n",
		"own tests: `hello` v0.1.0.\n",
	} {
		if !strings.Contains(pages[0].Body, want) {
			t.Errorf("the page lacks %q:\n%s", want, pages[0].Body)
		}
	}
	if strings.Contains(pages[0].Body, "Deployments") {
		t.Error("a kind without an entry has a table")
	}
}

func TestPageFails(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ list, src, want string }{
		"no version": {strings.Replace(list, "fast ", "slow ", 1), src, "no version of fast"},
		"a new kind": {list, strings.Replace(src, "kind: Compute", "kind: Widget", 1), "has a Widget"},
	} {
		if _, err := (Generator{}).Pages(files(test.list, test.src)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want %q", name, err, test.want)
		}
	}
	if pages, err := (Generator{}).Pages(generate.Version{Files: fstest.MapFS{}}); pages != nil || err != nil {
		t.Errorf("a version without the files: %v, %v", pages, err)
	}
}
