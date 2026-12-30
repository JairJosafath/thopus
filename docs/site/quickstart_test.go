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

package main

import (
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"text/template"
	"unicode/utf8"

	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

const (
	quickstartPage = "docs/getting-started/quickstart.md"
	agentPage      = "docs/getting-started/ai-agent.md"
	agentSetup     = "docs/getting-started/agent-setup.md"
	installPage    = "docs/getting-started.md"
)

// quickstart is the script the pages are about. It is found by its name: a Go
// test that spells out the path of a script must be in the table by which make
// test picks packages of the operator's module, and this module's tests are
// not among them.
func quickstart(t *testing.T, repo fs.FS) string {
	t.Helper()
	found, err := fs.Glob(repo, "*/quickstart.sh")
	if err != nil || len(found) != 1 {
		t.Fatalf("one quickstart.sh is wanted, found %q, %v", found, err)
	}
	return text(t, repo, found[0])
}

// text is a file, or for a pointer the page that has its text now: what a test
// asks of a page holds for the page that took it over.
func text(t *testing.T, repo fs.FS, name string) string {
	t.Helper()
	b, err := fs.ReadFile(repo, name)
	if err != nil {
		t.Fatal(err)
	}
	if to, _, ok := markdown.Moved(b); ok {
		file, _, _ := strings.Cut(to, "#")
		return text(t, repo, file)
	}
	return string(b)
}

func TestTextFollowsAPointer(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"docs/old.md": {Data: []byte("<!-- moved: docs/new.md#part -->\n# Old\n\n[New](new.md#part)\n")},
		"docs/new.md": {Data: []byte("# New\n\n## Part\n")},
	}
	for _, name := range []string{"docs/old.md", "docs/new.md"} {
		if got := text(t, repo, name); !strings.HasPrefix(got, "# New\n") {
			t.Errorf("%s reads %q", name, got)
		}
	}
}

// one is the only group of the pattern's first match.
func one(t *testing.T, s, pattern string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("nothing matches %s", pattern)
	}
	return m[1]
}

// TestQuickstartPagesFollowTheScript holds the three pages that run the
// quickstart script to the script: the release, the options, the variables and
// the names they give are its own (#681).
func TestQuickstartPagesFollowTheScript(t *testing.T) {
	t.Parallel()
	repo := os.DirFS(filepath.Join("..", ".."))
	script := quickstart(t, repo)
	header, _, _ := strings.Cut(script, "\nset -euo")

	branches := regexp.MustCompile(`(?m)^    (-[-a-z |]+)\) `).FindAllStringSubmatch(script, -1)
	options := make([]string, 0, len(branches))
	for _, m := range branches {
		options = append(options, strings.Split(m[1], " | ")...)
	}
	if !slices.Contains(options, "--down") {
		t.Fatalf("the script's options are read as %q", options)
	}
	defaults := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\w+=\$\{(THOPUS_\w+):-(.+)\}$`).FindAllStringSubmatch(script, -1) {
		defaults[m[1]] = m[2]
	}

	for _, page := range []string{quickstartPage, agentPage, agentSetup} {
		s := text(t, repo, page)
		sets := regexp.MustCompile(`(?m)^VERSION=(.*)$`).FindAllStringSubmatch(s, -1)
		if len(sets) == 0 {
			t.Errorf("%s sets no VERSION at the start of a line, where a release bumps it", page)
		}
		for _, m := range sets {
			if m[1] != defaults["THOPUS_VERSION"] {
				t.Errorf("%s sets VERSION=%s; the script installs %s", page, m[1], defaults["THOPUS_VERSION"])
			}
		}
		given := regexp.MustCompile("bash quickstart\\.sh (-[-a-z]+)|`(--[a-z-]+)`")
		for _, m := range given.FindAllStringSubmatch(s, -1) {
			if o := m[1] + m[2]; !slices.Contains(options, o) && o != "--context" {
				t.Errorf("%s gives the script %s; its options are %q", page, o, options)
			}
		}
		for _, name := range regexp.MustCompile(`\b(?:THOPUS|GHCR)_[A-Z_]+`).FindAllString(s, -1) {
			if !strings.Contains(header, name) {
				t.Errorf("%s names %s, which the script doesn't list", page, name)
			}
		}
	}

	// The install takes the wait's minutes too, when they are more than its least.
	wait := one(t, script, `(?m)^  WAIT_MINUTES=(\d+)$`)
	least := one(t, script, `--wait --timeout "\$\(\(WAIT_MINUTES > (\d+) \? WAIT_MINUTES : \d+\)\)m"`)
	if len(wait) < len(least) || wait < least {
		t.Fatalf("the script waits %s minutes by default, and %s at least for the install", wait, least)
	}

	// The names an agent looks for, and proves its work by.
	setup := text(t, repo, agentSetup)
	for _, want := range []string{
		"`" + defaults["THOPUS_CLUSTER_NAME"] + "`",
		"THOPUS_UI_PORT=" + defaults["THOPUS_UI_PORT"] + " ",
		"/dev/tcp/localhost/" + defaults["THOPUS_UI_PORT"] + ")",
		"-n " + defaults["THOPUS_PROJECT"] + " get tasks",
		strings.Replace(defaults["THOPUS_HOME"], "$HOME", "~", 1) + "/kubeconfig",
		"-u THOPUS_MODEL_KEY",
		"waits up to " + wait + " minutes for the install, " + wait + " for the plan",
	} {
		if !strings.Contains(setup, want) {
			t.Errorf("%s doesn't say %q, as the script has it", agentSetup, want)
		}
	}
	for _, name := range []string{
		one(t, script, `name=(\S+) agents="the stand-in`),
		one(t, script, `name=(\S+) agents="the chart's`),
	} {
		if s := text(t, repo, quickstartPage); !strings.Contains(s, "`"+name+"`") {
			t.Errorf("%s doesn't name the Problem %s that the script makes", quickstartPage, name)
		}
	}
	for _, line := range []string{"An idea became a merged change in ", ", with no model and no key"} {
		if !strings.Contains(script, line) || !strings.Contains(text(t, repo, quickstartPage), line) {
			t.Errorf("%s and the script's last words differ on %q", quickstartPage, line)
		}
	}
}

