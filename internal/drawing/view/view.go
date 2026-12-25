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

// Package view reads an ontology and gives every diagram that can be drawn of
// it, each in the notation of its field (#811). What a diagram needs and the
// ontology doesn't say is a gap: the strict drawing then isn't made, and the
// easy view still is. Nothing here guesses.
//
// The ontology's own words say who does what, what leads to what and what
// changes what. What only a notation asks, such as the type of a column, stands
// in a table in the text of a file; docs/notations/from-the-ontology.md lists
// the tables.
package view

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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
	"github.com/JairJosafath/thopus/internal/ontology"
)

// A Gap is something that a diagram needs and the ontology doesn't say: the
// rule of the notation that asks for it, where, and what is missing.
type Gap = drawing.Broken

// ErrGaps is why a strict drawing isn't made.
var ErrGaps = errors.New("the ontology doesn't say enough for this diagram")

// A View is one diagram of an ontology. It never changes: another version of
// the ontology has views of its own.
type View struct {
	// ID is what to ask for it by, such as data or states/case.
	ID    string
	Title string
	Gaps  []Gap

	version string
	draw    func(drawing.Theme) (*drawing.File, []drawing.Broken, error)
	text    func() string
	easy    func() easy.View
}

// Draw is the strict drawing. With a gap there is none, and the error is
// ErrGaps.
func (v View) Draw(theme drawing.Theme) (*drawing.File, error) {
	if len(v.Gaps) > 0 {
		return nil, fmt.Errorf("%s: %w:\n%s", v.ID, ErrGaps, v.gaps())
	}
	return made(v.draw(theme))
}

// Easy is the view for who doesn't know the notation, of what is there.
func (v View) Easy(theme drawing.Theme) (*drawing.File, error) {
	return made(easy.Draw(v.easy(), v.version, theme))
}

func made(file *drawing.File, broken []drawing.Broken, err error) (*drawing.File, error) {
	if err == nil && len(broken) > 0 {
		err = fmt.Errorf("the drawing breaks its own rules: %v", broken)
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

// Text is the diagram for an agent: what the ontology says, and then its gaps.
func (v View) Text() string {
	if len(v.Gaps) == 0 {
		return v.text()
	}
	return v.text() + "\nNot drawn, as the ontology doesn't say:\n" + v.gaps()
}

// EasyText is the easy view in words.
func (v View) EasyText() string { return easy.Text(v.easy(), v.version) }

func (v View) gaps() string {
	var b strings.Builder
	for _, g := range v.Gaps {
		b.WriteString("- " + g.String() + "\n")
	}
	return b.String()
}

// All are the diagrams of an ontology. icons is AWS's own set, or nil.
func All(g *ontology.Graph, icons *aws.Icons) []View {
	version := g.Version()
	out := make([]View, 0, 8)
	for _, one := range []struct {
		id    string
		level c4.Level
	}{{"context", c4.Context}, {"containers", c4.Container}} {
		d, gaps := Software(g, one.level)
		out = append(out, view(one.id, version, d, gaps, c4.Title, c4.Check, c4.Draw, c4.Text, easy.Software))
	}
	data, gaps := Data(g)
	out = append(out, view("data", version, data, gaps, erd.Title, erd.Check, erd.Draw, erd.Text, easy.Data))
	for _, p := range Processes(g) {
		out = append(out, view("process/"+p.ID, version, p.Model, p.Gaps, bpmn.Title, bpmn.Check, bpmn.Draw, bpmn.Text, easy.Process))
	}
	for _, m := range States(g) {
		out = append(out, view("states/"+m.ID, version, m.Model, m.Gaps, uml.Title, uml.Check, uml.Draw, uml.Text, easy.States))
	}
	for _, t := range Decisions(g) {
		out = append(out, view("decisions/"+t.ID, version, t.Model, t.Gaps, dmn.Title, dmn.Check, dmn.Draw, dmn.Text, easy.Decision))
	}
	r, gaps := Privacy(g)
	out = append(out, view("register", version, r, gaps, register.Title, register.Check, register.Draw, register.Text, easy.Privacy))
	cloud, gaps := OnAWS(g)
	cluster, clusterGaps := Cluster(g)
	// With no table at all the choices say which drawing is asked for, and
	// without a choice it is the cluster's.
	onAWS, _ := routed(g, ontology.RouteAWS)
	inCluster, chosen := routed(g, ontology.RouteKubernetes)
	if len(cluster.Objects) > 0 || inCluster || len(cloud.Services) == 0 && !chosen {
		out = append(out, view("kubernetes", version, cluster, clusterGaps, kubernetes.Title, kubernetes.Check, kubernetes.Draw, kubernetes.Text, easy.Running))
	}
	if len(cloud.Services) > 0 || onAWS {
		draw := func(a aws.Architecture, version string, t drawing.Theme) (*drawing.File, []drawing.Broken, error) {
			return aws.Draw(a, icons, version, t)
		}
		out = append(out, view("aws", version, cloud, gaps, aws.Title, aws.Check, draw, aws.Text, easy.OnAWS))
	}
	return out
}

func view[M any](id, version string, model M, gaps []Gap, title func(M) string, check func(M) []drawing.Broken,
	draw func(M, string, drawing.Theme) (*drawing.File, []drawing.Broken, error), text func(M, string) string, plain func(M) easy.View,
) View {
	return View{
		ID: id, Title: title(model), Gaps: slices.Concat(gaps, check(model)), version: version,
		draw: func(t drawing.Theme) (*drawing.File, []drawing.Broken, error) { return draw(model, version, t) },
		text: func() string { return text(model, version) },
		easy: func() easy.View { return plain(model) },
	}
}

// One is a diagram of which an ontology has more than one.
type One[M any] struct {
	ID    string
	Model M
	Gaps  []Gap
}
