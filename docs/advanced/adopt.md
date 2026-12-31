# Bring your own repository, by hand

For people who know Kubernetes, at your own risk. Adding a repository that exists has no form in the UI yet. [Bring your own
repository](../guides/adopt.md) says what it changes, and how to work with it once it is there.

## What you need

| You need | Notes |
| --- | --- |
| The organization as [GitProvider `github`](../guides/github.md) | With the agents' GitHub App on this repository |
| A default branch `main` | With CI on each pull request and push |
| [`thopus-session`](../reference/commands/thopus-session.md#thopus-session-adopt) | From your release, or `go run ./cmd/thopus-session` in a clone |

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
  checkContexts: ["test*"]
```

Correct it. The Unit's name must be the repository's name. If your clone's folder is
called differently, run step 1 with `--name`: else thopus makes a new, empty
repository.

The command names the checks as your Git host does: `test*` on GitHub, `ci / test*`
on Gitea. It tells the host by the GitProvider's name, `github` or `gitea`, or else by
a clone's origin on github.com. When it can't tell, it says so under `# Look at this:`
with both forms: run it again with `--host`. It leaves out `checkCommand` when your
`Makefile` has `check`.
**What overrules it:** `checkCommand` and `checkContexts` are only for a part
without a Standard, which brings its own check. Changing them later takes the right to
[change settings](../operate/access.md) ([`after v0.34.1`](../reference/status.md)).

## 2. Say that thopus may work here

```bash
git -C ~/src/invoices add .thopus.yaml
git -C ~/src/invoices commit -m "Let project webshop work here"
git -C ~/src/invoices push origin main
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

Until then, no agent starts. The rule lets only thopus or an administrator merge. A
second one lets only them make tags that begin with `v`. So tell the people who push
to `main`, and check the workflow that tags your releases.

Every feature waits for you now (`require: Person`). [Start with one issue](../guides/adopt.md#3-start-with-one-issue).

## Or let thopus make the model

If you may create a Problem but no Unit or Crew, one Problem does steps 1 and 3:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Problem
metadata: {name: invoices, namespace: webshop}
spec:
  displayName: invoices
  gitProviderRef: {name: github}
  adopt:
    repository: invoices
    checkCommand: cargo test
```

thopus makes the Unit and the Crew, and touches nothing in the repository until somebody commits the file it asks for:

```bash
kubectl -n webshop get problem invoices -o jsonpath='{.status.adoption.identity}'
```

After that, it proposes the checks it sees. [What each condition says](../reference/conditions.md#a-repository-you-have).

## Watch the money

A repository that you brought belongs to no planned app. Limit [the day of its
project](../operate/cost.md#limit-the-day-of-a-whole-project) in the UI, or each attempt (10 dollars is an example):

```bash
kubectl -n webshop patch crew invoices --type merge -p '{"spec":{"taskBudgetUSD":10}}'
```

## Let go over four weeks

In weeks 1 and 2 every feature waits for you. The pace is a suggestion. In week 3,
documentation merges without you. Put this in the Crew in `model.yaml`, and apply it:

```yaml
approval:
  - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
            "docs/agents/", ".claude/", ".mcp.json", "Makefile"]
    require: Person              # what agents are told, and the check, stay yours
  - paths: ["docs/", "*.md"]
    require: None                # CI alone
  - require: Person
```

The first rule that fits a file wins, so without the first one `*.md` would cover
the guides. In week 4 only risky changes wait. Name your own dependency files:

```yaml
approval:
  - paths: ["AGENTS.md", "CLAUDE.md", "*/AGENTS.md", "*/CLAUDE.md",
            "docs/agents/", ".claude/", ".mcp.json", "Makefile"]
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

The rest then merges after CI and the reviewer.
[Approval rules](rules.md#what-a-rule-says).

## Undo it

```bash
kubectl -n webshop delete crew/invoices unit/invoices problem/invoices
```

The repository stays. On GitHub, delete the two rulesets whose names begin with
`thopus:` yourself, and `.thopus.yaml`.

## On the Gitea that comes with thopus

Use `--git-provider gitea`. Apply the model first: thopus
makes an empty repository and the Unit fails with `NothingToAdopt`. Push your
history there as Gitea's admin, with
[the port open](../getting-started/first-app.md#3-the-model-and-the-crew), then retry:

```bash
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
git -C ~/src/invoices push "http://$ADMIN:$PASS@localhost:3000/webshop/invoices.git" HEAD:main
kubectl -n webshop annotate unit invoices factory.thopus.io/retry=$(date +%s) --overwrite
```

A workflow job runs only if its `runs-on` is one of the project's runner labels.
Any other waits and never starts. See the labels:

```bash
kubectl -n webshop get gitprovider gitea -o jsonpath='{.spec.ci}{"\n"}'
```

## When it doesn't work

| Reason | Do |
| --- | --- |
| `IdentityMismatch` | Push `.thopus.yaml` to `main`, then retry: `kubectl -n webshop annotate unit invoices factory.thopus.io/retry=$(date +%s) --overwrite` |
| `NoMatchingCheck` | Put the checks the message lists into `checkContexts`, and apply again |
| `NothingToAdopt` | The repository is empty: push to it, then retry as above. If your repository has another name than the Unit, thopus made this one: delete the Unit and the empty repository, then run step 1 with `--name` |

## Add a Standard later

Set `spec.standardRef` and `frameworkRef`, and remove `checkCommand` and
`checkContexts`: the API refuses them beside a Standard. thopus opens a pull
request that replaces files, such as a `Makefile`. **No agent works until you
merge it.** Or close it, then take the Standard off the Unit and put your checks
back. It takes the right to [change settings](../operate/access.md)
([`after v0.34.1`](../reference/status.md)).
