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

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// ReasonGitHubAppRefused: GitHub takes the operator's token and refuses the
// agents' App, whose id or private key is no longer the App's.
const ReasonGitHubAppRefused = "GitHubAppRefused"

// CheckCredential asks GitHub whose the operator's token is, and then, where
// the Secret names an App, whether GitHub knows the App by its id and key
// (#981). GitHub answers 403 for a rate limit and for an account that may not
// ask, so only a 401 is a refusal, and for the App a 404 too: no App has that
// id.
func (h *host) CheckCredential(ctx context.Context) error {
	status, data, err := h.do(ctx, http.MethodGet, "/user", nil)
	if err != nil {
		return err
	}
	var user struct {
		Login string `json:"login"`
	}
	_ = json.Unmarshal(data, &user)
	if err := ports.CredentialAnswer("github", status, user.Login); err != nil {
		return err
	}
	if h.agents == nil {
		return nil
	}
	jwt, err := AppJWT(h.agents.id, h.agents.key, h.now())
	if err != nil {
		return fmt.Errorf("github: signing as GitHub App %s: %w", h.agents.id, err)
	}
	status, _, err = h.doAs(ctx, jwt, http.MethodGet, "/app", nil)
	switch {
	case err != nil:
		return err
	case status == http.StatusUnauthorized, status == http.StatusNotFound:
		return &ports.CredentialRefusedError{Reason: ReasonGitHubAppRefused, Status: status,
			Message: fmt.Sprintf("GitHub takes the token and refuses GitHub App %s, so agents get no credential. Set %s "+
				"to the App's id and %s to a private key the App has now.", h.agents.id, model.GitHubSecretAppID,
				model.GitHubSecretPrivateKey)}
	case status != http.StatusOK:
		return fmt.Errorf("github: checking GitHub App %s failed (HTTP %d)", h.agents.id, status)
	}
	return nil
}
