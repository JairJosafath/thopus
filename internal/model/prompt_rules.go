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
	"fmt"
	"strconv"
	"strings"
)

// The rules the factory owns, which the agents' prompts state and nothing
// else does (#555, #546's recommendation 8): how a protected file changes,
// what a Standard change may do, what CI runs on a change, and how a
// reviewer sorts its findings. A Standard's role guides and AGENTS.md refer
// to the prompt for them instead of restating them, so a rule changes in one
// place; scaffold's TestNoPromptRuleInAStandard holds every Standard to it.

// ImplementProtectedRule is what an implementer of an issue is told about
// protected files: a change one needs moves to a Standard change. never
// names the paths no Standard change may touch, as prose.
func ImplementProtectedRule(protected []string, base, never string) string {
	return fmt.Sprintf(`Protected files: %[1]s.
If the issue truly needs a change to one of them, make it in the same work. The
runner moves that edit to a proposal branch, and a separate Task merges it as a
Standard change. The protected change merges first, so it must work on %[2]s without
the rest of your work: do not have it call a file only this branch has, but use a
hook that does nothing until the rest lands, such as a Makefile target that skips
a step whose file isn't there yet (your role guide may name this stack's).
The rest of your work merges after it and may rely on it. End your summary with a line
"Standard change: <why the issue needs it>". Never change %[3]s;
no Standard change can. This holds even if your role guide or AGENTS.md says to stop
or to leave such files alone.
`, strings.Join(protected, ", "), base, never)
}

// ImplementPersonPathsRule is what an implementer is told, before it starts,
// about the paths its Git host takes from no agent (CI.PersonPaths, #756).
// blocked is the line it stops on purpose with.
func ImplementPersonPathsRule(person []string, blocked string) string {
	return fmt.Sprintf(`Only a person can change %[1]s: this Git host refuses an agent's push that
does, on any branch, so no Standard change can carry it either. Settle first, before
any other work, whether the issue needs such a change. If it does, change nothing and
stop on purpose: end your summary with a line %[2]q that names each file, says exactly
what a person must change in it, and why the issue needs it. A round that changes one
of these files is lost whole.
`, strings.Join(person, ", "), blocked)
}

// ImplementStandardChangeRule is what the implementer of a Standard change,
// a Task gated to the allowed protected paths, is told it may do.
func ImplementStandardChangeRule(allowed []string, check, base string) string {
	return fmt.Sprintf(`This Task carries a Standard change, a change to files that are normally protected.
The issue names the proposal branch. Start with
git merge origin/standard/<task>, using the branch the issue names, then finish the
work the issue asks for.
Change %[1]s. Change another file only where %[2]q fails without it, such
as a test that checks what %[1]s produce, and only that file's lines the
change makes wrong; never weaken or remove a check. Change no other protected
file, and do not propose another Standard change. The pull request names every
file you change besides %[1]s.
A Standard change weakens no check: it removes or skips no target, test, lint
rule or CI job, not even for some changes. If the issue can't be met without
that, don't put %[1]s back as on %[3]s: stop on purpose as said below, naming
the rule and what the issue's author can do instead (for CI that runs the full
check less often: the Unit's checks setting, BeforeRelease). A round that
leaves %[1]s as on %[3]s ends the Task: it has nothing to merge.
This holds even if your role guide or AGENTS.md says to stop or to leave such files alone.
`, strings.Join(allowed, ", "), check, base)
}

// ReviewProtectedRule is what the reviewer of a normal pull request is told
// about protected files.
func ReviewProtectedRule(protected []string) string {
	return fmt.Sprintf(`Protected files: %s. Changes to them come through a Standard change, a separate
Task, so do not require them in this pull request.
`, strings.Join(protected, ", "))
}

