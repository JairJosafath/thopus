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
	"net/netip"
	"slices"
	"strings"
)

// The fence: the rules that keep agents inside their Unit and off the
// cluster (docs/design.md, "The fence" and "The CI fence"). The paths no
// agent may change, the operator's own files, and the private address
// ranges HTTPS egress never reaches live here, so one file guards them
// (docs/plans/done/self-hosting.md, step 2).

// identityFile is where a Unit's identity, and a shared repository's, is
// (scaffold.IdentityPath).
const identityFile = ".thopus.yaml"

// AgentNeverPaths are the protected paths no agent may change, even through a
// Standard change: the agents' own rules, the platform's contract, and what
// configures the agents' Claude Code (the subagents in .claude/agents/,
// settings and hooks, CLAUDE.md, MCP servers), so a change can't rewrite the
// agents that check it (#259). They hold at the repository's root and in the
// folder of each Unit that shares it, where the Unit's own guides are (#660).
var AgentNeverPaths = []string{"AGENTS.md", "docs/agents/", identityFile, ".claude/", "CLAUDE.md", ".mcp.json"}

// neverPath reports whether p is under AgentNeverPaths, at the repository's
// root or in any folder of it. Outside the root it means something only for a
// protected path: an app's own pkg/AGENTS.md is the app's.
func neverPath(p string) bool {
	for {
		if coveredByAny(AgentNeverPaths, p) {
			return true
		}
		_, rest, ok := strings.Cut(p, "/")
		if !ok {
			return false
		}
		p = rest
	}
}

// OperatorPaths are the operator's own files in every Unit, whatever its
// CI system: the identity file and the dev container.
var OperatorPaths = []string{identityFile, ".devcontainer/"}

// AgentProtectedPaths returns the paths agents may not change in a Unit:
// the platform's for its CI system and its Standard's, sorted and without
// duplicates.
func AgentProtectedPaths(ci CI, standard []string) []string {
	return sortedPaths(PlatformProtectedPaths(ci), standard)
}

// PrivateRanges are the addresses the fences keep agents and CI jobs from over
// HTTPS: the cluster's pods, services and nodes, and anything else on a
// private network (docs/design.md, "The fence" and "The CI fence"). more are
// the install's own (--closed-range, ClosedRanges), which only ever add: the
// four are always there, first (#756).
func PrivateRanges(more ...string) []string {
	ranges := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"}
	for _, r := range more {
		if !slices.Contains(ranges, r) {
			ranges = append(ranges, r)
		}
	}
	return ranges
}

// closableRanges are the blocks an install may close besides PrivateRanges,
// each whole or in part: the IPv4 blocks the internet doesn't route, which
// clusters and private networks use when the four run out. The chart's
// thopus.closedRanges helper holds the same list (hack/chart-closed-ranges_test.sh).
var closableRanges = []string{"100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
	"203.0.113.0/24", "240.0.0.0/4"}

// ClosedRanges checks the ranges an install closes besides PrivateRanges
// (--closed-range, #756): each an IPv4 address block written from its first
// address, inside a block no public site is in. A public one is refused: it
// would cut the agents off from sites they need, with nothing private behind
// it. One inside PrivateRanges is closed already and changes nothing.
func ClosedRanges(entries []string) ([]string, error) {
	allowed := PrivateRanges(closableRanges...)
	for _, entry := range entries {
		block, err := netip.ParsePrefix(entry)
		if err != nil || !block.Addr().Is4() {
			return nil, fmt.Errorf("closed range %q: not an IPv4 address block, such as 100.64.0.0/10", entry)
		}
		if first := block.Masked(); first != block {
			return nil, fmt.Errorf("closed range %q: the block starts at another address; write %s", entry, first)
		}
		if !blockInsideAny(allowed, block) {
			return nil, fmt.Errorf("closed range %q: reaches public addresses; want a block inside %s", entry,
				strings.Join(allowed, ", "))
		}
	}
	return slices.Clone(entries), nil
}

// blockInsideAny reports whether block lies whole inside one of ranges.
func blockInsideAny(ranges []string, block netip.Prefix) bool {
	return slices.ContainsFunc(ranges, func(r string) bool {
		outer := netip.MustParsePrefix(r)
		return outer.Bits() <= block.Bits() && outer.Contains(block.Addr())
	})
}

// PrivateBlock reports whether cidr is an address block (10.96.0.10/32,
// 169.254.20.10/32) that lies inside one of PrivateRanges: an address the
// cluster's own services answer on, which is where cluster DNS runs (#1257).
func PrivateBlock(cidr string) bool {
	block, err := netip.ParsePrefix(cidr)
	if err != nil {
		return false
	}
	return blockInsideAny(PrivateRanges(), block)
}

// neverPathsCode is AgentNeverPaths as prose, each path in backticks.
func neverPathsCode() string { return pathsCode(AgentNeverPaths) }

// pathsCode is paths as prose, each in backticks.
func pathsCode(paths []string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = "`" + p + "`"
	}
	return joinAnd(quoted)
}

// PersonPathsTouched are the changed paths under person, the paths the Git
// host takes from no agent (CI.PersonPaths, #756).
func PersonPathsTouched(changed, person []string) []string {
	var out []string
	for _, p := range changed {
		if coveredByAny(person, p) {
			out = append(out, p)
		}
	}
	return out
}

