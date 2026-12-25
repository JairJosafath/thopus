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
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

const templatesUsage = `Usage:
  thopus templates [list] [-f FILE] [-list LIST]
  thopus templates add [-f FILE] [-list LIST] [-o FILE] NAME[@VERSION]
  thopus templates used [-f FILE] [-list LIST]

Templates people share, each version proven by tests (docs/shared-templates.md).
list shows them with the result and the date of their proof. add shows what
a template tells agents, asks a person for a yes, and prints the catalog
entries for kubectl apply. used says what the list says now of the entries a
project has, and exits with 1 when one is withdrawn.

FILE is what kubectl get -o yaml printed of the project's catalog. thopus
itself reaches no cluster.
`

// templatesDeps are what thopus templates reaches the world through.
type templatesDeps struct {
	// fetch reads a folder of a repository at a pinned ref.
	fetch func(ctx context.Context, repoURL, ref, dir string, creds *ports.Credentials) (templatelist.Tree, error)
	// list reads a list's address.
	list func(ctx context.Context, address string) ([]byte, error)
	// terminal reports whether a person can type at stdin.
	terminal func() bool
}

// errAct is a used that ran and found something to act on.
var errAct = errors.New("an entry needs a look")

// templatesIn are the flags of thopus templates.
type templatesIn struct {
	file, list, out string
	what            string
}

func runTemplates(ctx context.Context, args []string, d deps) int {
	cmd := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("thopus templates "+cmd, flag.ContinueOnError)
	flags.SetOutput(d.stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprint(d.stderr, templatesUsage+"\nFlags:\n")
		flags.PrintDefaults()
	}
	var in templatesIn
	flags.StringVar(&in.file, "f", "", "what kubectl get -o yaml printed of the project and its catalog; add and used "+
		"read "+objectsFile+" unless set")
	flags.StringVar(&in.list, "list", "", "the list to read, an address or a file, in place of the project's own")
	flags.StringVar(&in.out, "o", "", "add: the file to write the catalog entries to, in place of printing them")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	in.what = flags.Arg(0)
	var err error
	switch {
	case cmd == "list" && flags.NArg() == 0:
		err = listTemplates(ctx, in, d)
	case cmd == "used" && flags.NArg() == 0:
		err = usedTemplates(ctx, in, d)
	case cmd == "add" && flags.NArg() == 1:
		err = addTemplate(ctx, in, d)
	default:
		flags.Usage()
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "thopus templates %s: %v\n", cmd, err)
		return 1
	}
	return 0
}

func readInstalled(file string) (templatelist.Installed, error) {
	file = cmp.Or(file, objectsFile)
	data, err := os.ReadFile(file) //nolint:gosec // the person's own -f
	if err != nil {
		return templatelist.Installed{}, fmt.Errorf("%w; write it with kubectl get -o yaml "+
			"(docs/shared-templates.md), or name it with -f", err)
	}
	installed, err := templatelist.ReadInstalled(data)
	if err != nil {
		return templatelist.Installed{}, fmt.Errorf("%s: %w", file, err)
	}
	return installed, nil
}

// readList reads the list at address; ok is false for a project that reads
// none.
func readList(ctx context.Context, address string, d deps) (list templatelist.List, ok bool, err error) {
	if address == templatelist.None {
		_, err := fmt.Fprintln(d.stderr, "This project reads no list of shared templates.")
		return list, false, err
	}
	var data []byte
	if strings.Contains(address, "://") {
		data, err = d.templates.list(ctx, address)
	} else {
		data, err = os.ReadFile(address) //nolint:gosec // the person's own list
	}
	if err != nil {
		return list, false, fmt.Errorf("read the list: %w", err)
	}
	list, err = templatelist.Parse(data)
	return list, err == nil, err
}

func listTemplates(ctx context.Context, in templatesIn, d deps) error {
	address := cmp.Or(in.list, templatelist.Public)
	if in.list == "" && in.file != "" {
		installed, err := readInstalled(in.file)
		if err != nil {
			return err
		}
		address = installed.List
	}
	list, ok, err := readList(ctx, address, d)
	if err != nil || !ok {
		return err
	}
	if len(list.Templates) == 0 {
		_, err := fmt.Fprintln(d.stdout, "The list has no templates yet.")
		return err
	}
	for i, t := range list.Templates {
		if i > 0 {
			_, _ = fmt.Fprintln(d.stdout)
		}
		if err := printTemplate(d.stdout, t); err != nil {
			return err
		}
	}
	return nil
}

func printTemplate(out io.Writer, t templatelist.Template) error {
	_, _ = fmt.Fprintf(out, "%s: %s\n", t.Name, oneLine(t.Description))
	if t.Withdrawn != "" {
		_, _ = fmt.Fprintf(out, "  WITHDRAWN: %s\n", oneLine(t.Withdrawn))
	}
	needs := "nothing more than thopus"
	if len(t.Needs) > 0 {
		needs = oneLine(strings.Join(t.Needs, "; "))
	}
	makes := "no app of its own"
	if len(t.Types) > 0 {
		makes = strings.Join(t.Types, " or ") + ", about " + oneLine(strings.Join(t.About, ", "))
	}
	_, _ = fmt.Fprintf(out, "  from %s, licence %s\n  makes: %s\n  needs: %s\n", t.Repository, t.License, makes, needs)
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, v := range t.Versions {
		date := "-"
		if v.Proof != nil {
			date = v.Proof.Date
		}
		_, _ = fmt.Fprintf(table, "  %s\t%s\t%s\n", v.Ref, date, oneLine(v.Result()))
	}
	return table.Flush()
}

