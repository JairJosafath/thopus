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
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// Branch and tag rules on GitLab (#296). The factory's own Standard keeps
// this file from agents (factory-self's protectedPaths): it is what refuses
// a rule GitLab can't hold.

// GitLab's access levels.
const (
	accessNoOne      = 0
	accessMaintainer = 40
)

// ProtectBranch fences branch as GitLab's protected branches can: nobody
// pushes to it, or the maintainers alone, the token's account among them,
// when the rule lets the operator push; maintainers merge; nobody forces a
// push. A rule with checks also makes the project merge only a merge
// request whose pipeline passed. A protected branch holds no paths: the
// operator's merge holds them, as on GitHub. It is safe to repeat.
func (h *host) ProtectBranch(ctx context.Context, repo ports.Repository, branch string, rule ports.BranchRule) error {
	what := "protecting branch " + branch + " of " + repo.Owner + "/" + repo.Name
	// The rule is kept first, so a call cut short leaves the merge holding
	// the new rule, never an older, looser one.
	if err := h.keepBranchRule(ctx, repo, branch, rule); err != nil {
		return err
	}
	push := accessNoOne
	if rule.OperatorPushes {
		push = accessMaintainer
	}
	if err := h.replaceBranchRule(ctx, repo, branch, what, map[string]any{keyName: branch, "push_access_level": push,
		"merge_access_level": accessMaintainer, "allow_force_push": false}); err != nil {
		return err
	}
	if len(rule.StatusContexts) == 0 {
		return nil
	}
	_, err := h.call(ctx, what, http.MethodPut, projectPath(repo),
		map[string]any{"only_allow_merge_if_pipeline_succeeds": true}, nil, http.StatusOK)
	return err
}

