# Build an app by hand

You write the objects yourself that a planner writes in [Build your first
app](problems.md): one app, its Crew of agents, and one issue. The agents turn
the issue into a merged pull request. At the end you have read what they wrote
and what their reviewer said of it, and you have run `orders-cli`, a small Go
program that totals an order.

## What you need

- **A running factory with a model key:** the [Quickstart](quickstart.md) with [a
  model key](quickstart.md#with-a-model-key) on your own machine, or [Install
  with Helm](../getting-started.md) with the agents' token.
- **Tools:** `git`, and for the last step Go 1.27 or Docker. To file the issue
  from a terminal also `jq` and `curl`.
- **Time:** about 10 minutes of yours, and 10 to 30 for the agents.
- **Money:** real models do the work, so it spends from your Claude or Anthropic
  account.

## 1. Check the factory

After the Quickstart, point your terminal at the cluster it made:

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
have a clone already: go to its folder and skip this step. Else clone it at the
release you run, and stay in that folder:

```bash
VERSION=0.33.2
git clone --branch "v$VERSION" --depth 1 https://github.com/JairJosafath/thopus
cd thopus
```

## 3. The model and the Crew

The folder [config/samples/first-app/](../../config/samples/first-app/)
describes the app:

| File | What it holds |
| --- | --- |
| `project.yaml` | Project `webshop`, named after its namespace |
| `story.yaml` | Problem `webshop-core` (what the software is for), and in it Unit `orders-cli` (one app or service), a Go command-line program |
| `crew.yaml` | Crew `orders-cli`: it takes the Unit's ready issues, Agent `implementer` writes the code and Agent `reviewer` judges it |

