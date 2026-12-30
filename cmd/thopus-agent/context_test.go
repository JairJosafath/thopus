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
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestContextPrintsWhatItDid holds thopus-agent context to what it printed
// before its commands moved to internal/contextcli (#962), byte for byte. The
// program built from the commit before wrote testdata/context.txt: per
// question a line with its words, the answer, what it says on standard error
// and the exit code. A change that means to alter a text edits that file.
//
//nolint:paralleltest // t.Chdir: the commands find context/ and plan/ in the working directory
func TestContextPrintsWhatItDid(t *testing.T) {
	recorded, err := os.ReadFile("testdata/context.txt")
	if err != nil {
		t.Fatal(err)
	}
	// The planner's folder: context/, plan/ and seen/, found by their defaults.
	t.Chdir("testdata/shop")
	const prompt = "$ thopus-agent context "
	questions := strings.Split(string(recorded), prompt)[1:]
	if len(questions) < 30 {
		t.Fatalf("testdata/context.txt has only %d questions", len(questions))
	}
	for _, want := range questions {
		words, _, _ := strings.Cut(want, "\n")
		//nolint:paralleltest // the test changed the working directory
		t.Run(words, func(t *testing.T) {
			var out, errOut strings.Builder
			code := contextCLI.Main(strings.Fields(words), &out, &errOut)
			got := fmt.Sprintf("%s\n%s--- standard error\n%s--- exit %d\n", words, &out, &errOut, code)
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}
