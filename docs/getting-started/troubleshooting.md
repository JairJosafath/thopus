# Troubleshooting

Find what you see, and what to do about it. The examples use the project
`webshop` and its Unit `orders-cli`; put your own names there.

## Look here first

The factory says in its own objects what it waits for.

1. In the UI, a Problem's card lists **Needs you**: what only a person can
   decide, with a suggestion.
2. With `kubectl`, look at all of a project, and then at the object that is
   stuck. Its conditions say why, in a sentence:

   ```bash
   kubectl -n webshop get thopus
   kubectl -n webshop describe problem webshop
   kubectl -n webshop get task NAME -o jsonpath='{range .status.conditions[*]}{.type}: {.message}{"\n"}{end}'
   ```

3. If nothing there explains it, read the operator's log:

   ```bash
   kubectl -n thopus-system logs deployment/thopus-controller-manager --tail=100
   ```

## When it doesn't work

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
| The `image` runner's pod is refused, with `PodSecurity` in the event | The cluster enforces Pod Security on `gitea`. Set `runners.image.enabled=false` ([Requirements](../install/requirements.md#the-cluster)). |
| `install.sh` refuses, naming a Secret | Make that Secret, and run it again ([The install](dedicated.md#the-install)). |

### The UI and signing in

| What you see | Why, and what to do |
| --- | --- |
| The UI doesn't open at `http://localhost:8080` | The port-forward stopped, which it does when the UI's pod restarts. Start it again: `kubectl -n thopus-system port-forward svc/thopus-ui 8080`. |
| The UI refuses its host name behind an Ingress | The name isn't in `ui.ingress.host` or `ui.allowedHosts`. |
| "Sign in to act" | You are signed out. A restart of the UI signs everyone out. |
| Signed in, an action is refused | Your account has no right to it. Check that your group is in `actionGroups`, and that your provider sends the groups ([Providers](../operate/access.md#providers)). |
| Gitea doesn't start after you set up its sign-in | `kubectl -n gitea logs deployment/gitea -c setup` says why. The provider has to answer at the first start ([Sign in to Gitea](../operate/access.md#sign-in-to-gitea-with-the-same-account)). |

### A Problem

| What you see | Why, and what to do |
| --- | --- |
| It stays `NeedsInput` | It says what it waits for in one sentence, on its card in the UI or with `kubectl -n webshop get problem webshop -o jsonpath='{.status.conditions[?(@.type=="NeedsInput")].message}'`. Most often Secret `claude-credentials` is missing ([Give the agents a model credential](../install/credentials.md)), or the planner has a question, which you answer in a prompt. It goes on within a minute of the fix. |
| It says that the namespace needs a label | The project's namespace was made by hand. Run `kubectl label namespace webshop factory.thopus.io/shared-secrets=true`. |
| It is `Failed` | Its conditions say what went wrong. Fix it, and add a prompt for a new round. |
| **Needs you** has an entry | Do what it suggests, or say in a prompt what you want. |
| Nothing happens, and it says `Paused` | Someone paused it. Use **Resume** on its card. |

### A Unit

| What you see | Why, and what to do |
| --- | --- |
| It doesn't become `Ready` | `kubectl -n webshop describe unit orders-cli`: the message says which template or GitProvider is missing. |
| It is `Failed` | A failed Unit doesn't heal by itself. Fix what the message says and retry: `kubectl -n webshop annotate unit orders-cli factory.thopus.io/retry=$(date +%s) --overwrite`, or **Retry** in the UI when its actions are on. |
| It asks for test environments that the project lacks | Add the TestEnvironments, or take them off its Standard or Framework ([Test environments](../guides/test-environments.md#add-an-environment-of-your-own)). |

### An issue that nobody takes

| What you see | Why, and what to do |
| --- | --- |
| It has the label `status/needs-human` and there is no Task | The Crew sent it back, and says why in a comment, such as a missing checklist. Fix the text, and label it `status/ready` again. |
| It has the label `status/proposed` | It waits for a triager or for you. Label it `status/ready` to let the Crew take it. |
| The Crew stays `Waiting` | `kubectl -n webshop describe crew orders-cli` says what it waits for, such as its Unit. |
| The Crew is `Paused` | Set its `spec.paused` to `false`, or resume its Problem. |

### A Task that doesn't move

Read its message first: `kubectl -n webshop describe task NAME`.

| What it says | Why, and what to do |
| --- | --- |
| It waits for an agent slot (`WaitingForSlot`) | As many agents work as the cluster is set to take. It goes on by itself. To run more at once, add a node or raise `agentSandboxes.perNode`; look at `agentSandboxes.max` too. |
| It waits for `main` (`BaseRed`) | The checks on the repository's `main` branch fail, and only a person mends that. Fix them, or revert the change that broke them. |
| It waits for your approval (`AwaitingApproval`) | Approve the pull request on the Git host, ask for changes there, or close it to drop the change. |
| It reached the Crew's cost cap (`OverBudget`) | Raise the Crew's `taskBudgetUSD`, or delete the Task. |
| It tries again at a certain time (`AgentUnavailable`) | The model's service refused: a usage limit, an overload, or a credential it doesn't take. See [Agents and models](#agents-and-models). |
| It waits for a test environment | One that is taken frees by itself. If the project has none, add it or take the `env/` label off the issue. If its budget for today is spent, wait or raise `limits.budgetUSDPerDay`. If its credential is refused, fix its Secret. |
| Its sandbox's pod is `Pending` | No node has room, or its checkpoint volume can't be made. `kubectl -n webshop describe pod NAME` says which. |
| It stays in one step for hours | Read its agent's log with `kubectl -n webshop logs POD`. Or delete the Task, and the Crew starts it again. |

### Agents and models

| What you see | Why, and what to do |
| --- | --- |
| Agents get 503, `The model proxy has no credential yet.` | Secret `claude-credentials` in **`thopus-system`** is missing or empty, or its key isn't `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY`. [Check it](../install/credentials.md#see-that-it-worked). A Secret of that name in the project's namespace does nothing. |
| The agent says that it isn't logged in, or the token expired | The credential is there, and Claude refuses it. [Replace it](../install/credentials.md#replace-it). For an Agent with a Secret of its own (`credentialsSecretRef`), replace that one. |
| Agents wait for a usage limit | The plan or the key has used up its limit. The Task goes on when the limit resets. Fewer agents at once make it last longer: lower the Crews' `parallel`. |
| Agents can't reach the model, and the network plugin or DNS isn't the usual one | The fence lets out only the DNS that `clusterDNS` names. Set it to yours. |

### CI and the Git host

| What you see | Why, and what to do |
| --- | --- |
| A CI job waits for a runner | `kubectl -n webshop get pods -l factory.thopus.io/ci-runner` shows the project's runners. If there are none, look at the operator's log. If they are `Pending`, no node has room. A job with `runs-on: image`, which builds a release's image, has **no** runner in a project unless you register one: the chart's `image` runner serves the templates only. |
| A check fails with no space left, or was killed for memory | The runner ran short, and not because of the change. Free disk space on the node, or raise the runner's resources (`runners.<label>.resources`). |
| CI can't fetch the repository after you gave Gitea an address | The address isn't public ([Give Gitea an address](../operate/gitea.md#before-you-start)). |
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

Some pages keep a table of their own next to what they set up:

- [Publish releases to GitHub](deploys.md#publish-releases-to-github);
- [Ship each release to its targets](deploys.md#ship-each-release-to-its-targets);
- [When a node goes away](../operate/node-loss.md);
- [Choose models and providers](../guides/models.md#see-that-it-worked);
- [Test environments](../guides/test-environments.md#see-that-it-worked);
- [GitLab](../guides/gitlab.md#when-it-doesnt-work);
- [Deploy to AWS](../guides/aws.md#see-that-it-worked);
- chat on [Matrix](../guides/matrix.md#see-that-it-worked) and
  [Slack](../chat-slack.md#when-it-isnt-ready);
- requests from [GitHub issues](requests.md#see-how-far-each-got),
  [Linear](../requests-linear.md#when-requests-cant-be-read) and
  [Jira](../requests-jira.md#when-requests-cant-be-read);
- [Alerts from a running app](../alerts.md).

Not here? [Get help](../help/support.md).
