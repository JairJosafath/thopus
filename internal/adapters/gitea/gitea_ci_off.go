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
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/JairJosafath/thopus/internal/ports"
)

// DisableCI takes the Actions unit off repo. Gitea answers with the repository
// as it is then; a Gitea with no Actions at all answers false too.
func (g *gitea) DisableCI(ctx context.Context, repo ports.Repository) error {
	what := "turning Actions off in " + repoPath(repo)
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/repos/"+repoPath(repo), []byte(`{"has_actions":false}`))
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: %s failed (HTTP %d): %s", what, status, apiMessage(data))
	}
	var now struct {
		HasActions *bool `json:"has_actions"`
	}
	if err := json.Unmarshal(data, &now); err != nil || now.HasActions == nil || *now.HasActions {
		return fmt.Errorf("gitea: %s failed: Gitea does not report them as off", what)
	}
	return nil
}
