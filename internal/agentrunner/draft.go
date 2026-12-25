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

package agentrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/prover"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The two steps of a round that lacks a Framework (#814; docs/design.md, "A
// template that agents drafted"). In one an agent writes a draft. In the other,
// in a sandbox of its own, the draft's commands run and no agent does, so that
// the record of a proof is never an agent's word.

const (
	// proofUser is the user a draft's commands run as: nobody the images know,
	// and not thopus-agent's.
	proofUser = 64814
	// proofTimeout is how long each command of a proof may take.
	proofTimeout = 10 * time.Minute
)

// proofPassed are the variables of the sandbox a draft's commands get, when
// they are set: how to reach the network.
var proofPassed = []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy"}

// draftTemplate has the agent write or mend the draft of the template the
// round lacks. This is the one place that starts to draft: what may spare the
// drafting, such as a template on the shared list (#816), comes before the
// session here.
func draftTemplate(ctx context.Context, job Job, agent Agent, r *repo, prog *runProgress, result Result) Result {
	fail := func(err error) Result {
		result.Error = err.Error()
		return result
	}
	files, err := r.passFiles(ctx, job, job.PlanFrom)
	if err != nil {
		return fail(err)
	}
	need, err := model.ParseTemplateNeed(files[model.PlanNeedsTemplateFile])
	if err != nil {
		return fail(fmt.Errorf("%s: %w", model.PlanNeedsTemplateFile, err))
	}
	guide, err := model.DrafterGuide(job.CI)
	if err != nil {
		return fail(err)
	}
	prompt, err := model.DraftPrompt(guide, need, job.PlanStep.Try(), job.Goal)
	if err != nil {
		return fail(err)
	}
	if prog.from == nil {
		if err := r.startFrom(ctx, job.PlanFrom); err != nil {
			return fail(err)
		}
	}
	dir := filepath.Join(r.dir, filepath.FromSlash(model.PlanDraftDir))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fail(err)
	}
	summary, err := prog.session(ctx, agent, r.dir, prompt)
	result.Summary = shorten(summary, maxPlanSummary)
	if err != nil {
		return agentFailed(job, result, err)
	}
	// The next try reads what was asked, not what this one made of it.
	for _, name := range []string{model.PlanNeedsTemplateFile, model.PlanNeedsInputFile} {
		if err := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(name)), []byte(files[name]), 0o600); err != nil {
			return fail(err)
		}
	}
	// Only the step that proves a draft leaves a proof.
	if err := os.RemoveAll(filepath.Join(dir, scaffold.ProofDir)); err != nil {
		return fail(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) == 0 {
		return fail(fmt.Errorf("the agent wrote no draft in %s/", model.PlanDraftDir))
	}
	return pushPlan(ctx, job, r, result)
}

// proveDraft runs the proof of the draft on PlanFrom and pushes it with the
// record. No agent takes part. While the draft's commands run there is no clone
// and no credential file, and they run as another user than thopus-agent.
func proveDraft(ctx context.Context, job Job, r *repo, prog *runProgress, result Result) Result {
	fail := func(err error) Result {
		result.Error = err.Error()
		return result
	}
	if err := r.startFrom(ctx, job.PlanFrom); err != nil {
		return fail(err)
	}
	work, err := os.MkdirTemp("", "draft-") // for thopus-agent's user alone
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	draft := filepath.Join(work, "draft")
	if err := os.Rename(filepath.Join(r.dir, filepath.FromSlash(model.PlanDraftDir)), draft); err != nil {
		// Another file system, such as a workspace volume.
		if err := copyDraft(filepath.Join(r.dir, filepath.FromSlash(model.PlanDraftDir)), draft); err != nil {
			return fail(err)
		}
	}
	// A proof that is stopped starts over: there is no session to keep.
	prog.repo = nil
	if err := emptyDir(r.dir); err != nil {
		return fail(err)
	}
	user := uint32(proofUser)
	if job.tuning.proofAsSelf {
		user = 0
	}
	record, err := prove(ctx, draft, job.CI, user, os.Stdout)
	if err != nil {
		return fail(err)
	}
	result.Summary = shorten(proofSummary(record), maxPlanSummary)
	// A proof may outlast the token the job started with, and no .netrc was
	// written for the draft to find: the clone's own address has it.
	if username, token, ok := ReadCredentials(job.CredentialsDir); ok {
		job.Username, job.Token = username, token
	}
	job.CredentialsDir = ""
	if r, err = planAgain(ctx, job, r.dir); err != nil {
		return fail(err)
	}
	to := filepath.Join(r.dir, filepath.FromSlash(model.PlanDraftDir), scaffold.ProofDir)
	if err := errors.Join(os.RemoveAll(to), copyDraft(filepath.Join(draft, scaffold.ProofDir), to)); err != nil {
		return fail(err)
	}
	return pushPlan(ctx, job, r, result)
}

// prove runs the proof of the draft in dir for a CI system, here and as user.
func prove(ctx context.Context, dir, ciName string, user uint32, out io.Writer) (scaffold.ProofRecord, error) {
	ci, err := model.CIByName(ciName)
	if err != nil {
		return scaffold.ProofRecord{}, err
	}
	runner := prover.Runner{OnHost: true, User: user, Timeout: proofTimeout}
	for _, name := range proofPassed {
		if value := os.Getenv(name); value != "" {
			if problem := prover.EnvProblem(name, value); problem != "" {
				slog.Warn("Left a variable out of the proof", "reason", problem)
				continue
			}
			runner.Passed = append(runner.Passed, name)
		}
	}
	return prover.Prove(ctx, prover.Options{Draft: dir, CI: ci, Runner: runner}, out)
}

// ProveCommand is the subcommand of thopus-agent with which the agent that
// drafts tries its draft. What it says counts for nothing with the operator.
const ProveCommand = "prove"

// ProveMain runs `thopus-agent prove DIR`: 0 for a proven draft, 1 for one that
// isn't, 2 for a wrong call.
func ProveMain(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprintln(stderr, "usage: thopus-agent prove DIR, the folder of a drafted template")
		return 2
	}
	var user uint32
	if os.Getuid() == 0 {
		user = proofUser
	}
	record, err := prove(ctx, args[0], os.Getenv(EnvCI), user, stdout)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "prove:", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "\n%s\nThe output is in %s\n", prover.Summary(record), filepath.Join(args[0], scaffold.ProofDir))
	if !record.Proven {
		return 1
	}
	return 0
}

// proofSummary is a proof in a sentence.
func proofSummary(record scaffold.ProofRecord) string {
	if record.Proven {
		return "Proven in " + strconv.Itoa(len(record.Steps)) + " steps."
	}
	for _, s := range record.Steps {
		if !s.OK {
			return "Not proven. " + s.Name + ": " + s.Why
		}
	}
	return "Not proven."
}

// startFrom puts the plan/ of a pushed branch in the working tree in place of
// what is there.
func (r *repo) startFrom(ctx context.Context, branch string) error {
	if _, err := r.git(ctx, r.dir, "rm", "-r", "--quiet", "--ignore-unmatch", "--", model.PlanDir); err != nil {
		return err
	}
	_, err := r.git(ctx, r.dir, "checkout", "origin/"+branch, "--", model.PlanDir)
	return err
}

// copyDraft copies a folder of a draft. A link stays one, which the prover then
// follows nowhere out of the draft.
func copyDraft(from, to string) error {
	return os.CopyFS(to, os.DirFS(from))
}
