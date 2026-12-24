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
	"fmt"
	"slices"
	"strings"
)

// The CI runner that builds container images (docs/design.md, "The CI
// fence"). Rootless BuildKit needs seccomp and AppArmor Unconfined, which no
// pod the operator starts in a project's namespace may have: it runs the
// agents' code, and Pod Security baseline refuses it. So the factory keeps
// no pool of them, and says so (#685).

// ImageRunnerLabel is the job label the templates' image jobs run on.
const ImageRunnerLabel = "image"

// ReasonImagePoolRefused is the Project's CIRunners reason when a
// GitProvider's ci block names ImageRunnerLabel, which gets no pool.
const ReasonImagePoolRefused = "ImagePoolRefused"

// The reasons of a Unit's ImageRunner condition.
const (
	ReasonImageRunnerRegistered = "RunnerRegistered"
	ReasonNoImageRunner         = "NoImageRunner"
)

// imageRunnerDocs is where a person reads how to register one.
const imageRunnerDocs = `docs/operate/gitea.md, "Build container images"`

// RunnerTakes reports whether a runner registered with labels takes the jobs
// of label; a label may carry its schema, as in image:host.
func RunnerTakes(labels []string, label string) bool {
	return slices.ContainsFunc(labels, func(l string) bool {
		name, _, _ := strings.Cut(l, ":")
		return name == label
	})
}

// ImagePoolRefusedMessage says why GitProvider provider's ci block gets no
// pool for ImageRunnerLabel.
func ImagePoolRefusedMessage(provider string) string {
	return fmt.Sprintf("%s: label %s gets no pool: a project's runner pods keep seccomp and AppArmor on, and "+
		"building an image needs them off; take it out of the ci block and register a runner of your own (%s)",
		provider, ImageRunnerLabel, imageRunnerDocs)
}

// NoImageRunnerMessage says that no runner of owner builds a Unit's image.
func NoImageRunnerMessage(owner string) string {
	return fmt.Sprintf("its release builds a container image on a CI runner labelled %s, and %s has none "+
		"registered, so the release waits; the factory keeps none, as building needs seccomp and AppArmor off: "+
		"register one (%s)", ImageRunnerLabel, owner, imageRunnerDocs)
}
