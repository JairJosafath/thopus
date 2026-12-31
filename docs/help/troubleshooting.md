# Troubleshooting

Find what went wrong, then go to the section of that name.

![Which section of this page helps, by what goes wrong. While you set thopus up: the quickstart, and the install, upgrading or uninstalling, which has a page of its own. From the app to a change, in the order of the work: nothing happens after you describe an app, a part that isn't ready, checks that fail on v0.33.0 to v0.33.2, an issue that nobody takes, work that doesn't move, an issue that failed. At any time: agents and models, CI and the Git host, the UI and signing in.](../drawings/find-your-trouble.svg "On the site, each box leads to its section.")

When an agent stops, thopus writes a reason and a sentence on its page: read them
first. [Conditions and reasons](../reference/conditions.md) has every reason. The examples
use project `webshop` and part `orders-api`.

## Look here first

*What is stuck*, on the UI's page *Health*, has a line and a fix for each problem.
*Decisions* has what waits for you.

![Four things that are stuck, each with its fix: credentials, agents, deploys and CI runners](../guides/images/crop-stuck.webp "What is stuck, on the page Health. Demo data.")

You know Kubernetes? [The commands](../advanced/troubleshooting.md), and what goes wrong in the cluster, have a page of
their own.

## Nothing happens after you describe an app

The app waits, and its page says what for:

