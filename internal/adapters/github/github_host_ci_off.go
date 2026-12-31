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

package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/JairJosafath/thopus/internal/ports"
)

// DisableCI turns GitHub Actions off in repo, and reads it back: the PUT answers
// with nothing. Where they are off already, by the organization's rule too, it
// writes nothing, as GitHub may refuse the write there.
func (h *host) DisableCI(ctx context.Context, repo ports.Repository) error {
	on, err := h.actionsOn(ctx, repo)
	if err != nil || !on {
		return err
	}
	status, data, err := h.do(ctx, http.MethodPut, h.repoPath(repo)+"/actions/permissions", map[string]bool{"enabled": false})
	if err != nil {
		return err
	}
	if status != http.StatusNoContent {
		return failed("turning Actions off in "+repo.Owner+"/"+repo.Name, status, data)
	}
	if on, err = h.actionsOn(ctx, repo); err == nil && on {
		return fmt.Errorf("github: turning Actions off in %s/%s failed: GitHub still reports them as on", repo.Owner, repo.Name)
	}
	return err
}

// actionsOn reports whether repo runs Actions.
func (h *host) actionsOn(ctx context.Context, repo ports.Repository) (bool, error) {
	status, data, err := h.do(ctx, http.MethodGet, h.repoPath(repo)+"/actions/permissions", nil)
	if err != nil {
		return false, err
	}
	what := "reading whether " + repo.Owner + "/" + repo.Name + " runs Actions"
	if status != http.StatusOK {
		return false, failed(what, status, data)
	}
	var now struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.Unmarshal(data, &now); err != nil || now.Enabled == nil {
		return false, failed(what, status, data)
	}
	return *now.Enabled, nil
}
