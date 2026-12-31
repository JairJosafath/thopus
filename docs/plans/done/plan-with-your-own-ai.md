# Plan an app with the AI you already have

Issue [#962](https://github.com/JairJosafath/thopus/issues/962). It extends [external-agents.md](external-agents.md),
whose decision 4 kept the planner inside, and stands beside [settings-in-the-ui.md](../settings-in-the-ui.md),
[harnesses.md](../harnesses.md) and [existing-software.md](../existing-software.md).

## Goal

On a fresh install without a model key, a person connects the AI they already have, such as a Claude Code session on
their subscription, and enters an idea. Their AI plans it. thopus checks the plan, the person approves it, and the parts,
the first issues and the context appear, in the explorer too. No Kubernetes, no YAML.

This is one more way to add an agent. The agents that thopus runs itself, on a key or a model server, stay as they are.

![Your own AI plans an app. You enter an idea. thopus offers the work on the Git host. Your AI, on your laptop, claims it and pushes a plan. thopus checks the plan; one that breaks a rule goes back with the reasons. One that passes waits for you: you ask for changes, or approve it, and then thopus makes the parts, the first issues and the context.](../../drawings/your-ai-plans.svg)

## Where we stand

- An outside agent implements, writes specs and triages. It is offered work in a comment on an issue, claims it there,
  pushes a branch and says `done`. `thopus` and its MCP tools do this for it (`internal/outside`, `cmd/thopus`).
- `model.ExternalRun` refuses every other spot. A Plan Task has no reviewer, and by the CRD's rule no issue either, so
  there is nowhere to post an offer.
- An inside plan is checked by the Problem, not by the planner's run: `checkPlan` when it is pushed and again in
  `applyRound`. The operator reads `plan/` alone from the branch, at the commit it checked, and writes `main` itself.
- An inside round then goes through passes: close, look up, read, ask. Each is one more run of the planner. The runner
  confirms a looked-up quote in a second session, and only that makes a fact `checked`.
- A spec already waits for a person at one commit: phase `AwaitingApproval`, two annotations, a policy that takes them
  from people alone, buttons in the UI.
- To set up an outside agent takes `kubectl` four times, a hand-made account and token, and a copy of the model that knows
  only the Crews that existed when it was made ([the guide](../../guides/external-agents.md)).

## 1. The person's way

From a fresh quickstart, signed in:

| # | The person | Where |
| --- | --- | --- |
| 1 | presses *Connect your AI* | *Settings*, *Set up*, the row *Give thopus an AI* |
| 2 | downloads `thopus`, and copies three lines and a code | *Account settings*, *Agents acting for you* |
| 3 | enters an idea; *Planned by* already says *Your AI* | *New idea* |
| 4 | tells their AI "Plan what thopus has for me" | their AI |
| 5 | reads the plan and approves it | the app's page, or *Decisions* |

The mock-ups of the four pages, at 1440 and 390 pixels, are in the pull request that added this plan.

**What they copy:**

```text
bash quickstart.sh --open git                                            only without a public address
thopus connect http://localhost:3000 webshop-my-ai --operator <login>    asks for the code, without echo
claude mcp add --scope user thopus -- thopus mcp                         or the line of another tool
```

| Question | Choice | Why, and what else was weighed |
| --- | --- | --- |
| Which channel? | The Git host, as for outside agents today | *An MCP endpoint in the cluster* saves the download and the forward. It would also be a new door with its own sign-in, its own credentials and its own limits, for work that ends on the Git host anyway |
| Where is it connected? | *Account settings*: the AI acts for that person, as `delegateOf` says. *Set up* and *New idea* lead there | *Settings*, *Agents* is everybody's page. It lists the AI, read-only |
| Who makes the account on the built-in Git host? | The operator, for a one-time code that the page made (below) | *The person by hand*, as today: needs the administrator's password, which takes `kubectl`. *The person's own account*: its approvals are a person's, so the AI's would be too |
| How does the token reach the AI? | `thopus connect` makes it on the person's machine with the code. thopus never sees it | *The operator makes it and the page shows it*: then a page can read a credential, which decision "written and never read" of the settings refuses |
| Where does the code go? | It is asked for, never an argument | An argument stays in the shell's history and is visible to other programs |
| How does the client know the repositories? | It asks the Git host which ones the account may write, and counts the offers of the operator's login alone | *The downloaded copy of the model* (settings, step 11) is stale at the next idea, and a fresh install has no Crew to put in it. The copy stays for who uses it today |
| Which address? | The Git host's public one. Without it `http://localhost:3000`, in a field that the person can change | The page can't know what the person's machine reaches. `--open git` is the settings plan's step 6 (#937) |

**The code.** The page makes 192 random bits. As the person, it creates a Secret `ui-…` (the create-only grant of #939)
and then the Agent that names it in `spec.external.codeSecretRef`. The operator makes the account, restricted and in no
team, with the code as its password. It marks the account with the Agent's `uid`, in a field that only a site
administrator writes ([step 3](#3-the-git-hosts)). **An account that exists
without that mark is refused and never touched**, so the form can't take over anyone's account. `thopus connect` signs in once with
the code and makes one token with the scopes the guide names today. When the token is there, or after an hour, the
operator replaces the password with a random one that it doesn't keep, and deletes the Secret. *New code* ends the
old token first.

**On GitHub and GitLab** thopus can't make an account. The page asks for the name of one that administers nothing, and
`thopus connect` asks for a token of it. The rest is the same.

**What the pages say while the AI isn't running.** thopus can't start it and can't see it. It says what it saw last:

| State, from the resources | What the page says |
| --- | --- |
| the code isn't used | *Waiting for step 3*, until when, and *New code* |
| connected, no offer | *Connected. It gets work when an app is planned by it* |
| offered, not claimed | *Your AI hasn't taken this plan yet*, how to start it, and *Let another agent plan*. After one lease it is in *Decisions* |
| claimed | *Your AI took it 10 min ago; last sign 3 min ago* |
| lease over | *No sign since 14:05. Offered again* |

`thopus_next` can wait up to 50 seconds for an offer, so an AI that is told to keep looking doesn't have to ask in a loop.

## 2. What stands in for the reviewer of a plan

**First every check, then a person. Always, and for every round.**

1. **All checks run in the operator on what came back.** `checkPlan` reads `plan/` at the commit that `done` names, as
   from a stranger. Nothing the AI says about its own checks counts. Refusals are the next offer's feedback, up to the
   Agent's `maxRounds`, as inside.
2. **No passes outside.** An outside round goes the way of a round whose budget is spent: what the passes would have closed or
   looked up is left as open questions, each with what is built meanwhile. *Offering every pass* would be
   several more waits for the person's AI, and nobody could show that a "fresh" reader is one.
3. **What only a pass can say, an outside plan can't.** It can't call a fact `checked`, and so can't name a licence. It can't
   have a template drafted: that round ends in *Needs input* with the reason. A question with `whole: true` ends there too, as inside.
4. **The Task waits, `AwaitingApproval`, at that commit.** Autopilot doesn't shorten it, `On` neither. The wait follows from
   how the plan was made, recorded in the round's runs, not from what the Agent says now. So an edit of the Agent during a
   round frees nothing.
5. **Applying asks again.** `applyRound` takes a plan with an outside run only with the recorded approval of a person for exactly that commit,
   and runs the check once more against the model as it is then.

**What the person sees**, from the new `Problem.status.proposal`, which the operator works out from the checked plan and
the current model:

- what is taken away, first, when a plan merges a part into another;
- the parts, new and changed, each with its type, what it is built on and its description;
- the first issues with their criteria; the choices, marked *nobody checked*; the open questions with what is built meanwhile;
- the form of the context, in the shape `status.context` has, so the explorer draws the proposal with the code it has;
- what happens after the approval: that building waits, when no reviewer has a model.

It holds at most 64 KiB and says how many entries it left out. The whole text is one link away, on the Git host at that
commit. *Showing everything in the UI* was weighed: a plan's text can be larger than an object in the cluster may be.

**How they ask for changes.** The words go to the AI as the next offer's feedback. It pushes again, everything is checked
again, and a new approval is needed: one for an older commit counts for nothing. A person's request starts the count of tries
again: the limit is there to stop a planner that can't, not a person who wants something else.

**How they say it.** The words exist: `approve-spec` and `spec-changes` on the Task, with the policy that takes them from a
person and never from a `system:` identity, and the server's action. An approval on the Git host doesn't count: the AI has an
account there. Chat says that a plan waits and links to the page, without a button: a message can't show what is approved.

*Weighed:* an inside agent as the reviewer (needs the key that is missing), and applying without a person when autopilot is
`On` (then nobody at all has judged the plan).

**A later round** works the same: the current model is in the workspace, the proposal shows what differs. A **tending
round** decides failed issues by itself and has no person after it, so it is never offered outside. With an outside planner, those issues
go to *Decisions* as with autopilot `Off`.

## 3. Trust

Nothing here is looser than for an outside implementer, and two things are stricter: a person approves everything, and the
operator takes one folder from the branch and nothing else.

| Question | Answer |
| --- | --- |
| What may it read? | The planning repositories, each app's `status.repositoryURL`, of the apps that name it as planner: the idea, the prompts, the catalog, the model, the context. And what any visitor may read on that Git host: on the built-in one its public repositories and people's names, and no private repository, for an account the operator made |
| What may it send back? | Comments on the round's issue that begin with a marker, and files under `plan/` on the round's branch. Anything else on the branch is never read |
| For which project? | One: an Agent lives in a project's namespace. Another project is another connection, with an account of its own |
| How long? | Access to a planning repository lasts while a round of that app is the Agent's to plan, and not between rounds. A claim lasts its lease, 60 minutes. The connection lasts until it is stopped. *An end date* was weighed: a link that ends by itself looks like a fault, and the page shows the last sign instead |
| How is it taken away? | *Stop* sets `spec.external.stopped`. The operator ends the run, takes the access away and, for an account it made, deletes the token and locks the account. The account stays, as the author of what it wrote. On GitHub and GitLab the page also says where to end the token. The person who connected it may stop it, and so may anyone who may change Agents: the policy lets others change that one field, and only to `true` |
| Who may connect one? | A person, as themselves, as today (`external-agents-by-a-person`), with the settings grant |
| What does thopus hold? | No key of the AI. For at most an hour the one-time code. Never the token |

**A stolen connection** can read those planning repositories, claim an offer, push plans, and comment on, label and close
issues there. It can't change `main`, make a part, file an issue in an app, approve, or reach the cluster, a model key or
another project. The worst is a bad plan that a person approves, and text of the app that is read. A **stolen code** gives the same, until
it is used or an hour is over; the person's own `connect` then fails, and the page says to press *Stop*.

**An AI that uses the person's browser is the person.** It can press *Approve*. No check can tell, so the page and the guide say
not to let it.

What the AI reads can hold words of strangers: requests from a tracker, pages it opened by itself. The work order fences them as data,
as today, and the approval is what stands after them.

**In the API** the losses are the words that exist: `NoFence`, `OwnModelCredential`, `NoCheckpoint`, `CostUnreported`,
`OwnCredential`, `OfferIsAComment`. One is new for a planner: `NoPasses`.

## 4. Review and verify stay inside

**Neither the same AI nor another one reviews or verifies from outside.**

- **"Another AI" can't be shown.** thopus sees an account on a Git host. Two accounts can be two sessions of one person, or one
  session with two tokens. A rule that a reviewer isn't the author would hold for names only.
- **Nothing stands after a review.** After a plan stands a person, after a change the reviewer. A reviewer's yes merges, and a
  verifier's yes lets it. The text they judge is another agent's, and can be written to talk them into it.
- **A verifier needs the environment** that the operator leases inside the fence.

*Weighed:* an outside review as advice, with a person approving every merge. That is possible, but the person then does the
review many times a day, and for the few who want that the approval rules exist. It can be an issue of its own once
planning outside is used.

**So setup says it plainly.** With an AI connected and no key, *Set up* is done for a first plan. Below it stands: *Build and
review what is planned. A reviewer decides what is merged, so it runs inside thopus. It needs a model key, or a model server of
yours.* A server without a key is a named upstream ([harnesses.md](../harnesses.md)). The implementer may be outside, as today, which
leaves one inside agent to pay for.

**After an approval without a key** the parts, repositories, crews and issues are made. The agents that build find no model,
which is `AgentUnavailable`: they wait and no try is spent. This needs the Secret to exist, empty, which #936 brings. Before
it, the round stops in *Needs input* and names the Secret, as today.

## 5. What thopus can't know

| It can't know | What it does |
| --- | --- |
| What the AI spends | Counts the run in `runsWithoutCost`, says *cost not reported* and never 0, and says beside *Daily budget* that it doesn't hold this planner |
| Whether it runs | Shows the last sign, and never says *running* without one |
| Which model it is | Says *Your AI* and the account |
| Whether it read the guide | Checks the plan |

**A plan begun and never finished** ends by itself. After the lease and the grace, the operator ends the run and offers it again, twice at no cost;
then the try fails, and after the last one the round, with *Retry*. The branch keeps what was pushed, and nothing was made. **An offer that nobody takes** waits and costs
nothing. **A plan that nobody approves** waits. In both, *Let another agent plan* changes the app's planner: the
operator ends the outside run and starts the round again with the other one. A prompt that comes in the meantime waits for the next round, as today.

## 6. The changes

**The API.** `planner` in `spec.external.roles`; `spec.external.codeSecretRef` and `stopped`; `Agent.status` with the account's state and the last sign;
`Problem.status.proposal` and `outsideAccounts`; a Plan Task may name an issue. All optional, so
`test/compat` holds. The names are [below](#1-the-api-the-policy-the-role).

**The offer.** Each round the Problem opens one issue in its planning repository, *Plan round 2*, makes the branch `plan/2` at `main`, and
the Task names that issue. From there the outside path is the one that exists: `OutsideTurnMarker`, the markers, the leases. *One
issue for all rounds* was weighed: its comments would grow until they are slow to read, and every run is read from them. The issue is closed when the round ends.

**The client.** `thopus connect`; `next`, `claim` and `done` for a plan; `thopus context`, the commands that `PLANNER.md` tells an inside planner to use, from
the same package; `thopus check`, which says before `done` what is wrong as far as the files tell. MCP gets `thopus_context` and `thopus_check`, and the five
tools keep their names. The work order says to read `PLANNER.md` and to use `thopus context` where it says `thopus-agent context`.

## 7. Tests

At the lowest tier that sees each rule. No test calls a model or costs money.

| Tier | What it shows |
| --- | --- |
| 1, `internal/model` | the table of spots, a row per role: planner yes with an issue, reviewer and verifier no; an accepted plan with an outside run waits, with autopilot `On` too; an approval for another commit counts for nothing; a request for changes starts the tries again; the proposal: a merge first, what is left out counted, 64 KiB; an outside plan that says `checked` or needs a draft is refused; a tending round isn't offered |
| 1, `internal/outside` | on the fake host: `next` finds a plan in a repository no file named; an offer from another login is nothing; `connect` puts no code or token in an argument, an error or a log line, and its file is readable by its owner alone; `done` refuses a branch with changes outside `plan/` |
| 1, adapters | the contract for the repositories an account may write, on the fake, GitHub's and GitLab's test servers |
| 3, `make test-gitea` | an account made with a code, one token, the code useless after; *New code* and *Stop* end the token, asked with the token itself; an account without the mark untouched |
| 4, envtest | each CEL rule's failing case; the policy: `stopped` by another person taken, any other field refused; no Unit exists before the approval; applying without it fails even when the Task says accepted; access given, taken at a change of planner, at *Stop* and at the deletion; the operator under its own role; silent, offered twice, failed |
| UI | the rows of *Set up* and of the states above as tables; server tests that refuse every other field; e2e at both widths from *Connect* to *Approve* on the fake API, with the words and accessibility tests |

**The stand-in for the outside AI** is a Go test helper: the client's own package on the fake host, which claims, takes a recorded plan of the webshop, pushes and says
`done`. It has a bad plan and a silent mode. One envtest runs the whole loop with it, from the idea to the context in the Problem's status.

**One real try, a line in [#361](https://github.com/JairJosafath/thopus/issues/361):** on a fresh quickstart without a key, connect a Claude Code session on a subscription,
enter an idea, ask for one change, approve, open the explorer. Then press *Stop* and see the AI refused. About 45 minutes, and the use of a subscription. No step waits for it.

## 8. Steps

Each is one pull request and leaves main usable. Step 6 lets an external Agent plan.

| # | Step | Needs | Reserved path |
| --- | --- | --- | --- |
| 1 | The API, the policy, the role | – | `dist/chart/` |
| 2 | The rules in `internal/model` | – | – |
| 3 | The Git hosts: own repositories, an account for a code | – | – |
| 4 | The context commands in a package that both programs use | – | – |
| 5 | The operator shows a plan and waits for a person | 1, 2 | – |
| 6 | The operator offers a plan | 5 | – |
| 7 | The operator makes the account, and stops it | 1, 3 | – |
| 8 | `thopus` connects and plans | 2, 3, 4 | – |
| 9 | The app's page: waiting, the proposal, *Planned by* | 1, #935 | – |
| 10 | *Connect your AI* and *Set up* | 7, 8, 9, #942 | – |
| 11 | The whole loop in one test, the guide, the line in #361 | 6, 10, #947 | – |

**At once:** 1, 2, 3 and 4 share no file. **Then in parallel:** 5, 7, 8 and 9. Step 5 comes before 6 so that no commit of main can
apply an outside plan without a person.

**With settings-in-the-ui.md.** Step 1 shares `agent_types.go`, `config/crd/` and `dist/chart/` with #939, #941, #943 and #944: it goes into that chain wherever it is
free, best before #941. Steps 9 and 10 join the UI's chain, 9 after #935 and 10 after #942, which makes the form that 10 extends. #937 brings `--open git`, and #939 the create-only Secret; 10 gets both
through #942 and the quickstart. #936 brings the empty Secret of [4](#4-review-and-verify-stay-inside). Nothing here changes what those steps do.

### 1. The API, the policy, the role

- **What:** the fields of [6](#6-the-changes) with their CEL rules; the policy's exception for `stopped`; the operator's rights.
- **Files:** `api/v1beta1/{agent,problem,task}_types.go`, `config/{crd,policy}/`, `dist/chart/templates/` (copies), `config/samples/`.
- **Done when:** the failing case of each rule is in envtest, and an Agent of today validates unchanged.

What the step settled, for the steps after it:

| Name | What it is, and why so |
| --- | --- |
| `Agent.spec.external.codeSecretRef.name` | Only `ui-<8 to 40 small letters and digits>`. The operator deletes that Secret, so the name must not be able to point at another. Every Secret with a token has its address after a dot. Step 7 still takes a Secret only if it is `Opaque` with the key `code` alone |
| `Agent.spec.external.stopped` | Its delegate may take it away again, with a new code. For anyone else it goes one way, and a machine can't set it |
| `Agent.status.external` | `account`, `accountMade`, `codeSecret`, `codeExpiresAt`, `connectedAt`, `lastSignAt`. `codeSecret` is the code last taken up: `spec` keeps the name after the Secret is gone, so only another name is a new code |
| `Agent.status.conditions`, `Connected` | The state is a condition, not a word of its own. Reasons: `Connected`, `WaitingForCode`, `CodeExpired`, `WaitingForSign` (an account that thopus didn't make), `AccountRefused`, `Stopped` |
| `Problem.status.proposal` | `round`, `task` (it takes the person's word), `commit`, `url`, `agent`, `account`, `since`, `summary`, `removes`, `parts`, `issues`, `effects`, `choices`, `questions`, `context`, `waits`, `leftOut`. `effects` is new: a plan also closes issues and turns requests down, and the person must see that before they approve |
| `Problem.status.outsideAccounts` | The entries of a Unit's `outsideAccounts` |
| `Task.spec.issue` of a Plan Task | At most one of `goal` and `issue`; neither, as today, is fine |
| `Task.status.approval` | The record of the approval, which exists: `require: Person`, `commit`, `approvedBy`. Step 5 applies a plan with an outside run only when `commit` is the plan's and `approvedBy` is set |

**The role needs nothing.** `agents/status` came with `status.image` (#941). Changing an Agent for the finalizer, and reading and
deleting a Secret, are in it too. So there was no `agent_connect.go` before step 7.

### 2. The rules

- **What:** what may run outside, when a plan waits, the proposal, what an outside plan may not say.
- **Files:** `internal/model/{external,task,outside_offer}.go`, new `plan_proposal.go` and `plan_outside.go` there, and their tests.
- **Done when:** the first row of [the tests](#7-tests) passes, and the spot is still refused by the switch that step 6 turns.

What the step settled, for steps 5 and 6:

| Name in `internal/model` | What it is, and why so |
| --- | --- |
| `planOutside` | The switch that step 6 turns. Until then `ExternalRun` refuses a planner as before |
| `PlanNotOffered`, `TendMode` | A tending round, a pass and a template's draft are never offered. With a planner outside, failed issues are tended as with autopilot `Off` |
| `PlannedOutside` | One outside run of the Task is enough: a later try inside goes on from what the branch holds |
| `TaskFacts.PlanOutside`, `PlanAsks`, `TriesFrom` | The wait. There is no fact for autopilot, so none can shorten it. A plan that only asks something builds nothing, so it doesn't wait. Only a word on the Task ends the wait, nothing on the Git host |
| `TaskStep.TriesAgain` | A person asked for changes: step 5 records that round, and passes it back as `TriesFrom`. `Task.status` has no field for it yet |
| `CheckOutsidePlan`, `OutsidePlan` | What only a pass can say is refused. A plan that needs a drafted template isn't refused as a try, as another try can't mend it: its round ends in *Needs input*, and nothing is drafted |
| `PlanNotApproved` | What `applyRound` asks before it applies anything |
| `ProposePlan` | `status.proposal`, with the same JSON, so that the 64 KiB are its real size |
| `OutsideLeftovers` | The questions that nobody looked up, marked so. The proposal shows them, so applying has to write them too. They are the operator's own files and leave the approved commit as it is |

**Removals and effects are never left out.** If the effects don't fit with their reasons, they are named together by what they do, and the last
line says that the reasons are in the plan's text. If they don't fit even so, the plan is refused, and the planner is told to do fewer:
nobody approves what they can't be shown. A round can hold at most 50 answers of each kind, and those fit when named, so a round that has to
answer every request isn't stuck. Parts, issues, questions, choices and context are counted in `leftOut` when they don't fit, filled in that order.

### 3. The Git hosts

- **What:** the port for the repositories an account may write; for Gitea alone, make, renew and close an account with a mark.
- **Files:** `internal/ports/`, `internal/adapters/{gitea,github,gitlab}/` in new files, the fake. Not `gitea_agents.go`, `github_host_agents.go` or `gitlab_host_agents.go`, which are reserved: the new files call nothing that must change there.
- **Done when:** the contract passes on all, and `make test-gitea` shows the account's rows.

What the step settled:

| Question | Choice | Why |
| --- | --- | --- |
| Where is the mark? | In Gitea's `login_name` of a local account: `thopus:agent:<uid>`, and after it `:code` while the code works, `:closed` or `:spent` | Only a site administrator writes it, and Gitea finds an account by it exactly. It is in the account's own row, written with the password, so a backup holds both or neither. No name can hold a colon, and an agent's account has its own name there, so neither is taken for the other. The account's description says what it is to who looks, and proves nothing: the code's holder can change it |
| How is an account asked for? | By the Agent's `uid`, never by a name, except to open it | A name is then nothing that could be wrong: an account without the mark isn't found. It is found after its holder renamed it |
| What of a restored Gitea? | The caller holds it to what it wants at each look: it seals an account whose code is nobody's any more, and closes a stopped Agent's | An older backup can bring a code or a token back. The mark says whose the account is, not what is due |
| What does the code let its holder do? | Sign in, add an address, make any token, for as long as it works | Gitea has no password for one call. So sealing looks at what was done, after the code is over. Anything but the one token of `thopus connect` ends the account for good, `:spent` |
| Is the account deleted at *Stop*? | No: its tokens are deleted and it is locked | Gitea shows what a deleted account wrote, its reviews too, as nobody's, and refuses to delete one that has a fork. A new code opens it again |
| What can the token still do? | Read what a visitor reads. On a Gitea that the user runs, also fork what it reads, below its own name | Gitea lets a fork past the account's limit of no repositories, unless its setting `ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT` is `false`, as the chart sets it. It makes no repository, organization, key or token |

**For steps 7 and 8.** `ports.OutsideAccounts` is the operator's side and `ports.CodeExchange` the person's, both Gitea's alone;
`ports.OwnAccount` lists what an account may write, on every host. Step 7 seals when the state is `CodeUsed`, or the hour is over, and closes
at an `OutsideAccountRefused`. It gives and takes access with `GiveWriteAccess` and `RemoveAccountAccess`, and refuses a name with
`model.AccountClaimed` first. A name stays its Agent's after a *Stop*, so the name that step 10 proposes has something new in it each time.

### 4. The context commands (done)

- **What:** `cmd/thopus-agent/{context,draw,tasks}.go` move to `internal/contextcli`; the program's name in the texts becomes a parameter. No behaviour changes.
- **Files:** those and `cmd/thopus-agent/main.go`. No layer rule in `.golangci.yml` has to name the new package, so that reserved file stays as it is.
- **Done when:** the tests move with it and pass, and `thopus-agent context` prints what it did.
- **Decided:** a program offers the commands as `contextcli.CLI{Program, Dir}`. `draw.go` moves too, as `context draw` is one of them.
- **A second parameter, `Dir`:** the commands took `context/`, `plan/` and `seen/` from the folder the process runs in. That is right in a sandbox and wrong
  for `thopus mcp`, which stays in one folder while each claim is a clone in another. Relative paths start from `Dir`; `thopus-agent` leaves it empty.
  No environment variable is read.
- **For step 8:** this step gives `thopus` no command. The answers of `thopus_context` read any file the question names, as in a shell; step 8 decides
  what it takes from an MCP client.
- **Two tests stay in `cmd/thopus-agent`:** the one that holds its output to what the program printed before the move, byte for byte, and the one that draws
  the deposit example, because the table in `hack/test-packages.sh` names that package as the example's reader.

### 5. Show and wait

- **What:** `status.proposal`; `AwaitingApproval` for a Plan Task; the two words; the demand in `applyRound`; no passes.
- **Files:** `internal/controller/{task_plan,task_approval,problem_round,problem_passes,problem_apply}.go`, new `problem_proposal.go`, `internal/engine/task.go`.
- **Done when:** envtest, with the run's record written by the test, shows every row on approval above, and an inside round is as before.

Built. What the step settled, for steps 6 and 9:

| Question | Choice | Why |
| --- | --- | --- |
| What says that a plan is an outside one? | The Task's record alone: an outside run in `status.runs`, or `status.approval.require: Person`. Never the Agent | An edit of the Agent would free the plan. `runs` keeps the newest 64, so the approval, once needed, stays needed |
| Where is the approval kept? | In `Task.status.approval`, made anew for each commit that waits | The operator writes the approver in the same write as the step it decides, so applying never finds an accepted plan with no record of it |
| Where is a request for changes kept? | `Task.status.changesAsked`: the round, the commit, who | The count of tries starts again after that round. The same commit handed in again is refused, and costs a try: the person has said no to it |
| How does a plan that only asks end? | The Problem marks its commit, annotation `factory.thopus.io/plan-asks`, and the Task ends with no approval. The Problem then shows the question and writes nothing: no part, no context, no file on `main` | There is nothing to approve. The mark frees no other plan, as applying reads the plan again and demands the approval of anything that builds |
| What if the branch moves? | While the plan waits, `proposal.waits` says that it can't be made any more. An approval then ends the round as failed, with nothing made | The approval is of a commit. The operator takes nothing it can't read at that commit |
| And while it is applied? | `Problem.status.proposal.mergedAs`: the commit of `main` that holds the plan. The round goes on from there | A round waits for its parts between two steps, and the agent could push meanwhile |
| Which files get onto `main`? | The plan's at the approved commit, and over them the questions that nobody looked up, marked so | They are what the proposal showed |
| When does `proposal` go? | With the wait: asked changes, the end of the round, a deleted Task. While the round is applied it stays | Its page shows what is being made |
| What does `waits` say? | The first thing that keeps building from starting: an Agent that is missing, without its Secret, or whose Secret is empty | An empty Secret is what *Add a key later* leaves. It is read again while the plan waits |

**For step 6.** Set `status.approval` with `require: Person` when the plan is offered, not when it comes back: a run that ends without
a trace then still holds the plan of an inside planner that goes on from its branch. An Agent that is stopped or gone must not end a
Task that waits for a person, as nothing of the Agent is needed any more. A deleted Plan Task takes its record with it while the
branch stays, so the next Task's branch must not start from it unseen.

### 6. Offer

- **What:** the round's issue and branch, the access, the work order, the end, a changed planner, tending rounds.
- **Files:** `internal/controller/{task_outside,agent_external,unit_outside}.go`, new `problem_outside.go`, `internal/method/`, `internal/model/external.go` (the switch).
- **Done when:** envtest goes from offer to a waiting plan with the test posting the markers, and no Sandbox is made.

Built: `internal/controller/problem_outside.go` is the Problem's half (the issue, the access, another planner) and
`task_plan_outside.go` the Task's. What the step settled, for steps 9, 10 and 11:

| Question | Choice | Why |
| --- | --- | --- |
| How long does the access last? | While the round's Plan Task is this Agent's: from the offer to the accepted plan. It goes at the end of the round, at another planner, at *Stop*, and with the Agent or the Problem | Section 7 said as long as the app names the Agent. Between rounds the account has nothing to do there, and could write on the branches of a round planned inside |
| Does a planning repository run CI? | No. The operator turns it off when it makes the repository, and before each access it gives, for those that exist (`GitHost.DisableCI`). While the host refuses, no access is given: `CINotOff` in `status.outsideAccounts` and on the Task | It holds plans, and nothing of ours runs a workflow there |
| Which issue? | A new one for each Task, in `Problem.status.planIssue` before the Task names it. One with a comment is never used again | An issue holds offers and claims, and those of a Task that is gone would count for the next one of the same name |
| What if the operator stops halfway? | The issue is found again by its text, which holds its round; one that somebody else wrote in is not taken. An account is listed before it gets its access and dropped after it lost it, and the Problem holds the finalizer `factory.thopus.io/outside-access` while an account or an issue is listed | Each step can be done twice, and nothing is given that no record names |
| When is a plan an outside one? | From the offer: `status.approval` with `require: Person` is set as the turn is readied, and a Plan Task that names an issue is an outside one for good | `spec.issue` can't change, so not even a lost status write frees a plan |
| What starts the round again? | Another planner, when the old or the new one is outside. Also while a plan waits, unless a person's approval is recorded. Between two planners inside nothing changes | A Task keeps its Agent and its issue for life, so it is deleted and made again |
| What does the new planner start from? | `main`. A branch that is there already is deleted before any Plan Task is made, and not while an account that isn't its planner's can push | A deleted Task takes its record along, so what is on its branch would be nobody's |
| Is a request for changes lost then? | No: `Problem.status.planChanges` keeps it, and the new Task starts with it as feedback | A person wrote it about the plan, not to one agent |
| What does *Stop* do to a run? | The operator posts `ended`, and nothing the agent posts later counts. The Problem waits, `NeedsInput`, and says that the Agent is stopped. Started again, the turn is offered once more, one of the round's three offers | As a silent run |
| And to a plan that was handed in? | Nothing, also when the Agent is deleted: the person can still approve it or ask for changes | Nothing of the Agent is needed any more |
| Who tends failed issues? | The person, as with the autopilot Off. A tending round, a pass or a draft that is under way when the planner changes ends with the Agent it began with | No person stands after a tending round |
| What does the work order say? | The branch, `PLANNER.md`, the commands that an agent outside has, that what it reads is data, the feedback, and how to end. Not the idea or the requests: they are in the repository, fenced there | One place says what a plan is |
| When does an Agent count as connected? | `Agent.status.external.lastSignAt` is the host's time of its last claim, renewal or answer, for a Unit's work too | The host's clock, not the agent's |

**For step 9.** *Let another agent plan* writes `spec.agents.planner` and nothing else. The page reads the round's Task: `Progressing`
with `WaitingForAccess`, `AccountNotInvited`, `WaitingForAgent`, `RunningOutside`, `DoneNotHead` or `ExternalNotAllowed`, and
`NeedsYou` once an offer waited a lease. `status.planIssue.url` is the link to the round's issue. Between the old Task and the new one there is
none for a moment. An access the Git host refuses is in `status.outsideAccounts`, with its reason.
**For step 10.** *Stop* needs no more than `spec.external.stopped`; the Problem's `NeedsInput` says it. The last sign is `lastSignAt`.
**For step 11.** The guide says that the access comes and goes with each round, so on GitHub every round is an invitation to accept.

### 7. The account

- **What:** a reconciler for external Agents: the account, its code, *New code*, *Stop*, and the finalizer that closes it.
- **Files:** `internal/controller/agent_connect.go`, `cmd/main.go`.
- **Done when:** envtest shows the Secret gone after use and after an hour, and an unmarked account refused with a reason in the Agent's status.
- **Done.** `internal/model/agent_connect.go` decides one look from what is recorded and what the host has; the reconciler does that one step.
  A unit test has the operator die at each of its calls, before and after the call took effect, and compares how the story ends.

What the step settled, for steps 6, 8, 10 and 11:

| Question | Choice | Why |
| --- | --- | --- |
| When does the code's Secret go? | Right after the account is made with it; also when it is refused, replaced or an hour old, and at *Stop* and deletion, whatever the host does | The operator needs the code for one call, so keeping it until it is used only gives others time to read it. The hour counts from when the Secret was made |
| What may the Secret be? | Named `ui-…`, `Opaque`, with the key `code` alone and 32 characters or more. Another is left alone: `CodeRefused` | The operator deletes it. A Secret that is missing isn't recorded as taken up, as it may still come; what was connected before is ended all the same |
| What if the operator stops half way? | The code's name, its end and the account are in the status before the host hears the code. The Secret goes before an account is closed | The next look then knows whose code the host has, and never opens a closed account with an old code |
| Which Git host? | The project's oldest GitProvider that makes such accounts. The account is looked for, and closed, on each | A project can have more than one. One that can't be asked counts as a failure, as it may have the account |
| What on a host that makes none? | The code is deleted unused, and the account is its holder's: `WaitingForSign`, then `Connected` once `status.external.lastSignAt` is set | Nothing takes a code there. This step never writes `lastSignAt`: step 6 does, when the account claims or renews, and that wakes this reconciler |
| Who may have the name? | `model.AccountClaimed` before the account is opened. Once it is this Agent's on the host, another Agent that names it changes nothing | Otherwise anyone who may make an Agent could end another's connection |
| What does a failing host do? | `HostNotReached`, tried again each 30 seconds. An Agent that is connected stays so, except when the look was to end it | An outage of the Git host says nothing about the connection. The code's Secret still goes at its hour |
| Who gets work and access? | Not an Agent that is stopped, or that asked for an account the operator didn't make or has refused: `ExternalNotAllowed`. One whose code isn't used yet may be named | The name could be somebody else's account. The Units take the access away as they do for an Agent that leaves its Crew |
| What of a deleted Agent? | The finalizer `factory.thopus.io/outside-account` holds it until its account is closed, for 10 minutes at most or until the namespace goes; then an `OutsideAccountLeft` Event names the account | As a deleted Unit does. An account the operator didn't make has no finalizer |

**A restored Git host** is held to what is due every 10 minutes. One case it can't see: a backup from before a *New code* holds the older
connection's token, and the port doesn't tell one token from another. After a restore, press *New code* or *Stop*.

**A run that is under way** when its Agent is stopped loses its access and its token here; ending the run's record is step 6's for a plan.

### 8. The client (done)

- **What:** as in [6](#6-the-changes).
- **Files:** `internal/outside/`, `cmd/thopus/`, `docs/reference/commands/thopus.md`.
- **Done when:** its row of the tests passes, and what `thopus` does for an implementer is unchanged.
- **Two ways to know where to look** (`outside.Source`). With `THOPUS_GIT_HOST`, `THOPUS_OPERATOR` or `-f` set, `thopus` reads the objects file as it always
  did; else it uses what `thopus connect` stored. Nobody who has the old setup is moved, and neither way mixes with the other.
- **The connection** is one file, `connections.json` in `thopus/` of the person's configuration folder, mode 0600 in a folder of 0700. A file that others can read is
  refused. *The system's keychain* was weighed: three systems, three programs, and none on a server without a screen.
- **What was typed is never repeated,** as it may be the code: an unknown flag, a word too many and a wrong address are refused without quoting them. An error of the
  host that repeats the code or the token is not shown.
- **Git gets the token by asking.** A clone that a claim makes names `thopus git-credential` as its only helper for that host. The token is in no
  argument, no variable and no file of the clone, and a push from it works without a setting of the person's. As with any credential helper of git, a
  program that runs as the person can ask it too. *A token in the clone's address* is what this avoids.
- **`thopus disconnect`** takes the token off the machine, and says that *Stop* ends it on the host (on GitHub and GitLab, deleting it there).
- **`thopus_context` and `thopus_check` read the claimed clone alone,** links included: `contextcli.CLI.Root`, an `os.Root`, replaces `Dir`. The Task's name is
  checked before it names a folder. `thopus-agent` gives no root and reads as in a shell.
- **`thopus check` is advice.** It runs `model.CheckPlanFiles` on the clone's files, and `done` doesn't wait for it: the operator checks again and knows more. `done` itself refuses a
  branch that changes a file outside `plan/`, compared with main and with main's last commits, as main may have moved since the round began.
- **`next` waits** with `-wait`, or `wait` in seconds, 50 at most. It looks every 10 seconds, and more seldom with many repositories. A repository or a
  connection that can't be read is named in `unreached` and holds up no other.
- **For step 6:** the client finds an offer only on an issue with the label `status/in-progress`, and in a repository that the account may write. The offer names the round's
  branch (`model.OnBranch`).
- **For step 10:** the page shows `thopus connect <address> <account> --operator <login>`, then `claude mcp add --scope user thopus -- thopus mcp`. On GitHub and GitLab the
  same line asks for a token. A GitHub or GitLab of one's own needs `-provider github` or `-provider gitlab`.

### 9. The app's page

- **What:** the states, the proposal with *Approve plan* and *Ask for changes*, the explorer on a proposal, *Let another agent plan*, *Planned by* in *New idea*, chat's link.
- **Files:** `ui/src/components/problems/`, `ui/src/model/{decisions,problem}.ts`, `ui/src/demo/`, `ui/server.mjs` (the planner of a Problem), `ui/test/`, `internal/chatbot/`.
- **Done when:** the e2e test approves and asks for changes at both widths, and *Decisions* has one entry per waiting plan.
- **Done.** `ui/test/plan-proposal.e2e.mjs` does both at 1440 and 390 px. The tests and the demo's app *wish-lists* make the plan: no real AI made one yet.

What the step settled, for steps 6, 10 and 11:

| What | Choice, and why |
| --- | --- |
| The approval | It is the Task's word that specs have, with the full commit of the proposal **on the page**. The server refuses it, `409`, when the Task waits at another commit by then. No new write |
| A plan that changes while it is read | The page keeps what was read, also through the moment between two plans when there is none to show. Another plan takes *Approve plan* away until the person presses *I read the new plan*. *Showing it with a note alone* was weighed: a click already under way would approve what nobody read |
| A proposal and a Task that differ | No plan is shown while `status.proposal.commit` isn't the Task's commit |
| A stranger's words | Text only. A control, zero-width, bidirectional or tag character is drawn as a mark (�), so what is read is all there is. The one link goes to the Git host, by the operator's address |
| *Decisions* | One entry per waiting plan, made from the Task, that opens the app's page. It has no approve button: the pane shows a summary, and that isn't what is approved. An offer that nobody took for as long as a claim lasts is an entry too |
| Asking on a plan that moved on | When the branch moved on after the check, only *Ask for changes* is there: an approval would only fail the round |
| *Let another agent plan* | It sets `spec.agents.planner` and nothing else, from a page that read the old one. The agents an app works with are its settings, so it takes the project's settings right, as who helps a crew does. The same form is under the app's settings, *Who plans it*, so an app that exists can be given to one's AI |
| Who can plan | An agent inside, or an outside one that lists `planner`, isn't stopped and wasn't refused. One that isn't connected yet can be chosen, and the list says so. The page offers no other, and the server refuses it |
| *Planned by* in *New idea* | A question when several agents can plan, a line when one can, and a plain word when none can. The usual planner is chosen first, else one inside: an outside one waits for somebody to start it. *Your AI* is only the AI of who is signed in |
| Chat | One post per commit in `specs`, without a thread, so `approve` there answers nothing. It has none of the plan's words, and it is said on a new Chat's first pass too |
| A planner that is stopped, or an account that is refused | Not a setup fault, though the Problem says `NeedsInput`: the page and *Decisions* say that nobody can plan it and offer another agent, also before the round has a Task. The page finds it by the operator's sentence about the Agent. A refused account is said with its reason, never as an offer on its way |
| For step 6 | The page tells the states by the Task's reasons `WaitingForAgent`, `RunningOutside`, `DoneNotHead`, `AccountNotInvited`, `ExternalNotAllowed` and those that refuse an account, and *offered too long* by `NeedsYou`. It finds *moved on* and why building waits by the operator's sentences; `ui/src/model/planOutside.test.ts` fails when one changes |
| For step 10 | *How to start it* says "Plan what thopus has for me", and links to *Account settings*, the AIs that act for you |

### 10. Connect (done)

- **What:** the form, the code, the lines per tool, the states, *New code*, *Stop*; *Set up*'s rows.
- **Files:** `ui/src/components/account/DelegatedAgents.tsx` and new ones beside it, `ui/src/components/settings/SetUp.tsx`, `ui/src/model/setup.ts`, `ui/server.mjs`, `ui/test/`.
- **Done when:** no answer of the server and nothing the browser stores holds the code, and the e2e test connects at both widths.
- **Done.** `ui/test/connect.e2e.mjs` does it at 1440 and 390 px: after each act it looks for the code in what the server answered and logged, the address, the browser's stores and the page. `ui/test/settings-connect.test.mjs` has the server's writes. The tests do the operator's part: no real AI was connected from the page yet.

What the step settled, for step 11:

| What | Choice, and why |
| --- | --- |
| Who makes the code | The page, 192 random bits, when the form is sent, and a new one for each try. The server puts it in the Secret and answers with the Secret's name alone, so no answer has it. The name lets the page tell its own code from a later one |
| Where the code is | In the memory of the page that made it. It is gone when the page is left, by the way back too, when somebody else signs in, and when it is used, over, stopped or replaced |
| Showing it | Covered, with *Copy code*, so it needn't be on a screen that is shared. *Show it* is for copying by hand, and for a browser that refuses to copy without `https` |
| The writes | A dry run of the agent, the note on the Project, the Secret, the agent: as for every credential of Settings. What stopped halfway is said. A Secret that no agent names opens nothing, and the operator removes it after a day. The next try makes another |
| Two pages at once | *New code* sends what the page showed: the agent, its account, its code and whether it is stopped. The server refuses it, `409`, when one of them is another by then. A page's `resourceVersion` would not do: the operator writes the status every few seconds |
| *Stop* | It sends `stopped: true` and nothing else, and always goes through: taking access away never waits for a page to be up to date |
| Who may stop it | Its person, in *Account settings*, and who may change the project's agents, in Settings, *Agents*. Connecting it again, a new code and a change stay its person's |
| Its name | `<project>-my-ai-` and five random characters, for the agent and its account. A name stays taken after a stop, also by an AI that is gone from the list, so the page can't know which one is free. Where the operator refuses the account, *New code* proposes another |
| Which Git host | The project's oldest Gitea, where the operator makes the account. A project with GitHub or GitLab alone asks for an account that the person made: no code, and `thopus connect` asks for its token on the machine |
| Other tools | Lines for Claude Code, Codex and the Gemini CLI, from their documentation. *Another one* has the bare command `thopus mcp` |
| *Set up* | One step, *Give thopus an AI*, is done with a key, or with a connected AI that may plan. *Build and review what is planned* is a row under *When you need it*, done with a key only: an app can be planned without it |
| *Register an agent of yours* | Stays for agents that build, write specs or triage. *Change* now has *Plan apps* too, so saving doesn't take it away unseen, and no field for an account that a code made |

### 11. The loop and the docs (done)

- **What:** the whole-loop test; `docs/guides/external-agents.md` starts from the page; `docs/reference/status.md`; the design's *planned* marks go; the line in #361.
- **Files:** `internal/controller/` (a test), `docs/`.
- **Done when:** the test passes, and the evidence is in `docs/screenshots/962-your-ai-plans.txt`.
- **Done.** `internal/controller/problem_outside_loop_test.go` goes from the connection to the context with the client's own
  code, on envtest. The Git host, `git` and the AI are played: no real AI planned an app yet. That is O3, in
  [#361](https://github.com/JairJosafath/thopus/issues/361).

What the step settled:

| What | Choice, and why |
| --- | --- |
| Two guides | [One to plan](../../guides/external-agents.md), which starts from the page, and [one for a crew](../../guides/your-ai-in-a-crew.md). They have other accounts, other set-ups and other readers, and one page would be twice as long as a guide may be |
| Where the states are | In [Conditions and reasons](../../reference/conditions.md#a-plan-by-your-own-ai), which has every other reason. [Feature status](../../reference/status.md) says how far it was tested, and links there |

## Needs the owner

| # | What | My choice, and why |
| --- | --- | --- |
| O1 | **`dist/chart/`, in step 1**: `dist/chart/templates/crd/`, `dist/chart/templates/rbac/manager-role.yaml` and `dist/chart/templates/extras/external-agents-by-a-person.yaml` | **Yes.** They are generated or copied from `config/`, and `make check` fails when they differ. It is one step, so it is asked once |
| O2 | **Access** (reserved by [GOVERNANCE.md](../../../GOVERNANCE.md)): on the built-in Git host the operator makes a restricted account for a person's AI, and that account may write planning repositories | **Yes**, decided: by the orchestrating session, on the owner's delegation of 2026-12-30, for an account made only on that person's own request. The operator makes such accounts for its own agents today, a person must ask for each, and nothing it writes applies without a person |
| O3 | **One real try**, a line in #361: about 45 minutes and the use of a subscription | **Yes, once step 11 is in.** Nothing waits for it |

No step needs `hack/`, `Makefile`, `.github/`, `.claude/`, `internal/agentrunner/`, `internal/modelproxy/` or the fence. A yes to settings-in-the-ui.md's own requests is counted there.

## Done when

- On a fresh install without a key, the steps of [1](#1-the-persons-way) lead to a planned app whose context the explorer shows. The whole-loop test shows it without a model, the line in #361 with one.
- No plan that an outside agent wrote was ever applied without a person's approval of its commit: a test tries each way around it.
- *Set up* says what planning needs, and what building needs.
- An install that connects no AI works as before.

## Not in this plan

- Review or verification from outside, also as advice ([4](#4-review-and-verify-stay-inside)).
- An MCP endpoint in the cluster, which would spare the download. If many people stop at step 2, it is worth an issue.
- Passes, drafted templates and tending rounds outside.
- A thopus that starts or watches the person's AI.
