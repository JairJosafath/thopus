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

package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// A project's starter (docs/design.md, "Settings and Account settings"; #944): the
// install's Job that puts in a new project what it needs to work.

// StarterRun is what one Job of a starter is for. A Job is named after it, so that
// asking for the same one twice finds the first.
type StarterRun struct {
	// Project is its name, and UID tells it from an earlier one of that name.
	Project, UID string
	// Template tells the install's Job template from that of another release.
	Template string
	// Retry is what the person last asked a new try with.
	Retry string
}

// starterProjectMax keeps a Job's name within the 63 characters of a label.
const starterProjectMax = 40

// JobName is the run's Job.
func (s StarterRun) JobName() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{s.UID, s.Template, s.Retry}, "\x00")))
	project := s.Project[:min(len(s.Project), starterProjectMax)]
	return "starter-" + strings.TrimRight(project, "-") + "-" + hex.EncodeToString(sum[:6])
}

// Why a starter's Job failed, the words hack/seed/ leaves as its container's
// termination message. Only these are ever shown: whatever else a Job says stays in
// its log.
const (
	StarterNameRefused      = "name-refused"
	StarterNameTaken        = "name-taken"
	StarterGitHostDown      = "git-host-down"
	StarterTemplatesMissing = "templates-missing"
	StarterProjectGone      = "project-gone"
	// StarterTimeout is the operator's own, for a Job that ran out of time.
	StarterTimeout = "timeout"
)

// StarterFailure says to a person why the starter of a project failed and what to do. where
// is the Job, for whoever runs the install.
func StarterFailure(why, project, where string) string {
	const again = "then choose Try again"
	switch strings.TrimSpace(why) {
	case StarterNameRefused:
		return fmt.Sprintf("the Git host doesn't take the name %q: it is reserved or somebody's account there, longer "+
			"than 40 characters, or has two - in a row. Make a new project with another name", project)
	case StarterNameTaken:
		return fmt.Sprintf("the Git host already has an organization %q that wasn't made for this project; it may be "+
			"a deleted project's. Make a new project with another name, or have an administrator of the Git host rename or "+
			"delete that organization, "+again, project)
	case StarterGitHostDown:
		return "the Git host didn't answer. Wait until it runs, " + again
	case StarterTemplatesMissing:
		return "the templates of this release aren't on the Git host yet. Wait a few minutes after an install or upgrade, " +
			again
	case StarterProjectGone:
		return "the project was deleted or made again meanwhile. Choose Try again"
	case StarterTimeout:
		return "it took too long. Choose Try again; if it happens twice, whoever runs this install finds why at Job " + where
	}
	return "something went wrong. Choose Try again; if it happens twice, whoever runs this install finds why in the log of Job " +
		where
}
