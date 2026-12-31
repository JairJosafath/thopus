# Conditions and reasons

A reason says why a condition in an object's status is True or False. Search this page
for the word you see.

## Read them

In the UI, turn on *Advanced mode* in **Account settings**, *Preferences*. The page of each app, part, crew and piece of
work then lists its *Conditions*. The same [as commands](../advanced/troubleshooting.md#the-conditions-that-arent-true).

In the UI's demo data:

```console
Applied  AddedAfterScaffold  Connectors added after the scaffold: redis; scaffolding happens once
Deployed  WaitingForApproval  v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry
```

- **Read the message:** it names the object, file or version, often the fix.
- **False isn't always wrong,** as with `Paused` and `NeedsInput`, and most others
  while thopus is still at work.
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
| Agent | [An AI of your own](#an-ai-of-your-own) |
| TestEnvironment | [TestEnvironment](#testenvironment) |
| Project, Benchmark, Scorer | [The rest](#project-benchmark-and-scorer) |

## Problem

| Reason | Meaning and fix |
| --- | --- |
| `Applied` | `Planned` True. The last plan is in place. |
| `Applying` | `Planned` False. Being applied. Waits for its Units. |
| `ApplyFailed` | `Planned` False. A step failed; retried. The message has the cause. |
| `RoundFailed` | `Planned` False. No plan came out. Repair what's named, then add a prompt. |
| `PlannerNeedsInput` | `Planned` False, `NeedsInput` True. [Answer the planner](../guides/steer.md#answer-a-question) in a prompt. |
| `NotFound` | `NeedsInput` True. An Agent, GitProvider, Secret or catalog entry is missing; the message names it. Make it. |
| `WaitsForRemoval` | `NeedsInput` False. Something with a name it needs is still being removed. Nothing to do; after ten minutes it is `NotFound`, with what to clear. |
| `Resolved` | `NeedsInput`, `IssuesFailed`, `NeedsYou` False. Nothing waits for you. |
| `IssuesWaiting` | `IssuesFailed` True. Agents gave up on one or more issues. [Answer them](../guides/steer.md#answer-a-failed-issue). |
| `Waiting` | `NeedsYou` True. The *Needs you* list has an entry that only a person can settle. |
| `WithinBudget` | `WithinDailyBudget` True. Says what the agents cost today. Only with a `dailyBudgetUSD`. |
| `OverDailyBudget` | `WithinDailyBudget` False. Today's [budget](../operate/cost.md#limit-the-cost-of-a-day) is spent: no run starts until 00:00 UTC, or until you raise it. |
| `Paused` | `Paused` True. The message names Tasks still running. |
| `Resumed` | `Paused` False. It goes on. |

### A repository you have

On the conditions `Adopted` and `ChecksProposed` of a Problem with `spec.adopt`. `Adopted` can also have a reason of
[the Unit](#unit).

| Reason | Meaning and fix |
| --- | --- |
| `Adopted` | `Adopted` True. The crew may work there once `main` is protected. |
| `WaitingForFile` | `Adopted` False. Commit `status.adoption.identity` as `.thopus.yaml` on the repository's `main`. If it is there, check the repository's name, and that thopus may read it. |
| `NameTaken` | `Adopted` False. Another Unit has this name. Delete that one, or this Problem. |
| `UnitDeleted` | `Adopted` False. Somebody deleted the Unit. Delete the Problem and make a new one. |
| `Adopting` | `Adopted` False. Not looked at yet. Waits. |
| `ChecksProposed` | `ChecksProposed` True. Put `status.adoption.checkContexts`, or those a change must pass, in the Unit's `checkContexts`. |
| `ChecksFound` | `ChecksProposed` False. `main` requires the checks the Unit names. |
| `NoChecksToPropose` | `ChecksProposed` False. The message says what lacks: a workflow on pull requests, or one on pushes to `main`. |

### Requests of a Problem

On the condition `Requests`, for [requests from your users](../guides/requests.md).

| Reason | Meaning and fix |
| --- | --- |
| `Reading` | All sources are read. |
| `SecretMissing`, `SecretUnreadable` | The source's Secret is missing, lacks a key or can't be used. Make it as the message says. |
| `Unauthorized` | The tracker refuses the credential. Renew it. |
| `TokenLacksIssues` | Give the token read and write of issues. |
| `TokenLacksMembers` | Give the token team membership, or drop `teams`. |
| `TrackerNotFound` | No such repository, team or project, or the credential can't see it. |
| `IssuesDisabled` | Issues are turned off. |
| `IssueNotFound` | A request's item is gone, or can't be seen any more. |
| `CannotClose` | The workflow can't close it. Close it, or [name the state](../advanced/requests.md#if-your-jira-workflow-differs). |
| `TrackerUnavailable`, `TrackerError` | A limit, outage or unreadable answer. Waits. |

## Unit

| Reason | Meaning and fix |
| --- | --- |
| `Resolved` | `ReferencesResolved` True. Everything named exists. |
| `NotFound` | `ReferencesResolved` False. Something it names doesn't exist. Make it. |
| `Valid` | `ChoicesValid` True. The templates fit together. |
| `UnsupportedType` | `ChoicesValid` False. A template doesn't support the Unit's `type`. Choose another. |
| `UnsupportedFramework` | `ChoicesValid`, `StandardUpdated` False. The Standard or another template doesn't support the Framework. Choose another. |
| `DeploysItself` | `ChoicesValid` False. This Framework deploys itself: use Deployment `gitea-release`. |
| `NotWired` | `ChoicesValid` False. The Framework lacks code for a named Connector. |
| `Created` | `RepositoryCreated` True. The repository exists, at the address in the message. It counts as the Unit's, in `status.repositoryURL`, once the Unit is scaffolded or adopted there. |
| `Settling` | `Scaffolded` False. Waits a moment for what's applied with it. |
| `Scaffolding`, `Moving` | `Scaffolded` False. Files are being written; for a move, in the new place. |
| `WaitingForRepository` | `Scaffolded` False. Another Unit makes the shared repository first. Waits. |
| `WaitingForFile` | `Scaffolded` False. The [repository you have](#a-repository-you-have) lacks its `.thopus.yaml`. Looks again each minute. |
| `Scaffolded` | `Scaffolded` True. The first commit is in place. |
| `GitError` | Several, False. The Git host failed; retried. If it stays, check the GitProvider. |
| `WaitingForScaffold` | `Applied` Unknown. Connectors go in with the first commit. Waits. |
| `AppliedAtScaffold` | `Applied`, `DomainsApplied`, `OperationsApplied` True. In the first commit. |
| `AddedAfterScaffold` | `Applied`, `DomainsApplied`, `ChecksApplied`, `StandardUpdated` False. You added it after the first commit, which [is written once](../concepts/scaffolding.md#what-is-written-once). File an issue that adds it to the code. |
| `Present` | `TestEnvironments` True. The project has what the parts ask for. |
| `RunnerRegistered` | `ImageRunner` True. A runner takes the jobs that build the release's image. |
| `NoImageRunner` | `ImageRunner` False. No CI runner builds the release's image, so the release waits. [Register one](../operate/gitea.md#build-container-images). |
| `DockerfileFound` | `ImageBuildable` True. The repository has the `Dockerfile` its release builds the image from. |
| `NoDockerfile` | `ImageBuildable` False. The Deployment `k8s-manifests` has no `Dockerfile` for this Framework, and the Framework brought none, so no image is built. File an issue that adds one; the message says where, and which port and probes it must serve. |
| `NotInProject` | `TestEnvironments` False. One is lacking; runs go on. [Add it](../guides/test-environments.md#add-an-environment-of-your-own). |

These leave the Unit `Failed` until you repair the cause and press *Retry the scaffold* on the part's page:

| Reason | Meaning and fix |
| --- | --- |
| `Failed` | Rendering or the first commit failed. The message has the cause. |
| `UnpinnedRef` | A template's `ref` is a branch, or a tag that doesn't exist. Use a tag or commit. |
| `GuidesNotAccepted` | [Accept](../advanced/templates.md#take-a-new-version) its agent instructions. |
| `TemplatePathNotFound` | The template's `path` isn't at that `ref`. |
| `LayerConflict` | Two templates write the same file; the message has the path. Drop one. |
| `UnsupportedCI` | A template lacks this host's CI workflow. |
| `DomainNotMarkdown`, `DomainNoReadme` | A Domain holds only `*.md`, with a `README.md`. |
| `ForeignCommits` | The repository has commits that thopus didn't make. Choose another name, or [adopt it](../guides/adopt.md). |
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
| `EveryChange`, `BeforeRelease` | `ChecksApplied` True. [When the full check runs](../operate/cost.md#run-the-full-checks-only-before-a-release). |
| `Updating` | `StandardUpdated`, `OperationsApplied` False. A pull request merges when green. |
| `PullRequestOpen` | `StandardUpdated` False. Adopted repository: you merge or close it. |
| `ChecksFailed` | `StandardUpdated`, `OperationsApplied` False. The update's checks failed. thopus files an issue for a Standard. Repair `main` or read the pull request. |
| `UpdateClosed` | `StandardUpdated`, `OperationsApplied`, `ChecksApplied` False. You closed it; that version isn't offered again. |
| `UpdateRefused` | `StandardUpdated`, `OperationsApplied`, `ChecksApplied` False. Somebody else pushed to the pull request's branch, or it changes files it may not. |
| `FilesBehind` | `StandardUpdated` False. The update left out Standard files that you changed. The message has commands to take the Standard's or keep yours. |
| `StandardFilesDiffer` | `StandardUpdated` False. In an adopted repository, `main` holds other contents than the Standard. |
| `GuidesNotAccepted` | `StandardUpdated` False. [Accept](../advanced/templates.md#take-a-new-version) its instructions. |
| `Failed` | Several, False. The update couldn't be made. The message has the cause. |
| `Pending` | `ChecksApplied` False. The new checks aren't merged. Wait, or read the pull request's checks. |
| `StandardRunsFullChecks` | `ChecksApplied` False. No light check, so the full one runs. |
| `NoLightCheck` | `StandardUpdated`, `ChecksApplied` False. No `check-light` in the `Makefile`. File an issue that adds it; the switch then goes on by itself. |
| `ChecksLeftOut` | `StandardUpdated`, `ChecksApplied` False. You edited a file the new checks have to change; the message names it. Undo your edit, then set `checks` back and forth once. |
| `BundleChanged` | `BundleCurrent` False. The Bundle now names other templates. The Unit keeps what it has. |
| `Protected` | `Protected` True. Adopted `main` requires your checks. |
| `NoMatchingCheck` | `Protected` False. `main` has no check of that name; no agent works. [Correct the name](../guides/adopt.md#when-it-doesnt-work). |
| `ChangedAfterScaffold`, `AdoptedRepository`, `NotReadByFramework` | `OperationsApplied` False. `spec.operations` can't be carried over. File an issue for `infra/operations.ts`. |

### Calls to AWS

On the condition `AWSFunctionsConnected` of a part that [calls a function on
AWS](../guides/aws-from-cluster.md). It is True with reason `Connected`, else False:

| Reason | Meaning and fix |
| --- | --- |
| `CannotSign` | A page can't hold a login. Call the function from a service that the page uses. |
| `AddedAfterScaffold` | You added the function after the first commit. File an issue that adds the login. |
| `FunctionTakesNoCallers` | The function's stack predates roles for callers. File an issue that adds them. |
| `NoClusterTarget` | The part ships to no `argoCD` target. Add one. |
| `TokenIssuerMissing` | The target has no `tokenIssuer`, so AWS can't trust its cluster. [Set it](../guides/aws-from-cluster.md#2-name-the-issuer). |
| `FunctionNotDeployed` | The function has no target of the same tier. Add one. |
| `WaitingForFunction` | The function's running release doesn't let the part in yet. Its next release does. |

### Deploys of a Unit

On the condition `Deployed` and in `status.deploys[].reason`; see [deploys](../guides/deploys.md).

| Reason | Meaning and fix |
| --- | --- |
| `Deployed` | The newest version that should run there does. |
| `Deploying` | Under way. |
| `NoRelease` | No release with green CI yet. |
| `WaitingForPrevious` | The place before it, `after`, must run this version first. |
| `WaitingForApproval` | A person must [approve the version](../guides/deploys.md#approve-a-version). |
| `TargetNotReady` | See the [DeployTarget](#connections). |
| `Incompatible` | The Unit lacks what that place needs. |
| `Unreachable`, `GitHostUnreachable` | The place or the Git host didn't answer. Waits. |
| `CredentialRefused` | The place refuses the credential. Replace it. |
| `PrerequisiteMissing` | Something is missing at the place, such as the CDK bootstrap in AWS. |
| `ReleaseNotFound` | Your pinned version is no release. |
| `NameRejected` | The place refuses the name. The message says which. |
| `FolderOverlaps` | Two Units publish to one folder. Change one path. |

These stop that version for good. Repair, then release anew:

| Reason | Meaning and fix |
| --- | --- |
| `DeployFailed` | A deploy failed at the place. The message has its answer. |
| `ArtifactMissing` | The release lacks a file: check the tag's CI run. |
| `LicenseMissing`, `ReadmeMissing` | The source goes public without a `LICENSE` or `README.md`. Commit it. |
| `SecretFound` | The source seems to hold a secret, at the named line. |
| `SyncFailed` | Argo CD gave up; see its page. |
| `RolledBack` | CloudFormation restored the previous version. |
| `RollbackFailed`, `StackFailed`, `StackDeleted` | The stack is broken or gone: repair it in AWS. |

A release's image has the condition `ImagePublished`:

| Reason | Meaning and fix |
| --- | --- |
| `Published` | The image is in the registry. |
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
| `ExternalNotAllowed` | `Ready` False. An [outside agent](../guides/external-agents.md) can't have this job. |
| `InvalidTimeZone` | `Ready` False. `releaseCadence.timeZone` needs an IANA name, such as `Europe/Amsterdam`. |
| `GitProviderUnavailable`, `GitHostUnavailable` | `Ready` False. thopus can't use the Git host. It tries again. |
| `Paused`, `Resumed` | `Paused` True, False. Its runs are paused, or go on again. |
| `OutsideAgents` | `OutsideAgents` True: [less of a fence](../guides/external-agents.md#what-this-agent-does-not-get). |
| `Scheduled` | `Scheduled` True. Every schedule waits for its time. |
| `InvalidSchedule` | `Scheduled` False. A cron expression or time zone can't be read. |
| `ScheduleNotFiled` | `Scheduled` False. The issue wasn't taken. Waits. |
| `UnknownSchedule` | `Scheduled` False. No schedule of that name. |

### Releases of a Crew

[Releases](../concepts/releases.md) explains them.

| Reason | Meaning and fix |
| --- | --- |
| `Released` | `Released` True. The message names the tag, and late CI. |
| `NoReleaseDone` | `Released` True. No **open** milestone is finished. |
| `PreparingRelease` | `Released` True. A version-and-changelog issue was filed. |
| `ReleaseCut` | `Released` True. Cut at your time; no more work joins. |
| `WaitingForCut` | `Released` False. Goes out at the message's time. |
| `PrepareWaitsForTasks` | `Released` False. Tasks end first, for the changelog. |
| `WaitsForEarlierRelease` | `Released` False. A lower version isn't out yet. Waits. |
| `FullCheckRunning` | `Released` False. The full check runs. |
| `FullCheckFailed` | `Released` False. It failed; a repair issue joined the release. |
| `NoFullCheck` | `Released` False. No run within an hour. Check CI, then tag yourself. |
| `NoMergedIssue` | `Released` False. All its issues are closed and no Task merged one. Tag it yourself. |
| `NoMergeCommit` | `Released` False. thopus doesn't know yet which commit an issue became. Move that issue out to release without it. |
| `MergedAfterPrepare` | `Released` False. Work merged after the changelog. File another `kind/release` issue, or tag. |
| `BehindPreviousRelease` | `Released` False. Older code than the last tag. Tag yourself. |
| `TagClash` | `Released` False. The tag is on another commit; never moved. |
| `GitHostUnavailable` | `Released`, `ModulePublished`, `PackagesPublished` False. No answer from the host. Waits. |
| `SetByProblem` | `ReleaseTarget` True. Change the place on the Problem. |
| `DiffersFromProblem` | `ReleaseTarget` False. The Crew names another place than its Problem. Make them agree. |
| `TargetDiffersFromProblem` | `Published` False. For that reason the release is held. |

`Published` is for releases to GitHub or GitLab:

| Reason | Meaning and fix |
| --- | --- |
| `Published` | The release is there. |
| `Publishing`, `Waiting` | Under way, or waiting for the tag's CI. |
| `SecretMissing`, `SecretUnreadable` | Make the named Secret, or press *Replace the token* on the app's page. A token pasted for another address is sent nowhere. |
| `Unauthorized` | The token may not write releases there. Check the repository and the token. |
| `RepositoryNotFound` | Missing, or unseen by the token. |
| `RepositoryRenamed`, `RepositoryReplaced` | Not the last release's place. Correct the name or accept it as the message says. |
| `EmptyRepository` | Push a first commit. |
| `NoReleaseFiles` | No files: check the tag's CI run. |
| `TagTaken`, `SourceTagTaken` | The place has a tag thopus didn't make. |
| `BranchProtected` | The token can't push to the default branch. |
| `FolderOverlaps`, `SourceTooLarge`, `SourceUnsupported` | The source can't go there: two share a folder, a file is too large, or it holds a link GitLab can't. |
| `LicenseMissing`, `ReadmeMissing`, `SecretFound` | As under [deploys](#deploys-of-a-unit). |
| `GitHubError`, `GitLabError` | The place failed. The message has its answer. |
| `GitLabRejected` | GitLab refused part of the release. The message says which. |

`ModulePublished` is for Go, `PackagesPublished` for npm and Python:

| Reason | Meaning and fix |
| --- | --- |
| `ModulePublished`, `PackagesPublished` | Installable. |
| `NotGo`, `NoPackage` | Nothing of this kind to publish, or no release due. |
| `InvalidModule`, `InvalidPackage` | A file can't be published. The message says why. |
| `WaitsForRelease`, `WaitsForReleaseRun` | The release or its CI comes first. |
| `NoRelease` | `PackagesPublished` False. The tag's CI passed but made no release. Bumps wait for it. [Look for a skipped job](../help/troubleshooting.md#a-release-has-no-files). |
| `NotFetchable` | `go get` can't find it: check the public path. |
| `ProxyUnavailable` | No answer from the Go proxy. Waits. |

## A Task under way

On the condition `Progressing`, or `Paused` where said.

| Reason | Meaning and fix |
| --- | --- |
| `Running` | An agent works. |
| `Waiting` | The message says for what, such as its turn or `main`'s checks. |
| `Checking`, `WaitingForChecks` | CI runs. |
| `GitHostUnavailable` | The Git host refused the step or didn't answer. The message has its words. Tries again. |
| `RerunningChecks` | The runner failed; reruns, at most twice a round. |
| `UpdatingBranch`, `BranchMoved` | `main` or branch moved: checks rerun. |
| `ResolvingConflicts` | Conflicts with `main`; the implementer merges it, no round lost. |
| `NextRound` | Checks, reviewer or person asked for more. |
| `Verifying`, `VerifierFailed` | The verifier tries, or tries again. |
| `ReviewerFailed` | No verdict; runs again. |
| `Interrupted` | The sandbox went away, such as with its node. Goes on or restarts. |
| `ApprovalEnded` | CI outlasted the approval: checked and reviewed again. |
| `Resumed` | The change it waited for is in, and it goes on. |
| `WaitingForSlot` | As many agents work as you allow. Waits. [More at once](../operate/cost.md#change-how-much-runs-at-once) |
| `WaitingForProblem` | Another Task plans for this Problem. Waits. |
| `WaitingForStandardChange` | A change to protected files goes first, in an issue of its own. |
| `WaitingForRelease` | A release is being tagged, and the merge waits for it. |
| `WaitingForEnvironment` | It needs a [test environment](../guides/test-environments.md#when-it-doesnt-work). The message starts with: `NotInProject`, `AllLeased`, `OverBudget`, `CredentialRefused`, `Pending` or `Failed`. |
| `WaitingForApproval` | **A person decides.** [Approve](../guides/approvals.md#answer-a-change-that-waits), ask for changes or close. Phase `AwaitingApproval`. |
| `AgentUnavailable` | The model refused (limit, overload, credential); the message says when it retries. |
| `BaseRed` | `main`'s checks fail, so no work starts. Repair them. |
| `OverBudget` | Its runs have cost the Crew's `taskBudgetUSD`. Raise it or delete the Task. |
| `OverDailyBudget` | The app's runs have cost its [`dailyBudgetUSD`](../operate/cost.md#limit-the-cost-of-a-day) today. Goes on at 00:00 UTC, or once you raise it. |
| `OverProjectDailyBudget` | The runs of all the project's apps have cost [its `dailyBudgetUSD`](../operate/cost.md#limit-the-day-of-a-whole-project) today. Goes on the same way. |
| `ModelNotPriced` | A budget holds for this work, and its model server [has no price](../advanced/agents.md#give-a-model-a-price). Give it one, 0 when it costs nothing, or take the budget away. |
| `FenceNotEnforced` | On `Progressing`: you hold agents until [a check](../concepts/fence.md#how-thopus-checks-it) finds that the cluster enforces the fence. On `Fenced` False: an agent of this Task ran in a cluster that ignores it; this stays as a record. |
| `Paused` | Crew or Problem paused it. On `Paused`: no agent runs. |
| `Pausing` | On `Paused`: stops at the next step. |
| `UnitNotProtected` | `main` doesn't require its checks yet. |
| `UnitNotFound`, `AgentNotFound`, `ProblemNotFound` | The message names what's missing. |
| `AgentImageUnknown` | The Agent names no image and the operator has none to give it. Set the Agent's `spec.image`, or the operator's `--agent-image`, which the chart sets. |
| `CredentialsNotFound` | The Agent's Secret is missing, or the namespace isn't [labelled for the shared one](../help/troubleshooting.md#nothing-happens-after-you-describe-an-app). |
| `NeedsGitHubApp`, `GitHubAppInvalid`, `NeedsProjectAccessTokens`, `AgentAccountNotOurs`, `CheckFailed` | The [GitProvider](#connections) can't give agents a credential. |

With an [outside agent](../guides/your-ai-in-a-crew.md#when-it-doesnt-work):

| Reason | Meaning and fix |
| --- | --- |
| `WaitingForAgent` | Offered, unclaimed. |
| `RunningOutside` | The agent has it. |
| `DoneNotHead` | The named commit isn't the head: push it. |
| `WaitingForAccess`, `AccountNotInvited` | No access yet, or invitation not accepted. |
| `AccountNotFound`, `AccountInUse`, `AccountIsOperators`, `AccountAlreadyWrites`, `AccountAdministers` | Unusable account: use another, or remove the extra right. |
| `CINotOff` | A planning repository runs no CI, and the Git host didn't turn it off: turn it off there, or let the operator's token administer the repository. |
| `ExternalNotAllowed` | Not a job for an outside agent. |
| `AgentLeftCrew` | No crew names the agent for this job any more. Name it again before the time in the message, or the crew's present agent takes over. On `AgentNamed` False: since when. |
| `Named` | `AgentNamed` True. A crew names the outside agent for this job. Nothing to do. |
| `PersonMerges`, `NotBuilt`, `OfferHeld` | The program that runs the Task doesn't do this step itself, or not yet. |

## A Task that ended

On the condition `Succeeded`.

| Reason | Meaning and fix |
| --- | --- |
| `Merged` | True. The change is on `main`. A Benchmark merges nothing: it was approved. |
| `DoneByStandardChange` | True. Another change did the issue. |
| `NothingToDo` | True. No change needed; the issue says why. |
| `PlanAccepted`, `Triaged`, `Scored` | True. Finished. |
| `Failed` | False. Out of rounds or broken; issue gets `status/needs-human` and a comment. |
| `Blocked` | False. The agent says why; change or answer the issue. |
| `IssueClosed`, `PullRequestClosed` | False. A person closed the issue or pull request. |
| `SpecDeclined` | False. The spec's pull request was closed. |
| `GatedMergeRefused` | False. The Git host or thopus refused to merge a change to protected files. The message says why. |
| `IssueUnseen` | False. The agent didn't get the issue's text; first time is free. |
| `AgentLeftCrew` | False. Its outside agent was taken out of the crew. The crew starts the issue again from what was pushed; no try is lost. If nobody has the job now, the issue gets `status/needs-human`. |

These are the CI runner's fault and cost no try. Repair it, then set `status/ready`:

| Reason | Meaning |
| --- | --- |
| `NoCIResult` | No result: no run or runner for 30 minutes, 6 hours queued, or over 3h15 running. |
| `RunnerOutOfSpace` | Disk full. |
| `RunnerOutOfMemory` | Killed for memory three times in a round: raise `runners.<label>.resources.limits.memory`, or free memory on the node. |
| `RunnerLost` | Runner stopped mid-job three times in a round. |
| `ApprovalRanOut` | CI keeps outlasting a protected-files approval. |

## Connections

| Reason | Meaning and fix |
| --- | --- |
| `Receiving` | GitProvider `Events` True, AlertSource `Ready` True. Messages arrive. |
| `Registered` | GitProvider `Events` False. Webhook made, nothing yet: normal before a push. |
| `Disabled` | GitProvider `Events` False. No webhook address: thopus asks the Git host now and then, which is slower. |
| `Unsupported` | GitProvider `Events` False. This host sends none usable. |
| `RegisterFailed` | GitProvider `Events` False. The host refused the webhook. The message has its answer. |
| `DeliveryRefused` | GitProvider `Events` False. Wrong signature. |
| `Valid` | GitProvider, TestEnvironment `CredentialsValid` True. The other side takes the token. |
| `GitHubAppRefused` | GitProvider `CredentialsValid` False. GitHub takes the token and refuses the agents' App. [Fix `appId` and `privateKey`](../guides/github.md#use-github-as-the-git-host) in the Secret. |
| `Available` | GitProvider `AgentAccess` True. Agents can get a credential. |
| `NeedsGitHubApp`, `GitHubAppInvalid` | GitProvider `AgentAccess` False. [Make the agents' GitHub App](../guides/github.md#use-github-as-the-git-host), or fix its Secret. No Task starts. |
| `NeedsProjectAccessTokens` | Task `Progressing` False. GitLab refused the [project access token](../guides/github.md#use-gitlab-as-the-git-host); the message has its answer. Check the plan, and that the account is a maintainer. thopus asks again each minute. |
| `AgentAccountNotOurs` | Task `Progressing` False. Gitea has an account of the agent's name that the operator didn't make. [Rename or delete it](../help/troubleshooting.md#an-agents-name-is-taken-in-gitea). thopus asks again each minute. |
| `CheckFailed` | GitProvider `AgentAccess` False. thopus couldn't find out. Waits. |
| `Complete` | GitProvider `Capabilities` True. Nothing is missing. |
| `Missing` | GitProvider `Capabilities` False. The message names what's lacking. |
| `ReceiverOff` | AlertSource `Ready` False. [No alert listener](../advanced/alerts.md#where-alerts-are-delivered). |
| `Ready` | DeployTarget, Chat `Ready` True. Works. |
| `SecretMissing`, `SecretIncomplete` | DeployTarget, Chat, AlertSource `Ready` False, GitProvider `CredentialsValid` False. Make the Secret with the named keys. |
| `CredentialRefused` | DeployTarget, Chat `Ready` False, GitProvider `CredentialsValid` False. The other side refuses it. Make a new one. |
| `Unreachable` | DeployTarget, Chat `Ready` False. No answer. Waits. |
| `HomeserverUnset` | Chat `Ready` False. Set the address. |
| `SecretForAnotherServer` | Chat `Ready` False. The Secret's `homeserver` is not the Chat's: [make them the same](../advanced/chat.md#move-to-another-homeserver). Its token goes nowhere until then. |
| `ScopeMissing` | Chat `Ready` False. Give the bot the named scope. |
| `AliasTaken` | Chat `Ready` False. Room name taken: change `aliasPrefix`. |
| `Duplicate` | Chat `Ready` False. Already a Chat here. |
| `HostNotSupported` | Chat `Ready` False. This version can't talk to that chat. |
| `Invited` | Chat `Invited` True. All people are in the rooms. |
| `InviteRefused` | Chat `Invited` False. The message names who isn't, and why. |
| `AddedElsewhere` | Chat `Invited` False. The message names who was added on another server or Slack workspace. Take their entry out, and then they add themselves again. |
| `NotChecked` | Chat `Invited` Unknown. Not Ready, so nobody invited. |

## An AI of your own

`Connected` of an [outside agent](../guides/external-agents.md). thopus can't see whether the AI runs.

| Reason | Meaning and fix |
| --- | --- |
| `Connected` | True. Its account works, or gave a sign. |
| `WaitingForCode` | False. The account is made. Use the code on your machine, within its hour. |
| `CodeExpired` | False. The code is over, or was replaced or never there. Connect again, with a new code. |
| `CodeRefused` | False. The Secret isn't a one-time code's: type `Opaque`, the key `code` alone, 32 characters or more. It is left alone. |
| `WaitingForSign` | False. thopus didn't make this account, and it hasn't taken work yet. |
| `AccountRefused` | False. The account is somebody else's, or was used for something else. Connect again, with a new code and another name. |
| `HostNotReached` | False. The Git host gave no answer, or an error. Waits. |
| `Stopped` | False. Somebody stopped it. Its delegate may connect it again, with a new code. |

### A plan by your own AI

What an app's page says while [your own AI plans it](../guides/external-agents.md), and the reason behind it: on
`Progressing` of the round's Task, unless the table names another.

| The page says | Reason | What to do |
| --- | --- | --- |
| It gets the round ready | `WaitingForAccess` | Nothing. thopus gives its account access to the planning repository. |
| *Waiting for* it: invited | `AccountNotInvited` | On GitHub, sign in as its account and accept the invitation. Each round has a new one. |
| *Waiting for* it: offered | `WaitingForAgent` | Open your AI and say *Plan what thopus has for me*. It is offered again after 65 minutes without a sign. |
| *Taken by* it | `RunningOutside` | Nothing. The page shows its last sign. |
| *Taken by* it, though it says it is done | `DoneNotHead` | It pushed another commit than it named: tell it to hand in the newest one. |
| *Checking the plan* | `Checking` | Nothing. A plan that breaks a rule goes back to your AI, with the reasons. |
| *Plan waits for you* | `WaitingForApproval` | Approve it, or ask for changes. Phase `AwaitingApproval`; the plan is the app's `status.proposal`. |
| *Plan waits for you*, but it can't be made any more | `WaitingForApproval` | Ask for changes: it pushed another plan after the check. |
| *Nobody can plan it*: refused | `CINotOff`, or a reason that starts with `Account` | [Mend what it names](#a-task-under-way), or let another agent plan. |
| *Nobody can plan it*: stopped, or not let | `ExternalNotAllowed` on the Task, `NotFound` on `NeedsInput` of the app | Connect it again, or let another agent plan. |

## TestEnvironment

| Reason | Meaning and fix |
| --- | --- |
| `Ready` | `Ready` True: leasable. |
| `ImageNotPinned` | `Ready` False. Use a tag other than `latest`, or a digest. |
| `FenceMissing` | `Ready` False. Its NetworkPolicy isn't there yet. The operator makes it. |
| `CredentialsInvalid` | `Ready` False. See `CredentialsValid`. |
| `Valid` | `CredentialsValid` True. The provider takes the credential. |
| `SecretMissing`, `SecretIncomplete` | `CredentialsValid` False. Make the Secret with the named keys. |
| `CredentialRefused` | `CredentialsValid` False. The provider refuses it, or it is of another account than you named. |
| `Unreachable` | `CredentialsValid`, `CI` False. No answer. Waits. |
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
| `Enforced` | Project `FenceEnforced` True: the cluster enforces [the agents' network rules](../concepts/fence.md#how-thopus-checks-it). |
| `NotEnforced` | Project `FenceEnforced` False: it ignores them. [Change the network plugin](../install/requirements.md#check-the-network-plugin); thopus looks again within minutes. |
| `CouldNotCheck` | Project `FenceEnforced` Unknown: three checks in a row couldn't tell. The message says what held them. |
| `Checking`, `CheckOff` | Project `FenceEnforced` Unknown: no answer yet, or `fenceCheck.enabled` is `false`. |
| `WithinBudget`, `OverProjectDailyBudget` | Project `WithinDailyBudget` True, False: what all its apps cost today. Only with [a `dailyBudgetUSD`](../operate/cost.md#limit-the-day-of-a-whole-project). |
| `Shared` | Project `SecretsShared` True: it uses the install's model credential. |
| `NotOptedIn` | Project `SecretsShared` False: no label `factory.thopus.io/shared-secrets=true`; right for its own credential. |
| `SourceMissing` | Project `SecretsShared` False: `thopus-system` lacks the Secret. [Make it](../getting-started.md#2-the-agents-token). |
| `Granted` | Project `SettingsGranted` True: the people it names may [change the project's settings](../operate/access.md#let-people-change-settings) in the UI. |
| `PolicyNotEnforced` | Project `SettingsGranted` False: nobody may, as the cluster lacks the admission policies it names. Apply the chart again. |
| `RoleNotFound` | Project `SettingsGranted` False: the chart's ClusterRole it names is gone. Apply the chart again. |
| `Started` | Project `Started` True: the install set it up. |
| `NeedsGitHost` | Project `Started` True: it has its catalog and still needs a Git host. Connect one. |
| `UpdateFailed` | Project `Started` True: it works, but an upgrade couldn't update its catalog and agents. The message says what to do. |
| `NoUpdates` | Project `Started` True: the install no longer updates it. Name [who may change settings](../operate/access.md#let-people-change-settings) again, or add it to `gitea.projects`. |
| `Starting` | Project `Started` False. It is being set up. Waits. |
| `StartFailed` | Project `Started` False. The message says why and what to do. |
| `NotAvailable` | Project `Started` False: this install sets no projects up. Add it to `gitea.projects` or `catalog.projects`. |
| `NotMadeForIt` | Project `Started` False: a starter is only for a namespace made for the project, with the label `factory.thopus.io/made-in=ui`. |
| `PoolKept` | Project `CIRunners` True. The runners are there, or the message says what one waits for, such as `ImagePullBackOff`. |
| `ProviderUnavailable` | Project `CIRunners` False. No answer from the host. Waits. |
| `UnsupportedCI` | Project `CIRunners` False: none for this host's CI. |
| `ImagePoolRefused` | Project `CIRunners` False: a project gets no pool for the label `image`. Take it out of the `ci` block and [register a runner](../operate/gitea.md#build-container-images). |
| `LabelClash` | Project `CIRunners` False: rename a clashing label. |
| `Running`, `Finished` | Benchmark `Done` False, True. It is under way, or has its result. |
| `OverBudget` | Benchmark `Done` False: the budget is spent. Make a new Benchmark with more; this one can't change. |
| `UnitNotFound`, `IssueUnreadable` | Benchmark `Done` False: the message names what it can't find or read. |
| `UnitNotReady` | Benchmark `Done` False: the Unit hasn't adopted its repository yet. Waits. |
| `Judging` | Scorer `Ready` True. It judges what finishes. |
| `JudgeNotFound` | Scorer `Ready` False: make `judgeRef`'s Agent. |
| `Paused` | Scorer `Ready` False: `samplePercent` 0, judges only Benchmarks. |
| `DailyCapReached`, `BudgetReached` | Scorer `Ready` False until the next UTC day, or a higher limit. |

## Next steps

- [Troubleshooting](../help/troubleshooting.md), when you have a symptom
  and no reason yet.
- [Monitoring](../operate/monitoring.md), to hear of it before somebody asks.
