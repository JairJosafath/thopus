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

// Package agentrunner is the logic of thopus-agent, the program that runs inside an
// agent's sandbox. It reads one job from its environment, clones the Unit's
// repository (or, planning, the Problem's) with a token scoped to that
// repository, runs the agent, and returns one Result. It has no Kubernetes credentials: the operator reads the Result from
// the sandbox pod's termination message.
//
// It must not import Kubernetes, controller-runtime, the api package or the Git
// host adapter; see docs/architecture.md.
package agentrunner

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// Roles a sandbox can play in a Task round. Verify builds, starts and checks a
// change the reviewer approved, and pushes nothing. Plan is a Plan Task's
// round: it plans a Problem in the Problem's repository. Triage is a Triage
// Task's run: it reads the issue and the repository, and pushes nothing.
// Score is a Score Task's run: it judges a finished change against a
// Scorer's criteria, and pushes nothing.
const (
	RoleImplement = "implement"
	RoleReview    = "review"
	RoleVerify    = "verify"
	RolePlan      = "plan"
	RoleTriage    = "triage"
	RoleScore     = model.RoleScorer
)

// triageBranch is the local branch a triage run reads the base on; it is
// never pushed.
const triageBranch = "triage"

// scoreBranch is the local branch a judge run reads the base on; it is never
// pushed.
const scoreBranch = "score"

