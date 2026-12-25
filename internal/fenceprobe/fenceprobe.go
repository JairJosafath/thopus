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
// Package fenceprobe is what the pods of the operator's check of the fence run
// (docs/plans/done/fence-noticed.md, #778): one listens, two dial it. It is part
// of the manager's binary, /manager fence-probe, so the check pulls no image
// of its own.
package fenceprobe

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// Command is the manager's argument that runs the probe instead of the
// operator, and Listen and Dial are what follows it.
const (
	Command = "fence-probe"
	Listen  = "listen"
	Dial    = "dial"
)

// Port is where the listening pod listens: neither 443 nor 53, which the
// agents' policy lets out to some addresses.
const Port = 8080

// The dialing pods' tries. They span half a minute, and the last three alone
// count, so a network plugin that applies a policy some seconds after the pod
// starts passes for one that enforces it, which it is.
const (
	tries      = 15
	tryEvery   = 2 * time.Second
	lastTries  = 3
	ioDeadline = 2 * time.Second
)

// terminationLog is where a container leaves its termination message.
const terminationLog = "/dev/termination-log"

// Main runs the probe with the arguments after Command and returns its exit
// code. A dialing pod's result is its termination message, not its exit code:
// refused is an answer, not a failure.
func Main(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := run(ctx, args, terminationLog); err != nil {
		fmt.Fprintln(os.Stderr, "fence-probe:", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, result string) error {
	if len(args) == 0 {
		return fmt.Errorf("want %s or %s", Listen, Dial)
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	word := flags.String("word", "", "What the listening pod answers each connection with.")
	addr := flags.String("addr", "", "The address to listen on or to dial.")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *word == "" || *addr == "" {
		return errors.New("want --word and --addr")
	}
	switch args[0] {
	case Listen:
		var lc net.ListenConfig
		l, err := lc.Listen(ctx, "tcp", *addr)
		if err != nil {
			return err
		}
		return serve(ctx, l, *word)
	case Dial:
		got := dial(ctx, *addr, *word, tries, tryEvery)
		if ctx.Err() != nil {
			return ctx.Err() // stopped before its time: it tells nothing
		}
		return os.WriteFile(result, []byte(got), 0o600)
	}
	return fmt.Errorf("unknown command %q: want %s or %s", args[0], Listen, Dial)
}

// serve answers every connection with word until ctx ends.
func serve(ctx context.Context, l net.Listener, word string) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	for {
		conn, err := l.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		go func() {
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(ioDeadline))
			_, _ = io.WriteString(conn, word)
		}()
	}
}

// dial tries addr n times, one each every, and says what the last tries found.
func dial(ctx context.Context, addr, word string, n int, every time.Duration) model.DialResult {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var got []bool
	for i := range n {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ""
			case <-ticker.C:
			}
		}
		got = append(got, reaches(ctx, addr, word, every))
	}
	return judge(got)
}

// judge is what the last lastTries of the tries say.
func judge(got []bool) model.DialResult {
	got = got[max(0, len(got)-lastTries):]
	reached := 0
	for _, ok := range got {
		if ok {
			reached++
		}
	}
	switch {
	case reached == 0:
		return model.DialRefused
	case reached == len(got):
		return model.DialReached
	}
	return model.DialMixed
}

// reaches reports whether addr answers with word. A connection alone proves
// nothing: a service mesh's proxy in the pod accepts every one itself.
func reaches(ctx context.Context, addr, word string, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, min(timeout, ioDeadline))
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	answer, _ := io.ReadAll(io.LimitReader(conn, int64(len(word))+1))
	return strings.TrimSpace(string(answer)) == word
}
