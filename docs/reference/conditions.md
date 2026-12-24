# Conditions and reasons

When the Unit `catalog-api` doesn't get its repository, its status says why:
condition `ReferencesResolved`, reason `NotFound`, and the message `Framework
"go-chi" not found`. This page lists every such reason in thopus 0.33.2, what it
means and what to do. Search it for the word you see.

## Read them

This prints the conditions of one object that aren't True:

```bash
kubectl -n webshop get unit orders-api -o json | jq -r \
  '.status.conditions[] | select(.status != "True") | "\(.type)  \(.reason)  \(.message)"'
```

For the Unit `orders-api` of the UI's demo data that is:

```console
Applied  AddedAfterScaffold  Connectors added after the scaffold: redis; add its settings by hand, as scaffolding happens once
Deployed  WaitingForApproval  v0.2.0 waits for a person's approval to ship to prod: set approved to v0.2.0 in its spec.deploy entry
```

- **The message is worth more than the reason.** It names the object, the file or
  the version, and often the fix.
- **False isn't always wrong.** `Paused` and `NeedsInput` are False when all is well,
  and most others while thopus is still busy.
- **"Waits" means that you do nothing:** thopus looks again by itself, and goes on
  once the cause is gone.
- One reason can stand on several kinds, such as `SecretMissing`. Look under the kind
  that you see it on.

