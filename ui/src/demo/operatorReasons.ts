// The reasons that the demo's conditions and Task histories give, by the
// condition's type; `history` is a Task's status.history. fixture.test.ts
// holds the demo to this list, so that it says nothing the operator can't.
//
// The operator's Go code is where they come from. operatorReasons.test.ts
// looks for each word there, but can't tell which condition it is written
// on. So look yourself before you add a word, and take one out that the demo
// no longer gives. A reason is a constant, or a word beside a condition's status:
//
//   grep -rnE '"WaitingForSlot"' api/v1beta1 internal --include='*.go' --exclude='*_test.go'
//
// Check that the constant found is written on this condition: a phase, such as
// Reviewing or AwaitingApproval, is a word in the same files, but no reason.
// docs/reference/conditions.md says what each reason means. Last compared with
// the operator in December 2026, after v0.33.2.

export const OPERATOR_REASONS: Record<string, readonly string[]> = {
  // Tasks: internal/controller/task_*.go, internal/engine and internal/model/spec.go.
  history: [
    'AgentUnavailable',
    'Checking',
    'Failed',
    'Merged',
    'NextRound',
    'Running',
    'RunningOutside',
    'Triaged',
    'Verifying',
    'Waiting',
    'WaitingForAgent',
    'WaitingForApproval',
    'WaitingForEnvironment',
    'WaitingForSlot',
  ],
  NeedsYou: ['WaitingForApproval'],
  Progressing: [
    'AgentUnavailable',
    'Checking',
    'Failed',
    'Merged',
    'Triaged',
    'Waiting',
    'WaitingForApproval',
    'WaitingForSlot',
  ],
  Succeeded: ['Failed', 'Merged', 'Scored', 'Triaged'],

  // Problems: internal/controller/problem_*.go and internal/model/problem_round.go.
  NeedsInput: ['PlannerNeedsInput', 'Resolved'],
  Paused: ['Paused'],
  Planned: ['Applied', 'PlannerNeedsInput'],
  WithinDailyBudget: ['OverDailyBudget', 'WithinBudget'],

  // Agents: internal/controller/agent_connect.go.
  Connected: ['Connected'],

  // Units: api/v1beta1/shared_types.go and, for Deployed, internal/model/deploy_ship.go.
  Applied: ['AddedAfterScaffold', 'WaitingForScaffold'],
  BundleCurrent: ['UpToDate'],
  ChoicesValid: ['UnsupportedType', 'Valid'],
  Deployed: ['WaitingForApproval'],
  DomainsApplied: ['AddedAfterScaffold', 'AppliedAtScaffold'],
  ReferencesResolved: ['NotFound', 'Resolved'],
  RepositoryCreated: ['Created'],
  Scaffolded: ['Scaffolded', 'Scaffolding'],

  // Crews: internal/controller/crew_*.go, and gomodule.go, publish.go and schedule.go in internal/model.
  ModulePublished: ['WaitsForRelease'],
  Published: ['Unauthorized'],
  ReleaseTarget: ['SetByProblem'],
  Released: ['Released'],
  Scheduled: ['Scheduled'],

  // A Crew's phase or UnitNotReady (crewReady in internal/controller/crew_controller.go); of a Chat, a
  // DeployTarget and a TestEnvironment, Ready or what is wrong (chat.go, deploy.go and testenv*.go in internal/model); of an AlertSource, Receiving.
  Ready: ['CredentialsInvalid', 'Paused', 'Ready', 'Receiving', 'UnitNotReady', 'Working'],
  CI: ['Serving'],
  CredentialsValid: ['CredentialRefused', 'Valid'],
  Invited: ['InviteRefused'],

  // Benchmarks: internal/model/benchmark.go.
  Done: ['Finished'],
}