// PersonPathsNote is the blocked note of a round whose change touches files
// only a person can push: which files, why the issue needs them in the
// agent's words, and what to do. The Task ends on it at once, since no more
// rounds can push them.
func PersonPathsNote(touched []string, reason string) string {
	note := fmt.Sprintf("a person must change %s on main: the Git host takes no change to it from an agent, so "+
		"nothing of this round was kept. Make that change, then give the issue back to the agents.", pathsCode(touched))
	if room := MaxBlockedNote - len(note) - len(personPathsWhy); room > 0 {
		if reason = ClipSentences(strings.Join(strings.Fields(reason), " "), room); reason != "" {
			note += personPathsWhy + reason
		}
	}
	return note
}

const personPathsWhy = " Why the issue needs it, in the agent's words: "

// renderPersonPaths is problem.md's section on the paths only a person can
// change on the Problem's Git host (#756); nothing on a host with none.
func renderPersonPaths(person []string) string {
	if len(person) == 0 {
		return ""
	}
	return fmt.Sprintf("\n## What only a person can change\n\nThe Problem's Git host takes no change to %s from an "+
		"agent. So no agents' issue asks for one, and none names such a file in its title or acceptance "+
		"criteria: a Task on it ends at once, and waits for a person. When the work needs one, make it an issue "+
		"of its own labelled `%s` that names each file and says exactly what to change in it, and plan the "+
		"agents' issues so that their work merges and passes its checks without it. Say in `%s` that the "+
		"person has it to do.\n", pathsCode(person), LabelByHand, PlanSummaryFile)
}

// PersonPathNamed returns the first path under person that text names, as
// NeverPathNamed does for AgentNeverPaths.
func PersonPathNamed(text string, person []string) string { return pathNamed(text, person) }

// renderNeverPaths is problem.md's section on the paths no issue may change
// (docs/plans/done/out-of-reach-asks.md, decision 2).
func renderNeverPaths() string {
	return fmt.Sprintf("\n## What no issue can change\n\n%s, at a repository's root and in a Unit's folder, are the agents' rules and the platform's settings: "+
		"a person changes them (the Standard's own release changes `.claude/agents/` and `docs/agents/`), "+
		"never a pull request. So no issue asks "+
		"to change them, and none names them in its title or acceptance criteria. When a **new** prompt or "+
		"request asks for such a change, file no issue for it: say what wasn't planned in `%s` and why, and "+
		"where it can go instead, in `%s`; skip such a request saying why. Notes for the agents go in `%s` "+
		"in the Unit's folder, or at the root of a repository it has to itself, which the Unit's agents read "+
		"and its issues may write.\n",
		neverPathsCode(), PlanSummaryFile, PlanChoicesFile, ProjectNotesPath)
}

// NeverPathNamed returns the first path under AgentNeverPaths that text names
// as a word (AGENTS.md, docs/agents/reviewer.md, .thopus.yaml, with or
// without backticks), as written, or "" when it names none. A file of the
// same name elsewhere (pkg/AGENTS.md) is not under them.
func NeverPathNamed(text string) string { return pathNamed(text, AgentNeverPaths) }

// pathNamed returns the first of paths, or path under one of them, that text
// names as a word, as written, or "".
func pathNamed(text string, paths []string) string {
	if spans := pathSpans(text, paths); len(spans) > 0 {
		return text[spans[0][0]:spans[0][1]]
	}
	return ""
}

// withoutNeverPaths is text with each path under AgentNeverPaths it names
// put as "a protected file", so a stand-in title asks for no such change.
func withoutNeverPaths(text string) string {
	spans := pathSpans(text, AgentNeverPaths)
	for _, s := range slices.Backward(spans) {
		start, end := s[0], s[1]
		if start > 0 && end < len(text) && text[start-1] == '`' && text[end] == '`' {
			start, end = start-1, end+1
		}
		text = text[:start] + "a protected file" + text[end:]
	}
	return text
}

// pathSpans finds each path under paths that text names as a
// word, ordered by where it starts, with the "./" written before it; a
// directory's span runs to the end of the path written under it.
func pathSpans(text string, paths []string) [][2]int {
	var spans [][2]int
	for _, p := range paths {
		base := strings.TrimSuffix(p, "/")
		dir := base != p
		for from := 0; ; {
			i := strings.Index(text[from:], base)
			if i < 0 {
				break
			}
			start := from + i
			end := start + len(base)
			from = start + 1
			left := start
			if left >= 2 && text[left-2:left] == "./" {
				left -= 2
			}
			if left > 0 && isPathByte(text[left-1]) {
				continue
			}
			if dir && end < len(text) && text[end] == '/' {
				for end < len(text) && isPathByte(text[end]) {
					end++
				}
				for text[end-1] == '.' {
					end--
				}
			} else if !wordEnds(text[end:]) {
				continue
			}
			spans = append(spans, [2]int{left, end})
		}
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	return spans
}

// wordEnds says whether a path ends where rest starts: at the end, before a
// byte no path holds, or before dots that end a sentence ("AGENTS.md...").
func wordEnds(rest string) bool {
	rest = strings.TrimLeft(rest, ".")
	return rest == "" || !isPathByte(rest[0])
}

// isPathByte says whether c may stand inside a path.
func isPathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '_' || c == '-' || c == '.' || c == '/'
}

// ProtectedTouched are the files that protected names: a path itself, a
// folder's (ending in "/") files, or a glob's matches (*, any run of
// characters).
func ProtectedTouched(files, protected []string) []string {
	var out []string
	for _, f := range files {
		if slices.ContainsFunc(protected, func(p string) bool {
			return f == p || strings.HasSuffix(p, "/") && strings.HasPrefix(f, p) || matchGlob(p, f)
		}) {
			out = append(out, f)
		}
	}
	return out
}