// Environment variables the operator sets on the sandbox.
const (
	EnvRole        = "THOPUS_ROLE"
	EnvRepoURL     = "THOPUS_REPO_URL"
	EnvBranch      = "THOPUS_BRANCH"
	EnvBase        = "THOPUS_BASE"
	EnvGoal        = "THOPUS_GOAL"
	EnvFeedback    = "THOPUS_FEEDBACK"
	EnvProject     = "THOPUS_PROJECT"
	EnvUnit        = "THOPUS_UNIT"
	EnvTask        = "THOPUS_TASK"
	EnvRound       = "THOPUS_ROUND"
	EnvMaxRounds   = "THOPUS_MAX_ROUNDS"
	EnvGitUsername = "THOPUS_GIT_USERNAME"
	EnvGitToken    = "THOPUS_GIT_TOKEN" //nolint:gosec // an environment variable's name
	// EnvGitCredentialsDir is where the sandbox mounts the Unit's agent
	// Git Secret, its username and token, which the kubelet keeps up to date:
	// a token the operator mints again during a run reaches it there (#418).
	EnvGitCredentialsDir = "THOPUS_GIT_CREDENTIALS_DIR" //nolint:gosec // an environment variable's name
	// GitCredentialsDir is where the operator mounts that Secret.
	GitCredentialsDir = "/etc/thopus-agent/git" //nolint:gosec // a folder, not a credential
	// EnvGitReadDir is where the sandbox mounts the credential that reads
	// the project's other repositories, its username and token, on a host
	// whose agent token reaches one repository (#418); unset elsewhere.
	EnvGitReadDir = "THOPUS_GIT_READ_DIR"
	// GitReadDir is where the operator mounts it.
	GitReadDir      = "/etc/thopus-agent/git-read"
	EnvCheckCommand = "THOPUS_CHECK_COMMAND"
	EnvContext      = "THOPUS_CONTEXT"
	// EnvProtectedPaths lists the paths the agent must not change, the
	// platform's and the Standard's, comma-separated.
	EnvProtectedPaths = "THOPUS_PROTECTED_PATHS"
	// EnvPersonPaths lists the protected paths the Git host takes from no
	// agent, comma-separated: only a person changes them (#756).
	EnvPersonPaths = "THOPUS_PERSON_PATHS"
	// EnvUnitPath is the folder of the Unit's code in a repository Units
	// share, "" at its root: the agent may change only files under it, besides
	// a Standard change's allowed paths (#270).
	EnvUnitPath = "THOPUS_UNIT_PATH"
	// EnvGuidesPath is the folder that holds the Unit's AGENTS.md,
	// docs/agents/ and docs/style/ in a repository Units share, "" when they
	// are at the root. The operator names it only when the folder's are the
	// Standard's and protected, never a file an agent wrote there (#660).
	EnvGuidesPath = "THOPUS_GUIDES_PATH"
	// EnvMovedFrom is the folder a move a Problem's round asked for took
	// the Unit from, in the same repository: its agents may change it too,
	// to take the code out once it is copied (docs/plans/done/reshape.md).
	EnvMovedFrom = "THOPUS_MOVED_FROM"
	// EnvAllowedPaths lists the protected paths an approved Standard change lets
	// this Task change, comma-separated.
	EnvAllowedPaths = "THOPUS_ALLOWED_PATHS"
	// EnvResumed is "true" when the Task resumes after its Standard change merged.
	EnvResumed = "THOPUS_RESUMED"
	// EnvIssue is the number of the issue the goal comes from, if any.
	EnvIssue = "THOPUS_ISSUE"
	// EnvSpecPath is the spec file of a Spec Task's issue, docs/specs/<issue>.md:
	// its implement run writes the spec there and changes nothing else, and
	// its review run reviews that spec.
	EnvSpecPath = "THOPUS_SPEC_PATH"
	// EnvPullRequest is the number of the Task's open pull request, when an
	// implement run's branch already has one.
	EnvPullRequest = "THOPUS_PULL_REQUEST"
	// EnvHarness and EnvModel say which agent program runs, with which model.
	EnvHarness = "THOPUS_HARNESS"
	EnvModel   = "THOPUS_MODEL"
	// EnvApproach is the Agent's approach: how the harness is run for the
	// role (model.Approaches); empty is the default.
	EnvApproach = "THOPUS_APPROACH"
	// EnvModelBaseURL is the model proxy's URL, set by the operator for a
	// sandbox on the shared key, whatever its harness; each harness turns it
	// into its CLI's own setting (docs/plans/harnesses.md, decision 4).
	EnvModelBaseURL = "THOPUS_MODEL_BASE_URL"
	// EnvModelUpstream names the proxy's upstream the harness calls instead
	// of its own (Agent.spec.upstream, decision 4); set only with
	// EnvModelBaseURL.
	EnvModelUpstream = "THOPUS_MODEL_UPSTREAM"
	// EnvRelated lists the repositories of related Units, as
	// name=url pairs, comma-separated. They are cloned read-only.
	EnvRelated = "THOPUS_RELATED"
	// EnvContextRepository is the clone URL of the repository that holds
	// the Unit's slice of its Problem's open context, and EnvContextPath the
	// slice's path in it. The runner clones it read-only, as a related one,
	// and every role's prompt holds the slice.
	EnvContextRepository = "THOPUS_CONTEXT_REPOSITORY"
	EnvContextPath       = "THOPUS_CONTEXT_PATH"
	// EnvProblem is the Problem a plan run plans.
	EnvProblem = "THOPUS_PROBLEM"
	// EnvPlanStep is the step of a round's passes a plan run does
	// (model.PassStep), unset for the round's plan itself; EnvPlanFrom is the
	// branch that holds the plan it starts from (#809).
	EnvPlanStep = "THOPUS_PLAN_STEP"
	EnvPlanFrom = "THOPUS_PLAN_FROM"
	// EnvCI is the CI system a drafted template is proven for, by its name in
	// internal/model.
	EnvCI = "THOPUS_CI"
	// EnvGoRegistry is the owner's Go package registry, where GoProxy sends
	// the factory's module paths.
	EnvGoRegistry = "THOPUS_GO_REGISTRY"
	// EnvNpmScope is the scope the owner's npm packages are named under, and
	// EnvNpmRegistry the registry that serves it; both or neither.
	EnvNpmScope    = "THOPUS_NPM_SCOPE"
	EnvNpmRegistry = "THOPUS_NPM_REGISTRY"
	// EnvNpmToken installs from a registry on another host than the Git
	// host; the Git host's own registry takes the agent's Git token.
	EnvNpmToken = "THOPUS_NPM_TOKEN" //nolint:gosec // an environment variable's name
	// EnvPyPIIndex is the simple index the owner's Python packages are
	// installed from, and EnvPyPIToken installs from one on another host
	// than the Git host.
	EnvPyPIIndex = "THOPUS_PYPI_INDEX"
	EnvPyPIToken = "THOPUS_PYPI_TOKEN" //nolint:gosec // an environment variable's name
	// EnvSessionTokenLimit is the Agent's sessionTokenLimit: the size at which
	// an agent session hands off to a fresh one.
	EnvSessionTokenLimit = "THOPUS_AGENT_SESSION_TOKEN_LIMIT" //nolint:gosec // an environment variable's name
	// EnvCheckpointDir is where the sandbox mounts its checkpoint volume:
	// thopus-agent saves an interrupted run there and goes on from it in the
	// sandbox's next pod (checkpoint.go). Unset: no checkpoints.
	EnvCheckpointDir = "THOPUS_CHECKPOINT_DIR"
	// EnvCriteria is a judge run's criteria, a JSON array of strings: what
	// the Scorer asks, kept apart from the evidence in the goal, which the
	// judge reads as data.
	EnvCriteria = "THOPUS_CRITERIA"
	// EnvEnvironments are the test environments the run leased, a JSON
	// array of {"name", "description"}: the prompt lists them, and
	// thopus-env run reaches each at THOPUS_ENV_<NAME>_URL
	// (docs/plans/done/test-environments.md, T4 and T13).
	EnvEnvironments = "THOPUS_ENVIRONMENTS"
	// EnvIssues are the repository's other issues a triager compares the
	// issue with, a JSON array of {"number", "title", "closed"}
	// (model.TriageOthers): a "duplicate" names one of them.
	EnvIssues = "THOPUS_ISSUES"
	// EnvChecks is the Unit's checks setting as CI applies it,
	// model.ChecksBeforeRelease when CI runs only the light check on a
	// change; unset when CI runs the full check on every change (#555).
	EnvChecks = "THOPUS_CHECKS"
)

