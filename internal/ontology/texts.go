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

import "strings"

// OpenTexts is OpenPartly for files in memory, by file name, such as cart.md.
func OpenTexts(texts map[string]string, units ...Unit) (*Graph, Errors) {
	r := &reader{}
	for _, name := range sortedKeys(texts) {
		r.file(name, texts[name])
	}
	return r.open(units)
}

// Same is what an error says without its line and what would be allowed
// instead: both change with what else there is. Two readings of a context
// have an error in common when it is the same in both.
func (e Error) Same() string {
	text, _, _ := strings.Cut(e.Text, " (did you mean ")
	text, _, _ = strings.Cut(text, "; ")
	return e.Place.File + ": " + text
}
