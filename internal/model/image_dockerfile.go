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
	"path"
)

// The reasons of a Unit's ImageBuildable condition (#806).
const (
	ReasonDockerfileFound = "DockerfileFound"
	ReasonNoDockerfile    = "NoDockerfile"
)

// DockerfileOwed is the Dockerfile, relative to the repository's root, that
// the release of a Unit in folder dir ("" for the root) builds its image
// from, and "" for a Deployment other than k8s-manifests. That template writes
// one only for the Frameworks it knows; any other brings its own, and without
// it the release's image job builds nothing and still passes (#806).
func DockerfileOwed(deployment, dir string) string {
	if deployment != DeploymentK8sManifests {
		return ""
	}
	return path.Join(dir, "Dockerfile")
}

// NoDockerfileMessage says that a Unit of type typ in folder dir has no
// image, as the file DockerfileOwed names is missing, and what to add.
func NoDockerfileMessage(typ, dir string) string {
	manifests := path.Join(dir, ArgoCDManifestsPath)
	runs := fmt.Sprintf("whose app serves the port and the probes %s/deployment.yaml names (port 8000 and "+
		"GET /healthz for a Framework %s doesn't know), or change that file",
		manifests, DeploymentK8sManifests)
	if typ == TypeJob {
		runs = "whose app runs once and exits"
	}
	return fmt.Sprintf("no image is built, so what %s holds can't start: there is no %s, and %s writes one only "+
		"for the Frameworks it knows; add a Dockerfile %s (%s/README.md says how the release builds it)",
		manifests, DockerfileOwed(DeploymentK8sManifests, dir), DeploymentK8sManifests, runs, manifests)
}
