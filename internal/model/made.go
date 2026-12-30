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
	"path"
	"strings"
)

// MadeUnit is what MadeRepository reads of a Unit.
type MadeUnit struct {
	// Named is the repository the Unit's spec names.
	Named string
	// Ready says the Unit is Ready.
	Ready bool
	// Scaffolded is the repository of status.scaffoldedPlace, "" for none.
	Scaffolded string
	// URL is status.repositoryURL.
	URL string
}

// MadeRepository is the repository the Unit was scaffolded or adopted in, ""
// while it was in none: a repository counts as the project's once its Unit
// was made there, not once a Unit names it. A Unit on its way to another
// place stays in the one it has until the new one is scaffolded.
//
// A Unit that went Ready before the operator recorded the place it scaffolded
// was made where its address says, which may spell the name the host's way.
func MadeRepository(u MadeUnit) string {
	if u.Scaffolded != "" {
		return u.Scaffolded
	}
	if !u.Ready {
		return ""
	}
	if at := RepositoryOfURL(u.URL); at != "" && !strings.EqualFold(at, u.Named) {
		return strings.ToLower(at)
	}
	return u.Named
}

// RepositoryOfURL is the name of the repository at a web address, its last
// part; "" for no address.
func RepositoryOfURL(url string) string {
	name := path.Base(strings.TrimSuffix(url, "/"))
	if name == "." || name == "/" {
		return ""
	}
	return name
}
