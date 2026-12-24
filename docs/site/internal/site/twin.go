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

package site

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

// inside reads a link of the file source that stays in the repository: its
// path from the root, and the rest of it. It is false for any other link.
func inside(source, dest string) (string, *url.URL, bool) {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", nil, false
	}
	return content.Resolve(source, u.Path), u, true
}

// nameLinks gives a link that shows only a file's name the menu title of the
// page it leads to: a reader of the site doesn't know the file.
func nameLinks(set *content.Set, source, body string) string {
	return string(markdown.NameLinks([]byte(body), func(dest string) string {
		file, _, ok := inside(source, dest)
		if target := set.Links[file]; ok && target != nil {
			return content.Escape(target.Menu)
		}
		return ""
	}))
}

// twin is a page as Markdown for an agent, which has it alone: each link is a
// whole address, and that of the Markdown where it leads to a page. A dead
// link stays as it is. layouts/_partials/resolve.html is the same for a
// reader, and reports the dead ones.
func (b *builder) twin(v *version, title, source, body string) string {
	home := b.origin + b.url(v, nil)
	text := markdown.Retarget(markdown.WithoutIDs([]byte(body)), func(dest string) string {
		file, u, ok := inside(source, dest)
		if !ok {
			return dest
		}
		address := ""
		switch kind := v.kinds[file]; {
		case v.pages.Links[file] != nil && u.RawQuery == "":
			address = home + v.pages.Links[file].URL + "index.md"
			if m, moved := v.pages.To(file); moved {
				u.Fragment = m.Anchor
			}
		case v.pages.Images[file]:
			address = home + imageURL(file)
		case kind != "":
			address = b.set.GitHub + "/" + kind + "/" + v.ref + "/" + file
			if u.RawQuery != "" {
				address += "?" + u.RawQuery
			}
		default:
			return dest
		}
		if u.Fragment != "" {
			address += "#" + u.Fragment
		}
		// A file's name may hold what ends a link.
		return strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(address)
	})
	return fmt.Sprintf("# %s\n\n> %s. Every page, for agents: %sllms.txt\n\n%s\n", title, siteTitle(v), home, bytes.TrimSpace(text))
}

var shortcode = regexp.MustCompile(`(?s)\{\{<.*?>\}\}|\{\{%.*?%\}\}|\{\{[<%]`)

// noShortcodes marks as text what Hugo would run, {{< x >}} and {{% x %}}: in
// GitHub's Markdown it is an example. Hugo has no mark for one without an
// end, which gets a space.
func noShortcodes(body string) string {
	return shortcode.ReplaceAllStringFunc(body, func(s string) string {
		if len(s) == 3 {
			return "{{ " + s[2:]
		}
		return s[:3] + "/*" + s[3:len(s)-3] + "*/" + s[len(s)-3:]
	})
}
