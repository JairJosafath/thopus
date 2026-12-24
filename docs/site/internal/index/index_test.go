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

package index

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

func TestList(t *testing.T) {
	t.Parallel()
	got, err := List(fstest.MapFS{
		nav.Dir + "/10-start.yaml": {Data: []byte(`
title: Get started
description: Begin at the <top>.
pages: [{source: docs/start/first.md, menu: First, description: How to begin.}]
`)},
		nav.Dir + "/20-install.yaml": {Data: []byte(`
title: Install
tab: Get started
pages:
  - generated: values
  - source: CONTRIBUTING.md
  - {group: Made by a program, pages: [{generated: resources}]}
  - group: Hosts
    description: Where it runs. See [A](docs/a.md), [later](docs/later.md#x) and [how](CONTRIBUTING.md#x).
    pages: [{source: docs/a.md, menu: A}, {source: docs/old.md}, {source: docs/later.md, planned: true}, {source: docs/b.md, hidden: true}]
  - {group: Not yet, pages: [{source: docs/later.md, planned: true}, {source: docs/old.md}]}
`)},
		nav.Dir + "/30-later.yaml": {Data: []byte("{title: Later, pages: [{source: docs/later.md, planned: true}]}")},
		"docs/old.md":              {Data: []byte("<!-- moved: docs/a.md -->\n# Old\n\n[A](a.md)\n")},
		"docs/b.md":                {Data: []byte("# B\n")},
		"CONTRIBUTING.md":          {Data: []byte("# How to help\n\nAll are welcome.\n")},
		"docs/a.md":                {Data: []byte("# A\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := head + `
## Get started

Begin at the \<top>.

- [First](start/first.md): How to begin.

### Install

- [How to help](../CONTRIBUTING.md): All are welcome.

#### Hosts

Where it runs. See [A](a.md), later and [how](../CONTRIBUTING.md#x).

- [A](a.md)
`
	if got != want {
		t.Errorf("the list is\n%s\nwant\n%s", strings.TrimPrefix(got, head), strings.TrimPrefix(want, head))
	}
}
