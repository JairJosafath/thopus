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

package contract

import "testing"

// disablesCI turns CI off in one repository, twice, and only there (#962).
func (s suite) disablesCI(t *testing.T) {
	h := s.env.New(t)
	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the GitHost contract suite"))(t)
	for i := range 2 { // the second finds it off
		if err := h.DisableCI(s.ctx, repo); err != nil {
			t.Fatalf("DisableCI() #%d = %v", i+1, err)
		}
		if s.env.RunsCI(t, repo) {
			t.Errorf("the repository runs CI after DisableCI() #%d", i+1)
		}
	}
	if err := h.DisableCI(s.ctx, h.Repository("no-such-repository")); err == nil {
		t.Error("DisableCI() of a repository the host does not have = nil, want an error")
	}
}
