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

package prover

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Where a step's folder is in its container.
const inContainer = "/proof"

// maxOutput is how much of a command's output is judged, and maxLog how much
// of it the draft keeps: the end, where a check says what failed.
const (
	maxOutput = 8 << 20
	maxLog    = 64 << 10
)

// Runner runs a draft's commands in a container, or on the host.
type Runner struct {
	// Tool is the command that runs the container, such as docker.
	Tool string
	// OnHost runs the commands here, without a container.
	OnHost bool
	// User, with OnHost, is the user id the commands run as, so that they reach
	// nothing of the prover's own, which has to be root for it; 0 is the
	// prover's own user.
	User uint32
	// Timeout is how long each command may take.
	Timeout time.Duration
	// Passed are the names of the caller's variables the commands get
	// (EnvProblem).
	Passed []string

	image string
}

// run runs command in dir/app with dir/home as its home. The error is one of
// starting it, never of the command itself.
func (r Runner) run(ctx context.Context, dir, command string) (scaffold.ProofRun, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	cmd := r.command(ctx, dir, command)
	out := &ending{}
	cmd.Stdout, cmd.Stderr = out, out
	// A process that outlives its parent keeps the pipe open.
	cmd.WaitDelay = 10 * time.Second
	err := cmd.Run()
	result := scaffold.ProofRun{ExitCode: cmd.ProcessState.ExitCode(), Output: out.String()}
	var exited *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.TimedOut = true
		return result, nil
	case ctx.Err() != nil:
		return result, ctx.Err()
	case errors.As(err, &exited), errors.Is(err, exec.ErrWaitDelay):
		if !r.OnHost && result.ExitCode == 125 {
			return result, fmt.Errorf("%s run: %s", r.Tool, strings.TrimSpace(result.Output))
		}
		return result, nil
	}
	return result, err
}

func (r Runner) command(ctx context.Context, dir, command string) *exec.Cmd {
	if r.OnHost {
		cmd := exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // the draft's command, by -on-host
		cmd.Dir = filepath.Join(dir, "app")
		cmd.Env = r.env(filepath.Join(dir, "home"))
		cmd.Env = append(cmd.Env, "PATH="+os.Getenv("PATH"))
		// Its own group, so that what it started ends with it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if r.User != 0 {
			cmd.SysProcAttr.Credential = &syscall.Credential{Uid: r.User, Gid: r.User}
		}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		return cmd
	}
	name := filepath.Base(filepath.Dir(dir))
	args := []string{"run", "--rm", "--name", name, "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", "4096", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"--volume", dir + ":" + inContainer, "--workdir", inContainer + "/app", "--entrypoint", "sh"}
	for _, e := range r.env(inContainer + "/home") {
		args = append(args, "--env", e)
	}
	args = append(args, r.image, "-c", command)
	cmd := exec.CommandContext(ctx, r.Tool, args...) //nolint:gosec // the caller's tool, on a pinned image
	cmd.Cancel = func() error {
		// Killing the client leaves the container running.
		return exec.Command(r.Tool, "rm", "--force", name).Run() //nolint:gosec // the container started above
	}
	return cmd
}

// env is every variable a command gets, but the host's PATH.
func (r Runner) env(home string) []string {
	env := make([]string, 0, 2+len(r.Passed))
	env = append(env, "HOME="+home, "LANG=C.UTF-8")
	for _, name := range r.Passed {
		env = append(env, name+"="+os.Getenv(name))
	}
	return env
}

// credentialName is a variable whose name says it holds a credential.
var credentialName = regexp.MustCompile(`(?i)token|secret|passw|credential|key|auth|cookie`)

// EnvProblem says why the variable may not reach a draft's commands, or "".
func EnvProblem(name, value string) string {
	switch {
	case name == "" || strings.ContainsAny(name, "= "):
		return "name a variable, without its value"
	case credentialName.MatchString(name):
		return name + " looks like a credential, and a draft gets none"
	case value == "":
		return name + " is not set"
	}
	if u, err := url.Parse(value); err == nil && u.User != nil {
		return name + " has a user in its address, and a draft gets no credential"
	}
	return ""
}

// writeApp makes dir/app, files as a repository with one commit, and
// dir/home, a copy of home with the prepare script in it when there is one.
func writeApp(ctx context.Context, dir, home string, files scaffold.Tree, prepare []byte) error {
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(app, 0o700); err != nil {
		return err
	}
	for _, p := range files.Paths() {
		mode := os.FileMode(0o644)
		if files[p].Executable {
			mode = 0o755
		}
		dst := filepath.Join(app, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(dst, files[p].Data, mode); err != nil {
			return err
		}
	}
	if len(files) > 0 {
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "Scaffold"}} {
			if err := git(ctx, app, args...); err != nil {
				return err
			}
		}
	}
	// cp keeps links and modes, which a toolchain in a home relies on.
	//nolint:gosec // our own folders
	out, err := exec.CommandContext(ctx, "cp", "-a", home, filepath.Join(dir, "home")).CombinedOutput()
	if err != nil {
		return fmt.Errorf("copy the home: %w: %s", err, out)
	}
	if prepare == nil {
		return nil
	}
	return os.WriteFile(filepath.Join(dir, "home", ".prepare.sh"), prepare, 0o600)
}

// git runs git without any configuration but this, hooks and signing off.
func git(ctx context.Context, dir string, args ...string) error {
	args = append([]string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false",
		"-c", "user.name=prove", "-c", "user.email=prove@thopus.local"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // the fixed commands of writeApp
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[len(args)-1], err, out)
	}
	return nil
}

// produced reports whether the app has a file name with something in it; a
// link out of the app is no file of it.
func produced(app, name string) bool {
	root, err := os.OpenRoot(app)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(name)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// wipe removes dir, with the read-only folders a tool such as go leaves in
// its cache.
func wipe(dir string) error {
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			return os.Chmod(p, 0o700) //nolint:gosec // a folder of ours, about to go
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.RemoveAll(dir)
}

// ending keeps the last maxOutput bytes written to it.
type ending struct {
	mu   sync.Mutex
	data []byte
}

func (e *ending) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.data = append(e.data, p...)
	if len(e.data) > 2*maxOutput {
		e.data = append([]byte(nil), e.data[len(e.data)-maxOutput:]...)
	}
	return len(p), nil
}

func (e *ending) String() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return string(e.data[max(0, len(e.data)-maxOutput):])
}

// tail is the end of a command's output, for its log.
func tail(output string) string {
	if output != "" && !strings.HasSuffix(output, "\n") {
		output += "\n"
	}
	if len(output) <= maxLog {
		return output
	}
	return "(the start is left out)\n" + strings.ToValidUTF8(output[len(output)-maxLog:], "")
}