// TestEnvironment is a test environment a run leased, as the prompt names it.
type TestEnvironment struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// TestRuns means the environment runs test packages on devices, with
	// `thopus-env test`, rather than commands (T12).
	TestRuns bool `json:"testRuns,omitempty"`
}

// CheckpointDir is where the operator mounts a sandbox's checkpoint volume.
const CheckpointDir = "/checkpoint"

// Job is one sandbox run: implement a goal on a branch, review or verify that branch, or
// plan a round of a Problem on plan/<round>.
type Job struct {
	Role     string
	RepoURL  string
	Branch   string
	Base     string
	Goal     string
	Feedback string
	// Context says what the application is for: its system, description and needs.
	Context string
	Project string
	Unit    string
	Task    string
	Round   int
	// MaxRounds is the last round the Task gets; 0 when unknown.
	MaxRounds int
	Username  string
	Token     string
	// CredentialsDir holds the files username and token, the Git
	// credentials as they are now: the run reads them again while it works
	// (WatchCredentials). Empty when the sandbox mounts none.
	CredentialsDir string
	// ReadDir holds the files username and token of the credential that
	// reads the project's other repositories, "" for none (#418).
	ReadDir string
	// CheckCommand is the quality contract, run in the repository after the agent.
	CheckCommand []string
	// ProtectedPaths are the paths the agent must not change, as the operator
	// computed them for the Unit's CI system: the platform's and the
	// Standard's.
	ProtectedPaths []string
	// PersonPaths are the paths the Git host refuses from an agent's push: a
	// change that needs one ends the Task as a request to a person (#756).
	PersonPaths []string
	// AllowedPaths gate the Task: when set, it may change only these paths.
	AllowedPaths []string
	// UnitPath is the folder of the Unit's code in a repository Units
	// share, "" at its root: the agent may change files only under it,
	// besides AllowedPaths (#270).
	UnitPath string
	// GuidesPath is the folder that holds the Unit's guides, "" at the root
	// (#660).
	GuidesPath string
	// MovedFrom is the Unit's old folder in the same repository while a
	// move is carried out: the agent may change files under it too.
	MovedFrom string
	// Resumed is true when the Task resumes after its Standard change merged.
	Resumed bool
	// ChecksBeforeRelease means CI runs only the light check on a change and
	// the full check before a release (EnvChecks): the prompts say so.
	ChecksBeforeRelease bool
	// Issue is the issue the goal comes from; 0 for a written goal.
	Issue int
	// SpecPath is a Spec Task's spec file: the implement run writes the spec
	// there and nothing else, and the review run reviews it. Empty for any
	// other Task.
	SpecPath string
	// PullRequest is the open pull request of the branch an implement run
	// works on; 0 when it has none yet. With one, a run that commits nothing
	// is a round for the reviewer: it may have changed only the pull request.
	PullRequest int
	// Harness is the agent program, and Model the model it uses (empty: its default).
	Harness string
	Model   string
	// Approach is how the harness is run for the role (model.Approaches).
	Approach string
	// Related are the repositories of related Units, by Unit name.
	Related map[string]string
	// ContextRepository and ContextPath are where the Unit's slice of its
	// Problem's open context is; empty: it has none.
	ContextRepository string
	ContextPath       string
	// Problem is the Problem a plan run plans; its repository is RepoURL.
	Problem string
	// PlanStep and PlanFrom are EnvPlanStep's and EnvPlanFrom's.
	PlanStep model.PassStep
	PlanFrom string
	// CI is EnvCI's, set for the steps that draft and prove a template.
	CI string
	// GoRegistry is the owner's Go package registry; empty: no GoProxy.
	GoRegistry string
	// NpmScope and NpmRegistry are the owner's npm scope and the registry
	// that serves it; empty: no .npmrc. NpmToken installs from a registry
	// on another host than the Git host.
	NpmScope, NpmRegistry, NpmToken string
	// PyPIIndex is the simple index the owner's Python packages are
	// installed from, and PyPIToken installs from one on another host than
	// the Git host.
	PyPIIndex, PyPIToken string
	// SessionTokenLimit is the size at which an agent session hands off to a
	// fresh one; 0: sessions run to their end.
	SessionTokenLimit int64
	// CheckpointDir is the sandbox's checkpoint volume; empty: none.
	CheckpointDir string
	// PodInfoDir is where the pod sees its own annotations, which may ask the
	// run to pause (pause.go); empty: the run never pauses.
	PodInfoDir string
	// Criteria are a judge run's criteria; empty for any other role.
	Criteria []string
	// Environments are the test environments the run leased, by name.
	Environments []TestEnvironment
	// Issues are a triage run's view of the repository's other issues,
	// open and recently closed; empty for any other role.
	Issues []model.TriageOther

	// tuning is the run's waits, clock and Claude Code config directory;
	// the zero value is the defaults (tuning.go).
	tuning tuning
}

