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
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Git's object ids
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// CommitStatuses returns the latest status of each check on commit sha.
func (g *gitea) CommitStatuses(ctx context.Context, repo ports.Repository, sha string) ([]ports.CommitStatus, error) {
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/commits/"+url.PathEscape(sha)+"/status", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("gitea: reading checks of %s at %s failed (HTTP %d): %s",
			repoPath(repo), sha, status, apiMessage(data))
	}
	var combined struct {
		Statuses []struct {
			Status      string `json:"status"`
			TargetURL   string `json:"target_url"`
			Context     string `json:"context"`
			Description string `json:"description"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(data, &combined); err != nil {
		return nil, fmt.Errorf("gitea: reading checks of %s: %w", repoPath(repo), err)
	}
	out := make([]ports.CommitStatus, 0, len(combined.Statuses))
	for _, s := range combined.Statuses {
		out = append(out, ports.CommitStatus{Context: s.Context, State: s.Status, TargetURL: s.TargetURL,
			Description: s.Description})
	}
	return out, nil
}

// SetCommitStatus writes a check's status onto commit sha.
func (g *gitea) SetCommitStatus(ctx context.Context, repo ports.Repository, sha string, s ports.CommitStatus) error {
	body, err := json.Marshal(struct {
		Context     string `json:"context"`
		State       string `json:"state"`
		TargetURL   string `json:"target_url"`
		Description string `json:"description"`
	}{s.Context, s.State, s.TargetURL, s.Description})
	if err != nil {
		return err
	}
	status, data, err := g.do(ctx, http.MethodPost,
		"/api/v1/repos/"+repoPath(repo)+"/statuses/"+url.PathEscape(sha), body)
	if err != nil {
		return err
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return fmt.Errorf("gitea: writing check %q of %s at %s failed (HTTP %d): %s",
			s.Context, repoPath(repo), sha, status, apiMessage(data))
	}
	return nil
}

// treePageSize is how many entries of a tree CommitTree asks for at a time,
// Gitea's default for its trees API; treePages bounds the pages it reads.
const (
	treePageSize = 1000
	treePages    = 20
)

// treeEntry is an entry of a tree as Gitea's trees API lists it.
type treeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

// CommitTree returns the id of the tree commit sha holds. Gitea's API names
// the commit where it should name the commit's tree: in Gitea 1.27 both
// git/commits/{sha}'s commit.tree.sha and git/trees/{sha}'s sha are sha
// itself, so two commits with the same tree, a squash merge and the head it
// merged, read as different trees, and the merge's carried checks turned
// into errors that left main red (#477). It lists the commit's tree, whose
// entries Gitea names right, and hashes them as Git hashes a tree.
func (g *gitea) CommitTree(ctx context.Context, repo ports.Repository, sha string) (string, error) {
	var entries []treeEntry
	for page := 1; ; page++ {
		// The trees API pages by per_page, not limit.
		query := pageQuery(page)
		query.Del("limit")
		query.Set("per_page", strconv.Itoa(treePageSize))
		status, data, err := g.do(ctx, http.MethodGet,
			"/api/v1/repos/"+repoPath(repo)+"/git/trees/"+url.PathEscape(sha)+"?"+query.Encode(), nil)
		if err != nil {
			return "", err
		}
		if status != http.StatusOK {
			return "", fmt.Errorf("gitea: reading the tree of commit %s of %s failed (HTTP %d): %s",
				sha, repoPath(repo), status, apiMessage(data))
		}
		var tree struct {
			Tree       []treeEntry `json:"tree"`
			TotalCount int         `json:"total_count"`
		}
		if err := json.Unmarshal(data, &tree); err != nil {
			return "", fmt.Errorf("gitea: reading the tree of commit %s of %s: %w", sha, repoPath(repo), err)
		}
		entries = append(entries, tree.Tree...)
		if len(tree.Tree) == 0 || len(entries) >= tree.TotalCount {
			break
		}
		if page == treePages {
			return "", fmt.Errorf("gitea: the tree of commit %s of %s has over %d entries",
				sha, repoPath(repo), treePages*treePageSize)
		}
	}
	id, err := gitTreeID(entries)
	if err != nil {
		return "", fmt.Errorf("gitea: the tree of commit %s of %s: %w", sha, repoPath(repo), err)
	}
	return id, nil
}

// gitTreeID returns the id Git gives a tree of entries: the hash of
// "tree <size>\x00" and, for each entry in Git's order, "<mode> <name>\x00"
// and the entry's id in bytes. The ids' length picks the hash: SHA-1 for 40
// hex digits, SHA-256 for 64.
func gitTreeID(entries []treeEntry) (string, error) {
	sorted := slices.Clone(entries)
	// Git orders a tree's entries by name, a subtree's as if it ended in a slash.
	key := func(e treeEntry) string {
		if e.Type == "tree" {
			return e.Path + "/"
		}
		return e.Path
	}
	slices.SortFunc(sorted, func(a, b treeEntry) int { return strings.Compare(key(a), key(b)) })
	var body bytes.Buffer
	long := false
	for i, e := range sorted {
		id, err := hex.DecodeString(e.SHA)
		if err != nil || len(id) != sha1.Size && len(id) != sha256.Size {
			return "", fmt.Errorf("entry %q names no object id: %q", e.Path, e.SHA)
		}
		if i == 0 {
			long = len(id) == sha256.Size
		} else if long != (len(id) == sha256.Size) {
			return "", fmt.Errorf("entry %q mixes SHA-1 and SHA-256 ids", e.Path)
		}
		// Git writes a mode without leading zeros: 40000 for a tree.
		mode := strings.TrimLeft(e.Mode, "0")
		if mode == "" || e.Path == "" || strings.ContainsAny(e.Path, "/\x00") {
			return "", fmt.Errorf("entry %q of mode %q is not a tree entry", e.Path, e.Mode)
		}
		body.WriteString(mode + " " + e.Path + "\x00")
		body.Write(id)
	}
	h := sha1.New() //nolint:gosec // Git's object id, not a security hash
	if long {
		h = sha256.New()
	}
	_, _ = fmt.Fprintf(h, "tree %d\x00", body.Len())
	_, _ = h.Write(body.Bytes())
	return hex.EncodeToString(h.Sum(nil)), nil
}
