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

package scaffold

import (
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

func TestUpdateFileAfter(t *testing.T) {
	t.Parallel()
	current := Tree{"Makefile": {Data: []byte("check:\n")}}
	for _, tc := range []struct {
		name string
		plan Update
		want string
	}{
		{"kept", Update{}, "check:\n"},
		{"written", Update{Files: Tree{"Makefile": {Data: []byte("check-light:\n")}}}, "check-light:\n"},
		{"left out", Update{LeftOut: []string{"Makefile"}}, "check:\n"},
		{"removed", Update{Removes: []string{"Makefile"}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := string(tc.plan.FileAfter(current, "Makefile")); got != tc.want {
				t.Errorf("FileAfter = %q, want %q", got, tc.want)
			}
		})
	}
}

// #295: the plan of a Standard's update holds a change of
// checks back when a file it writes is left out, and when the Makefile it
// leaves has no light check.
func TestStandardRendersPlan295(t *testing.T) {
	t.Parallel()
	every := model.StandardVersion{Ref: "v1", Checks: model.ChecksEveryChange}
	before := model.StandardVersion{Ref: "v2", Checks: model.ChecksBeforeRelease}
	for _, tc := range []struct {
		name          string
		r             StandardRenders
		current       Tree
		checksLeftOut []string
		noLightCheck  bool
		files         []string
	}{
		{name: "a plain update", r: StandardRenders{From: every, To: model.StandardVersion{Ref: "v2"},
			Old: tree("Makefile", "check:\n"), Next: tree("Makefile", "check:\n\ttest\n")},
			current: tree("Makefile", "check:\n"), files: []string{"Makefile"}},
		{name: "the checks' file left out", r: StandardRenders{From: every, To: before,
			Old: tree("ci.yml", "a\nb\nc\n"), Next: tree("ci.yml", "a\nB\nc\n"), ChecksPaths: []string{"ci.yml"}},
			current: tree("ci.yml", "a\nmine\nc\n"), checksLeftOut: []string{"ci.yml"}},
		{name: "no light check", r: StandardRenders{From: every, To: before,
			Old: tree("Makefile", "check:\n"), Next: tree("Makefile", "check:\n\ttest\n")},
			current: tree("Makefile", "check:\n"), noLightCheck: true, files: []string{"Makefile"}},
		{name: "a light check", r: StandardRenders{From: every, To: before,
			Old: tree("Makefile", "check:\n"), Next: tree("Makefile", "check:\ncheck-light:\n")},
			current: tree("Makefile", "check:\n"), files: []string{"Makefile"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := tc.r.Plan(tc.current, nil)
			if !slices.Equal(p.ChecksLeftOut, tc.checksLeftOut) || p.NoLightCheck != tc.noLightCheck ||
				!slices.Equal(p.Files.Paths(), tc.files) {
				t.Errorf("#295 plan: checks left out %v, no light check %v, files %v; want %v, %v, %v",
					p.ChecksLeftOut, p.NoLightCheck, p.Files.Paths(), tc.checksLeftOut, tc.noLightCheck, tc.files)
			}
		})
	}
}
