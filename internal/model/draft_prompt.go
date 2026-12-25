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
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed drafter.md
var drafterGuide string

const drafterCIHeading = "## CI: "

// DrafterGuide is what the agent that drafts a template is told to do, for a
// project whose repositories run ci.
func DrafterGuide(ci string) (string, error) {
	guide, rest, _ := strings.Cut(drafterGuide, drafterCIHeading)
	for section := range strings.SplitSeq(rest, drafterCIHeading) {
		if name, text, _ := strings.Cut(section, "\n"); name == ci {
			return guide + "## CI\n" + strings.TrimRight(text, "\n") + "\n", nil
		}
	}
	return "", fmt.Errorf("the drafter's guide has no workflow for the CI system %q", ci)
}

// DraftPrompt is what try n of a draft is asked. why is what was wrong with the
// draft it goes on from; empty for the first.
func DraftPrompt(guide string, need TemplateNeed, n int, why string) (string, error) {
	part, ok := need.Part()
	if !ok {
		return "", fmt.Errorf("%s: template.for names no part of the plan", PlanNeedsTemplateFile)
	}
	text, err := yaml.Marshal(part)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "You draft a template for a software factory. Your guide:\n\n%s\n", strings.TrimSpace(guide))
	fmt.Fprintf(&b, "\n# What to draft\n\nFramework `%s`, for the type `%s`, and a Standard for it. What it has to be good for:\n\n%s\n",
		need.Template.Name, part.Type, strings.TrimSpace(need.Template.What))
	fmt.Fprintf(&b, "\nThe part of the plan that needs it:\n\n```yaml\n%s```\n", text)
	if len(need.Template.Over) > 0 {
		b.WriteString("\nWhy what is installed won't do:\n\n")
		for _, name := range slices.Sorted(maps.Keys(need.Template.Over)) {
			fmt.Fprintf(&b, "- %s: %s\n", name, oneParagraph(need.Template.Over[name]))
		}
	}
	fmt.Fprintf(&b, "\nThis is try %d of at most %d.", n, MaxDraftTries)
	if why != "" {
		fmt.Fprintf(&b, " The draft in %[1]s/ was refused. Read it, and the output under %[1]s/proof/ when it is there, "+
			"and put right what is wrong rather than start over:\n\n%[2]s\n", PlanDraftDir, strings.TrimSpace(why))
	}
	fmt.Fprintf(&b, "\nWrite the draft in %s/ and change nothing else. Don't commit or push: thopus-agent does. End your "+
		"reply with a short summary, in a few plain sentences: what the template is for, and what it can't do yet.\n", PlanDraftDir)
	return b.String(), nil
}