| You see | Why, and what to do |
| --- | --- |
| Secret `claude-credentials` is missing | [Add a model key](../getting-started/set-up.md#add-a-model-key) |
| The namespace needs a label | [Label it](../advanced/troubleshooting.md#an-app-that-waits): it is a project made by hand |
| A question | [Answer it](../guides/steer.md#answer-a-question) in a prompt |
| Phase `Failed` | Planning ended without a plan: condition `Planned` says why. Repair, then add a prompt |
| Phase `Paused` | Press *Resume* on its page |

## Parts fail their checks on v0.33.0 to v0.33.2

TypeScript, Python and AWS parts that share a repository, the default, fail their own
checks. Fixed in the release after v0.33.2. Upgrade. If you can't, [give each part a repository of its
own](../advanced/day-to-day.md#on-v0332-or-older) before the first plan.

## A FastAPI part with no display name fails its checks

Up to v0.34.1, a `python-fastapi` part without `spec.displayName` got an empty title. Its crew waits with
`BaseRed`, and the checks say `A title must be provided for OpenAPI`. Put a title in `app/main.py`, in the
part's folder, and merge that to `main` yourself:

```python
app = FastAPI(title="orders-api", lifespan=lifespan)
```

Setting `displayName` now doesn't repair it: the code is [written
once](../concepts/scaffolding.md#what-is-written-once).

## An issue that nobody takes

The crew's page says what it waits for.

| You see | Why, and what to do |
| --- | --- |
| No `status/` label | Label it `status/ready` |
| `status/ready`, in a shared repository | Add `unit/orders-api` |
| `status/needs-human`, no Task | Its comment says why. Repair the text, label `status/ready` |
| `status/proposed` | It waits for a triager or you. Label it `status/ready` to let the crew take it |
| Comment: `This issue has no "Acceptance criteria" section with a checklist` | Add the checklist, then label it `status/ready` |
| Crew `Waiting` | Its condition `Ready` says for what, such as its part |
| Crew `Paused` | Press *Resume* on the crew or the app |

[Issue labels](../reference/labels.md) says which issue goes first.

## An issue that failed

| You see | Why, and what to do |
| --- | --- |
| Task `Failed`, issue `status/needs-human` | Its rounds ran out, or it broke. Read the comment, then [answer it](../guides/steer.md#answer-a-failed-issue) |
| `Blocked` | The agent says why. Change the issue, then label it `status/ready` |
| `NoCIResult`, `RunnerOutOfSpace`, `RunnerOutOfMemory`, `RunnerLost` | The CI runner's fault: it doesn't count as an attempt. Repair the runner, then label the issue `status/ready` |

## Work that doesn't move

The page of the work has its reason. You find it under *Work in progress*.

| You see | Why, and what to do |
| --- | --- |
| `WaitingForSlot` | All agent slots are taken. It goes on by itself. To run more at once, [the cluster needs more room](../operate/cost.md#change-how-much-runs-at-once) |
| `Interrupted` | Its sandbox went away, such as with its node. It goes on or starts again by itself |
| `BaseRed` | `main`'s checks failed. Repair them, or revert the change |
| `WaitingForApproval` | [Approve, ask changes or close](../guides/approvals.md#answer-a-change-that-waits) the pull request |
| `OverBudget` | The limit for one attempt is reached. [Raise it](../operate/cost.md#limit-the-cost-of-an-attempt), or split the issue |
| `OverDailyBudget` | Wait until 00:00 UTC, or raise the budget in the app's *Settings* |
| `OverProjectDailyBudget` | The same, for [the project's budget](../operate/cost.md#limit-the-day-of-a-whole-project) |
| `ModelNotPriced` | Give the model server [a price](../guides/models.md#give-a-model-a-price), or say that it costs nothing |
| `FenceNotEnforced` | You hold agents until the cluster [enforces the fence](../concepts/fence.md#how-thopus-checks-it). Repair the network plugin |
| `AgentUnavailable` | A usage limit, an overload or a refused credential: see [Agents and models](#agents-and-models) |
| `WaitingForEnvironment` | A taken one frees itself. Missing: add it or drop the `env/` label. Spent: wait until tomorrow. Refused: [repair its key](../advanced/test-environments.md#when-it-doesnt-work) |
| `Running`, pod `Pending` | No node has room, or no volume: [look at the pod](../advanced/troubleshooting.md#work-that-doesnt-move) |
| Hours in one phase | [Read its log](../advanced/troubleshooting.md#work-that-doesnt-move), or label its issue `status/ready` again once the work is deleted |

## Agents and models

| You see | Why, and what to do |
| --- | --- |
| 503 `The model proxy has no credential yet.` | [Add a model key](../getting-started/set-up.md#add-a-model-key) |
| Not logged in, or token expired | **Settings**, **Model keys**, *Replace* |
| Waiting for a usage limit | It resumes at the reset. Build [fewer issues at once](../operate/cost.md#change-how-much-runs-at-once) to make the limit last |

## A part that isn't ready

| You see | Why, and what to do |
| --- | --- |
| Not `Ready` | Its page names the missing template or Git host |
| `Failed` | It doesn't heal by itself. Repair what the page names, then press *Retry the scaffold* there |
| Asks for test environments the project lacks | [Add them](../guides/test-environments.md#add-an-environment-of-your-own), or drop them from its Standard or Framework |

## The UI and signing in

| You see | Why, and what to do |
| --- | --- |
| `http://localhost:8080` doesn't open | `bash quickstart.sh --open` again |
| "Sign in to act" | Sign in again: a UI restart signs all out |
| A link to a repository doesn't open | Only the cluster knows the address. After the quickstart, run `bash quickstart.sh --open git`. Else [give Gitea one](../operate/gitea.md#set-the-address) |
| Signed in, an action is refused | Your account has no right to it: [who may do what](../operate/access.md#who-can-do-what) |

## CI and the Git host

| You see | Why, and what to do |
| --- | --- |
| A job waits for a runner | *Health* says why. Often the cluster has no room. A runner that doesn't start within 30 minutes is replaced |
| A `runs-on: image` job waits | On the built-in Gitea, someone has to [register a runner for it](../operate/gitea.md#build-container-images) |
| A job is out of space | Free disk space on the machine it runs on |
| `RunnerOutOfMemory`: the checks were killed for memory | The job needs more than its runner may use, or the node ran out. [Raise](../install/upgrade.md#change-a-setting) `runners.base.resources.limits.memory` (`2Gi` by default), such as to `4Gi`; for a job that says `runs-on: go`, `runners.go`. The checkout, with the packages it installs, is in memory too and counts |
| `AgentAccountNotOurs`, or an app waits for you over an account in Gitea | [An agent's name is taken](#an-agents-name-is-taken-in-gitea) |

## An agent's name is taken in Gitea

Each part's agents work as an account of their own, such as `webshop-orders-api-agent`. thopus uses
only the accounts it made, which nobody signs in to ([`after v0.34.1`](../reference/status.md)). With
another one of that name, that part's work waits and the rest goes on.

Sign in to Gitea as the admin, and open the account under *Site administration*, *User accounts*:

| The account is | Do |
| --- | --- |
| a person's | give it another username |
| nobody's | delete it |
| an organization | rename it in its own settings, or delete it |

Does a person's account have the agent's email address? Then also give it its own back, clear
*Restricted*, delete its tokens whose name starts with `thopus-agent`, and take it out of the
repository's collaborators.

thopus then makes its own account, within about a minute.

An account such as `webshop-orders-api-1a2b3c4d-agent` is no fault: a part of another project had the
shorter name first.

## A deleted part's agents are still on the Git host

A part's agents lose their access when you delete the part ([`after v0.34.1`](../reference/status.md)). It stays when an
older release deleted the part, or when the Git host didn't answer for ten minutes: then an Event `AgentAccessLeft` names
the account. End it yourself:

| Git host | Do |
| --- | --- |
| Gitea | delete the account, such as `webshop-orders-api-agent`, under *Site administration*, *User accounts* |
| GitLab | in the project, *Settings*, *Access tokens*, revoke those whose name starts with `thopus-agent` |
| GitHub | nothing: the token ends within an hour |

## A release has no files

The run of the version tag passed, and the repository has no release of it. The crew's
condition `PackagesPublished` gives the reason `NoRelease`, and links the run.

A part made by v0.34.0 or v0.34.1 on Gitea does this when it builds no image: Gitea skips
its job `release`. An upgrade mends new parts only. In the repository of each older part, in
`.gitea/workflows/release.yaml`, change the `if:` of the job `release` to:

```yaml
    if: ${{ always() && needs.plan.result == 'success' && (needs.plan.outputs.image == 'false' || needs.image.result == 'success') }}
```

The next version ships its files. For the one without them, move its tag as the part's
`RELEASING.md` says.

Until the release is there, the parts that bundle this one get no issue to bump to it, and the
message above names them. They get it once the release appears.

## The install, upgrading and uninstalling

These go wrong in the cluster: [Look in the cluster](../advanced/troubleshooting.md#the-install) to repair them.

| You see | Why, and what to do |
| --- | --- |
| `install.sh` refuses the version | An API break, or older than installed ([upgrade](../install/update.md)) |
| `install.sh` names a missing Secret | Make it, run again ([production](../getting-started/dedicated.md#the-install)) |

## The quickstart

The script's last lines say why, mostly after `quickstart:`. Repair and run it again: it
goes on. `bash quickstart.sh --status` lists what is done.

| You see | Why, and what to do |
| --- | --- |
| `needs Docker` | Install Docker; on Windows run inside WSL |
| `Docker is installed but not running` | Start it, or give your user [the right](https://docs.docker.com/engine/install/linux-postinstall/) |
| `could not download` | No way to that address. Nothing was installed |
| `has sha256 ..., not the pinned ...` | Something changed the file, such as a proxy. Don't work around it |
| `can't pull the chart of thopus` | No way to `ghcr.io`, or a wrong `THOPUS_VERSION`: the line above says which |
| `docker-credential-desktop.exe ... doesn't run` | Harmless: it pulls without your Docker login. Your WSL can't start Windows programs |
| On WSL, after Docker Desktop restarted: Docker isn't running, or `No such file or directory` | Its link to WSL broke. Run `export DOCKER_HOST=unix:///mnt/wsl/docker-desktop/shared-sockets/guest-services/docker.proxy.sock`, then the script. If `docker` itself is gone, `wsl --shutdown` in Windows, then open WSL again |
| It gives up after 20 minutes | Still pulling: `THOPUS_WAIT_MINUTES=60` waits longer. Or no room: give Docker 4 CPUs and 8 GiB |
| `Problem stand-in-demo is Failed` or `is NeedsInput` | The lines above say why. With `--key`, check [the credential](#agents-and-models) |
| `not Planned, after 20 minutes` | A pod waits for memory or an image. With `--key` a plan takes 10 to 30 minutes: set `THOPUS_WAIT_MINUTES=45` |
| `no change of Problem stand-in-demo merged` | The same. A Task stuck `Checking` may lack room for CI |
| `Insufficient cpu` or `memory` | Give Docker 4 CPUs and 8 GiB |
| `exec format error` | A release before 0.34.1 on an ARM machine: take a later one |
| Page doesn't open, or another program answers | `THOPUS_UI_PORT=8090 bash quickstart.sh`; see `~/.thopus/ui-forward.log`. If it opened before, `bash quickstart.sh --open` |

## More for one task

These pages have a short table of their own, next to what they set up:

| About | Pages |
| --- | --- |
| Agents' work | [issues](../guides/write-issues.md#when-it-doesnt-work), [a running app](../guides/steer.md#when-it-doesnt-work), [an adopted repository](../guides/adopt.md#when-it-doesnt-work), [approvals](../guides/approvals.md#when-it-doesnt-work), [schedules](../guides/schedules.md#when-it-doesnt-work) |
| Configure | [coding rules](../guides/better-results.md#when-it-doesnt-work), [models](../guides/models.md#when-it-doesnt-work), [cost](../operate/cost.md#when-it-doesnt-work), [test environments](../guides/test-environments.md#when-it-doesnt-work), [benchmarks](../guides/benchmarks.md#when-it-doesnt-work), [your own Claude Code](../guides/external-agents.md#when-it-doesnt-work), [templates](../guides/template-authoring.md#when-it-doesnt-work) |
| Connect and ship | [GitHub or GitLab](../guides/github.md#when-it-doesnt-work), [requests](../guides/requests.md#when-it-doesnt-work), [Slack and Matrix](../guides/matrix.md#when-it-doesnt-work), [releases and deploys](../guides/deploys.md#when-it-doesnt-work), [AWS](../guides/aws.md#when-it-doesnt-work), [alerts](../guides/alerts.md#when-it-doesnt-work) |
| Install and operate | [install](../getting-started.md#when-it-doesnt-work), [upgrade](../install/upgrade.md#when-it-doesnt-work), [uninstall](../install/uninstall.md#when-it-doesnt-work), [sign-in](../operate/access.md#when-it-doesnt-work), [the built-in Gitea](../operate/gitea.md#when-it-doesnt-work), [monitoring](../operate/monitoring.md#when-it-doesnt-work), [a restore](../advanced/restore.md#when-it-doesnt-work) |

Not here? [Questions and support](support.md) says which output to collect first.
