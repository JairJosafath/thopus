# Bring your own repository

thopus can put a crew on a repository you already have. Your CI checks the changes,
and thopus scaffolds and rewrites nothing.

> **Status:** tested against stand-in Git hosts, not on a real cluster with a real repository. [What the levels mean](reference/status.md)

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

Every feature waits for you (`require: Person`). Its first pull request is
an `AGENTS.md`, which every later agent reads. Correct it, then approve it. Label
your issues `status/ready` with [a checklist](guides/write-issues.md).

## Let go over four weeks

| When | `approval` rules | What waits for you |
| --- | --- | --- |
| Week 1 | `require: Person` | Every feature |
| Week 3 | Agents' guides `Person`, then `docs/` and `*.md` `None`, then `Person` | All but documentation |
| Week 4 | Guides, dependencies, `risk/high`, over 400 lines `Person` | Risky changes |

The pace is a suggestion, and the first rule that fits a file wins: put the
guides first, or `*.md` would cover `AGENTS.md`. An agent's separate change
to protected files, such as the CI workflow, merges once the reviewer approves it.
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
history there as Gitea's admin, then retry:

```bash
kubectl -n webshop annotate unit invoices factory.thopus.io/retry=$(date +%s) --overwrite
```

A workflow job runs only if its `runs-on` is one of the project's runner labels.

## When it doesn't work

| Reason | Do |
| --- | --- |
| `IdentityMismatch` | Push `.thopus.yaml` to `main` |
| `NoMatchingCheck` | Put the checks the message lists into `checkContexts`, and apply again |
| `NothingToAdopt` | The repository is empty, or its name isn't the Unit's |

To use a thopus Standard too, set `spec.standardRef` and `frameworkRef`. thopus opens
a pull request with its files, and you merge it.
