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
	"net/http"

	"github.com/JairJosafath/thopus/internal/ports"
)

// CheckCredential asks /api/v1/user, also when the Secret names its user:
// Login takes that name at its word, so it never notices a token Gitea
// refuses (#981). A token that may not read its account gets a 403, which
// gives no verdict.
func (g *gitea) CheckCredential(ctx context.Context) error {
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/user", nil)
	if err != nil {
		return err
	}
	var user struct {
		Login string `json:"login"`
	}
	_ = json.Unmarshal(data, &user)
	return ports.CredentialAnswer("gitea", status, user.Login)
}
