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
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

var _ ports.IssueLabelHistory = (*gitea)(nil)

// giteaTimelineEntry is an entry of an issue's timeline, of which type label
// is a label put on, its body "1", or taken off, its body empty.
type giteaTimelineEntry struct {
	Type string `json:"type"`
	Body string `json:"body"`
	User *struct {
		Login string `json:"login"`
	} `json:"user"`
	Label *struct {
		Name string `json:"name"`
	} `json:"label"`
	Created time.Time `json:"created_at"`
}

// IssueLabelChanges reads the label entries of an issue's timeline, every
// page up to an empty one: Gitea leaves entries out of a page after it cut
// it. It drops a label's entries with the label.
func (g *gitea) IssueLabelChanges(ctx context.Context, repo ports.Repository, number int) ([]ports.LabelChange,
	error) {
	var out []ports.LabelChange
	for page := 1; ; page++ {
		status, data, err := g.do(ctx, http.MethodGet, fmt.Sprintf("%s/timeline?page=%d&limit=%d",
			issuePath(repo, number), page, issuePageSize), nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("gitea: issue %d of %s: %w", number, repoPath(repo), ports.ErrIssueNotFound)
		}
		var entries []giteaTimelineEntry
		if status != http.StatusOK || json.Unmarshal(data, &entries) != nil {
			// As for an issue's comments, Gitea may answer HTTP 500 for one it
			// lacks: the issue itself says whether that is why.
			if _, err := g.GetIssue(ctx, repo, number); errors.Is(err, ports.ErrIssueNotFound) {
				return nil, err
			}
			return nil, fmt.Errorf("gitea: reading the timeline of issue %d of %s failed (HTTP %d): %s", number,
				repoPath(repo), status, apiMessage(data))
		}
		if len(entries) == 0 {
			return out, nil
		}
		for _, e := range entries {
			if e.Type != "label" || e.Label == nil {
				continue
			}
			c := ports.LabelChange{Label: e.Label.Name, Removed: e.Body != "1", At: e.Created}
			if e.User != nil {
				c.By = e.User.Login
			}
			out = append(out, c)
		}
	}
}