// oneLine is somebody else's text on one line of a table.
func oneLine(text string) string {
	return templatelist.Printable(strings.Join(strings.Fields(text), " "))
}

func usedTemplates(ctx context.Context, in templatesIn, d deps) error {
	installed, err := readInstalled(in.file)
	if err != nil {
		return err
	}
	address := cmp.Or(in.list, installed.List)
	list, ok, err := readList(ctx, address, d)
	if err != nil || !ok {
		return err
	}
	uses := templatelist.Uses(installed, list, address)
	if len(uses) == 0 {
		_, err := fmt.Fprintf(d.stdout, "%s uses no shared template.\n", installed.Project)
		return err
	}
	bad := false
	table := tabwriter.NewWriter(d.stdout, 0, 0, 2, ' ', 0)
	for _, u := range uses {
		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\n", u.Entry, oneLine(u.From), oneLine(u.Says))
		bad = bad || u.Bad
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if bad {
		return errAct
	}
	return nil
}

func addTemplate(ctx context.Context, in templatesIn, d deps) error {
	installed, err := readInstalled(in.file)
	if err != nil {
		return err
	}
	address := cmp.Or(in.list, installed.List)
	list, ok, err := readList(ctx, address, d)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("so there is nothing to add; name a list with -list")
	}
	t, v, err := list.Pick(in.what)
	if err != nil {
		return err
	}
	tree, err := fetchTemplate(ctx, d, t.Repository, v.Proof.Commit, t.Path)
	if err != nil {
		return err
	}
	entries, err := templatelist.Entries(t, v, tree, installed.Project, address)
	if err != nil {
		return fmt.Errorf("%s@%s: %w", t.Name, v.Ref, err)
	}
	reviews := make([]templatelist.Review, 0, len(entries))
	known := true
	for _, e := range entries {
		was := installed.Find(e.Kind, e.Object.GetName())
		r, err := templatelist.Compare(e, was, guidesBefore(ctx, d, was))
		if err != nil {
			return err
		}
		known = known && r.Known
		reviews = append(reviews, r)
	}
	_ = printTemplate(d.stderr, t)
	_, _ = fmt.Fprintf(d.stderr, "\n%s@%s, commit %s, proven on %s with thopus %s.\n\n", t.Name, v.Ref, v.Proof.Commit,
		v.Proof.Date, oneLine(v.Proof.Release))
	for _, r := range reviews {
		_, _ = fmt.Fprintln(d.stderr, r)
	}
	if !known {
		if err := askPerson(t.Name, d); err != nil {
			return err
		}
	}
	return writeEntries(entries, in.out, d)
}

// guidesBefore is what the installed entry tells agents, or nil when that
// can't be read any more: then a person reads all of the new one.
func guidesBefore(ctx context.Context, d deps, was *templatelist.Entry) map[string]string {
	if was == nil {
		return nil
	}
	src := was.Source()
	if src.URL == "" {
		return nil
	}
	files, err := fetchTemplate(ctx, d, src.URL, src.Ref, src.Path)
	if err != nil {
		return nil
	}
	return was.AcceptedGuides(files)
}

// askPerson takes a person's yes, typed at a terminal: there is no flag for
// it, and thopus mcp has no tool for it.
func askPerson(name string, d deps) error {
	if !d.templates.terminal() {
		return errors.New("a person has to read this and say yes at a terminal; an agent may not")
	}
	_, _ = fmt.Fprintf(d.stderr, "Agents will follow the instructions above. If you read them and agree, type %s: ", name)
	line, err := bufio.NewReader(d.stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if strings.TrimSpace(line) != name {
		return errors.New("not accepted, so nothing was written")
	}
	return nil
}

func writeEntries(entries []templatelist.Entry, file string, d deps) error {
	var b strings.Builder
	for i, e := range entries {
		if i > 0 {
			b.WriteString("---\n")
		}
		data, err := e.Manifest()
		if err != nil {
			return err
		}
		b.Write(data)
	}
	if file == "" {
		_, err := io.WriteString(d.stdout, b.String())
		return err
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil { //nolint:gosec // for kubectl, no secret
		return err
	}
	_, err := fmt.Fprintf(d.stderr, "Wrote %s. Install it with: kubectl apply -f %s\n", file, file)
	return err
}

// fetchTemplate reads a template without a credential, but for a repository
// on the person's own Git host (THOPUS_GIT_HOST).
func fetchTemplate(ctx context.Context, d deps, repoURL, ref, dir string) (templatelist.Tree, error) {
	var creds *ports.Credentials
	if d.getenv(outside.HostVar) != "" {
		bound, err := outside.CredentialHost(d.getenv)
		if err != nil {
			return nil, err
		}
		if bound.Check(repoURL) == nil {
			c, err := outside.Credential(ctx, d.getenv, d.runner, bound, repoURL)
			if err != nil {
				return nil, err
			}
			creds = &c
		}
	}
	return d.templates.fetch(ctx, repoURL, ref, dir, creds)
}

// maxList bounds a list's size.
const maxList = 4 << 20

// getList reads a list over https, or over http from the machine itself, with
// no credential.
func getList(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.User != nil {
		return nil, errors.New("its address is no plain URL")
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return nil, fmt.Errorf("%s is not an https address", address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: sameOrigin}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", address, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxList+1))
	if err == nil && len(data) > maxList {
		return nil, fmt.Errorf("%s is larger than %d bytes", address, maxList)
	}
	return data, err
}

// realTemplates are main's templatesDeps.
func realTemplates(terminal func() bool) templatesDeps {
	return templatesDeps{fetch: git.Client{}.FetchTemplate, list: getList, terminal: terminal}
}
