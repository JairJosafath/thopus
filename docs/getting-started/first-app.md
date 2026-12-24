# Your first app: a model, a Crew and a real agent

In [Your first Problem](problems.md) a planner makes everything for you. Here
you make the same objects by hand, to see how they fit together: a small Go
command-line program, and the agents that build it. You file one issue, and
they turn it into a merged pull request.

It takes about 10 minutes of your time, and 10 to 30 minutes for the agents. It
uses real models, so it spends from your Claude or Anthropic account.

## 1. Check the factory

You need a running factory with a model key, from one of these:

- the [Quickstart](quickstart.md) with [a model
  key](quickstart.md#with-a-model-key), on your own machine;
- [Install with Helm](../getting-started.md), both the factory and the agents'
  token, on a cluster you own.

You also need `git`, `jq` and `curl`. After the Quickstart, point your terminal
at the cluster it made:

```bash
export KUBECONFIG=~/.thopus/kubeconfig
export PATH="$PATH:$HOME/.thopus/bin"
```

Check that the project `webshop` and its Agents are there:

```bash
kubectl -n webshop get project,agents
```

You see `webshop`, and among the Agents `implementer` and `reviewer`.

## 2. Get the files

The app's files are in the repository of thopus. If you installed with Helm, you
have a clone already: go to its folder and skip this step. Else clone it at the release you
run, and stay in that folder for the commands below:

```bash
VERSION=0.33.2
git clone --branch "v$VERSION" --depth 1 https://github.com/JairJosafath/thopus
cd thopus
```

## 3. The model and the Crew

The folder [config/samples/first-app/](../../config/samples/first-app/)
describes the app:

| File | What it is |
| --- | --- |
| `project.yaml` | Project `webshop`, named after its namespace |
| `story.yaml` | Problem `webshop-core`, and its Unit `orders-cli`: a Go command-line program |
| `crew.yaml` | Crew `orders-cli`: it takes the Unit's ready issues, Agent `implementer` writes the code and Agent `reviewer` reviews it |

The Unit names its templates: Framework `go-cli` for the program's skeleton,
Standard `go-standard` for the coding rules and checks, and Deployment
`gitea-release` for how it ships. These and the two Agents came with the
release. [The catalog](../concepts/model.md#the-catalog) says what each kind is
for.

Apply the files and wait until the Unit has its repository:

```bash
kubectl apply -k config/samples/first-app
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop get thopus
```

The second command prints `condition met`, and the last lists what the project
has. The Unit also names a place to ship to, `orders-cli-releases`, which
doesn't exist yet, so nothing ships from Gitea for now.

Gitea now holds the repository `webshop/orders-cli`: a Go module, a `Makefile`,
linter settings, guides for agents, CI that runs `make check`, and a workflow
that builds releases. Open a second terminal on the same cluster and leave this
running in it:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

Look at <http://localhost:3000/webshop/orders-cli>. You can read it without
signing in. To sign in, print the admin's name and password:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d; echo
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

The Crew is ready when its phase is `Idle`. By then the repository has the
labels it works with:

```bash
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

## 4. The first issue

A Crew works on open issues that have the label `status/ready` and a checklist
under the heading `## Acceptance criteria`. The reviewer judges each item of
the list.

File one with the commands below, or in Gitea's web page with the same title,
body and label:

```bash
GITEA=http://localhost:3000
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
READY=$(curl -fsS -u "$ADMIN:$PASS" "$GITEA/api/v1/repos/webshop/orders-cli/labels" |
  jq '.[] | select(.name == "status/ready") | .id')
jq -n --argjson ready "$READY" '{
  title: "Total an order",
  labels: [$ready],
  body: "## Goal\n\n`orders-cli total` reads an order from standard input, one line per item as `QUANTITY PRICE` (such as `2 4.50`), and prints the order'"'"'s total with two decimals.\n\n## Acceptance criteria\n\n- [ ] `printf \"2 4.50\\n1 10\\n\" | orders-cli total` prints `19.00` and exits 0.\n- [ ] Empty input prints `0.00`.\n- [ ] A line that is not two numbers prints an error naming its line number to standard error and exits 1.\n- [ ] `orders-cli` without a command prints its usage, which lists `total`, and exits 2.\n- [ ] Table tests cover each case, and `make check` passes.\n"
}' | curl -fsS -u "$ADMIN:$PASS" -H 'Content-Type: application/json' \
  -d @- "$GITEA/api/v1/repos/webshop/orders-cli/issues" | jq '{number, html_url}'
```

It prints the issue's number and address.

## 5. Watch it build

Within a minute the Crew's phase turns `Working` and it starts a Task,
`orders-cli-1`, named after the issue. Then:

1. The implementer writes the code in a sandbox of its own and pushes a branch.
   The operator opens the pull request.
2. CI runs `make check`.
3. The reviewer approves, or asks for changes and the implementer gets another
   round.
4. The operator merges the approved pull request once CI passes, and the issue
   closes.

```bash
kubectl -n webshop get crew,tasks
kubectl -n webshop get task orders-cli-1 -o jsonpath='{range .status.conditions[*]}{.type}={.status} {.reason}: {.message}{"\n"}{end}'
kubectl -n webshop get sandboxes,pods
```

The Task's phase ends as `Merged`. The pull request, its review and its CI run
are on <http://localhost:3000/webshop/orders-cli/pulls>.

If the Task fails, the issue gets the label `status/needs-human` and a comment
that says why. Put `status/ready` on it again to try once more.
[Troubleshooting](troubleshooting.md) has the common causes.

## Start small: let the factory merge only what you are sure of

This Crew merges every change that CI and the reviewer pass. On a repository
that matters, you may want to approve some changes yourself. [Choose what merges
without you](approvals.md) says how, with rules by file, label or size.

## What next

- [Choose what merges without you](approvals.md)
- [Give a Crew work on a timer](schedules.md), such as weekly dependency
  updates.
- [When CI runs the full check](checks.md)
- [Choose models and providers](../guides/models.md): other agents and models. To
  send only some issues to another Agent, by their label, see [Send some issues
  to another Agent](../guides/models.md#send-some-issues-to-another-agent).
- [Releases and deploys](deploys.md)
