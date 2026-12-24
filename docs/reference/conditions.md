# Conditions and reasons

A reason says why a condition in an object's status is True or False. Search this page
for the word you see.

## Read them

This prints the conditions of one object that aren't True:

```bash
kubectl -n webshop get unit orders-api -o json | jq -r \
  '.status.conditions[] | select(.status != "True") |
    "\(.type)  \(.reason)  \(.message)"'
```

In the UI's demo data:

```console
Applied  AddedAfterScaffold  Connectors added after the scaffold: redis; scaffolding happens once
Deployed  WaitingForApproval  v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry
```

- **Read the message:** it names the object, file or version, often the fix.
- **False isn't always wrong,** as with `Paused` and `NeedsInput`.
- **"Waits"** means do nothing: thopus looks again by itself.
- **A row starts with condition and status** where a table's reasons span several conditions.
- A reason such as `SecretMissing` stands on several kinds. Events aren't listed.

| Kind | Go to |
| --- | --- |
| Problem | [Problem](#problem), [its requests](#requests-of-a-problem) |
| Unit | [Unit](#unit), [its updates](#updates-of-a-unit), [its deploys](#deploys-of-a-unit) |
| Crew | [Crew](#crew), [its releases](#releases-of-a-crew) |
| Task | [Under way](#a-task-under-way), [ended](#a-task-that-ended) |
| GitProvider, DeployTarget, AlertSource, Chat | [Connections](#connections) |
| TestEnvironment | [TestEnvironment](#testenvironment) |
| Project, Benchmark, Scorer | [The rest](#project-benchmark-and-scorer) |

## Problem

| Reason | Meaning and fix |
| --- | --- |
| `Applied` | `Planned` True. The last plan is in place. |
| `Applying` | `Planned` False. Being applied. Waits for its Units. |
| `ApplyFailed` | `Planned` False. A step failed; retried. The message has the cause. |
| `RoundFailed` | `Planned` False. No plan came out. Repair what's named, then add a prompt. |
| `PlannerNeedsInput` | `Planned` False, `NeedsInput` True. [Answer the planner](../getting-started/steer.md#answer-a-question) in a prompt. |
| `NotFound` | `NeedsInput` True. Make the Agent, GitProvider, Secret or catalog entry that's named. |
| `Resolved` | `NeedsInput`, `IssuesFailed`, `NeedsYou` False. Nothing waits for you. |
| `IssuesWaiting` | `IssuesFailed` True. Agents gave up on one or more issues. [Answer them](../getting-started/steer.md#answer-a-failed-issue). |
| `Waiting` | `NeedsYou` True. See the *Needs you* list. |
| `Paused` | `Paused` True. The message names Tasks still running. |
| `Resumed` | `Paused` False. It goes on. |

### Requests of a Problem

On the condition `Requests`, for [requests from your users](../getting-started/requests.md).

| Reason | Meaning and fix |
| --- | --- |
| `Reading` | All sources are read. |
| `SecretMissing`, `SecretUnreadable` | Make the source's Secret as the message says. |
| `Unauthorized` | The tracker refuses the credential. Renew it. |
| `TokenLacksIssues` | Give the token read and write of issues. |
| `TokenLacksMembers` | Give the token team membership, or drop `teams`. |
| `TrackerNotFound` | No such repository, team or project, or it's unseen. |
| `IssuesDisabled` | Issues are turned off. |
| `IssueNotFound` | A request's item is gone or unseen. |
| `CannotClose` | The workflow can't close it. Close it, or [name the state](../requests-jira.md#5-say-how-an-item-is-closed-if-your-workflow-differs). |
| `TrackerUnavailable`, `TrackerError` | A limit, outage or unreadable answer. Waits. |

## Unit

| Reason | Meaning and fix |
| --- | --- |
| `Resolved` | `ReferencesResolved` True. Everything named exists. |
| `NotFound` | `ReferencesResolved` False. Make what's missing. |
| `Valid` | `ChoicesValid` True. The parts fit. |
| `UnsupportedType` | `ChoicesValid` False. A part doesn't support `type`. Choose another. |
| `UnsupportedFramework` | `ChoicesValid`, `StandardUpdated` False. A part doesn't support the Framework. Choose another. |
| `DeploysItself` | `ChoicesValid` False. This Framework deploys itself: use Deployment `gitea-release`. |
| `NotWired` | `ChoicesValid` False. The Framework lacks code for a named Connector. |
| `Created` | `RepositoryCreated` True. The repository exists. |
| `Settling` | `Scaffolded` False. Waits a moment for what's applied with it. |
| `Scaffolding`, `Moving` | `Scaffolded` False. Files are being written, or moved. |
| `WaitingForRepository` | `Scaffolded` False. Another Unit makes the shared repository first. |
| `Scaffolded` | `Scaffolded` True. The first commit is in place. |
| `GitError` | Several, False. The Git host failed; retried. If it stays, check the GitProvider. |
| `WaitingForScaffold` | `Applied` Unknown. Connectors go with the first commit. |
| `AppliedAtScaffold` | `Applied`, `DomainsApplied`, `OperationsApplied` True. In the first commit. |
| `AddedAfterScaffold` | `Applied`, `DomainsApplied`, `ChecksApplied`, `StandardUpdated` False. Added after the first commit, which [is written once](../concepts/scaffolding.md#what-is-written-once). File an issue for it. |
| `Present` | `TestEnvironments` True. The project has what the parts ask for. |
| `NotInProject` | `TestEnvironments` False. One is lacking; runs go on. [Add it](../guides/test-environments.md#add-an-environment-of-your-own). |

These leave the Unit `Failed` until you repair the cause and retry:

```bash
kubectl -n webshop annotate unit catalog-api factory.thopus.io/retry=$(date +%s) --overwrite
```

| Reason | Meaning and fix |
| --- | --- |
| `Failed` | Rendering or first commit failed. |
| `UnpinnedRef` | A template's `ref` is a branch. Use a tag or commit. |
| `TemplatePathNotFound` | The template's `path` isn't at that `ref`. |
| `LayerConflict` | Two templates write one file. Drop one. |
| `UnsupportedCI` | A template lacks this host's CI workflow. |
| `DomainNotMarkdown`, `DomainNoReadme` | A Domain holds only `*.md`, with a `README.md`. |
| `ForeignCommits` | Foreign commits. Rename, or [adopt it](../adopt.md). |
| `NothingToAdopt` | The adopted repository is empty. |
| `NoDefaultBranch` | No branch `main`. Rename the default branch. |
| `IdentityMismatch` | `.thopus.yaml` is missing, or names another project or Unit. |
| `PlaceOverlaps` | Its folder overlaps another Unit's. |
| `StackDiffers` | Shares a repository with a different Problem, GitProvider, Standard or Deployment. |
| `NotShared` | Folder outside the Problem's shared repository. |

### Updates of a Unit

[Standards keep following](../concepts/scaffolding.md#standards-keep-following) through pull requests, as do checks and some operations.

| Reason | Meaning and fix |
| --- | --- |
| `UpToDate` | `StandardUpdated`, `BundleCurrent`, `OperationsApplied` True. |
| `SharedRepository` | `StandardUpdated` True. Another Unit updates this shared repository. |
| `UpdateMerged` | `OperationsApplied` True. The change is in the repository. |
| `EveryChange`, `BeforeRelease` | `ChecksApplied` True. [When the full check runs](../getting-started/checks.md). |
| `Updating` | `StandardUpdated`, `OperationsApplied` False. A pull request merges when green. |
| `PullRequestOpen` | `StandardUpdated` False. Adopted repository: you merge or close it. |
| `ChecksFailed` | `StandardUpdated`, `OperationsApplied` False. Checks failed; a Standard gets an issue. Repair `main` or read the pull request. |
| `UpdateClosed` | `StandardUpdated`, `OperationsApplied`, `ChecksApplied` False. You closed it; that version isn't offered again. |
| `UpdateRefused` | `StandardUpdated`, `OperationsApplied`, `ChecksApplied` False. Others pushed to the branch, or forbidden files change. |
| `FilesBehind` | `StandardUpdated` False. Your changed Standard files were left out. The message has commands to take theirs or keep yours. |
| `StandardFilesDiffer` | `StandardUpdated` False. In an adopted repository, `main` differs. |
| `Failed` | Several, False. The update failed. |
| `Pending` | `ChecksApplied` False. The new checks aren't merged. |
| `StandardRunsFullChecks` | `ChecksApplied` False. No light check, so the full one runs. |
| `NoLightCheck` | `StandardUpdated`, `ChecksApplied` False. No `check-light` in the `Makefile`. File an issue. |
| `ChecksLeftOut` | `StandardUpdated`, `ChecksApplied` False. You changed a file the new checks need. [What to do](../getting-started/checks.md#when-it-doesnt-work). |
| `BundleChanged` | `BundleCurrent` False. The Bundle names other parts; the Unit keeps its own. |
| `Protected` | `Protected` True. Adopted `main` requires your checks. |
| `NoMatchingCheck` | `Protected` False. `main` has no check of that name; no agent works. [Correct the name](../adopt.md#when-it-doesnt-work). |
| `ChangedAfterScaffold`, `AdoptedRepository`, `NotReadByFramework` | `OperationsApplied` False. `spec.operations` can't be carried over. File an issue for `infra/operations.ts`. |

### Deploys of a Unit

On the condition `Deployed` and in `status.deploys[].reason`; see [deploys](../getting-started/deploys.md).

| Reason | Meaning and fix |
| --- | --- |
| `Deployed` | The right version runs there. |
| `Deploying` | Under way. |
| `NoRelease` | No release with green CI yet. |
| `WaitingForPrevious` | The place in `after` must run it first. |
| `WaitingForApproval` | A person must [approve the version](../getting-started/deploys.md#approve-a-version). |
| `TargetNotReady` | See the [DeployTarget](#connections). |
| `Incompatible` | The Unit lacks what that place needs. |
| `Unreachable`, `GitHostUnreachable` | No answer. |
| `CredentialRefused` | Replace the refused credential. |
| `PrerequisiteMissing` | Something is missing there, such as the CDK bootstrap. |
| `ReleaseNotFound` | Your pinned version is no release. |
| `NameRejected` | The place refuses the name. |
| `FolderOverlaps` | Two Units publish to one folder. Change one path. |

These stop that version for good. Repair, then release anew:

| Reason | Meaning and fix |
| --- | --- |
| `DeployFailed` | The deploy failed. |
| `ArtifactMissing` | The release lacks a file: check the tag's CI run. |
| `LicenseMissing`, `ReadmeMissing` | Commit the `LICENSE` or `README.md`. |
| `SecretFound` | The source seems to hold a secret, at the named line. |
| `SyncFailed` | Argo CD gave up; see its page. |
| `RolledBack` | CloudFormation restored the previous version. |
| `RollbackFailed`, `StackFailed`, `StackDeleted` | The stack is broken or gone: repair it in AWS. |

A release's image has the condition `ImagePublished`:

| Reason | Meaning and fix |
| --- | --- |
| `Published` | In the registry. |
| `Pushing` | Uploading. |
| `NoImage` | No image, right for a command-line tool. |
| `Invalid` | Unreadable image file: check the CI run. |
| `TagTaken` | The tag holds another image; left alone. |
| `Failed` | The Git host refused. Waits. |

## Crew

| Reason | Meaning and fix |
| --- | --- |
| `Idle`, `Working`, `Paused` | `Ready` True: idle, working or paused. |
| `UnitNotFound` | `Ready` False. `unitRef` names no Unit and can't change: make a new Crew. |
| `UnitNotReady` | `Ready` False. Look at the [Unit](#unit). |
| `UnitNotProtected` | `Ready` False. `main` doesn't require checks yet. |
| `AgentNotFound` | `Ready` False. Make the named Agent, or name another. |
| `ExternalNotAllowed` | `Ready` False. An [outside agent](../external-agents.md) can't have this job. |
| `InvalidTimeZone` | `Ready` False. `releaseCadence.timeZone` needs an IANA name, such as `Europe/Amsterdam`. |
| `GitProviderUnavailable`, `GitHostUnavailable` | `Ready` False. The Git host fails; retried. |
| `Paused`, `Resumed` | `Paused` True, False. Its runs are paused, or go on again. |
| `OutsideAgents` | `OutsideAgents` True: [less of a fence](../external-agents.md#what-this-agent-does-not-get). |
| `Scheduled` | `Scheduled` True. Every schedule waits for its time. |
| `InvalidSchedule` | `Scheduled` False. Bad cron or time zone. |
| `ScheduleNotFiled` | `Scheduled` False. The issue wasn't taken. Waits. |
| `UnknownSchedule` | `Scheduled` False. No schedule of that name. |

### Releases of a Crew

[Releases](../concepts/releases.md) explains them.

| Reason | Meaning and fix |
| --- | --- |
| `Released` | `Released` True. The message names the tag, and late CI. |
| `NoReleaseDone` | `Released` True. No milestone is finished. |
| `PreparingRelease` | `Released` True. A version-and-changelog issue was filed. |
| `ReleaseCut` | `Released` True. Cut at your time; no more work joins. |
| `WaitingForCut` | `Released` False. Goes out at the message's time. |
| `PrepareWaitsForTasks` | `Released` False. Tasks end first, for the changelog. |
| `WaitsForEarlierRelease` | `Released` False. A lower version is out first. |
| `FullCheckRunning` | `Released` False. The full check runs. |
| `FullCheckFailed` | `Released` False. It failed; a repair issue joined the release. |
| `NoFullCheck` | `Released` False. No run within an hour. Check CI, then tag yourself. |
| `NoMergedIssue` | `Released` False. No Task merged one. Tag yourself. |
| `NoMergeCommit` | `Released` False. An issue's commit is unknown. Move it out. |
| `MergedAfterPrepare` | `Released` False. Work merged after the changelog. File another `kind/release` issue, or tag. |
| `BehindPreviousRelease` | `Released` False. Older code than the last tag. Tag yourself. |
| `TagClash` | `Released` False. The tag is on another commit; never moved. |
| `GitHostUnavailable` | `Released`, `ModulePublished`, `PackagesPublished` False. No answer from the host. Waits. |
| `SetByProblem` | `ReleaseTarget` True. Change the place on the Problem. |
| `DiffersFromProblem` | `ReleaseTarget` False. Crew and Problem disagree. |
| `TargetDiffersFromProblem` | `Published` False: the release is held. |

`Published` is for releases to GitHub or GitLab:

| Reason | Meaning and fix |
| --- | --- |
| `Published` | The release is there. |
| `Publishing`, `Waiting` | Under way, or waiting for the tag's CI. |
| `SecretMissing`, `SecretUnreadable` | Make the named Secret. |
| `Unauthorized` | The token can't write releases there. |
| `RepositoryNotFound` | Missing, or unseen by the token. |
| `RepositoryRenamed`, `RepositoryReplaced` | Not the last release's place. Correct the name or accept it as the message says. |
| `EmptyRepository` | Push a first commit. |
| `NoReleaseFiles` | No files: check the tag's CI run. |
| `TagTaken`, `SourceTagTaken` | The place has a tag thopus didn't make. |
| `BranchProtected` | The token can't push to the default branch. |
| `FolderOverlaps`, `SourceTooLarge`, `SourceUnsupported` | Two share a folder, a file is too large, or a link GitLab can't hold. |
| `LicenseMissing`, `ReadmeMissing`, `SecretFound` | As under [deploys](#deploys-of-a-unit). |
| `GitHubError`, `GitLabError` | The place failed. |
| `GitLabRejected` | GitLab refused part of the release. |

`ModulePublished` is for Go, `PackagesPublished` for npm and Python:

| Reason | Meaning and fix |
| --- | --- |
| `ModulePublished`, `PackagesPublished` | Installable. |
| `NotGo`, `NoPackage` | Nothing to publish. |
| `InvalidModule`, `InvalidPackage` | A file can't be published. |
| `WaitsForRelease`, `WaitsForReleaseRun` | The release or its CI comes first. |
| `NotFetchable` | `go get` can't find it: check the public path. |
| `ProxyUnavailable` | No answer from the Go proxy. Waits. |

## A Task under way

On the condition `Progressing`, or `Paused` where said.

| Reason | Meaning and fix |
| --- | --- |
| `Running` | An agent works. |
| `Waiting` | Such as its turn or `main`'s checks. |
| `Checking`, `WaitingForChecks` | CI runs. |
| `RerunningChecks` | The runner failed; reruns, at most twice a round. |
| `UpdatingBranch`, `BranchMoved` | `main` or branch moved: checks rerun. |
| `ResolvingConflicts` | Conflicts with `main`; the implementer merges it, no round lost. |
| `NextRound` | Checks, reviewer or person asked for more. |
| `Verifying`, `VerifierFailed` | The verifier tries, or tries again. |
| `ReviewerFailed` | No verdict; runs again. |
| `Interrupted` | The sandbox went away, such as with its node. Goes on or restarts. |
| `ApprovalEnded` | CI outlasted the approval: checked and reviewed again. |
| `Resumed` | What it waited for is in. |
| `WaitingForSlot` | All slots are taken. [More at once](../operate/cost.md#the-switches) |
| `WaitingForProblem` | Another Task plans this Problem. |
| `WaitingForStandardChange` | A protected-files change goes first. |
| `WaitingForRelease` | A release is being tagged. |
| `WaitingForEnvironment` | It needs a [test environment](../guides/test-environments.md#when-it-doesnt-work). The message starts with: `NotInProject`, `AllLeased`, `OverBudget`, `CredentialRefused`, `Pending` or `Failed`. |
| `WaitingForApproval` | **A person decides.** [Approve](../getting-started/approvals.md#answer-a-change-that-waits), ask for changes or close. Phase `AwaitingApproval`. |
| `AgentUnavailable` | The model refused (limit, overload, credential); the message says when it retries. |
| `BaseRed` | `main`'s checks fail; repair them. |
| `OverBudget` | Runs cost `taskBudgetUSD`. Raise it or delete the Task. |
| `Paused` | Crew or Problem paused it. On `Paused`: no agent runs. |
| `Pausing` | On `Paused`: stops at the next step. |
| `UnitNotProtected` | `main` doesn't require its checks yet. |
| `UnitNotFound`, `AgentNotFound`, `ProblemNotFound` | The message names what's missing. |
| `CredentialsNotFound` | The Agent's Secret is missing, or the namespace lacks the label for the shared one: [labelled for the shared one](../getting-started/troubleshooting.md#nothing-happens-after-you-describe-an-app). |
| `NeedsGitHubApp`, `GitHubAppInvalid`, `NeedsProjectAccessTokens`, `CheckFailed` | The [GitProvider](#connections) can't give agents a credential. |

With an [outside agent](../external-agents.md#when-it-doesnt-work):

| Reason | Meaning and fix |
| --- | --- |
| `WaitingForAgent` | Offered, unclaimed. |
| `RunningOutside` | The agent has it. |
| `DoneNotHead` | The named commit isn't the head: push it. |
| `WaitingForAccess`, `AccountNotInvited` | No access yet, or invitation not accepted. |
| `AccountNotFound`, `AccountInUse`, `AccountIsOperators`, `AccountAlreadyWrites`, `AccountAdministers` | Unusable account: use another, or remove the extra right. |
| `ExternalNotAllowed` | Not a job for an outside agent. |
| `PersonMerges`, `NotBuilt`, `OfferHeld` | The outside program doesn't do this step, or not yet. |

## A Task that ended

On the condition `Succeeded`.

| Reason | Meaning and fix |
| --- | --- |
| `Merged` | True. Merged; for a Benchmark, approved. |
| `DoneByStandardChange` | True. Another change did the issue. |
| `NothingToDo` | True. No change needed; the issue says why. |
| `PlanAccepted`, `Triaged`, `Scored` | True. Finished. |
| `Failed` | False. Out of rounds or broken; issue gets `status/needs-human` and a comment. |
| `Blocked` | False. The agent says why; change or answer the issue. |
| `IssueClosed`, `PullRequestClosed` | False. A person closed the issue or pull request. |
| `SpecDeclined` | False. The spec's pull request was closed. |
| `GatedMergeRefused` | False. A protected-files merge was refused. |
| `IssueUnseen` | False. The agent didn't get the issue's text; first time is free. |

These are the CI runner's fault and cost no try. Repair it, then set `status/ready`:

| Reason | Meaning |
| --- | --- |
| `NoCIResult` | No result: no run or runner for 30 minutes, 6 hours queued, or over 3h15 running. |
| `RunnerOutOfSpace` | Disk full. |
| `RunnerOutOfMemory` | Killed for memory three times in a round. |
| `RunnerLost` | Runner stopped mid-job three times in a round. |
| `ApprovalRanOut` | CI keeps outlasting a protected-files approval. |

## Connections

| Reason | Meaning and fix |
| --- | --- |
| `Receiving` | GitProvider `Events` True, AlertSource `Ready` True. Messages arrive. |
| `Registered` | GitProvider `Events` False. Webhook made, nothing yet: normal before a push. |
| `Disabled` | GitProvider `Events` False. No webhook address: the operator polls, slower. |
| `Unsupported` | GitProvider `Events` False. This host sends none usable. |
| `RegisterFailed` | GitProvider `Events` False. The host refused the webhook. |
| `DeliveryRefused` | GitProvider `Events` False. Wrong signature. |
| `Available` | GitProvider `AgentAccess` True. Agents get a credential. |
| `NeedsGitHubApp`, `GitHubAppInvalid` | GitProvider `AgentAccess` False. [Make the agents' GitHub App](../github.md#1-the-agents-github-app), or fix its Secret. No Task starts. |
| `NeedsProjectAccessTokens` | GitProvider `AgentAccess` False. The GitLab plan lacks [project access tokens](../guides/gitlab.md#what-you-need). No Task starts. |
| `CheckFailed` | GitProvider `AgentAccess` False. thopus couldn't find out. Waits. |
| `Complete` | GitProvider `Capabilities` True. Nothing is missing. |
| `Missing` | GitProvider `Capabilities` False. The message names what's lacking. |
| `ReceiverOff` | AlertSource `Ready` False. [No alert listener](../alerts.md#where-alerts-are-delivered). |
| `Ready` | DeployTarget, Chat `Ready` True. Works. |
| `SecretMissing`, `SecretIncomplete` | DeployTarget, Chat, AlertSource `Ready` False. Make the Secret with the named keys. |
| `CredentialRefused` | DeployTarget, Chat `Ready` False. Refused. Renew it. |
| `Unreachable` | DeployTarget, Chat `Ready` False. No answer. |
| `HomeserverUnset` | Chat `Ready` False. Set the address. |
| `ScopeMissing` | Chat `Ready` False. Give the bot the named scope. |
| `AliasTaken` | Chat `Ready` False. Room name taken: change `aliasPrefix`. |
| `Duplicate` | Chat `Ready` False. Already a Chat here. |
| `HostNotSupported` | Chat `Ready` False. Unsupported chat. |
| `Invited` | Chat `Invited` True. All are in. |
| `InviteRefused` | Chat `Invited` False. The message names who and why. |
| `NotChecked` | Chat `Invited` Unknown. Not Ready, so nobody invited. |

## TestEnvironment

| Reason | Meaning and fix |
| --- | --- |
| `Ready` | `Ready` True: leasable. |
| `ImageNotPinned` | `Ready` False. Use a tag other than `latest`, or a digest. |
| `FenceMissing` | `Ready` False. The operator is making the NetworkPolicy. |
| `CredentialsInvalid` | `Ready` False. See `CredentialsValid`. |
| `Valid` | `CredentialsValid` True. Accepted. |
| `SecretMissing`, `SecretIncomplete` | `CredentialsValid` False. Make the Secret with the named keys. |
| `CredentialRefused` | `CredentialsValid` False. Refused, or another account than named. |
| `Unreachable` | `CredentialsValid`, `CI` False. No answer. |
| `Serving` | `CI` True. A machine per asking CI job. |
| `NoGitProvider` | `CI` False. No GitProvider `ci` block keeps runners. |
| `NoPublicAddress` | `CI` False. The leased machine can't reach the Git host. [Configure the built-in Gitea](../operate/gitea.md). |
| `Unsupported` | `CI` False. Provider or host can't run a job on a leased machine. |
| `OverBudget` | `CI` False. Budget spent until the next UTC day, or raise it. |
| `LabelClash` | `CI` False. A `ci` block uses the label. Rename one. |

## Project, Benchmark and Scorer

| Reason | Meaning and fix |
| --- | --- |
| `NameMatches`, `NameMismatch` | Project `NameMatchesNamespace` True, False. A Project has the name of its namespace. |
| `Shared` | Project `SecretsShared` True: the install's credential. |
| `NotOptedIn` | Project `SecretsShared` False: no label `factory.thopus.io/shared-secrets=true`; right for its own credential. |
| `SourceMissing` | Project `SecretsShared` False: `thopus-system` lacks the Secret. [Make it](../install/credentials.md). |
| `PoolKept` | Project `CIRunners` True. The runners are there. |
| `ProviderUnavailable` | Project `CIRunners` False. No answer from the host. Waits. |
| `UnsupportedCI` | Project `CIRunners` False: none for this host's CI. |
| `LabelClash` | Project `CIRunners` False: rename a clashing label. |
| `Running`, `Finished` | Benchmark `Done` False, True. It is under way, or has its result. |
| `OverBudget` | Benchmark `Done` False: raise the budget. |
| `UnitNotFound`, `IssueUnreadable` | Benchmark `Done` False: the message names what. |
| `Judging` | Scorer `Ready` True. It judges what finishes. |
| `JudgeNotFound` | Scorer `Ready` False: make `judgeRef`'s Agent. |
| `Paused` | Scorer `Ready` False: `samplePercent` 0, judges only Benchmarks. |
| `DailyCapReached`, `BudgetReached` | Scorer `Ready` False until the next UTC day, or a higher limit. |

## Next steps

- [Troubleshooting](../getting-started/troubleshooting.md), when you have a symptom
  and no reason yet.
- [Monitoring](../monitoring.md), to hear of it before somebody asks.
