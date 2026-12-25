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
package fenceprobe

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// #778: a dial counts as reached only when the listening pod's own word comes
// back.
func TestDial778(t *testing.T) {
	t.Parallel()
	good := listen(t)
	go func() { _ = serve(t.Context(), good, "word") }()
	// A mesh's proxy: it accepts, and closes without the word.
	proxy := listen(t)
	go func() {
		for {
			conn, err := proxy.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "")
			_ = conn.Close()
		}
	}()
	closed := listen(t)
	_ = closed.Close()
	for _, tt := range []struct {
		name, addr, word string
		want             model.DialResult
	}{
		{"the listening pod answers", good.Addr().String(), "word", model.DialReached},
		{"another check's pod answers", good.Addr().String(), "other", model.DialRefused},
		{"a proxy accepts", proxy.Addr().String(), "word", model.DialRefused},
		{"nothing listens", closed.Addr().String(), "word", model.DialRefused},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := dial(t.Context(), tt.addr, tt.word, 4, 200*time.Millisecond); got != tt.want {
				t.Errorf("dial = %q, want %q", got, tt.want)
			}
		})
	}
}

// #778: a policy applied some seconds late still counts as enforced: only the
// last three tries do.
func TestJudge778(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		got  []bool
		want model.DialResult
	}{
		{"the policy came late", []bool{true, true, true, false, false, false}, model.DialRefused},
		{"the listening pod came late", []bool{false, false, true, true, true}, model.DialReached},
		{"it came and went", []bool{true, false, true}, model.DialMixed},
	} {
		if got := judge(tt.got); got != tt.want {
			t.Errorf("%s: judge = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestRunArguments778(t *testing.T) {
	t.Parallel()
	result := filepath.Join(t.TempDir(), "result")
	for _, args := range [][]string{nil, {Listen}, {Dial, "--word=w"}, {"other", "--word=w", "--addr=:1"}} {
		if err := run(t.Context(), args, result); err == nil {
			t.Errorf("run(%q) succeeded, want an error", args)
		}
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(stopped, []string{Dial, "--word=w", "--addr=127.0.0.1:1"}, result); err == nil {
		t.Error("a stopped dial left a result, want an error")
	}
	if err := run(stopped, []string{Listen, "--word=w", "--addr=127.0.0.1:0"}, result); err != nil {
		t.Logf("a stopped listener: %v", err)
	}
}
