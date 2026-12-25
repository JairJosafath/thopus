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

// Command thopus-explorer answers the UI's explorer (#818): one request of
// internal/explorer as JSON on standard input, one answer on standard output.
// ui/server.mjs runs it for each question. It opens no file and no connection,
// and takes no arguments.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/JairJosafath/thopus/internal/explorer"
)

// maxRequest is more than a full status.context (256 KiB) with its Units.
const maxRequest = 1 << 20

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in io.Reader, out io.Writer) error {
	var req explorer.Request
	if err := json.NewDecoder(io.LimitReader(in, maxRequest)).Decode(&req); err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	answer, err := explorer.Explore(req)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(answer)
}