The Unit names its templates: Framework `go-cli` for the program's skeleton,
Standard `go-standard` for the coding rules and checks, and Deployment
`gitea-release` for how it ships. These and the two Agents came with the
release. [The catalog](../concepts/model.md#the-catalog) says what each kind is
for.

Apply the files and wait until the Unit has its repository:

```bash
kubectl apply -k config/samples/first-app
kubectl -n webshop wait unit/orders-cli --for=jsonpath='{.status.phase}'=Ready --timeout=5m
kubectl -n webshop wait crew/orders-cli --for=jsonpath='{.status.phase}'=Idle --timeout=5m
```

Each `wait` prints `condition met`. `Idle` means that the Crew is ready and has
no work. The Unit also names a place to ship to, `orders-cli-releases`, which
doesn't exist yet, so nothing leaves Gitea for now.

Gitea now holds the repository `webshop/orders-cli`: a Go module, a `Makefile`,
linter settings, guides for agents, CI that runs `make check`, and a workflow
that builds releases. Open a second terminal on the same cluster, after the
Quickstart with the two `export` lines of step 1, and leave this running in it:

```bash
kubectl -n gitea port-forward service/gitea 3000:3000
```

Look at <http://localhost:3000/webshop/orders-cli>. You can read it without
signing in. To file the issue you sign in as Gitea's admin. This prints the name,
`c4admin` unless you changed it, and the password:

```bash
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d; echo
kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

## 4. The first issue

A Crew works on open issues that have the label `status/ready` and a checklist
under the heading `## Acceptance criteria`. The reviewer judges each item of the
list.

In Gitea, open *Issues* and then *New Issue* in the repository. Give it the title
**Total an order**, the label **`status/ready`**, and this text in place of what
is there:

```markdown {filename="issue.md"}
## Goal

`orders-cli total` reads an order from standard input, one line per item as `QUANTITY PRICE` (such as `2 4.50`), and prints the order's total with two decimals.

## Acceptance criteria

- [ ] `printf "2 4.50\n1 10\n" | orders-cli total` prints `19.00` and exits 0.
- [ ] Empty input prints `0.00`.
- [ ] A line that is not two numbers prints an error naming its line number to standard error and exits 1.
- [ ] `orders-cli` without a command prints its usage, which lists `total`, and exits 2.
- [ ] Table tests cover each case, and `make check` passes.
```

Or do it from the terminal. Save the text as `issue.md`, and run:

```bash
GITEA=http://localhost:3000
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
READY=$(curl -fsS -u "$ADMIN:$PASS" "$GITEA/api/v1/repos/webshop/orders-cli/labels" |
  jq '.[] | select(.name == "status/ready") | .id')
jq -n --argjson ready "$READY" --rawfile body issue.md \
  '{title: "Total an order", labels: [$ready], body: $body}' |
  curl -fsS -u "$ADMIN:$PASS" -H 'Content-Type: application/json' \
    -d @- "$GITEA/api/v1/repos/webshop/orders-cli/issues" | jq '{number, html_url}'
```

It prints the issue's number and address.

## 5. Watch it build

Within a minute the Crew's phase turns `Working` and it starts a **Task**, the
work on one issue. It is named after the issue, `orders-cli-1`:

```bash
kubectl -n webshop get crew,tasks
kubectl -n webshop wait task/orders-cli-1 --for=jsonpath='{.status.phase}'=Merged --timeout=45m
```

While you wait, this happens:

1. The implementer writes the code in a sandbox of its own and pushes a branch.
   The operator opens the pull request.
2. CI runs `make check`.
3. The reviewer approves, or asks for changes and the implementer gets another
   round.
4. The operator merges the approved pull request once CI passes, and the issue
   closes.

If the phase becomes `Failed`, stop the `wait` with Ctrl+C. The issue then has the
label `status/needs-human` and a comment that says why. Put `status/ready` on it
again to try once more. That Task is called `orders-cli-1-2`.
[Troubleshooting](troubleshooting.md#a-task-that-doesnt-move) has the common causes.

## 6. Read the pull request

Open <http://localhost:3000/webshop/orders-cli/pulls?state=closed> and the pull
request in it. This one came from the same issue, in a real run of thopus 0.3.0:

![Pull request 2 of orders-cli in Gitea, "Total an order", merged, with the implementer's summary and its five acceptance criteria](../images/real-pull-request.webp "The implementer lists each criterion with the tests that show it. A real run, thopus 0.3.0.")

Yours has other words and other code: a model wrote it. Look for three things:

- **The summary.** The implementer says for each criterion whether it is met and
  which test shows it. It also names what the issue left open. In that run it
  chose to skip blank lines.
- **The files changed.** In that run, 232 lines added and 19 removed in 5 files.
- **The review:**

![The reviewer's approval, which finds each of the five criteria met and lists remarks that don't block](../images/real-review.webp "Another agent judged each criterion. A real run, thopus 0.3.0.")

The review stands under `c4admin`, the operator's own account, which posts it for
the reviewer. The remarks at the end became three new issues, such as *Report the
line number for overlong order lines*. They have the label `status/proposed`.
Nobody builds them unless you change it to `status/ready`.

## 7. Run it

Clone the repository, outside the folder of thopus, and try the first criterion:

```bash
cd ..
git clone http://localhost:3000/webshop/orders-cli
cd orders-cli
printf '2 4.50\n1 10\n' | go run . total
```

It prints what the issue asked for:

```text
19.00
```

Without Go, let Docker run the last line:

```bash
printf '2 4.50\n1 10\n' | docker run --rm -i -v "$PWD":/src -w /src golang:1.27 go run . total
```

## Clean up

Deleting the Problem removes its Unit, its Crew and the Tasks from the cluster.
The repository stays in Gitea:

```bash
kubectl -n webshop delete problem webshop-core
```

If you also applied [the webshop](webshop.md), its Units belong to `webshop-core`
too. Then delete only this one, with `kubectl -n webshop delete unit orders-cli`.

## Next steps

- [Write a good issue](../guides/write-issues.md): file your own, and get what you
  meant.
- [Require your approval](approvals.md): this Crew merged without asking you. Say
  which changes should wait.
- [Schedule recurring work](schedules.md): have the Crew update its dependencies
  every week.
- [Release an app](releases.md): turn what merged into a version to download.
