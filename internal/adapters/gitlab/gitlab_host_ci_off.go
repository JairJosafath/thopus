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

package gitlab

import (
	"context"
	"fmt"
	"net/http"

	"github.com/JairJosafath/thopus/internal/ports"
)

// DisableCI turns CI/CD off in repo's project. GitLab answers with the project as
// it is then.
func (h *host) DisableCI(ctx context.Context, repo ports.Repository) error {
	const key, off = "builds_access_level", "disabled"
	var now struct {
		Builds string `json:"builds_access_level"`
	}
	what := "turning CI/CD off in " + repo.Owner + "/" + repo.Name
	if _, err := h.call(ctx, what, http.MethodPut, projectPath(repo), map[string]any{key: off}, &now, http.StatusOK); err != nil {
		return err
	}
	if now.Builds != off {
		return fmt.Errorf("gitlab: %s failed: GitLab reports it as %q", what, now.Builds)
	}
	return nil
}
