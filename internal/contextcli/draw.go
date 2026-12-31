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
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/aws"
	"github.com/JairJosafath/thopus/internal/drawing/view"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// draw gives any diagram of the context (#811, docs/notations): its text, or
// its picture. One with gaps has only a text, which says what is missing.
func (c CLI) draw(g *ontology.Graph, args []string) (string, error) {
	var svg, easy bool
	icons := ""
	words, err := flags("draw", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&svg, "svg", false, "")
		fs.BoolVar(&easy, "easy", false, "")
		fs.StringVar(&icons, "aws-icons", "", "")
	})
	if err != nil {
		return "", err
	}
	var set *aws.Icons
	if icons != "" {
		folder, err := c.folder(icons)
		if err == nil {
			set, err = aws.ReadIcons(folder)
		}
		if err != nil {
			return "", errQuestion{err}
		}
	}
	all := view.All(g, set)
	if len(words) == 0 {
		return diagrams(all), nil
	}
	name := strings.Join(words, " ")
	i := slices.IndexFunc(all, func(v view.View) bool { return v.ID == name })
	if i < 0 {
		return "", ask("%q is no diagram of this context; there are:\n%s", name, diagrams(all))
	}
	v := all[i]
	if !svg {
		if easy {
			return v.EasyText(), nil
		}
		return v.Text(), nil
	}
	make := v.Draw
	if easy {
		make = v.Easy
	}
	file, err := make(drawing.Auto)
	if errors.Is(err, view.ErrGaps) {
		return "", errQuestion{err}
	}
	if err != nil {
		return "", err
	}
	return string(file.SVG), nil
}

func diagrams(all []view.View) string {
	var b strings.Builder
	for _, v := range all {
		fmt.Fprintf(&b, "%s: %s", v.ID, v.Title)
		if n := len(v.Gaps); n > 0 {
			fmt.Fprintf(&b, " (not drawn, %d missing)", n)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// withUnit adds a Unit, or with "shop>api" that one uses another.
func withUnit(units []ontology.Unit, name string) []ontology.Unit {
	name, used, uses := strings.Cut(name, ">")
	index := func(name string) int {
		i := slices.IndexFunc(units, func(u ontology.Unit) bool { return u.Name == name })
		if i < 0 {
			i, units = len(units), append(units, ontology.Unit{Name: name})
		}
		return i
	}
	i := index(strings.TrimSpace(name))
	if uses {
		used = strings.TrimSpace(used)
		index(used)
		units[i].Uses = append(units[i].Uses, used)
	}
	return units
}