// ReviewStandardChangeRule is what the reviewer of a Standard change is told
// to hold it to. blocked is the line an implementer stops on purpose with.
func ReviewStandardChangeRule(allowed []string, check, base, branch, blocked string) string {
	return fmt.Sprintf(`This pull request carries a Standard change to %[1]s. Do not require new tests,
code or docs, whatever a guide says. %[2]q passing with the change, and these
four checks, decide. Require changes unless all four hold:
- it weakens no check: no target, test, lint rule or CI job removed or skipped;
- every file it changes besides %[1]s changes only what %[2]q fails on without
  it, such as a test that checks what %[1]s produce;
- %[3]s works with this change alone, without another branch;
- it does no more than its issue asks.
If the issue can't be met without breaking one of these four, say so in the
summary: which rule, and what the issue's author can do instead (for CI that
runs the full check less often: the Unit's checks setting, BeforeRelease),
and ask the implementer to stop on purpose with a %[5]q line saying both,
not to undo the change. Never approve a change that leaves %[1]s as on %[3]s:
it has nothing to merge.
The proposal branch named in the issue was only the starting point: %[4]s merged
it, and the proposal branch is never merged itself. Judge %[4]s alone; never ask
for the proposal branch to be changed.
`, strings.Join(allowed, ", "), check, base, branch, blocked)
}

// ImplementCheckRule is the implementer's rule for the check: run it until
// it passes, and what CI runs besides. beforeRelease is the Unit's checks
// setting BeforeRelease: CI runs only the light check on a change, so the
// implementer's own run is the change's only full check until a release.
func ImplementCheckRule(check, base string, beforeRelease bool) string {
	if beforeRelease {
		return fmt.Sprintf(`- Run %[1]q and fix every failure until it passes. Fix lint findings instead of
  silencing them. CI runs only the light check on each change (lint and the
  type or vet checks, no tests), and %[1]q only on the commit a release will
  be tagged at, so your run is the only full check this change gets until
  then. A failure it has here before your change that is this workspace's (a
  download, a service it can't reach) is not a blocker: fix what your change
  causes, and say in your summary which tests you could not run and why.
`, check)
	}
	return fmt.Sprintf(`- Run %[1]q and fix every failure until it passes. Fix lint findings instead of
  silencing them. %[2]s was green in CI when this Task started, so a failure it
  has here too, before your change, is this workspace's (a download, a service
  it can't reach), not a blocker: fix what your change causes, say so in your
  summary, and leave that one to CI, which runs the same check.
`, check, base)
}

// ReviewCheckRule is the reviewer's rule for what CI ran on the change; see
// ImplementCheckRule for beforeRelease.
func ReviewCheckRule(check, base string, beforeRelease bool) string {
	if beforeRelease {
		return fmt.Sprintf(`CI runs only the light check on this head (lint and the type or vet checks, no
tests), and %[2]q only on the commit a release will be tagged at: take the
tests' result from the implementer's summary, judge the tests in the diff
yourself, and run %[2]q when you doubt it. A failure of it that %[1]s has here
as well is the workspace's, not the change's.
`, base, check)
	}
	return fmt.Sprintf(`%[1]s was green in CI when this Task started, and CI runs %[2]q on this head
too: a failure of it that %[1]s has here as well is the workspace's, not the
change's.
`, base, check)
}

// ReviewHolesRule tells the reviewer of a build to sort its blocking
// findings (LastRoundHoles, #302).
func ReviewHolesRule() string {
	return `When you ask for changes, sort every blocking finding into one of two kinds,
and still say each in the summary:
- "introduced": a defect this change adds, or makes worse than on the base
  branch. One sentence each.
- "holes": a new hole in an area this change improves, which it neither opens
  nor widens: the base branch has it too, and the change still leaves the
  code strictly better. Draft each as an issue, as a follow-up: a title, a
  few sentences, and one to three "criteria". At most ` + strconv.Itoa(MaxHoles) + `.
Both kinds block this round, and the next round may close them. Once the
rounds run out, a change whose every finding is a hole merges, and its holes
are filed as ready issues; any "introduced" finding fails it to a person.
When in doubt, a finding is "introduced".
`
}

// PromptRules is every rule above, in each of its forms, with placeholders
// for what a job fills in: the text no Standard may restate.
func PromptRules() []string {
	paths := []string{"PATHS"}
	var rules []string
	for _, beforeRelease := range []bool{false, true} {
		rules = append(rules, ImplementCheckRule("CHECK", "BASE", beforeRelease),
			ReviewCheckRule("CHECK", "BASE", beforeRelease))
	}
	return append(rules,
		ImplementProtectedRule(paths, "BASE", "NEVER"),
		ImplementPersonPathsRule(paths, BlockedPrefix),
		ImplementStandardChangeRule(paths, "CHECK", "BASE"),
		ReviewProtectedRule(paths),
		ReviewStandardChangeRule(paths, "CHECK", "BASE", "BRANCH", BlockedPrefix),
		ReviewHolesRule())
}
