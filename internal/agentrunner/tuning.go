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
	"os"
	"path/filepath"
	"time"
)

// tuning is what a run takes from its process and its clock, and the waits
// it keeps: the zero value is the defaults. Tests set it on the Job they run,
// so runs in parallel tests each have their own, and nothing is shared.
type tuning struct {
	// retryDelays are the waits before each retry of a clone or push; nil:
	// networkRetryDelays.
	retryDelays []time.Duration
	// pausePoll and pauseGrace are how often the run reads its pod's
	// annotations, and how long a paused run may stay busy; 0:
	// defaultPausePoll and PauseGrace.
	pausePoll, pauseGrace time.Duration
	// now is the clock of the periodic checkpoints; nil: time.Now.
	now func() time.Time
	// gitEnv is added to the environment of every git the run's clones
	// start, after the process's own; nil: none.
	gitEnv []string
	// claudeConfig is Claude Code's config directory; "": CLAUDE_CONFIG_DIR,
	// else ~/.claude.
	claudeConfig string
	// pages opens an expert's sources; nil: the web (WebPages).
	pages Pages
	// proofAsSelf runs a draft's commands as the test's own user: only root
	// can become another.
	proofAsSelf bool
}

func (t tuning) retries() []time.Duration {
	if t.retryDelays != nil {
		return t.retryDelays
	}
	return networkRetryDelays
}

func (t tuning) poll() time.Duration {
	if t.pausePoll > 0 {
		return t.pausePoll
	}
	return defaultPausePoll
}

func (t tuning) grace() time.Duration {
	if t.pauseGrace > 0 {
		return t.pauseGrace
	}
	return PauseGrace
}

func (t tuning) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// claudeConfigDir is Claude Code's config directory: the tuning's, else
// CLAUDE_CONFIG_DIR, else ~/.claude.
func (t tuning) claudeConfigDir() (string, error) {
	if t.claudeConfig != "" {
		return t.claudeConfig, nil
	}
	if config := os.Getenv("CLAUDE_CONFIG_DIR"); config != "" {
		return config, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}
