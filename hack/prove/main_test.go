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
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sample is a small draft that is proven, and what follows of it.
func sample(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "draft")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "internal", "prover", "testdata", "shell"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestCommand814 proves the sample draft as a person does, and says no of one
// whose check fails.
func TestCommand814(t *testing.T) {
	t.Parallel()
	dir := sample(t)
	var out strings.Builder
	args := []string{"-on-host", "-templates", t.TempDir(), dir}
	if err := run(t.Context(), "prove", args, &out, io.Discard); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Proven: ") ||
		!strings.Contains(out.String(), "Kept in "+filepath.Join(dir, "proof")) {
		t.Errorf("the output:\n%s", out.String())
	}
	test := filepath.Join(dir, "shell-cli", "tests", "greets.sh")
	if err := os.WriteFile(test, []byte("exit 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), "prove", []string{"-on-host", dir}, io.Discard, io.Discard); !errors.Is(err, errNotProven) {
		t.Errorf("a failing check: error %v", err)
	}
}

func TestExit814(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args []string
		want int
	}{
		{nil, 2}, {[]string{"-nope", "x"}, 2}, {[]string{"-h"}, 0}, {[]string{"-pass-env", "GH_TOKEN", "x"}, 2},
		{[]string{filepath.Join(t.TempDir(), "gone")}, 1},
		{[]string{"-image", "example.com/x:latest", sample(t)}, 1},
	} {
		if got := exit(run(t.Context(), "prove", c.args, io.Discard, io.Discard), io.Discard); got != c.want {
			t.Errorf("prove %v exits with %d, want %d", c.args, got, c.want)
		}
	}
}
