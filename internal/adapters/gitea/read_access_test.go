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

package gitea

import (
	"crypto/rand"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// #685: Gitea gives a project's agents no credential for its other
// repositories, so the list of them that the controllers make isn't read.
func TestNoReadAccess685(t *testing.T) {
	t.Parallel()
	p, err := Client{}.Provider(ports.Config{Kind: "gitea", URL: "https://git.example.com", Owner: "apps",
		Credentials: ports.Credentials{Username: "operator", Token: rand.Text()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(ports.ReadAccess); ok {
		t.Error("Gitea has ReadAccess: give it the controllers' case, TestReadAccessOfEachHost685")
	}
}
