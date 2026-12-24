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

package crds

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
	"github.com/JairJosafath/thopus/docs/site/internal/prose"
)

// definition is what the glossary says a kind is.
type definition struct {
	plain    string // without the links that send a reader on
	markdown string // whole, but for the link to the kind's own page
}

var (
	entry = regexp.MustCompile("(?m)^### (\\w+)\n\n((?:.+\n)+)")
	// further is what follows the definition: "See [Crews](crews.md)."
	further = regexp.MustCompile(`(?s)\s+See\s+\[.*$`)
)

// definitions reads the entries of the glossary. The comment on a kind's type
// says what it is to who works on the code; the glossary says it to who uses
// it. A version without the glossary has none.
func definitions(files fs.FS) (map[string]definition, error) {
	b, err := fs.ReadFile(files, glossary)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	kinds, _, _ := strings.Cut(string(b), "\n## Words\n")
	found := map[string]definition{}
	for _, m := range entry.FindAllStringSubmatch(kinds, -1) {
		text, _, _ := strings.Cut(m[2], "[Fields](")
		text = strings.TrimSpace(text)
		found[m[1]] = definition{
			plain: markdown.Plain(further.ReplaceAllString(text, "")),
			markdown: string(markdown.Retarget([]byte(text), func(dest string) string {
				file, id, isPart := strings.Cut(dest, "#")
				switch {
				case strings.Contains(dest, "://"):
					return dest
				case file == "":
					file = glossary
				default:
					file = content.Resolve(glossary, file)
				}
				if isPart {
					file += "#" + id
				}
				return "/" + file
			})),
		}
	}
	return found, nil
}

// Details is a comment without its first sentence, which says what the glossary
// says of a kind.
func Details(comment string) string {
	comment = prose.ForReaders(comment)
	first, more, _ := strings.Cut(comment, "\n\n")
	first = strings.Join(strings.Fields(first), " ")
	return strings.TrimSpace(strings.TrimPrefix(first, prose.Sentence(first)) + "\n\n" + more)
}
