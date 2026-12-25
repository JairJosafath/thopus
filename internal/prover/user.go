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
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// With User, a draft's commands run on a machine that does hold something: the
// sandbox of thopus-agent, whose environment has the token of the Problem's
// repository. They run as somebody else than thopus-agent, so the kernel keeps
// them from its environment, its files and its processes, and nothing they
// leave behind reaches the next step or the record.

// sharedFolders are where any user may write.
var sharedFolders = []string{"/tmp", "/var/tmp", "/dev/shm"}

// open lets the commands' user through to the folders under work.
func (r Runner) open(work string) error {
	if r.User == 0 {
		return nil
	}
	if !r.OnHost || os.Getuid() != 0 {
		return errors.New("running a draft's commands as another user needs root, on the host")
	}
	return os.Chmod(work, 0o711) //nolint:gosec // to pass through, not to list
}

// hand gives dir, a step's folder, to the commands' user.
func (r Runner) hand(ctx context.Context, dir string) error {
	if r.User == 0 {
		return nil
	}
	owner := fmt.Sprintf("%d:%d", r.User, r.User)
	//nolint:gosec // our own folder; -h follows no link a draft's home holds
	if out, err := exec.CommandContext(ctx, "chown", "-R", "-h", owner, dir).CombinedOutput(); err != nil {
		return fmt.Errorf("chown: %w: %s", err, out)
	}
	return nil
}

// end ends every process the commands left and takes away what they put in the
// folders everybody shares.
func (r Runner) end() error {
	if r.User == 0 {
		return nil
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		left, err := r.kill()
		if err != nil {
			return err
		}
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d processes of a step don't end", left)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, shared := range sharedFolders {
		entries, err := os.ReadDir(shared)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			p := filepath.Join(shared, e.Name())
			if info, err := os.Lstat(p); err != nil || !r.owns(info) {
				continue
			}
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// kill kills the user's processes and says how many it found, those that only
// wait for their parent to take note left out.
func (r Runner) kill() (int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	found := 0
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		info, err := os.Lstat(filepath.Join("/proc", e.Name()))
		if err != nil || !r.owns(info) {
			continue
		}
		if zombie(pid) {
			// As PID 1 of a sandbox it is ours to reap.
			_, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
			continue
		}
		found++
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	return found, nil
}

// zombie reports whether the kernel says so of the process, or it is gone.
func zombie(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	// The state follows the command's name, which may hold anything, ")" too.
	i := bytes.LastIndexByte(data, ')')
	return i >= 0 && i+2 < len(data) && data[i+2] == 'Z'
}

func (r Runner) owns(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == r.User
}