// TestQuickstartReadsTheSignIn runs the script's template over the Secret in each
// state the UI's server leaves it in, as kubectl does, and holds the link it makes
// to what the UI takes (#937). The script's own test has kubectl faked.
func TestQuickstartReadsTheSignIn(t *testing.T) {
	t.Parallel()
	repo := os.DirFS(filepath.Join("..", ".."))
	script := quickstart(t, repo)
	server := text(t, repo, "ui/account.mjs")

	secret := one(t, server, `(?m)^export const SECRET = '([\w-]+)'$`)
	for _, command := range []string{"get secret ", "patch secret "} {
		if !strings.Contains(script, "-n thopus-system "+command+secret+" ") {
			t.Errorf("the script doesn't %s%s, where the UI's server keeps its account", command, secret)
		}
	}

	decode := func(s string) (string, error) {
		b, err := base64.StdEncoding.DecodeString(s)
		return string(b), err
	}
	read, err := template.New("account").Funcs(template.FuncMap{"base64decode": decode}).
		Parse(one(t, script, `(?m)^ACCOUNT_TEMPLATE='(.*)'$`))
	if err != nil {
		t.Fatal(err)
	}
	encode := func(s string) any { return base64.StdEncoding.EncodeToString([]byte(s)) }
	code, made := rand.Text(), "2026-12-30T12:00:00.000Z"
	for name, c := range map[string]struct {
		secret map[string]any
		want   string
	}{
		"as the install makes it": {map[string]any{"type": "Opaque"}, "empty"},
		"with a code": {map[string]any{"data": map[string]any{
			"setup-code": encode(code), "created-at": encode(made), "signing-key": encode(rand.Text()),
		}}, "code " + made + " " + code},
		"with a password": {map[string]any{"data": map[string]any{
			"password-hash": encode(rand.Text()), "password-set-at": encode(made), "signing-key": encode(rand.Text()),
		}}, "claimed"},
	} {
		var got strings.Builder
		if err := read.Execute(&got, c.secret); err != nil || got.String() != c.want {
			t.Errorf("a Secret %s reads %q, %v; want %q", name, got.String(), err, c.want)
		}
		for key := range c.secret {
			data, _ := c.secret[key].(map[string]any)
			for field := range data {
				if !strings.Contains(server, "'"+field+"'") {
					t.Errorf("the UI's server writes no %s", field)
				}
			}
		}
	}

	link := one(t, script, `LINK="http://localhost:\$UI_PORT/(#\S+)\$got"`) + code
	takes := one(t, text(t, repo, "ui/src/k8s/account.ts"), `(?m)^const SETUP = /(.*)/$`)
	if !regexp.MustCompile(takes).MatchString(link) {
		t.Errorf("the script's link ends in %q; the UI takes %s", strings.TrimSuffix(link, code), takes)
	}
}

