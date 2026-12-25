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

package agentrunner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// The types of event more than one CLI prints.
const (
	eventText   = "text"
	eventError  = "error"
	eventResult = "result"
)

// runCLI runs a harness's CLI in dir to its end, with the prompt on its
// standard input and env added to thopus-agent's own, and returns what it
// printed. Ending the call ends what the CLI's tools started.
func runCLI(ctx context.Context, dir string, command, env []string, prompt string) (stdout []byte, stderr string, err error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // the Agent's command; running it is the runner's job
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Env = append(os.Environ(), env...)
	cmd.WaitDelay = stopWait
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.Bytes(), errOut.String(), err
}
