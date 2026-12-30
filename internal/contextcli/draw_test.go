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

package contextcli

import (
	"bytes"
	"strings"
	"testing"
)

func TestDrawSaysWhatIsMissing(t *testing.T) {
	t.Parallel()
	dir := writeContext(t, map[string]string{
		"stock.md": "---\nkind: Record\ncore: thing\nname: stock\nlinks:\n  - {to: api, as: kept by}\n---\nWhat is left.\n",
	})
	var out, wrong bytes.Buffer
	got := agent.Main([]string{"-in", dir, "draw", "data"}, &out, &wrong)
	if got != 0 || !strings.Contains(out.String(), "primary-key: Stock") {
		t.Errorf("exit %d: %s%s", got, out.String(), wrong.String())
	}
	got = agent.Main([]string{"-in", dir, "draw", "-svg", "data"}, &out, &wrong)
	if got != 2 || !strings.Contains(wrong.String(), "doesn't say enough") {
		t.Errorf("exit %d: %s", got, wrong.String())
	}
}
