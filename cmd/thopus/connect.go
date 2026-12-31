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
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/JairJosafath/thopus/internal/outside"
)

// thopus connect and disconnect: a person's machine and the accounts it works
// as (docs/plans/done/plan-with-your-own-ai.md). A code or a token is asked for and
// never an argument: a shell keeps those, and other programs can read them. So
// no message here repeats what was typed after the command either.

const connectUsage = `Usage:
  thopus connect URL ACCOUNT -operator LOGIN [-provider github|gitlab] [-token]
  thopus disconnect [ACCOUNT] [-url URL]

connect lets this machine work as ACCOUNT on the Git host at URL. Account
settings, Agents acting for you, shows the line and a one-time code; thopus
asks for the code, without showing it, and makes the account's token with it.
On GitHub, on GitLab and with -token there is no code: it asks for a token of
the account. The connection is one file in your own configuration folder,
which only you can read. An AI that runs as you can read it as well.

disconnect takes the connection off this machine. To end the token itself,
press Stop in Account settings; on GitHub and GitLab, delete it there.
`

// person parses the arguments of a person's command, flags wherever they stand,
// and returns the other words. The flag package's error quotes the argument.
func person(args []string, d deps, define func(*flag.FlagSet)) ([]string, error) {
	flags := flag.NewFlagSet(program, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	define(flags)
	var words []string
	for {
		if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprint(d.stderr, connectUsage+"\nFlags:\n")
			flags.SetOutput(d.stderr)
			flags.PrintDefaults()
			return nil, err
		} else if err != nil {
			return nil, errArguments
		}
		if flags.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, flags.Arg(0)), flags.Args()[1:]
	}
}

// errArguments is about arguments that aren't repeated.
var errArguments = errors.New("these are not its arguments; thopus connect -h shows them. A code or a token is never " +
	"one: thopus asks for it. If you typed one here, your shell may keep it, so make a new one")

// runPerson runs connect or disconnect and returns the exit code.
func runPerson(ctx context.Context, cmd string, args []string, d deps) int {
	do := connect
	if cmd == "disconnect" {
		do = disconnect
	}
	err := do(ctx, args, d)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		_, _ = fmt.Fprintf(d.stderr, "thopus %s: %v\n", cmd, err)
		if errors.Is(err, errArguments) {
			return 2
		}
		return 1
	}
	return 0
}

func connect(ctx context.Context, args []string, d deps) error {
	var operator, provider string
	var token bool
	words, err := person(args, d, func(f *flag.FlagSet) {
		f.StringVar(&operator, "operator", "", "the operator's `login` on the Git host: an offer counts only from it")
		f.StringVar(&provider, "provider", "",
			"github or gitlab, for a host of your own; github.com and gitlab.com are known")
		f.BoolVar(&token, "token", false, "ask for a token of the account, not for a one-time code")
	})
	if err != nil {
		return err
	}
	if len(words) != 2 {
		return errArguments
	}
	c, err := outside.NewConnection(words[0], words[1], operator, provider)
	if err != nil {
		return err
	}
	store, err := d.store()
	if err != nil {
		return err
	}
	coded := c.HasCodes() && !token
	ask := "The one-time code (it isn't shown): "
	if !coded {
		ask = "A token of the account (it isn't shown): "
	}
	if c.Exposed() {
		_, _ = fmt.Fprintln(d.stderr, "The address is on http, on another machine: who is on the way can read what is sent. "+
			"Prefer https, or a forward to this machine.")
	}
	secret, err := readSecret(ctx, d, ask)
	if err != nil {
		return err
	}
	if err := outside.Connect(ctx, d.hosts, store, c, secret, coded); err != nil {
		return err
	}
	_, err = fmt.Fprintf(d.stdout, `Connected as %s.
The connection is in %s, which only you can read.

Give your AI the tools of thopus, such as Claude Code:
  claude mcp add --scope user thopus -- thopus mcp
Then tell it, in a folder for its work: Plan what thopus has for me

To take it away: thopus disconnect %s
`, c, store.Path(), c.Account)
	return err
}

