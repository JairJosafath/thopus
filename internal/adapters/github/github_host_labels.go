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
	"errors"
	"fmt"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

var _ ports.IssueLabelHistory = (*host)(nil)

// ghLabelEvent is an event of an issue; labeled and unlabeled name a label.
type ghLabelEvent struct {
	Event string `json:"event"`
	Actor *struct {
		Login string `json:"login"`
	} `json:"actor"`
	Label struct {
		Name string `json:"name"`
	} `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// IssueLabelChanges reads the labeled and unlabeled events of an issue,
// oldest first, every page. An account GitHub no longer has did it as "".
func (h *host) IssueLabelChanges(ctx context.Context, repo ports.Repository, number int) ([]ports.LabelChange,
	error) {
	items, err := h.list(ctx, h.issuePath(repo, number)+"/events", nil)
	if err != nil {
		if _, gone := h.getIssue(ctx, repo, number); errors.Is(gone, ports.ErrIssueNotFound) {
			return nil, gone
		}
		return nil, err
	}
	var out []ports.LabelChange
	for _, item := range items {
		var e ghLabelEvent
		if err := json.Unmarshal(item, &e); err != nil {
			return nil, fmt.Errorf("github: reading an event of issue %d: %w", number, err)
		}
		if e.Event != "labeled" && e.Event != "unlabeled" {
			continue
		}
		c := ports.LabelChange{Label: e.Label.Name, Removed: e.Event == "unlabeled", At: e.CreatedAt}
		if e.Actor != nil {
			c.By = e.Actor.Login
		}
		out = append(out, c)
	}
	return out, nil
}