Kubernetes Events have reasons too. Those are messages of the moment, and aren't
listed here.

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

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `Applied` | `Planned` True | The last round's plan is in place. Nothing to do. |
| `Applying` | `Planned` False | The plan is being put in place. Waits for its Units. |
| `ApplyFailed` | `Planned` False | A step of the plan didn't work. thopus tries again; the message has the cause. |
| `RoundFailed` | `Planned` False | The round ended without a plan. Repair what the message names, then add a prompt, which starts a new round. |
| `PlannerNeedsInput` | `Planned` False, `NeedsInput` True | The planner asks you something. [Answer it](../getting-started/steer.md#answer-a-question) in a prompt. |
| `NotFound` | `NeedsInput` True | An Agent, a GitProvider, its Secret or an entry of the catalog is missing. The message names it. Make it, and the Problem goes on. |
| `Resolved` | `NeedsInput`, `IssuesFailed`, `NeedsYou` False | Nothing waits for you there. |
| `IssuesWaiting` | `IssuesFailed` True | Agents gave up on one or more issues. [Answer them](../getting-started/steer.md#answer-a-failed-issue). |
| `Waiting` | `NeedsYou` True | The *Needs you* list has an entry that only a person can settle. |
| `Paused` | `Paused` True | Somebody paused it. The message names the Tasks that still run. |
| `Resumed` | `Paused` False | It was paused, and goes on. |

### Requests of a Problem

These stand on the condition `Requests`, for
[requests from your users](../getting-started/requests.md).

| Reason | What it means, and what to do |
| --- | --- |
| `Reading` | All sources are read. Nothing to do. |
| `SecretMissing`, `SecretUnreadable` | The source's Secret isn't there, lacks a key or can't be used. Make it as the message says. |
| `Unauthorized` | The tracker refuses the credential. Make a new one. |
| `TokenLacksIssues` | The token may not read and write issues. Add the right. |
| `TokenLacksMembers` | The token may not read who is in a team. Add the right, or drop `teams`. |
| `TrackerNotFound` | There is no such repository, team or project, or the credential can't see it. |
| `IssuesDisabled` | The repository has its issues turned off. |
| `IssueNotFound` | An item that was a request is gone, or can't be seen any more. |
| `CannotClose` | The tracker's workflow has no step to close the item. Close it yourself, or [name the state](../requests-jira.md#5-say-how-an-item-is-closed-if-your-workflow-differs). |
| `TrackerUnavailable`, `TrackerError` | A limit, an outage or an answer that thopus can't read. Waits. |

## Unit

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `Resolved` | `ReferencesResolved` True | Everything that the Unit names exists. |
| `NotFound` | `ReferencesResolved` False | Something that it names doesn't. Make it, and the Unit goes on. |
| `Valid` | `ChoicesValid` True | The parts fit together. |
| `UnsupportedType` | `ChoicesValid` False | A part doesn't support the Unit's `type`. Choose another. |
| `UnsupportedFramework` | `ChoicesValid`, `StandardUpdated` False | The Standard or another part doesn't support the Framework. Choose another. |
| `DeploysItself` | `ChoicesValid` False | This Framework has its own way to deploy. Use the Deployment `gitea-release`, which only makes releases. |
| `NotWired` | `ChoicesValid` False | The Framework has no code for a Connector that you named. The message says which. |
| `Created` | `RepositoryCreated` True | The repository exists. |
| `Settling` | `Scaffolded` False | A new Unit waits a moment for what is applied with it. |
| `Scaffolding`, `Moving` | `Scaffolded` False | The files are being written, for a move in the new place. |
| `WaitingForRepository` | `Scaffolded` False | Another Unit makes the shared repository first. Waits. |
| `Scaffolded` | `Scaffolded` True | The first commit is in place. |
| `GitError` | several, False | The Git host didn't answer or refused. thopus tries again. Look at the GitProvider if it stays. |
| `WaitingForScaffold` | `Applied` Unknown | Connectors go in with the first commit. Waits. |
| `AppliedAtScaffold` | `Applied`, `DomainsApplied`, `OperationsApplied` True | It was in the first commit. |
| `AddedAfterScaffold` | `Applied`, `DomainsApplied`, `ChecksApplied`, `StandardUpdated` False | You added it after the first commit, and thopus [writes that once](../concepts/scaffolding.md#once). File an issue that adds it to the code. |
| `Present` | `TestEnvironments` True | The project has the environments that the parts ask for. |
| `NotInProject` | `TestEnvironments` False | It lacks one. Runs go on without it. [Add it](../guides/test-environments.md#add-an-environment-of-your-own) if you need it. |

The reasons below end the scaffolding: the Unit is `Failed`, and stays so until you
repair the cause and ask for another try:

```bash
kubectl -n webshop annotate unit catalog-api factory.thopus.io/retry=$(date +%s) --overwrite
```

| Reason | What it means, and what to do |
| --- | --- |
| `Failed` | Rendering or the first commit didn't work. The message has the cause. |
| `UnpinnedRef` | A template's `ref` is a branch. Name a tag or a commit. |
| `TemplatePathNotFound` | The template's `path` isn't in its repository at that `ref`. |
| `LayerConflict` | Two templates write the same file. The message has the path. Drop one of them. |
| `UnsupportedCI` | A template has no workflow for this Git host's CI. |
| `DomainNotMarkdown`, `DomainNoReadme` | A Domain may hold only `*.md` files, and needs a `README.md`. |
| `ForeignCommits` | The repository has commits that thopus didn't make. Choose another name, or [adopt it](../adopt.md). |
| `NothingToAdopt` | You adopt a repository that is empty. |
| `NoDefaultBranch` | The adopted repository has no branch `main`. Rename its default branch. |
| `IdentityMismatch` | The adopted repository's `.thopus.yaml` is missing, or names another project or Unit. |
| `PlaceOverlaps` | Its folder lies in, or around, the folder of another Unit. |
| `StackDiffers` | It shares a repository with a Unit of another Problem, GitProvider, Standard or Deployment. |
| `NotShared` | It names a folder in a repository that isn't its Problem's shared one. |

### Updates of a Unit

A [Standard's files keep following it](../concepts/scaffolding.md#standards-keep-following),
through pull requests. So do the checks and, for some Frameworks, the operations.

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `UpToDate` | `StandardUpdated`, `BundleCurrent`, `OperationsApplied` True | Nothing to do. |
| `SharedRepository` | `StandardUpdated` True | Another Unit's updates keep the files of this shared repository. |
| `UpdateMerged` | `OperationsApplied` True | The change is in the repository. |
| `EveryChange`, `BeforeRelease` | `ChecksApplied` True | [When the full check runs](../getting-started/checks.md). |
| `Updating` | `StandardUpdated`, `OperationsApplied` False | A pull request is open, and merges when its checks pass. |
| `PullRequestOpen` | `StandardUpdated` False | In an adopted repository, a person merges this pull request or closes it. |
| `ChecksFailed` | `StandardUpdated`, `OperationsApplied` False | The update's checks failed. thopus files an issue for a Standard. Repair `main`, or read the pull request. |
| `UpdateClosed` | the same, and `ChecksApplied` False | A person closed the pull request. thopus doesn't offer that version again. |
| `UpdateRefused` | the same, and `ChecksApplied` False | Somebody else pushed to the pull request's branch, or it changes files that it may not. |
| `FilesBehind` | `StandardUpdated` False | The repository changed some of the Standard's files, so an update left them out. Take the Standard's version or keep yours: the message has both commands. |
| `StandardFilesDiffer` | `StandardUpdated` False | The Standard came into an adopted repository, and `main` holds other contents. |
| `Failed` | several, False | The update couldn't be made. The message has the cause. |
| `Pending` | `ChecksApplied` False | The pull request with the new checks isn't merged yet. |
| `StandardRunsFullChecks` | `ChecksApplied` False | The Standard has no light check, so the full one runs. |
| `NoLightCheck` | `StandardUpdated`, `ChecksApplied` False | The `Makefile` has no `check-light`. File an issue that adds it. |
| `ChecksLeftOut` | `StandardUpdated`, `ChecksApplied` False | The repository changed a file that the new checks need. [What to do](../getting-started/checks.md#when-it-doesnt-work). |
| `BundleChanged` | `BundleCurrent` False | The Bundle now names other parts. The Unit keeps what it has. |
| `Protected` | `Protected` True | `main` of an adopted repository requires the checks that you named. |
| `NoMatchingCheck` | `Protected` False | `main` reports no check of that name, so no agent works there. [Correct the name](../adopt.md#when-it-doesnt-work). |
| `ChangedAfterScaffold`, `AdoptedRepository`, `NotReadByFramework` | `OperationsApplied` False | thopus can't carry `spec.operations` into this repository. File an issue that changes `infra/operations.ts`. |

### Deploys of a Unit

These stand on the condition `Deployed`, and for each place in
`status.deploys[].reason`. [Deploy an app](../getting-started/deploys.md) has the
steps.

| Reason | What it means, and what to do |
| --- | --- |
| `Deployed` | The newest version that should run there does. |
| `Deploying` | It is under way. |
| `NoRelease` | There is no release yet whose CI runs all passed. |
| `WaitingForPrevious` | The place before it, `after`, must run this version first. |
| `WaitingForApproval` | A person must [approve the version](../getting-started/deploys.md#approve-a-version). |
| `TargetNotReady` | Look at the [DeployTarget](#connections). |
| `Incompatible` | This Unit lacks what that kind of place needs. |
| `Unreachable`, `GitHostUnreachable` | The place or the Git host didn't answer. Waits. |
| `CredentialRefused` | The place refuses the credential. Replace it, and it goes on. |
| `PrerequisiteMissing` | Something at the place isn't there, such as the CDK bootstrap in AWS. |
| `ReleaseNotFound` | The version that you pinned is no release. |
| `NameRejected` | The place refuses the name. The message says which. |
| `FolderOverlaps` | Two Units publish their source to one folder. Give one another path. |

After these, thopus doesn't try that version again. Repair the cause, and make a new
release:

| Reason | What it means, and what to do |
| --- | --- |
| `DeployFailed` | A deploy failed at the place. The message has its answer. |
| `ArtifactMissing` | The release lacks a file to ship. Look at the CI run of its tag. |
| `LicenseMissing`, `ReadmeMissing` | The source goes public without a `LICENSE` or `README.md`. Commit it. |
| `SecretFound` | The source seems to hold a secret. The message has the file and the line. |
| `SyncFailed` | Argo CD gave up. Its own page has the details. |
| `RolledBack` | AWS CloudFormation put the version before back. |
| `RollbackFailed`, `StackFailed`, `StackDeleted` | The CloudFormation stack is broken or gone. A person repairs it in AWS. |

The container image of a release has a condition of its own, `ImagePublished`:

| Reason | What it means, and what to do |
| --- | --- |
| `Published` | The image is in the registry. |
| `Pushing` | It is on its way. |
| `NoImage` | The release has no image, which is right for a command-line tool. |
| `Invalid` | The release's image file can't be read. Look at its CI run. |
| `TagTaken` | The registry has another image under this tag. thopus leaves it alone. |
| `Failed` | The Git host didn't take it. Waits. |

## Crew

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `Idle`, `Working`, `Paused` | `Ready` True | The Crew's phase: no ready issue, at work, or paused. |
| `UnitNotFound` | `Ready` False | `unitRef` names no Unit here. It can't change, so make a new Crew. |
| `UnitNotReady` | `Ready` False | Look at the [Unit](#unit). |
| `UnitNotProtected` | `Ready` False | `main` doesn't require its checks yet. |
| `AgentNotFound` | `Ready` False | Make the Agent that the message names, or name another. |
| `ExternalNotAllowed` | `Ready` False | An [agent outside the cluster](../external-agents.md) can't have this job. |
| `InvalidTimeZone` | `Ready` False | Give `releaseCadence.timeZone` an IANA name, such as `Europe/Amsterdam`. |
| `GitProviderUnavailable`, `GitHostUnavailable` | `Ready` False | thopus can't use the Git host. It tries again. |
| `Paused`, `Resumed` | `Paused` True, False | Its runs are paused, or go on again. |
| `OutsideAgents` | `OutsideAgents` True | One of its Agents works outside the cluster, with [less of a fence](../external-agents.md#what-this-agent-does-not-get). |
| `Scheduled` | `Scheduled` True | Every schedule waits for its time. |
| `InvalidSchedule` | `Scheduled` False | A cron expression or time zone can't be read. |
| `ScheduleNotFiled` | `Scheduled` False | The Git host didn't take the issue. Waits. |
| `UnknownSchedule` | `Scheduled` False | You asked to run a schedule that the Crew doesn't have. |

### Releases of a Crew

[Releases and deploys](../concepts/releases.md) explains the steps.

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `Released` | `Released` True | The message names the tag. It also says when CI is late. |
| `NoReleaseDone` | `Released` True | No open milestone is finished. |
| `PreparingRelease` | `Released` True | An issue to set the version and write the changelog was filed. |
| `ReleaseCut` | `Released` True | The time you set came, and the release takes no more work. |
| `WaitingForCut` | `Released` False | It goes out at the time in the message. |
| `PrepareWaitsForTasks` | `Released` False | Tasks end first, so that the changelog has their work. |
| `WaitsForEarlierRelease` | `Released` False | A lower version isn't out yet. |
| `FullCheckRunning` | `Released` False | The full check runs before the tag. |
| `FullCheckFailed` | `Released` False | It failed. An issue to repair it is in the release. |
| `NoFullCheck` | `Released` False | No run of it started within an hour. Look at the CI, and tag it yourself. |
| `NoMergedIssue` | `Released` False | All its issues are closed and no Task merged one. Tag it yourself. |
| `NoMergeCommit` | `Released` False | thopus doesn't know yet which commit an issue became. Move that issue out to release without it. |
| `MergedAfterPrepare` | `Released` False | Work merged after the changelog was written. File another `kind/release` issue, or tag it yourself. |
| `BehindPreviousRelease` | `Released` False | The tag would be on older code than the last one. Tag it yourself. |
| `TagClash` | `Released` False | The tag exists on another commit. thopus never moves a tag. |
| `GitHostUnavailable` | `Released`, `ModulePublished`, `PackagesPublished` False | The Git host didn't answer. Waits. |
| `SetByProblem` | `ReleaseTarget` True | The Problem says where releases go. Change it there. |
| `DiffersFromProblem` | `ReleaseTarget` False | The Crew names another place than its Problem. Make them agree. |
| `TargetDiffersFromProblem` | `Published` False | For that reason the release is held. |

`Published` is about releases that go to GitHub or GitLab:

| Reason | What it means, and what to do |
| --- | --- |
| `Published` | The release is there. |
| `Publishing`, `Waiting` | Under way, or it waits for the CI runs of the tag. |
| `SecretMissing`, `SecretUnreadable` | Make the Secret that the message names. |
| `Unauthorized` | The token may not write releases there. Check the repository and the token. |
| `RepositoryNotFound` | It doesn't exist, or the token can't see it. |
| `RepositoryRenamed`, `RepositoryReplaced` | The place isn't the one that the last release went to. Correct the name, or accept it as the message says. |
| `EmptyRepository` | Push a first commit, so that there is something to tag. |
| `NoReleaseFiles` | The release has no files. Look at the CI run of its tag. |
| `TagTaken`, `SourceTagTaken` | The place has this tag, and thopus didn't make it. |
| `BranchProtected` | The token's account may not push to the default branch, where the source goes. |
| `FolderOverlaps`, `SourceTooLarge`, `SourceUnsupported` | The source can't go there: two share a folder, a file is too large, or it holds a link that GitLab can't. |
| `LicenseMissing`, `ReadmeMissing`, `SecretFound` | As under [deploys](#deploys-of-a-unit). |
| `GitHubError`, `GitLabError` | The place failed. The message has its answer. |
| `GitLabRejected` | GitLab refused a part of the release. The message says which. |

`ModulePublished` is for Go modules, `PackagesPublished` for npm and Python packages:

| Reason | What it means, and what to do |
| --- | --- |
| `ModulePublished`, `PackagesPublished` | They can be installed. |
| `NotGo`, `NoPackage` | There is nothing of this kind to publish. |
| `InvalidModule`, `InvalidPackage` | A file can't be published. The message says why. |
| `WaitsForRelease`, `WaitsForReleaseRun` | The release, or its CI run, comes first. |
| `NotFetchable` | `go get` doesn't find the module. Check that its path is where the source is public. |
| `ProxyUnavailable` | The Go proxy didn't answer. Waits. |

## A Task under way

These stand on the condition `Progressing`, or on `Paused` where it says so.

| Reason | What it means, and what to do |
| --- | --- |
| `Running` | An agent is at work. |
| `Waiting` | The message says for what, such as its turn or `main`'s checks. |
| `Checking`, `WaitingForChecks` | CI runs. |
| `RerunningChecks` | CI failed through its runner, and runs again. At most twice in a round. |
| `UpdatingBranch`, `BranchMoved` | `main` or the branch changed, so the checks run again. |
| `ResolvingConflicts` | The change conflicts with `main`. The implementer merges it, at no cost of a round. |
| `NextRound` | The checks, the reviewer or a person asked for more. |
| `Verifying`, `VerifierFailed` | The verifier tries the change, or gets another try. |
| `ReviewerFailed` | The reviewer gave no verdict, and runs again. |
| `Interrupted` | Its sandbox went away, for example with its node. The run goes on or starts again. |
| `ApprovalEnded` | CI took longer than the approval lasts. It is checked and reviewed again. |
| `Resumed` | The change it waited for is in, and it goes on. |
| `WaitingForSlot` | As many agents work as you allow. Waits. [More at once](../operate/cost.md#the-switches) |
| `WaitingForProblem` | Another Task plans for this Problem. Waits. |
| `WaitingForStandardChange` | A change to protected files goes first, in an issue of its own. |
| `WaitingForRelease` | A release is being tagged, and the merge waits for it. |
| `WaitingForEnvironment` | It needs a [test environment](../guides/test-environments.md#when-it-doesnt-work). The message starts with why: `NotInProject`, `AllLeased`, `OverBudget`, `CredentialRefused`, `Pending` or `Failed`. |
| `WaitingForApproval` | **A person decides.** [Approve the pull request](../getting-started/approvals.md#answer-a-change-that-waits), ask for changes, or close it. Its phase is `AwaitingApproval`. |
| `AgentUnavailable` | The model's service refused: a limit, an overload or the credential. The message says when it tries again. |
| `BaseRed` | `main`'s checks fail, so no work starts. Repair them. |
| `OverBudget` | Its runs cost the Crew's `taskBudgetUSD`. Raise it, or delete the Task. |
| `Paused` | The Crew or the Problem paused its runs. On the condition `Paused`: no agent runs. |
| `Pausing` | On the condition `Paused`: the agent stops at its next step. |
| `UnitNotProtected` | `main` doesn't require its checks yet. |
| `UnitNotFound`, `AgentNotFound`, `ProblemNotFound` | The message names what is missing. |
| `CredentialsNotFound` | The Agent's Secret is missing, or the namespace isn't [labelled for the shared one](../getting-started/troubleshooting.md#nothing-happens-after-you-describe-an-app). |
| `NeedsGitHubApp`, `GitHubAppInvalid`, `NeedsProjectAccessTokens`, `CheckFailed` | The [GitProvider](#connections) can't give agents a credential. |

With an [agent outside the cluster](../external-agents.md#when-it-doesnt-work):

| Reason | What it means, and what to do |
| --- | --- |
| `WaitingForAgent` | It is offered, and nobody claimed it. |
| `RunningOutside` | The agent has it. |
| `DoneNotHead` | The agent named a commit that isn't the head of the branch. Push it. |
| `WaitingForAccess`, `AccountNotInvited` | Its account has no access yet, or didn't accept the invitation. |
| `AccountNotFound`, `AccountInUse`, `AccountIsOperators`, `AccountAlreadyWrites`, `AccountAdministers` | The account can't be used. Use another, or take the extra right away. |
| `ExternalNotAllowed` | This job isn't for an agent outside the cluster. |
| `PersonMerges`, `NotBuilt`, `OfferHeld` | The program that runs the Task doesn't do this step itself, or not yet. |

## A Task that ended

These stand on the condition `Succeeded`.

| Reason | Status | What it means, and what to do |
| --- | --- | --- |
| `Merged` | True | The change is on `main`. For a Benchmark, which merges nothing, it was approved. |
| `DoneByStandardChange` | True | Another change did the whole issue. |
| `NothingToDo` | True | The agent found that the issue needs no change, and says why in it. |
| `PlanAccepted`, `Triaged`, `Scored` | True | A plan, a triage or a judgement is finished. |
| `Failed` | False | It used its rounds, or something broke. The issue has `status/needs-human` and a comment. |
| `Blocked` | False | The agent says why it can't do the issue. Change the issue, or answer it. |
| `IssueClosed`, `PullRequestClosed` | False | A person closed the issue or the pull request. |
| `SpecDeclined` | False | A person closed the spec's pull request. |
| `GatedMergeRefused` | False | The Git host or thopus refused to merge a change to protected files. The message says why. |
| `IssueUnseen` | False | The agent says it didn't get the issue's text. The first time costs the issue no try. |

These five are the CI runner's fault, and cost the issue no try. Repair the runner,
then label the issue `status/ready` again:

| Reason | What it means |
| --- | --- |
| `NoCIResult` | CI didn't report. No run started, or no runner was online, for 30 minutes; or the run waited 6 hours behind others; or it ran for more than 3 hours and 15 minutes. |
| `RunnerOutOfSpace` | The runner's disk was full. |
| `RunnerOutOfMemory` | The job was killed for memory, three times in one round. |
| `RunnerLost` | The runner stopped in the middle of the job, three times in one round. |
| `ApprovalRanOut` | CI kept taking longer than the approval of a change to protected files lasts. |

## Connections

| Reason | Kind and condition | What it means, and what to do |
| --- | --- | --- |
| `Receiving` | GitProvider `Events` True, AlertSource `Ready` True | Messages arrive. |
| `Registered` | GitProvider `Events` False | The webhook is made, and nothing came yet. Normal until the first push. |
| `Disabled` | GitProvider `Events` False | The operator has no address for webhooks. It asks the Git host now and then, which is slower. |
| `Unsupported` | GitProvider `Events` False | This Git host sends none that thopus can use. |
| `RegisterFailed` | GitProvider `Events` False | The Git host refused the webhook. The message has its answer. |
| `DeliveryRefused` | GitProvider `Events` False | A message had a wrong signature. |
| `Available` | GitProvider `AgentAccess` True | Agents can get a credential. |
| `NeedsGitHubApp`, `GitHubAppInvalid` | GitProvider `AgentAccess` False | [Make the agents' GitHub App](../github.md#1-the-agents-github-app), or correct its Secret. No Task starts. |
| `NeedsProjectAccessTokens` | GitProvider `AgentAccess` False | Your GitLab plan has no [project access tokens](../guides/gitlab.md#what-you-need). No Task starts. |
| `CheckFailed` | GitProvider `AgentAccess` False | thopus couldn't find out. Waits. |
| `Complete` | GitProvider `Capabilities` True | The host has all that thopus can use. |
| `Missing` | GitProvider `Capabilities` False | The message names what this host lacks. The rest works. |
| `ReceiverOff` | AlertSource `Ready` False | The operator [listens for no alerts](../alerts.md#where-alerts-are-delivered). |
| `Ready` | DeployTarget, Chat `Ready` True | It works. |
| `SecretMissing`, `SecretIncomplete` | DeployTarget, Chat, AlertSource `Ready` False | Make the Secret, with the keys that the message names. |
| `CredentialRefused` | DeployTarget, Chat `Ready` False | The other side refuses it. Make a new one. |
| `Unreachable` | DeployTarget, Chat `Ready` False | No answer. Waits. |
| `HomeserverUnset` | Chat `Ready` False | Set the chat's address. |
| `ScopeMissing` | Chat `Ready` False | Give the bot the scope that the message names. |
| `AliasTaken` | Chat `Ready` False | Another room has the name. Use another `aliasPrefix`. |
| `Duplicate` | Chat `Ready` False | The namespace has a Chat already. |
| `HostNotSupported` | Chat `Ready` False | This version can't talk to that chat. |
| `Invited` | Chat `Invited` True | All people are in the rooms. |
| `InviteRefused` | Chat `Invited` False | The message names who isn't, and why. |
| `NotChecked` | Chat `Invited` Unknown | The Chat isn't Ready, so nobody was invited yet. |

## TestEnvironment

| Reason | Condition | What it means, and what to do |
| --- | --- | --- |
| `Ready` | `Ready` True | Runs can lease it. |
| `ImageNotPinned` | `Ready` False | Name a tag other than `latest`, or a digest. |
| `FenceMissing` | `Ready` False | Its NetworkPolicy isn't there yet. The operator makes it. |
| `CredentialsInvalid` | `Ready` False | See `CredentialsValid`. |
| `Valid` | `CredentialsValid` True | The provider takes the credential. |
| `SecretMissing`, `SecretIncomplete` | `CredentialsValid` False | Make the Secret, with the keys that the message names. |
| `CredentialRefused` | `CredentialsValid` False | The provider refuses it, or it is of another account than you named. |
| `Unreachable` | `CredentialsValid`, `CI` False | No answer. Waits. |
| `Serving` | `CI` True | It leases a machine for each CI job that asks. |
| `NoGitProvider` | `CI` False | No GitProvider here has a `ci` block that keeps runners. |
| `NoPublicAddress` | `CI` False | A machine outside the cluster can't reach the Git host. [Configure the built-in Gitea](../operate/gitea.md). |
| `Unsupported` | `CI` False | The provider or the Git host can't run one job on a leased machine. |
| `OverBudget` | `CI` False | The day's budget is spent. It goes on at the next UTC day, or with a higher one. |
| `LabelClash` | `CI` False | A GitProvider's `ci` block uses its label already. Rename one. |

## Project, Benchmark and Scorer

| Reason | Kind and condition | What it means, and what to do |
| --- | --- | --- |
| `NameMatches`, `NameMismatch` | Project `NameMatchesNamespace` True, False | A Project has the name of its namespace. |
| `Shared` | Project `SecretsShared` True | The project uses the install's model credential. |
| `NotOptedIn` | Project `SecretsShared` False | The namespace lacks the label `factory.thopus.io/shared-secrets=true`. That is right for a project with its own credential. |
| `SourceMissing` | Project `SecretsShared` False | `thopus-system` has no such Secret. [Make it](../install/credentials.md). |
| `PoolKept` | Project `CIRunners` True | The project's CI runners are there. |
| `ProviderUnavailable` | Project `CIRunners` False | The Git host didn't answer. Waits. |
| `UnsupportedCI` | Project `CIRunners` False | thopus can keep no runners for this host's CI. |
| `LabelClash` | Project `CIRunners` False | A test environment uses the same label. Rename one. |
| `Running`, `Finished` | Benchmark `Done` False, True | It is under way, or has its result. |
| `OverBudget` | Benchmark `Done` False | It spent its budget. Raise it to go on. |
| `UnitNotFound`, `IssueUnreadable` | Benchmark `Done` False | The message names what it can't find or read. |
| `Judging` | Scorer `Ready` True | It judges what finishes. |
| `JudgeNotFound` | Scorer `Ready` False | Make the Agent that `judgeRef` names. |
| `Paused` | Scorer `Ready` False | `samplePercent` is 0, so it judges only what a Benchmark gives it. |
| `DailyCapReached`, `BudgetReached` | Scorer `Ready` False | It goes on at the next UTC day, or with a higher limit. |

## Next steps

- [Troubleshooting](../getting-started/troubleshooting.md), when you have a symptom
  and no reason yet.
- [Monitoring](../monitoring.md), to hear of it before somebody asks.
