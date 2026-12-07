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
	"testing"
)

func TestUnitContextText(t *testing.T) {
	t.Parallel()
	c := UnitContext{
		Unit: ContextUnit{Name: "vscode-extension", DisplayName: "Tools for VS Code", Type: "extension",
			Description: "CEL in the editor."},
		Uses: []ContextUse{
			{Unit: ContextUnit{Name: "cel-language-server", DisplayName: "CEL language server", Type: "cli",
				Description: "Checks CEL."}, Bundles: true, RepositoryURL: "http://gitea/tools/cel-language-server"},
			{Unit: ContextUnit{Name: "gone"}},
		},
	}
	want := `Application: Tools for VS Code (extension) — CEL in the editor.
Uses:
- CEL language server (Unit cel-language-server, cli): Checks CEL; this application ships a pinned release of it. Repository: http://gitea/tools/cel-language-server
- gone (Unit gone).`
	if got := c.Text(); got != want {
		t.Errorf("Text() =\n%s\nwant\n%s", got, want)
	}
	if got, want := c.RelatedRepositories(), map[string]string{"cel-language-server": "http://gitea/tools/cel-language-server"}; !reflect.DeepEqual(got, want) {
		t.Errorf("RelatedRepositories() = %v, want %v", got, want)
	}
}

func TestUnitContextTextMinimal(t *testing.T) {
	t.Parallel()
	c := UnitContext{Unit: ContextUnit{Name: "app", Type: "service"}}
	if got, want := c.Text(), "Application: app (service)"; got != want {
		t.Errorf("Text() = %q, want %q", got, want)
	}
}