// TestAgentSetupStandsAlone: an agent reads the page as one raw file, so it
// must fit what a fetch returns whole, lead nowhere by a relative link, and be
// where the prompt says.
func TestAgentSetupStandsAlone(t *testing.T) {
	t.Parallel()
	repo := os.DirFS(filepath.Join("..", ".."))
	setup := text(t, repo, agentSetup)
	if n := utf8.RuneCountInString(setup); n >= 10000 {
		t.Errorf("%s has %d characters; it must stay under 10,000", agentSetup, n)
	}
	for _, m := range regexp.MustCompile(`\]\(([^)]+)\)`).FindAllStringSubmatch(setup, -1) {
		if !strings.HasPrefix(m[1], "#") && !strings.HasPrefix(m[1], "https://") {
			t.Errorf("%s links to %s, which leads nowhere from a downloaded file", agentSetup, m[1])
		}
	}
	files := regexp.MustCompile(`(?:/blob/main|githubusercontent\.com/\S+/v\$VERSION)/([\w./-]+)`)
	for _, m := range files.FindAllStringSubmatch(setup, -1) {
		if _, err := fs.Stat(repo, m[1]); err != nil {
			t.Errorf("%s sends the agent to %s: %v", agentSetup, m[1], err)
		}
	}
	prompt := one(t, text(t, repo, agentPage), "(?s)```text\n(.*?)```")
	for _, want := range []string{`"$RAW/v$VERSION/` + agentSetup + `"`, `"$RAW/main/` + agentSetup + `"`} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt of %s doesn't download %s", agentPage, want)
		}
	}
}

// TestAgentSetupInstallsAsTheGuide holds the install on a cluster of the
// person's own to the guide's commands, each with the cluster named.
func TestAgentSetupInstallsAsTheGuide(t *testing.T) {
	t.Parallel()
	repo := os.DirFS(filepath.Join("..", ".."))
	setup := text(t, repo, agentSetup)
	_, install, ok := strings.Cut(setup, "\n## 7. ")
	if !ok {
		t.Fatalf("%s has no step 7", agentSetup)
	}
	space := regexp.MustCompile(`\s*\\\n\s*|\s+`)
	guide := space.ReplaceAllString(text(t, repo, installPage), " ")
	commands := 0
	for line := range strings.SplitSeq(install, "\n") {
		if !strings.HasPrefix(line, "kubectl ") && !strings.HasPrefix(line, "helm ") || line == "helm version --short" ||
			strings.HasPrefix(line, "kubectl config get-contexts") {
			continue
		}
		named := strings.NewReplacer(`--context "$CONTEXT" `, "", `--kube-context "$CONTEXT" `, "").Replace(line)
		if named == line {
			t.Errorf("%s doesn't name the cluster: %s", agentSetup, line)
		}
		if strings.Contains(line, "--type=json") || strings.Contains(line, "sandbox.yaml") ||
			strings.Contains(line, " install ") {
			commands++
			if !strings.Contains(guide, space.ReplaceAllString(named, " ")) {
				t.Errorf("%s doesn't have this command of %s: %s", installPage, agentSetup, named)
			}
		}
	}
	if commands != 3 {
		t.Errorf("%s has %d of the guide's three install commands", agentSetup, commands)
	}
}

// TestDocsNameTheAgentSandboxOfTheScript: the install, the uninstall and the
// compatibility page name the version of Agent Sandbox that the quickstart
// script installs, so an update of the script that forgets a page fails (#693).
func TestDocsNameTheAgentSandboxOfTheScript(t *testing.T) {
	t.Parallel()
	repo := os.DirFS(filepath.Join("..", ".."))
	version := one(t, quickstart(t, repo), `(?m)^AGENT_SANDBOX_VERSION=(v[0-9.]+)$`)

	pages := []string{installPage}
	for _, pattern := range []string{"docs/getting-started/*.md", "docs/install/*.md"} {
		found, err := fs.Glob(repo, pattern)
		if err != nil || len(found) == 0 {
			t.Fatalf("no page matches %s: %v", pattern, err)
		}
		pages = append(pages, found...)
	}
	named := map[string]bool{}
	download := regexp.MustCompile(`agent-sandbox/releases/download/(v[0-9.]+)/`)
	for _, page := range pages {
		for _, m := range download.FindAllStringSubmatch(text(t, repo, page), -1) {
			named[page] = true
			if m[1] != version {
				t.Errorf("%s downloads Agent Sandbox %s; the script installs %s", page, m[1], version)
			}
		}
	}
	for _, page := range []string{installPage, "docs/install/uninstall.md"} {
		if !named[page] {
			t.Errorf("%s names no download of Agent Sandbox", page)
		}
	}

	const compatibility = "docs/reference/compatibility.md"
	row := one(t, text(t, repo, compatibility), `(?m)^(\|[^|\n]*Agent Sandbox[^|\n]*\|.*)$`)
	if got := one(t, row, `(v[0-9]+\.[0-9.]*[0-9])`); got != version {
		t.Errorf("%s has Agent Sandbox %s; the script installs %s", compatibility, got, version)
	}
}