func disconnect(_ context.Context, args []string, d deps) error {
	at := ""
	words, err := person(args, d, func(f *flag.FlagSet) {
		f.StringVar(&at, "url", "", "the Git host, when two have such an account")
	})
	if err != nil {
		return err
	}
	if len(words) > 1 {
		return errArguments
	}
	account := ""
	if len(words) == 1 {
		account = words[0]
	}
	store, err := d.store()
	if err != nil {
		return err
	}
	all, err := store.Load()
	if err != nil {
		return err
	}
	found := choose(all, account, at)
	if len(found) != 1 {
		if len(all) == 0 {
			return errors.New("this machine has no connection")
		}
		return fmt.Errorf("that names %d connections; name one, and its -url when two have the same account: %s", len(found),
			strings.Join(names(all), ", "))
	}
	if err := store.Remove(found[0]); err != nil {
		return err
	}
	_, err = fmt.Fprintf(d.stdout, "Disconnected %s: this machine has its token no more.\n"+
		"The token still works. To end it, press Stop in Account settings, Agents acting for you; "+
		"on GitHub and GitLab, delete it there.\n", found[0])
	return err
}

// choose are the connections of account, "" for any, on the host at, "" for any.
func choose(all []outside.Connection, account, at string) []outside.Connection {
	return slices.DeleteFunc(slices.Clone(all), func(c outside.Connection) bool {
		return account != "" && !strings.EqualFold(c.Account, account) || at != "" && c.URL != strings.TrimRight(at, "/")
	})
}

func names(all []outside.Connection) []string {
	out := make([]string, 0, len(all))
	for _, c := range all {
		out = append(out, c.String())
	}
	return out
}

// store is where the person's connections are.
func (d deps) store() (outside.Store, error) {
	dir, err := d.configDir()
	if err != nil {
		return outside.Store{}, fmt.Errorf("where is your configuration folder? %w", err)
	}
	return outside.Store{Dir: filepath.Join(dir, program)}, nil
}

// maxSecret is the longest line readSecret takes.
const maxSecret = 4096

// readSecret asks for a line: without echo on a terminal, else as it stands on
// standard input, for a script.
func readSecret(ctx context.Context, d deps, ask string) (string, error) {
	_, _ = fmt.Fprint(d.stderr, ask)
	defer func() { _, _ = fmt.Fprintln(d.stderr) }()
	if f, ok := d.stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return readHidden(ctx, int(f.Fd()))
	}
	line, err := bufio.NewReader(io.LimitReader(d.stdin, maxSecret)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return line, nil
}

// readHidden is term.ReadPassword that ctx ends, with the terminal as it was.
func readHidden(ctx context.Context, terminal int) (string, error) {
	before, err := term.GetState(terminal)
	if err != nil {
		return "", err
	}
	type answer struct {
		line []byte
		err  error
	}
	read := make(chan answer, 1)
	go func() {
		line, err := term.ReadPassword(terminal)
		read <- answer{line, err}
	}()
	select {
	case a := <-read:
		return string(a.line), a.err
	case <-ctx.Done():
		return "", errors.Join(ctx.Err(), term.Restore(terminal, before))
	}
}

// credentialConfig are the settings of a clone that make git, there and for c's
// host alone, ask thopus git-credential and no other helper. The token goes to
// git through the pipe git opens for it, and stands in no argument, no variable
// and no file of the clone.
func credentialConfig(self string, c outside.Connection) []string {
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	key := "credential." + u.Scheme + "://" + u.Host + "."
	return []string{
		"-c", key + "helper=",
		"-c", key + "helper=!" + strings.Join([]string{quote(filepath.ToSlash(self)), "git-credential", "-url", quote(c.URL),
			"-account", quote(c.Account)}, " "),
		"-c", key + "username=" + c.Account,
	}
}

// gitCredential answers git as a credential helper does (gitcredentials(7)): get
// prints the token of the connection that the flags name, when git asks for its
// host over its scheme. store and erase do nothing: thopus disconnect does.
func gitCredential(args []string, d deps) error {
	var at, account string
	words, err := person(args, d, func(f *flag.FlagSet) {
		f.StringVar(&at, "url", "", "")
		f.StringVar(&account, "account", "", "")
	})
	if err != nil || len(words) != 1 {
		return errors.New("git calls this, in a clone that thopus made")
	}
	if words[0] != "get" {
		return nil
	}
	asked := map[string]string{}
	for lines := bufio.NewScanner(d.stdin); lines.Scan() && lines.Text() != ""; {
		key, value, _ := strings.Cut(lines.Text(), "=")
		asked[key] = value
	}
	store, err := d.store()
	if err != nil {
		return err
	}
	all, err := store.Load()
	if err != nil {
		return err
	}
	found := choose(all, account, at)
	if at == "" || account == "" || len(found) != 1 || !found[0].For(asked["protocol"], asked["host"]) {
		// Without quit, git would go on to ask the person.
		_, err = fmt.Fprint(d.stdout, "quit=1\n")
		return err
	}
	_, err = fmt.Fprintf(d.stdout, "username=%s\npassword=%s\n", found[0].Account, found[0].Token)
	return err
}