// parseRelated reads the related repositories, name=url pairs,
// comma-separated; nil when there are none.
func parseRelated(list string) (map[string]string, error) {
	var out map[string]string
	for pair := range strings.SplitSeq(list, ",") {
		if pair = strings.TrimSpace(pair); pair == "" {
			continue
		}
		name, repoURL, ok := strings.Cut(pair, "=")
		if !ok || name == "" || repoURL == "" {
			return nil, fmt.Errorf("%s: %q is not name=url", EnvRelated, pair)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = repoURL
	}
	return out, nil
}

// parseCriteria reads a judge run's criteria, a JSON array of strings; none
// when unset.
func parseCriteria(criteria string) ([]string, error) {
	if criteria == "" {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(criteria), &out); err != nil {
		return nil, fmt.Errorf("%s is not a JSON array of strings: %w", EnvCriteria, err)
	}
	return out, nil
}

// defaultHarness names the default harness and approach for a job that
// names none, and refuses a harness thopus-agent lacks or an approach its
// harness doesn't honour.
func (job *Job) defaultHarness() error {
	if job.Harness == "" {
		job.Harness = harnesses[0].Name
	}
	h, ok := harnessOf(job.Harness)
	if !ok {
		return fmt.Errorf("%s=%q: want %s", EnvHarness, job.Harness, oneOf(Harnesses()))
	}
	if job.Approach == "" {
		job.Approach = model.ApproachDefault
	}
	if !slices.Contains(h.approaches(), job.Approach) {
		return fmt.Errorf("%s=%q: the harness %s takes %s", EnvApproach, job.Approach, h.Name, oneOf(h.approaches()))
	}
	return nil
}

// parseLists reads the run's JSON lists into job: the test environments it
// leased and a triager's other issues; none when unset.
func parseLists(getenv func(string) string, job *Job) error {
	if envs := getenv(EnvEnvironments); envs != "" {
		if err := json.Unmarshal([]byte(envs), &job.Environments); err != nil {
			return fmt.Errorf("%s is not a JSON array of test environments: %w", EnvEnvironments, err)
		}
	}
	if issues := getenv(EnvIssues); issues != "" {
		if err := json.Unmarshal([]byte(issues), &job.Issues); err != nil {
			return fmt.Errorf("%s is not a JSON array of issues: %w", EnvIssues, err)
		}
	}
	return nil
}

// JobFromEnv reads a Job from environment variables.
func JobFromEnv(getenv func(string) string) (Job, error) {
	job := Job{
		Role:     getenv(EnvRole),
		RepoURL:  getenv(EnvRepoURL),
		Branch:   getenv(EnvBranch),
		Base:     getenv(EnvBase),
		Goal:     getenv(EnvGoal),
		Feedback: getenv(EnvFeedback),
		Context:  getenv(EnvContext),
		Project:  getenv(EnvProject),
		Unit:     getenv(EnvUnit),
		Task:     getenv(EnvTask),
		Username: getenv(EnvGitUsername),
		Token:    getenv(EnvGitToken),

		CredentialsDir: getenv(EnvGitCredentialsDir),
		ReadDir:        getenv(EnvGitReadDir),
		Harness:        getenv(EnvHarness),
		Model:          getenv(EnvModel),
		Approach:       getenv(EnvApproach),
		Problem:        getenv(EnvProblem),
		PlanStep:       model.PassStep(getenv(EnvPlanStep)),
		PlanFrom:       getenv(EnvPlanFrom),
		CI:             getenv(EnvCI),
		GoRegistry:     getenv(EnvGoRegistry),
		NpmScope:       getenv(EnvNpmScope),
		NpmRegistry:    getenv(EnvNpmRegistry),
		NpmToken:       getenv(EnvNpmToken),
		PyPIIndex:      getenv(EnvPyPIIndex),
		PyPIToken:      getenv(EnvPyPIToken),
		SpecPath:       getenv(EnvSpecPath),

		ContextRepository: getenv(EnvContextRepository),
		ContextPath:       getenv(EnvContextPath),

		CheckpointDir: getenv(EnvCheckpointDir),
		PodInfoDir:    PodInfoDir,
	}
	if job.Base == "" {
		job.Base = "main"
	}
	job.ProtectedPaths = splitList(getenv(EnvProtectedPaths))
	job.PersonPaths = splitList(getenv(EnvPersonPaths))
	job.AllowedPaths = splitList(getenv(EnvAllowedPaths))
	job.UnitPath = strings.Trim(getenv(EnvUnitPath), "/")
	job.GuidesPath = strings.Trim(getenv(EnvGuidesPath), "/")
	job.MovedFrom = strings.Trim(getenv(EnvMovedFrom), "/")
	if resumed := getenv(EnvResumed); resumed != "" {
		var err error
		if job.Resumed, err = strconv.ParseBool(resumed); err != nil {
			return Job{}, fmt.Errorf("%s=%q is not true or false", EnvResumed, resumed)
		}
	}
	var err error
	if job.ChecksBeforeRelease, err = parseChecks(getenv(EnvChecks)); err != nil {
		return Job{}, err
	}
	if err := job.defaultHarness(); err != nil {
		return Job{}, err
	}
	if issue := getenv(EnvIssue); issue != "" {
		n, err := strconv.Atoi(issue)
		if err != nil || n < 1 {
			return Job{}, fmt.Errorf("%s=%q is not an issue number", EnvIssue, issue)
		}
		job.Issue = n
	}
	if pr := getenv(EnvPullRequest); pr != "" {
		n, err := strconv.Atoi(pr)
		if err != nil || n < 1 {
			return Job{}, fmt.Errorf("%s=%q is not a pull request number", EnvPullRequest, pr)
		}
		job.PullRequest = n
	}
	related, err := parseRelated(getenv(EnvRelated))
	if err != nil {
		return Job{}, err
	}
	job.Related = related
	if (job.ContextRepository == "") != (job.ContextPath == "") {
		return Job{}, fmt.Errorf("%s and %s go together", EnvContextRepository, EnvContextPath)
	}
	if strings.HasPrefix(job.ContextPath, "/") || slices.Contains(strings.Split(job.ContextPath, "/"), "..") {
		return Job{}, fmt.Errorf("%s=%q is not a path in the repository", EnvContextPath, job.ContextPath)
	}
	criteria, err := parseCriteria(getenv(EnvCriteria))
	if err != nil {
		return Job{}, err
	}
	job.Criteria = criteria
	if err := parseLists(getenv, &job); err != nil {
		return Job{}, err
	}
	job.CheckCommand = strings.Fields(getenv(EnvCheckCommand))
	if len(job.CheckCommand) == 0 {
		job.CheckCommand = strings.Fields(model.CheckCommand)
	}
	round := getenv(EnvRound)
	if round == "" {
		round = "1"
	}
	n, err := strconv.Atoi(round)
	if err != nil || n < 1 {
		return Job{}, fmt.Errorf("%s=%q is not a round number", EnvRound, round)
	}
	job.Round = n
	if limit := getenv(EnvSessionTokenLimit); limit != "" {
		if job.SessionTokenLimit, err = strconv.ParseInt(limit, 10, 64); err != nil || job.SessionTokenLimit < 0 {
			return Job{}, fmt.Errorf("%s=%q is not a number of tokens", EnvSessionTokenLimit, limit)
		}
	}
	if last := getenv(EnvMaxRounds); last != "" {
		if job.MaxRounds, err = strconv.Atoi(last); err != nil || job.MaxRounds < 0 {
			return Job{}, fmt.Errorf("%s=%q is not a round number", EnvMaxRounds, last)
		}
	}

	if err := job.check(); err != nil {
		return Job{}, err
	}
	return job, nil
}

// check refuses a job that misses what its role needs, and sets a plan's branch.
func (job *Job) check() error {
	if job.Role == RolePlan {
		// A round's plan always goes to its own branch.
		if job.Branch == "" {
			job.Branch = model.PassBranch(job.Round, job.PlanStep)
		}
		if job.Branch != model.PassBranch(job.Round, job.PlanStep) {
			return fmt.Errorf("%s=%q: a plan of round %d goes to %s", EnvBranch, job.Branch, job.Round,
				model.PassBranch(job.Round, job.PlanStep))
		}
		if job.PlanStep != "" && !job.PlanStep.ByAgent() && !job.PlanStep.Drafts() && !job.PlanStep.Proves() {
			return fmt.Errorf("%s=%q is no step an agent does", EnvPlanStep, job.PlanStep)
		}
		if (job.PlanStep == "") != (job.PlanFrom == "") {
			return fmt.Errorf("%s and %s go together", EnvPlanStep, EnvPlanFrom)
		}
	}
	if job.Role == RoleTriage {
		// A triage reads the base, and pushes no branch.
		job.Branch = triageBranch
	}
	if job.Role == RoleScore {
		// A judge reads the base, and pushes no branch.
		job.Branch = scoreBranch
		if len(job.Criteria) == 0 || len(job.Criteria) > model.MaxScoreCriteria {
			return fmt.Errorf("%s: a judge run needs 1 to %d criteria", EnvCriteria, model.MaxScoreCriteria)
		}
	}

	required := map[string]string{
		EnvRole: job.Role, EnvRepoURL: job.RepoURL, EnvBranch: job.Branch, EnvGoal: job.Goal,
		EnvUnit: job.Unit, EnvGitUsername: job.Username, EnvGitToken: job.Token,
	}
	if job.Role == RolePlan {
		// The problem repository holds the goal, and a Problem has no Unit.
		delete(required, EnvGoal)
		delete(required, EnvUnit)
		required[EnvProblem] = job.Problem
	}
	var missing []string
	for name, value := range required {
		if value == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing %s", strings.Join(sortedCopy(missing), ", "))
	}
	if !slices.Contains([]string{RoleImplement, RoleReview, RoleVerify, RolePlan, RoleTriage, RoleScore}, job.Role) {
		return fmt.Errorf("%s=%q: want %s, %s, %s, %s, %s or %s", EnvRole, job.Role, RoleImplement, RoleReview,
			RoleVerify, RolePlan, RoleTriage, RoleScore)
	}
	if job.Branch == job.Base {
		return errors.New("the work branch must not be the base branch")
	}
	if job.SpecPath != "" && (job.Issue == 0 || job.SpecPath != model.SpecPath(job.Issue)) {
		// A Spec Task writes its own issue's spec, there and nowhere else.
		return fmt.Errorf("%s=%q is not the spec of %s=%d", EnvSpecPath, job.SpecPath, EnvIssue, job.Issue)
	}
	return nil
}

// splitList splits a comma-separated list, trimming blanks and dropping empties.
func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseChecks reads EnvChecks: whether CI runs only the light check on a change.
func parseChecks(checks string) (bool, error) {
	switch checks {
	case "":
		return false, nil
	case model.ChecksBeforeRelease:
		return true, nil
	}
	return false, fmt.Errorf("%s=%q: want %q or nothing", EnvChecks, checks, model.ChecksBeforeRelease)
}
