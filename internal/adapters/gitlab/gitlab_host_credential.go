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
	"encoding/json"
	"net/http"

	"github.com/JairJosafath/thopus/internal/ports"
)

// CheckCredential asks GitLab whose the token is (#981). GitLab answers 403,
// which gives no verdict, to a token without the scope to ask.
func (h *host) CheckCredential(ctx context.Context) error {
	a, err := h.do(ctx, http.MethodGet, "/user", nil)
	if err != nil {
		return err
	}
	var user struct {
		Username string `json:"username"`
	}
	_ = json.Unmarshal(a.data, &user)
	return ports.CredentialAnswer("gitlab", a.status, user.Username)
}