// replaceBranchRule makes rule the one of branch, in place of any there. After
// a project's first push GitLab protects its default branch by itself, in the
// background, and its rule can land between the two calls (#369): the POST is
// then refused, and both are made again, settleTries times in all. Only
// GitLab's 201 to this POST is success. ctx ends the tries, never a DELETE's
// POST: giving up leaves the rule that stood in the way, never none by this
// call's doing.
func (h *host) replaceBranchRule(ctx context.Context, repo ports.Repository, branch, what string,
	rule map[string]any) error {
	at := projectPath(repo) + "/protected_branches"
	replace := func() (answer, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
		defer cancel()
		if a, err := h.call(ctx, what, http.MethodDelete, at+"/"+url.PathEscape(branch), nil, nil,
			http.StatusNoContent, http.StatusNotFound); err != nil {
			return a, err
		}
		return h.call(ctx, what, http.MethodPost, at, rule, nil, http.StatusCreated)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for tries := 1; ; tries++ {
		a, err := replace()
		if err == nil || !ruleThere(a) || tries == settleTries {
			return err
		}
		if waitErr := settle(ctx); waitErr != nil {
			return errors.Join(err, waitErr)
		}
	}
}

// ruleThere reports whether a refuses a branch's rule because it has one:
// HTTP 409, or 422 when two are made at the same moment.
func ruleThere(a answer) bool {
	return a.status == http.StatusConflict ||
		a.status == http.StatusUnprocessableEntity && strings.Contains(string(a.data), "has already been taken")
}

// ProtectTags lets only maintainers create the tags pattern matches. It is
// safe to repeat (#369): GitLab answers 422 for a rule already there, as it
// does for one it can't hold, so only a read that shows this very rule
// makes a 422 a success.
func (h *host) ProtectTags(ctx context.Context, repo ports.Repository, pattern string) error {
	what := "protecting tags " + pattern + " of " + repo.Owner + "/" + repo.Name
	a, err := h.call(ctx, what, http.MethodPost, projectPath(repo)+"/protected_tags",
		map[string]any{keyName: pattern, "create_access_level": accessMaintainer}, nil, http.StatusCreated)
	if err == nil || a.status != http.StatusUnprocessableEntity {
		return err
	}
	var rule protectedTag
	read, readErr := h.call(ctx, "reading the rule of tags "+pattern+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/protected_tags/"+url.PathEscape(pattern), nil, &rule, http.StatusOK, http.StatusNotFound)
	switch {
	case readErr != nil:
		return errors.Join(err, readErr)
	case read.status == http.StatusNotFound:
		return err
	case !rule.maintainersOnly(pattern):
		return fmt.Errorf("%w; the rule there lets others than the maintainers create them", err)
	}
	return nil
}

// protectedTag is a protected tag as GitLab's API has it.
type protectedTag struct {
	Name   string `json:"name"`
	Create []struct {
		AccessLevel int    `json:"access_level"`
		UserID      *int64 `json:"user_id"`
		GroupID     *int64 `json:"group_id"`
		DeployKeyID *int64 `json:"deploy_key_id"`
	} `json:"create_access_levels"`
}

// maintainersOnly reports whether t is the rule ProtectTags makes for
// pattern: its tags are the maintainers' to create, and no lower role's,
// user's, group's or deploy key's.
func (t protectedTag) maintainersOnly(pattern string) bool {
	for _, c := range t.Create {
		if c.AccessLevel != accessMaintainer || c.UserID != nil || c.GroupID != nil || c.DeployKeyID != nil {
			return false
		}
	}
	return t.Name == pattern && len(t.Create) > 0
}

// The rule a merge is held to (#299). GitLab's protected branch holds who
// pushes and who merges; the paths no merge request may change and the
// checks that must pass on its head are MergePullRequest's to check, as
// GitHub's adapter does. They are kept in the project's CI/CD variable
// THOPUS_BRANCH_RULES, a JSON object of each protected branch's rule, which
// only a maintainer reads or writes: an agent's token is a developer's
// (gitlab_host_agents.go), so it can't loosen the rule it is held to.
const rulesVariable = "THOPUS_BRANCH_RULES"

// keptRule is what the variable keeps of a branch's rule.
type keptRule struct {
	StatusContexts []string `json:"statusContexts,omitempty"`
	ProtectedPaths []string `json:"protectedPaths,omitempty"`
}

// keptRules reads the variable; found is false without it.
func (h *host) keptRules(ctx context.Context, repo ports.Repository) (rules map[string]keptRule, found bool, err error) {
	var v struct {
		Value string `json:"value"`
	}
	a, err := h.call(ctx, "reading the branch rules of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/variables/"+rulesVariable, nil, &v, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return map[string]keptRule{}, false, err
	}
	rules = map[string]keptRule{}
	if err := json.Unmarshal([]byte(v.Value), &rules); err != nil {
		return nil, true, fmt.Errorf("gitlab: the variable %s of %s/%s is no rule the factory wrote: %w", rulesVariable,
			repo.Owner, repo.Name, err)
	}
	return rules, true, nil
}

// keepBranchRule writes branch's rule into the variable.
func (h *host) keepBranchRule(ctx context.Context, repo ports.Repository, branch string, rule ports.BranchRule) error {
	rules, found, err := h.keptRules(ctx, repo)
	if err != nil && !found {
		return err
	}
	if rules == nil {
		rules = map[string]keptRule{}
	}
	rules[branch] = keptRule{StatusContexts: rule.StatusContexts, ProtectedPaths: rule.ProtectedPaths}
	value, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	what := "keeping the branch rules of " + repo.Owner + "/" + repo.Name
	if found {
		_, err = h.call(ctx, what, http.MethodPut, projectPath(repo)+"/variables/"+rulesVariable,
			map[string]any{"value": string(value)}, nil, http.StatusOK)
		return err
	}
	_, err = h.call(ctx, what, http.MethodPost, projectPath(repo)+"/variables",
		map[string]any{"key": rulesVariable, "value": string(value), "raw": true}, nil, http.StatusCreated)
	return err
}

// refusal says why branch's kept rule refuses the merge of merge request
// number at headSHA, or "" when it passes. A variable that can't be read
// as a rule refuses every merge: a weakened rule stops merges, never
// loosens one.
func (h *host) refusal(ctx context.Context, repo ports.Repository, branch string, number int,
	headSHA string) (string, error) {
	rules, _, err := h.keptRules(ctx, repo)
	if err != nil {
		return "", err
	}
	rule := rules[branch]
	if len(rule.ProtectedPaths) > 0 {
		files, err := h.PullRequestFiles(ctx, repo, number)
		if err != nil {
			return "", err
		}
		var protected []string
		for _, f := range files {
			if underPaths(f, rule.ProtectedPaths) {
				protected = append(protected, f)
			}
		}
		if len(protected) > 0 {
			return "it changes " + strings.Join(protected, ", ") + ", which no merge request may", nil
		}
	}
	if len(rule.StatusContexts) > 0 {
		checks, err := h.CombinedStatus(ctx, repo, headSHA)
		if err != nil {
			return "", err
		}
		if unpassed := model.UnpassedChecks(rule.StatusContexts, checks.Contexts); len(unpassed) > 0 {
			return "no check matching " + strings.Join(unpassed, ", ") + " has passed on " + headSHA, nil
		}
	}
	return "", nil
}

// underPaths reports whether file is one of paths or below one that is a
// directory, ending in "/".
func underPaths(file string, paths []string) bool {
	for _, p := range paths {
		if file == p || strings.HasSuffix(p, "/") && strings.HasPrefix(file, p) {
			return true
		}
	}
	return false
}
