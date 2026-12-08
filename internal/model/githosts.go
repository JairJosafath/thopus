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

import ()

// The providers of the Git hosts whose address names one, as a
// GitProvider's spec.provider spells them.
const (
	ProviderGitHub = "github"
	ProviderGitLab = "gitlab"
)

// ProviderURL is a GitProvider's address: url as given, or, for a github
// provider that names none, github.com (#81). Only github has a default:
// every other host is one someone runs, at an address they name.
func ProviderURL(provider, url string) string {
	if url == "" && provider == ProviderGitHub {
		return GitHubWeb
	}
	return url
}

// HostCapabilities are the optional capabilities of a Git host the factory
// uses where a host has them (docs/plans/github-host.md, decision 3).
type HostCapabilities struct {
	// OwnRunners: the operator keeps a pool of the project's own CI runners
	// registered to the owner (spec.ci).
	OwnRunners bool
	// PyPI: there is a Python package index, the host's own or one
	// spec.packages.pypi names.
	PyPI bool
}

// MissingCapabilities names, in a sentence each, the optional capabilities c
// lacks and what follows from it, in a fixed order; none when it has all.
func MissingCapabilities(c HostCapabilities) []string {
	var missing []string
	if !c.OwnRunners {
		missing = append(missing, "own runners: the host's runners take the jobs, so spec.ci keeps no pool of the "+
			"project's own")
	}
	if !c.PyPI {
		missing = append(missing, "PyPI: the host has no Python package index, so name one in spec.packages.pypi "+
			"or Python packages aren't published")
	}
	return missing
}
