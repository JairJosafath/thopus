# Troubleshooting

When an agent stops, thopus writes why on the object it stopped at, as a reason such as
`BaseRed` and one sentence. Read that first. If the reason alone doesn't help you, look
it up in [Conditions and reasons](../reference/conditions.md), which has them all.

The examples use the project `webshop` and its Unit `orders-cli` (a Unit is one app or
service); put your own names there. If the quickstart's script stopped, go to [The
quickstart](#the-quickstart).

## Look here first

1. In the UI, *What is stuck* on the page *Health* has one line for each problem, with
   its fix. *Decisions* has what waits for you.

   ![Four things that are stuck, each with its fix: credentials, agents, deploys and CI runners](../guides/images/crop-stuck.webp "What is stuck, on the page Health. Demo data.")

2. With `kubectl`, look at all of a project, and then at the object that is stuck:

   ```bash
   kubectl -n webshop get thopus
   kubectl -n webshop describe problem webshop
   kubectl -n webshop get task NAME \
     -o jsonpath='{range .status.conditions[*]}{.type}: {.reason}: {.message}{"\n"}{end}'
   ```

3. If nothing there explains it, read the operator's log:

   ```bash
   kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=100
   ```

## The most frequent ones

### Nothing happens after you describe an app

The Problem (your app, in your words) stays `NeedsInput`, and its sentence says what for:

```bash
kubectl -n webshop get problem webshop \
  -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}{"\n"}'
```

| It says | What to do |
| --- | --- |
| that Secret `claude-credentials` is missing | [Give the agents a model credential](../install/credentials.md). It goes on within a minute. |
| that the namespace needs a label | The project's namespace was made by hand. Run `kubectl label namespace webshop factory.thopus.io/shared-secrets=true`. |
| a question | The planner asks you. [Answer it](steer.md#answer-a-question) in a prompt. |

If its phase is something else:

- `Failed`: the round of planning ended without a plan, and the condition `Planned` says
  why. Repair that, and add a prompt, which starts a new round.
- `Paused`: somebody paused it. Use **Resume** on its card.

### An issue that nobody takes

Look at its labels, then at the Crew, the agents that work for that Unit:

```bash
kubectl -n webshop describe crew orders-cli
```

| What you see | Why, and what to do |
| --- | --- |
| No label that starts with `status/` | Nobody said that it is ready. Label it `status/ready`. |
| `status/ready`, in a repository with more than one Unit | The Crew can't tell whose it is. Add the label `unit/orders-cli`. |
| `status/needs-human`, and no Task | The Crew sent it back, and says why in a comment. Repair the text, and label it `status/ready` again. |
| `status/proposed` | It waits for a triager or for you. Label it `status/ready` to let the Crew take it. |
| The Crew stays `Waiting` | Its condition `Ready` says for what, such as its Unit. |
| The Crew is `Paused` | Set its `spec.paused` to `false`, or resume its Problem. |

The comment on an issue without a checklist begins:

> This issue has no "Acceptance criteria" section with a checklist ("- [ ] ..."), so a
> reviewer could not tell when it is done.

[Issue labels](../reference/labels.md) has every label, and which issue goes first.

### A Task that doesn't move

A Task is one try at one issue. Read its message first:
`kubectl -n webshop describe task NAME`.

| Reason | Why, and what to do |
| --- | --- |
| `WaitingForSlot` | "Waiting for a free agent slot": as many agents work as the cluster is set to take. It goes on by itself. To run more at once, add a node or raise `agentSandboxes.perNode`; look at `agentSandboxes.max` too. |
| `BaseRed` | "Main's checks failed": no work starts on a red `main`, and only a person mends that. Repair the checks, or revert the change that broke them. |
| `WaitingForApproval` | [Approve the pull request](approvals.md#answer-a-change-that-waits) on the Git host, ask for changes there, or close it to drop the change. The Task's phase is `AwaitingApproval`. |
| `OverBudget` | It reached the Crew's cost cap. Raise the Crew's `taskBudgetUSD`, or delete the Task. |
| `AgentUnavailable` | The model's service refused: a usage limit, an overload, or a credential it doesn't take. The message says when it tries again. See [Agents and models](#agents-and-models). |
| `WaitingForEnvironment` | A test environment that is taken frees by itself. If the project has none, add it or take the `env/` label off the issue. If its budget for today is spent, wait or raise `limits.budgetUSDPerDay`. If its credential is refused, repair its Secret. |

And where the reason is `Running`, but nothing happens:

- **Its sandbox's pod is `Pending`.** No node has room, or its checkpoint volume can't be
  made. `kubectl -n webshop describe pod NAME` says which.
- **It stays in one phase for hours.** Read its agent's log with
  `kubectl -n webshop logs POD`. Or delete the Task, and the Crew starts it again.

### `kubectl apply` says "is invalid"

The cluster refuses an object that can't work, before anything runs. The end of the
answer is the rule that it breaks. For example:

> The Crew "orders-cli" is invalid: spec: Invalid value: publishReleases needs
> tagReleases: only a release the Crew tagged is published

| The answer says | What to do |
| --- | --- |
| `publishReleases needs tagReleases: only a release the Crew tagged is published` | Set `tagReleases: true` in the Crew too. |
| `requests need authors or teams unless mode is Off` | Say in the Problem's `releases[].requests` whose requests count: `authors` or `teams`. |
| `image must be pinned: a tag other than latest, or a digest` | Name a version of the TestEnvironment's image. |
| `a Project must be named after its namespace: want shop, got not-shop` | Give the Project the name of its namespace. |
| `some validation rules were not checked because the object was invalid` | Not the fault itself. Repair the line above it, and apply again. |

`Warning: resource ... is missing the kubectl.kubernetes.io/last-applied-configuration
annotation` is harmless: the chart made that object, and `kubectl` adds what is missing.

### Agents and models

| What you see | Why, and what to do |
| --- | --- |
| Agents get 503, `The model proxy has no credential yet.` | Secret `claude-credentials` in **`thopus-system`** is missing or empty, or its key isn't `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY`. [Check it](../install/credentials.md#see-that-it-worked). A Secret of that name in the project's namespace does nothing. |
| The agent says that it isn't logged in, or the token expired | The credential is there, and Claude refuses it. [Replace it](../install/credentials.md#replace-it). For an Agent with a Secret of its own (`credentialsSecretRef`), replace that one. |
| Agents wait for a usage limit | The plan or the key has used up its limit. The Task goes on when the limit resets. Fewer agents at once make it last longer: lower the `parallel` of the Problem, or of a Crew that you made yourself. |
| Agents can't reach the model, and the network plugin or DNS isn't the usual one | The fence lets out only the DNS that `clusterDNS` names. Set it to yours. |

## The quickstart

The script's last lines say why it stopped, most often after `quickstart:`. Repair that and
run the same command again: it goes on with the cluster it made. To list what the factory
has done so far, run `bash quickstart.sh --status`.

| It says | Why, and what to do |
| --- | --- |
| `needs Docker: install Docker Desktop or Docker Engine` | There is no `docker` command. On Windows, run the script inside WSL. |
| `Docker is installed but not running, or this user may not use it` | `docker info` fails. Start Docker. If `sudo docker info` works, your user has no right to it: follow [Docker's steps for Linux](https://docs.docker.com/engine/install/linux-postinstall/). |
| `could not download` | The machine can't reach that address, or a proxy stops it. Nothing was installed. |
| `has sha256 ..., not the pinned ...` | The file isn't the one that the script expects, and it was removed. Something between you and the site changed it, such as a proxy. Don't work around the check. |
| `can't pull the chart of thopus` | The machine can't reach `ghcr.io`, or `THOPUS_VERSION` names a release that isn't there. Nothing was made yet. |
| Helm's own error, after 15 minutes | The images are still being pulled, or a pod has no room. Look at the pods, as below. |
| `Problem stand-in-demo is Failed` or `is NeedsInput` | The lines above it say why, and so does the app's page. With `--key`, look at [the credential](#agents-and-models) first. |
| `not Planned, after 20 minutes` | Mostly a pod that waits for memory or for an image. Look at the pods, as below. With `--key` a plan takes 10 to 30 minutes: set `THOPUS_WAIT_MINUTES=45`. |
| `no change of Problem stand-in-demo merged after 20 minutes` | The same. If the Task stays `Checking`, a CI job's pod may have no room. |

This shows the pods that don't run, and why:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
kubectl get events -A --field-selector type=Warning --sort-by=.lastTimestamp
```

- **`Insufficient cpu` or `Insufficient memory`:** the cluster is too small. Give Docker
  about 4 CPUs and 8 GiB, in Docker Desktop's settings, or stop other containers.
- **`exec format error` in a pod's log:** the processor isn't `amd64`, which the images need.

**The page doesn't open, or another program answers.** A taken port doesn't stop the
script: only the way to the page fails, and `~/.thopus/ui-forward.log` says so. Choose
another port and run it again:

```bash
THOPUS_UI_PORT=8090 bash quickstart.sh
```

The way to the page also ends when the UI's pod restarts. Running the script again opens
it, on the port you give.

## The rest, by part

### The install

| What you see | Why, and what to do |
| --- | --- |
| `helm install` stops with `namespaces "agent-sandbox-system" not found` | Agent Sandbox isn't installed. Install it first ([step 1](../getting-started.md#1-install-the-factory)). |
| `helm install` or `helm upgrade` times out | Gitea's image is still being pulled, or the seed failed and the CI runners wait for what it makes. `kubectl -n gitea get pods` and `kubectl -n gitea logs -l app.kubernetes.io/name=seed` say which. Fix it, then run `helm upgrade` with the same settings. |
| A pod in `ImagePullBackOff` | `kubectl describe pod` says why. From `ghcr.io`: the node can't reach it, or `--version` names a release that isn't there. From a registry of your own: the pull secret is missing or not named ([Use your own registry](../install/verify.md#use-your-own-registry)). Fix it, then delete the pod. |
| A pod fails with `exec format error` | The node's processor isn't `amd64`, which the published images need. |
| The operator's pod restarts, and its log names the kind `Sandbox` | Agent Sandbox isn't installed, or was removed. |
| Agent Sandbox's controller restarts with `leader election lost` | Its patch is missing. Run the `kubectl patch` of [step 1](../getting-started.md#1-install-the-factory) again. Every `kubectl apply` of `sandbox.yaml` undoes it. |
| A volume stays `Pending` | The cluster has no default StorageClass. Name one in `gitea.persistence.storageClassName` and `checkpointStorageClass`. |
| The `image` runner's pod is refused, with `PodSecurity` in the event | The cluster enforces Pod Security on `gitea`. Set `runners.image.enabled=false` ([A small or a strict cluster](../install/requirements.md#a-small-or-a-strict-cluster)). |
| `install.sh` refuses, naming a Secret | Make that Secret, and run it again ([The install](dedicated.md#the-install)). |

### The UI and signing in

| What you see | Why, and what to do |
| --- | --- |
| The UI doesn't open at `http://localhost:8080` | The port-forward stopped, which it does when the UI's pod restarts. Start it again: `kubectl -n thopus-system port-forward svc/thopus-ui 8080`. |
| `Misdirected Request: this server does not answer for that host` | The name isn't in `ui.ingress.host` or `ui.allowedHosts`. |
| "Sign in to act" | You are signed out. A restart of the UI signs everyone out. |
| Signed in, an action is refused | Your account has no right to it. Check that your group is in `actionGroups`, and that your provider sends the groups ([Providers](../operate/access.md#providers)). |
| Gitea doesn't start after you set up its sign-in | `kubectl -n gitea logs deployment/gitea -c setup` says why. The provider has to answer at the first start ([Sign in to Gitea](../operate/access.md#sign-in-to-gitea-with-the-same-account)). |

### A Unit

| What you see | Why, and what to do |
| --- | --- |
| It doesn't become `Ready` | `kubectl -n webshop describe unit orders-cli`: the message says which template or GitProvider is missing. |
| It is `Failed` | A failed Unit doesn't heal by itself. Fix what the message says and retry: `kubectl -n webshop annotate unit orders-cli factory.thopus.io/retry=$(date +%s) --overwrite`, or **Retry** in the UI when its actions are on. |
| It asks for test environments that the project lacks | Add the TestEnvironments, or take them off its Standard or Framework ([Test environments](../guides/test-environments.md#add-an-environment-of-your-own)). |

### CI and the Git host

| What you see | Why, and what to do |
| --- | --- |
| A CI job waits for a runner | `kubectl -n webshop get pods -l factory.thopus.io/ci-runner` shows the project's runners. If there are none, look at the operator's log. If they are `Pending`, no node has room. A job with `runs-on: image`, which builds a release's image, has **no** runner in a project unless you [register one](../operate/gitea.md#build-container-images): the chart's `image` runner serves the templates only. |
| A check fails with no space left, or was killed for memory | The runner ran short, and not because of the change. Free disk space on the node, or raise the runner's resources (`runners.<label>.resources`). |
| CI can't fetch the repository after you gave Gitea an address | The address isn't public ([Configure the built-in Gitea](../operate/gitea.md#what-you-need)). |
| GitProvider `gitea`'s condition `Events` stays `Registered` after a Task's first push | Gitea's messages don't reach the operator. The factory still works, only slower, because it also asks Gitea regularly. With the chart's Gitea, `kubectl -n gitea get configmap gitea-env -o jsonpath='{.data.GITEA__webhook__ALLOWED_HOST_LIST}'` must print the host of the operator's `--git-events-url`. A Gitea of your own needs `gitEvents.url`, `gitEvents.from` and its own list of allowed hosts ([the chart's README](../../dist/chart/README.md#git-events)). |
| Everything stopped, and Gitea's pod is `Pending` | Its node or its volume is gone ([When a node goes away](../operate/node-loss.md)). |

### Upgrading and uninstalling

| What you see | Why, and what to do |
| --- | --- |
| `install.sh` refuses the version | It lies across an API break, or is older than what is installed ([Upgrade and roll back](../install/upgrade.md)). |
| An Agent's model or image went back after an upgrade | The chart sets it. Change it in your settings file ([What stays yours](../install/upgrade.md#what-happens-to-work-that-is-going-on)). |
| A namespace stays in `Terminating` | The operator was removed before the project ([how to free it](../install/uninstall.md#a-namespace-stays-in-terminating)). |
| `helm install` refuses to import a resource that exists | An earlier install left it, under another release name or namespace. Use the same ones as before. |

## More for one task

These pages keep a table of their own, next to what they set up:

- how agents work: [Crews](../guides/crew.md#when-it-doesnt-work),
  [issues](../guides/write-issues.md#when-it-doesnt-work),
  [checks](checks.md#when-it-doesnt-work),
  [approvals](approvals.md#when-it-doesnt-work),
  [schedules](schedules.md#when-it-doesnt-work) and
  [better results](../guides/better-results.md#when-it-doesnt-work);
- [models and providers](../guides/models.md#when-it-doesnt-work) and
  [test environments](../guides/test-environments.md#when-it-doesnt-work);
- Git hosts: [GitHub](../github.md#when-it-doesnt-work) and
  [GitLab](../guides/gitlab.md#when-it-doesnt-work);
- releases: [publish](../guides/publish-releases.md#when-it-doesnt-work),
  [deploy](deploys.md#when-it-doesnt-work) and [AWS](../guides/aws.md#when-it-doesnt-work);
- chat on [Matrix](../guides/matrix.md#when-it-doesnt-work) and
  [Slack](../chat-slack.md#when-it-isnt-ready);
- requests from [GitHub issues](requests.md#when-it-doesnt-work),
  [Linear](../requests-linear.md#when-requests-cant-be-read) and
  [Jira](../requests-jira.md#when-requests-cant-be-read);
- [alerts from a running app](../alerts.md#when-it-doesnt-work) and
  [the factory's own numbers](../monitoring.md#when-it-doesnt-work);
- [a node that goes away](../operate/node-loss.md#when-it-doesnt-work).

Not here? [Get help](../help/support.md): it says which output to collect first.
