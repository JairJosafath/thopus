# Bring your own repository

thopus can put a crew on a repository you already have. Your CI checks the changes,
and thopus scaffolds and rewrites nothing.

> **Status:** tested against fakes, not on a real cluster with a real repository. [What the levels mean](reference/status.md)

![What thopus changes in a repository you have. You add one file, .thopus.yaml, and thopus puts one rule on main. Your code, your CI and your history stay as they are.](drawings/your-house.svg)

## What you need

| You need | Notes |
| --- | --- |
| A factory with a [model credential](install/credentials.md) | Project `webshop` here |
| The organization as [GitProvider `github`](github.md) | With the agents' GitHub App on this repository |
| A default branch `main` | With CI on each pull request and push |
| [`thopus-session`](reference/commands/thopus-session.md#thopus-session-adopt) | From your release, or `go run ./cmd/thopus-session` in a clone |

## 1. Ask what thopus sees

```bash
thopus-session adopt --dir ~/src/invoices --project webshop --problem invoices \
  --git-provider github --write-identity > model.yaml
```

It talks to no cluster. It writes a Problem, a Unit and a Crew to `model.yaml`:

```yaml {filename="model.yaml",hl_lines=["9-11"]}
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata: {name: invoices, namespace: webshop}
spec:
  problemRef: {name: invoices}
  displayName: invoices
  type: service
  gitProviderRef: {name: github}
  adopt: true
  checkCommand: cargo test
  checkContexts: ["ci / test*"]
```

Correct it. **On GitHub write `test*`:** GitHub names a check after its job, and the
command writes Gitea's `workflow / job`. It leaves out `checkCommand` when your
`Makefile` has `check`.
**What overrules it:** `checkCommand` and `checkContexts` are only for a part
without a Standard, which brings its own check.

## 2. Say that thopus may work here

```bash
cd ~/src/invoices
git add .thopus.yaml && git commit -m "Let project webshop work here" && git push origin main
```

## 3. Apply the model

```bash
kubectl apply -f model.yaml
kubectl -n webshop get unit invoices \
  -o jsonpath='{.status.conditions[?(@.type=="Protected")].message}{"\n"}'
```

thopus protects `main` once it finds your checks. This output is an example:

```console
main requires the checks matching test*, which its head reports (test)
```

Until then, no agent starts. The rule lets only thopus or an administrator merge, so
tell the people who push to `main`.

## 4. Start with one issue

Every feature waits for you (`require: Person`). The first pull request is
an `AGENTS.md` for later agents: correct it, approve it. Label
your issues `status/ready` with [a checklist](guides/write-issues.md).

## Watch the money

```bash
kubectl -n webshop patch crew invoices --type merge -p '{"spec":{"taskBudgetUSD":10}}'
kubectl -n webshop patch crew invoices --type merge -p '{"spec":{"paused":true}}'
```

There is no limit until you set `taskBudgetUSD`, in US dollars per task (10 is an
example). `paused` stops new work.

## Let go over four weeks

In weeks 1 and 2 everything waits for you. The pace is a suggestion. In week 3,
documentation merges alone. Put this in the Crew in `model.yaml`, and apply it:

```yaml
approval:
  - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
            "docs/agents/", ".claude/", ".mcp.json"]
    require: Person              # what agents are told stays yours
  - paths: ["docs/", "*.md"]
    require: None                # CI alone
  - require: Person
```

The first rule that fits a file wins, so without the first one `*.md` would cover
the guides. In week 4 only risky changes wait. Name your own dependency files:

```yaml
approval:
  - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
            "docs/agents/", ".claude/", ".mcp.json"]
    require: Person
  - paths: ["Cargo.toml", "Cargo.lock", "migrations/"]
    require: Person
  - labels: ["risk/high"]        # you put it on an issue
    require: Person
  - changedLinesOver: 400
    require: Person
  - paths: ["docs/", "*.md"]
    require: None
```

The rest then merges after CI and the reviewer. So does an agent's separate change
to protected files, such as the CI workflow.
[Approval rules](getting-started/approvals.md#what-a-rule-says).

## Undo it

```bash
kubectl -n webshop delete crew/invoices unit/invoices problem/invoices
```

The repository stays. Delete the `thopus: main` ruleset on GitHub and `.thopus.yaml`
yourself.

## On the Gitea that comes with thopus

Use `--git-provider gitea` and keep `ci / test*`. Apply the model first: thopus
makes an empty repository and the Unit fails with `NothingToAdopt`. Push your
history there as Gitea's admin, with
[the port open](getting-started/first-app.md#3-the-model-and-the-crew), then retry:

```bash
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
git push "http://$ADMIN:$PASS@localhost:3000/webshop/invoices.git" HEAD:main
kubectl -n webshop annotate unit invoices factory.thopus.io/retry=$(date +%s) --overwrite
```

A workflow job runs only if its `runs-on` is one of the project's runner labels.

## When it doesn't work

| Reason | Do |
| --- | --- |
| `IdentityMismatch` | Push `.thopus.yaml` to `main` |
| `NoMatchingCheck` | Put the checks the message lists into `checkContexts`, and apply again |
| `NothingToAdopt` | The repository is empty, or its name isn't the Unit's |

## Add a Standard later

Set `spec.standardRef` and `frameworkRef`, and remove `checkCommand` and
`checkContexts`: the API refuses them beside a Standard. thopus opens a pull
request that replaces files, such as a `Makefile`. **No agent works until you
merge it.** Or close it, then take the Standard off the Unit and put your checks
back.
