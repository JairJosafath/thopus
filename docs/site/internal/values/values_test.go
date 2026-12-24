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

package values

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

const src = `## The name.
##
# nameOverride: ""

## The UI.
ui:
  enabled: true
  # The port of ui.host.
  port: 8080
  ## Where people reach it.
  # host: ui.example.com
  ## Its size.
  resources:
    limits:
      cpu: 1

## One nested value alone.
slack:
  api:
    ## The address.
    url: https://slack.com/api

## Labels for every pod.
labels: {}
#  team: web

## Pull secrets.
# pull:
#   - name: key

## Kinds.
kinds: [a, b]
`

func TestPage(t *testing.T) {
	t.Parallel()
	pages, err := Generator{}.Pages(generate.Version{Files: fstest.MapFS{File: {Data: []byte(src)}}})
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages = %v, %v", pages, err)
	}
	for _, want := range []string{
		"| [`ui`](#ui) | The UI. |\n",
		"\n## `nameOverride` {#nameoverride}\n\nDefault: *not set*\n\nThe name.\n",
		"\n## `ui` {#ui}\n\nThe UI.\n\n| Value | What it is for |\n| --- | --- |\n| [`ui.enabled`](#ui-enabled) |  |\n| [`ui.port`](#ui-port) | The port of ui.host. |\n",
		"\n## `slack` {#slack}\n\nOne nested value alone.\n\n### `slack.api` {#slack-api}\n",
		"\n### `ui.enabled` {#ui-enabled}\n\nDefault: `true`\n",
		"\n### `ui.port` {#ui-port}\n\nDefault: `8080`\n\nThe port of [`ui.host`](#ui-host).\n",
		"\n### `ui.host` {#ui-host}\n\nDefault: *not set*. For example: `ui.example.com`\n\nWhere people reach it.\n",
		"\n### `ui.resources` {#ui-resources}\n\nDefault:\n\n```yaml\nlimits:\n  cpu: 1\n```\n\nHolds `ui.resources.limits`, `ui.resources.limits.cpu`.\n\nIts size.\n",
		"\n#### `slack.api.url` {#slack-api-url}\n\nDefault: `https://slack.com/api`\n\nThe address.\n",
		"\n## `labels` {#labels}\n\nDefault: `{}`\n\nLabels for every pod.\n\nFor example:\n\n```yaml\nteam: web\n```\n",
		"\n## `pull` {#pull}\n\nDefault: *not set*. For example:\n\n```yaml\n- name: key\n```\n\nPull secrets.\n",
		"\n## `kinds` {#kinds}\n\nDefault: `[a, b]`\n\nKinds.\n",
	} {
		if !strings.Contains(pages[0].Body, want) {
			t.Errorf("the page lacks\n%s", want)
		}
	}
	if !slices.Equal(pages[0].Folded, []string{"ui"}) {
		t.Errorf("folded are %q", pages[0].Folded)
	}
	if t.Failed() {
		t.Log(pages[0].Body)
	}
}

func TestNoValues(t *testing.T) {
	t.Parallel()
	if pages, err := (Generator{}).Pages(generate.Version{Files: fstest.MapFS{}}); err != nil || pages != nil {
		t.Errorf("a version without the chart has the pages %v, %v", pages, err)
	}
	for _, text := range []string{"a: [", "- a\n", ""} {
		if _, err := Read([]byte(text)); err == nil {
			t.Errorf("%q is read as values", text)
		}
	}
}
