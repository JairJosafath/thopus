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

package example

import (
	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/bpmn"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/dmn"
	"github.com/JairJosafath/thopus/internal/drawing/easy"
	"github.com/JairJosafath/thopus/internal/drawing/erd"
	"github.com/JairJosafath/thopus/internal/drawing/kubernetes"
	"github.com/JairJosafath/thopus/internal/drawing/register"
	"github.com/JairJosafath/thopus/internal/drawing/uml"
)

// Version is the version of the ontology that the examples are drawn from.
var Version = Graph().Version()

// A Kind is one notation with its examples.
type Kind struct {
	Name  string // of its page in docs/notations, and of its pictures
	Sheet drawing.Sheet
	// Page lays out the right example, and Broken what its model breaks.
	Page   func() (*drawing.Page, error)
	Broken func() []drawing.Broken
	Draw   func(drawing.Theme) (*drawing.File, []drawing.Broken, error)
	// Wrong lays out the wrong example, with the rules that it breaks. A
	// context diagram has that of the containers.
	Wrong func() (*drawing.Page, []drawing.Broken, error)
	// Easy is the right example for who doesn't know the notation.
	Easy func() easy.View
}

// kind puts the parts of a notation's package together.
func kind[M any](name string, sheet drawing.Sheet, right, wrong M,
	lay func(M, string) (*drawing.Page, error), check func(M) []drawing.Broken,
	draw func(M, string, drawing.Theme) (*drawing.File, []drawing.Broken, error), view func(M) easy.View,
) Kind {
	return Kind{
		Name: name, Sheet: sheet,
		Page:   func() (*drawing.Page, error) { return lay(right, Version) },
		Broken: func() []drawing.Broken { return check(right) },
		Draw: func(t drawing.Theme) (*drawing.File, []drawing.Broken, error) {
			return draw(right, Version, t)
		},
		Wrong: func() (*drawing.Page, []drawing.Broken, error) {
			page, err := lay(wrong, "an example made to be wrong")
			return page, check(wrong), err
		},
		Easy: func() easy.View { return view(right) },
	}
}

// sure is a layout that can't fail.
func sure[M any](lay func(M, string) *drawing.Page) func(M, string) (*drawing.Page, error) {
	return func(m M, version string) (*drawing.Page, error) { return lay(m, version), nil }
}

// Kinds are all notations. set is a package of AWS's icons, or nil for those in
// thopus.
func Kinds(set *aws.Icons) []Kind {
	return []Kind{
		kind("c4-context", c4.Sheet, Context(), wrongSoftware(), c4.Lay, c4.Check, c4.Draw, easy.Software),
		kind("c4", c4.Sheet, Software(), wrongSoftware(), c4.Lay, c4.Check, c4.Draw, easy.Software),
		kind("erd", erd.Sheet, Data(), wrongData(), erd.Lay, erd.Check, erd.Draw, easy.Data),
		kind("bpmn", bpmn.Sheet, Process(), wrongProcess(), bpmn.Lay, bpmn.Check, bpmn.Draw, easy.Process),
		kind("states", uml.Sheet, States(), wrongStates(), uml.Lay, uml.Check, uml.Draw, easy.States),
		kind("decisions", dmn.Sheet, Decision(), wrongDecision(), sure(dmn.Lay), dmn.Check, dmn.Draw, easy.Decision),
		kind("register", register.Sheet, Register(), wrongRegister(), sure(register.Lay), register.Check, register.Draw, easy.Privacy),
		kind("kubernetes", kubernetes.Sheet, Cluster(), wrongCluster(), kubernetes.Lay, kubernetes.Check, kubernetes.Draw, easy.Running),
		kind("aws", aws.Sheet, OnAWS(), wrongOnAWS(),
			func(a aws.Architecture, v string) (*drawing.Page, error) { return aws.Lay(a, set, v) }, aws.Check,
			func(a aws.Architecture, v string, t drawing.Theme) (*drawing.File, []drawing.Broken, error) {
				return aws.Draw(a, set, v, t)
			}, easy.OnAWS),
	}
}
