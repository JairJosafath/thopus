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

package ontology

// A Question is one somebody asked.
type Question struct {
	// ID is its file's name, Text what it asks and Assume what we go on until
	// there is an answer, which is Answer.
	ID, Text, Assume, Answer string
	// About is what it is on.
	About []string
	// World says it is about the world, so that it can be looked up; any other
	// is for the person to answer.
	World bool
	// Whole says it is on software that may do most of what the person wants.
	Whole bool
}

// Questions are the open questions, in file order: without an answer, and not
// marked as somebody else's.
func (g *Graph) Questions() []Question {
	var out []Question
	for _, it := range g.o.Items {
		if it.Class != Pin || it.Kind != question || !blank(it.Text(answerField)) || it.is(fromElsewhere) {
			continue
		}
		out = append(out, asQuestion(&it))
	}
	return out
}

func asQuestion(it *Item) Question {
	return Question{ID: it.ID, Text: it.Text(textField), Assume: it.Text(assumeField), Answer: it.Text(answerField),
		About: it.About, World: it.is(askWorld), Whole: it.is(onWhole)}
}
