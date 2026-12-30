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
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

var _ ports.IssueLabelHistory = (*host)(nil)

// labelEvent is a resource label event of an issue; a label deleted since is
// null in it.
type labelEvent struct {
	ID   int64 `json:"id"`
	User *struct {
		Username string `json:"username"`
	} `json:"user"`
	CreatedAt time.Time `json:"created_at"`
	Action    string    `json:"action"`
	Label     *struct {
		Name string `json:"name"`
	} `json:"label"`
}

// IssueLabelChanges reads an issue's resource label events, oldest first,
// every page.
func (h *host) IssueLabelChanges(ctx context.Context, repo ports.Repository, number int) ([]ports.LabelChange,
	error) {
	if _, err := h.getIssue(ctx, repo, number); err != nil {
		return nil, err
	}
	what := "listing the label events of issue #" + strconv.Itoa(number)
	items, err := h.list(ctx, what, issuePath(repo, number)+"/resource_label_events", nil)
	if err != nil {
		return nil, err
	}
	events, err := decode[labelEvent](items, what)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(events, func(a, b labelEvent) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	var out []ports.LabelChange
	for _, e := range events {
		if e.Label == nil {
			continue
		}
		c := ports.LabelChange{Label: e.Label.Name, Removed: e.Action == "remove", At: e.CreatedAt}
		if e.User != nil {
			c.By = e.User.Username
		}
		out = append(out, c)
	}
	return out, nil
}
