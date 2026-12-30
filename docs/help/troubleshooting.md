# Troubleshooting

Find what went wrong, then go to the section of that name.

![Which section of this page helps, by what goes wrong. While you set thopus up: the quickstart, the install, or upgrading and uninstalling. From the app to a change, in the order of the work: nothing happens after you describe an app, a Unit, checks that fail on v0.33.0 to v0.33.2, an issue that nobody takes, a Task that doesn't move, an issue that failed. At any time: agents and models, CI and the Git host, the UI and signing in, and kubectl apply that says "is invalid".](../drawings/find-your-trouble.svg "On the site, each box leads to its section.")

When an agent stops, thopus writes a reason and a sentence on the object: read them
first. [Conditions and reasons](../reference/conditions.md) has every reason. The examples
use project `webshop` and part `orders-api`.

## Look here first

*What is stuck*, on the UI's page *Health*, has a line and a fix for each problem.
*Decisions* has what waits for you.

![Four things that are stuck, each with its fix: credentials, agents, deploys and CI runners](../guides/images/crop-stuck.webp "What is stuck, on the page Health. Demo data.")

```bash
kubectl -n webshop get thopus
kubectl -n webshop describe problem webshop
kubectl -n webshop describe task NAME
kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=100
```

## Nothing happens after you describe an app

The app stays `NeedsInput`, and its sentence says what for:

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

| You see | Why, and what to do |
| --- | --- |
| Secret `claude-credentials` is missing | [Give the agents a model credential](../getting-started.md#2-the-agents-token) |
| The namespace needs a label | `kubectl label namespace webshop factory.thopus.io/shared-secrets=true` |
| A question | [Answer it](../guides/steer.md#answer-a-question) in a prompt |
| Phase `Failed` | Planning ended without a plan: condition `Planned` says why. Repair, then add a prompt |
| Phase `Paused` | Use **Resume** on its card |

## Parts fail their checks on v0.33.0 to v0.33.2

TypeScript, Python and AWS parts that share a repository, the default, fail their own
checks. Fixed in the release after v0.33.2. **Before the first plan**, give each part a
repository of its own:

```bash
kubectl -n webshop patch project webshop --type merge -p '{"spec":{"layout":"multirepo"}}'
```

It moves no part that exists.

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

`kubectl -n webshop describe crew orders-api` shows its crew.

| You see | Why, and what to do |
| --- | --- |
| No `status/` label | Label it `status/ready` |
| `status/ready`, in a shared repository | Add `unit/orders-api` |
| `status/needs-human`, no Task | Its comment says why. Repair the text, label `status/ready` |
| `status/proposed` | It waits for a triager or you. Label it `status/ready` to let the crew take it |
| Comment: `This issue has no "Acceptance criteria" section with a checklist` | Add the checklist, then label it `status/ready` |
| Crew `Waiting` | Its condition `Ready` says for what, such as its part |
| Crew `Paused` | Set `spec.paused` to `false`, or resume the app |

[Issue labels](../reference/labels.md) says which issue goes first.

## An issue that failed

| You see | Why, and what to do |
| --- | --- |
| Task `Failed`, issue `status/needs-human` | Its rounds ran out, or it broke. Read the comment, then [answer it](../guides/steer.md#answer-a-failed-issue) |
| `Blocked` | The agent says why. Change the issue, then label it `status/ready` |
| `NoCIResult`, `RunnerOutOfSpace`, `RunnerOutOfMemory`, `RunnerLost` | The CI runner's fault: it doesn't count as an attempt. Repair the runner, then label the issue `status/ready` |

## A Task that doesn't move

`kubectl -n webshop describe task NAME` has its reason.

| You see | Why, and what to do |
| --- | --- |
| `WaitingForSlot` | All agent slots are taken. It goes on by itself. To run more at once, add a node or raise `agentSandboxes.perNode`; look at `agentSandboxes.max` too |
| `Interrupted` | Its sandbox went away, such as with its node. It goes on or starts again by itself |
| `BaseRed` | `main`'s checks failed. Repair them, or revert the change |
| `WaitingForApproval` | [Approve, ask changes or close](../guides/approvals.md#answer-a-change-that-waits) the pull request |
| `OverBudget` | Raise the crew's `taskBudgetUSD`, or delete the Task |
| `OverDailyBudget` | Wait until 00:00 UTC, or raise the app's `dailyBudgetUSD` |
| `OverProjectDailyBudget` | The same, for [the project's](../operate/cost.md#limit-the-day-of-a-whole-project) `dailyBudgetUSD` |
| `FenceNotEnforced` | You hold agents until the cluster [enforces the fence](../concepts/fence.md#how-thopus-checks-it). Repair the network plugin |
| `AgentUnavailable` | A usage limit, an overload or a refused credential: see [Agents and models](#agents-and-models) |
| `WaitingForEnvironment` | A taken one frees itself. Missing: add it or drop the `env/` label. Spent: wait, or raise `limits.budgetUSDPerDay`. Refused: repair its Secret |
| `Running`, pod `Pending` | No node has room, or no checkpoint volume: `kubectl -n webshop describe pod NAME` |
| Hours in one phase | `kubectl -n webshop logs POD`, or delete the Task and label its issue `status/ready` again |

## `kubectl apply` says "is invalid"

The end of the answer is the rule the object breaks.

| The answer says | What to do |
| --- | --- |
| `publishReleases needs tagReleases` | Set `tagReleases: true` |
| `prompts are append-only` | A merge patch replaces the list: [add your prompt at its end](../guides/steer.md#ask-for-a-change) |
| `requests need authors or teams unless mode is Off` | Set `authors` or `teams` in `releases[].requests` |
| `image must be pinned: a tag other than latest, or a digest` | Name a version of the TestEnvironment's image |
| `a Project must be named after its namespace` | Give the Project its namespace's name |
| `some validation rules were not checked` | Repair the line above, apply again |
| `Warning: ... missing the kubectl.kubernetes.io/last-applied-configuration annotation` | Harmless |

## Agents and models

| You see | Why, and what to do |
| --- | --- |
| 503 `The model proxy has no credential yet.` | [Secret `claude-credentials`](../getting-started.md#2-the-agents-token) in **`thopus-system`**, with key `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY`. One in the project's namespace does nothing |
| Not logged in, or token expired | [Replace the credential](../getting-started.md#replace-or-remove-it), or the Agent's `credentialsSecretRef` Secret |
| Waiting for a usage limit | It resumes at the reset. Lower `parallel` to make the limit last |
| Model unreachable with unusual DNS | Set `clusterDNS` to yours |

## A Unit

| You see | Why, and what to do |
| --- | --- |
| Not `Ready` | `kubectl -n webshop describe unit orders-api` names the missing template or GitProvider |
| `Failed` | It doesn't heal. Fix, then retry below, or **Retry** in the UI |
| Asks for test environments the project lacks | [Add them](../guides/test-environments.md#add-an-environment-of-your-own), or drop them from its Standard or Framework |

```bash
kubectl -n webshop annotate unit orders-api factory.thopus.io/retry=$(date +%s) --overwrite
```

## The install

| You see | Why, and what to do |
| --- | --- |
| `namespaces "agent-sandbox-system" not found` | [Install Agent Sandbox first](../getting-started.md#1-install-the-factory) |
| `helm install` or `upgrade` times out | Image pull, or the seed failed: `kubectl -n gitea get pods`, `kubectl -n gitea logs -l app.kubernetes.io/name=seed`. Fix, `helm upgrade` |
| `ImagePullBackOff` | `kubectl describe pod`: no way to `ghcr.io`, a wrong `--version`, or a [pull secret](../getting-started/dedicated.md#use-your-own-registry). Delete the pod |
| `exec format error` | A release before 0.34.1 on an `arm64` node: its images are for `amd64` only |
| Operator restarts, naming kind `Sandbox` | Agent Sandbox is missing |
| Agent Sandbox restarts: `leader election lost` | Re-run the `kubectl patch` of [step 1](../getting-started.md#1-install-the-factory); each `apply` undoes it |
| Volume `Pending` | Set `gitea.persistence.storageClassName` and `checkpointStorageClass` |
| `image` runner refused, `PodSecurity` | Set `runners.image.enabled=false` ([strict cluster](../install/requirements.md#a-small-or-a-strict-cluster)) |
| `install.sh` names a missing Secret | Make it, run again ([production](../getting-started/dedicated.md#the-install)) |

## The UI and signing in

| You see | Why, and what to do |
| --- | --- |
| `http://localhost:8080` doesn't open | `kubectl -n thopus-system port-forward svc/thopus-ui 8080` again |
| `Misdirected Request: this server does not answer for that host` | Add the name to `ui.ingress.host` or `ui.allowedHosts` |
| "Sign in to act" | Sign in again: a UI restart signs all out |
| A link to a repository doesn't open | Only the cluster knows the address: [give Gitea one](../operate/gitea.md#set-the-address), or read it through a port-forward |
| A devcontainer doesn't show as a Session | It couldn't download `thopus-session`: a port-forward's `localhost` is out of its reach. Set [`sessionBinaryURL`](../../dist/chart/values.yaml#sessionbinaryurl) |
| Signed in, an action is refused | Your account has no right to it. Check that your group is in `actionGroups`, and that your [provider sends the groups](../operate/access.md#providers) |
| Gitea doesn't start after sign-in setup | `kubectl -n gitea logs deployment/gitea -c setup`. The [provider must answer](../operate/access.md#sign-in-to-gitea-with-the-same-account) |

## CI and the Git host

| You see | Why, and what to do |
| --- | --- |
| A job waits for a runner | `kubectl -n webshop get pods -l factory.thopus.io/ci-runner`. None: see the operator's log. `Pending`: no room |
| A `runs-on: image` job waits | Projects have none: [register one](../operate/gitea.md#build-container-images) |
| A job is out of space | Free node disk |
| `RunnerOutOfMemory`: the checks were killed for memory | The job needs more than its runner may use, or the node ran out. [Raise](../install/upgrade.md#change-a-setting) `runners.base.resources.limits.memory`, such as to `2Gi`; for a job that says `runs-on: go`, `runners.go`. The checkout, with the packages it installs, is in memory too and counts |
| CI can't fetch after giving Gitea an address | It isn't public ([what you need](../operate/gitea.md#what-you-need)) |
| An app's pod can't pull its image from Gitea | The DeployTarget lacks [`imageRegistry`](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry), or the node doesn't trust the address |
| GitProvider `Events` stays `Registered` after a push | Messages don't arrive; polling still works. `kubectl -n gitea get configmap gitea-env -o jsonpath='{.data.GITEA__webhook__ALLOWED_HOST_LIST}'` must print the host of the operator's `--git-events-url`. Own Gitea: [`gitEvents.url` and `gitEvents.from`](../../dist/chart/README.md#git-events) |
| `AgentAccountNotOurs`, or an app that `NeedsInput` over an account in Gitea | [An agent's name is taken](#an-agents-name-is-taken-in-gitea) |
| Gitea's pod `Pending`, all stopped | [Its node or volume is gone](../getting-started/operations.md#when-a-node-goes-away) |
| Gitea's pod `ContainerCreating`, `Multi-Attach error` | The volume still hangs on the old node. Wait some minutes; if the node is gone for good, `kubectl delete node NODE` |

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

## Upgrading and uninstalling

| You see | Why, and what to do |
| --- | --- |
| `install.sh` refuses the version | An API break, or older than installed ([upgrade](../install/upgrade.md)) |
| An Agent's model or image went back | The chart sets it: [change your settings](../install/upgrade.md#what-happens-to-work-that-is-going-on) |
| Namespace stuck `Terminating` | The operator went first: [free it](../install/uninstall.md#a-namespace-stays-in-terminating) |
| `helm install` won't import an existing resource | Use the earlier release name and namespace |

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
| Helm errors after 20 minutes | Still pulling: `THOPUS_WAIT_MINUTES=60` waits longer. Or no room: the commands below |
| `Problem stand-in-demo is Failed` or `is NeedsInput` | The lines above say why. With `--key`, check [the credential](#agents-and-models) |
| `not Planned, after 20 minutes` | A pod waits for memory or an image. With `--key` a plan takes 10 to 30 minutes: set `THOPUS_WAIT_MINUTES=45` |
| `no change of Problem stand-in-demo merged` | The same. A Task stuck `Checking` may lack room for CI |
| `Insufficient cpu` or `memory` | Give Docker 4 CPUs and 8 GiB |
| `exec format error` | A release before 0.34.1 on an ARM machine: take a later one |
| Page doesn't open, or another program answers | `THOPUS_UI_PORT=8090 bash quickstart.sh`; see `~/.thopus/ui-forward.log`. A restart of the UI's pod ends it too: run `kubectl -n thopus-system port-forward svc/thopus-ui 8080` (the script would also reset settings that you changed with Helm) |

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
kubectl get events -A --field-selector type=Warning --sort-by=.lastTimestamp
```

## More for one task

These pages have a short table of their own, next to what they set up:

| About | Pages |
| --- | --- |
| Agents' work | [issues](../guides/write-issues.md#when-it-doesnt-work), [a running app](../guides/steer.md#when-it-doesnt-work), [an adopted repository](../guides/adopt.md#when-it-doesnt-work), [approvals](../guides/approvals.md#when-it-doesnt-work), [schedules](../guides/schedules.md#when-it-doesnt-work) |
| Configure | [coding rules](../guides/better-results.md#when-it-doesnt-work), [models](../guides/models.md#when-it-doesnt-work), [cost](../operate/cost.md#when-it-doesnt-work), [test environments](../guides/test-environments.md#when-it-doesnt-work), [benchmarks](../guides/benchmarks.md#when-it-doesnt-work), [your own Claude Code](../guides/external-agents.md#when-it-doesnt-work), [templates](../guides/template-authoring.md#when-it-doesnt-work) |
| Connect and ship | [GitHub or GitLab](../guides/github.md#when-it-doesnt-work), [requests](../guides/requests.md#when-it-doesnt-work), [Slack and Matrix](../guides/matrix.md#when-it-doesnt-work), [releases and deploys](../guides/deploys.md#when-it-doesnt-work), [AWS](../guides/aws.md#when-it-doesnt-work), [alerts](../guides/alerts.md#when-it-doesnt-work) |
| Install and operate | [install](../getting-started.md#when-it-doesnt-work), [upgrade](../install/upgrade.md#when-it-doesnt-work), [uninstall](../install/uninstall.md#when-it-doesnt-work), [sign-in](../operate/access.md#when-it-doesnt-work), [the built-in Gitea](../operate/gitea.md#when-it-doesnt-work), [monitoring](../operate/monitoring.md#when-it-doesnt-work), [backups](../operate/backup.md#when-it-doesnt-work) |

Not here? [Questions and support](support.md) says which output to collect first.
