# Adopt a repository you already have

You have a repository that works. This page puts a Crew on it: agents take its issues, its
own CI checks their changes, and you approve what merges. thopus scaffolds nothing there and
rewrites nothing. The steps are for a repository on GitHub, which stays where it is. For the
Git host that comes with thopus, read [the difference](#on-the-gitea-that-comes-with-thopus)
first.

> **Status:** each step is tested against stand-in Git hosts, not yet on a real cluster with
> a real repository. [What the levels mean](reference/status.md)

## What you need

- A factory that runs, with a project (`webshop` here) and [a model
  credential](install/credentials.md).
- The repository's organization [connected as the GitProvider `github`](github.md), with the
  agents' GitHub App installed on this repository.
- A repository whose default branch is `main`, with a workflow that checks each pull request
  and each push to `main`. thopus reads from `main` which checks there are.
- A clone of it, and the command
  [`thopus-session`](reference/commands/thopus-session.md#thopus-session-adopt). On Linux it is
  `thopus-session-linux-amd64` or `-arm64` of your
  [release](https://github.com/JairJosafath/thopus/releases). Elsewhere, run
  `go run ./cmd/thopus-session` in a clone of thopus in its place.

## What changes for the repository

- **You add one file,** `.thopus.yaml`, which says that thopus may work there. thopus writes
  nothing to `main` itself.
- **`main` gets a rule.** It requires your checks, and changes go in through pull requests that
  only the operator or an administrator of the repository merges. Tell the people who push to
  `main` today.
- **Agents can't change** the CI workflows, `.thopus.yaml` or `.devcontainer/`.
- **Agents know only what the repository tells them.** So the Crew's first job is an
  `AGENTS.md`, for you to approve.

## 1. Ask what thopus sees

With the clone at `~/src/invoices`:

```bash
thopus-session adopt --dir ~/src/invoices --project webshop --problem invoices \
  --git-provider github --write-identity > model.yaml
```

This talks to no cluster and changes nothing but the clone. It reads the build files at the
root and the workflows, and writes to `model.yaml` a Problem, a Unit that adopts the
repository, and a Crew. For an example repository in Rust the Unit is:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: invoices
  namespace: webshop
spec:
  problemRef:
    name: invoices
  displayName: invoices
  type: service
  gitProviderRef:
    name: github
  adopt: true
  checkCommand: cargo test
  checkContexts:
  - "ci / test*"
```

Read it and correct it:

- `metadata.name` must be the repository's name. It comes from the clone's folder, or from
  `--name`.
- `checkCommand` is what an agent runs to check its change. It is left out when the `Makefile`
  has a target `check`, because `make check` is the default.
- `checkContexts` are the checks that `main` will require. The command writes them as Gitea
  names them, workflow and job. **GitHub names a check after its job only, so write `test*` in
  place of `ci / test*`.**
- `type` is `service` when nothing in the repository says what it is.

What the command could not tell is a comment at the top, `# Look at this:`. It never guesses.

## 2. Say that thopus may work here

`--write-identity` wrote `.thopus.yaml` into the clone. Commit it to `main`, by a pull request
if your repository wants one:

```bash
cd ~/src/invoices
git add .thopus.yaml
git commit -m "Let project webshop work here"
git push origin main
```

## 3. Apply the model

```bash
kubectl apply -f model.yaml
kubectl -n webshop get unit invoices \
  -o jsonpath='{.status.conditions[?(@.type=="Protected")].message}{"\n"}'
```

The operator reads which checks `main` reports now. When it finds yours, it protects `main` with
them and says so, as in this example output:

```console
main requires the checks matching test*, which its head reports (test)
```

Until then it protects nothing and no agent starts, because a check that nothing reports would
block every merge, yours too. The message then lists what `main` does report. Put those names in
`checkContexts`, with `*` for the part that varies, and apply the model again.

## 4. Start with one issue

The Crew in `model.yaml` holds every change for you:

```yaml
approval:
  - require: Person
```

Its first issue is its own: *Write AGENTS.md for this repository, and say what you found*, or
*Check and complete AGENTS.md* when there is one. The pull request has the guide that every later
agent reads, and changes none of your code. Its description lists what the agent found, such as a
test that fails on `main`. It waits for you under *Decisions* in the UI, or approve it on GitHub.

Then [write an issue](guides/write-issues.md) of your own, with the label `status/ready` and a
checklist under *Acceptance criteria*. When the first changes are good,
[let some merge without you](getting-started/approvals.md), documentation first.

## See that it worked

```bash
kubectl -n webshop get unit,crew,tasks
```

The Unit is `Ready`, and the Task for `AGENTS.md` waits at `AwaitingApproval`.

## When it doesn't work

| Reason | What to do |
| --- | --- |
| `IdentityMismatch` | `main` has no `.thopus.yaml` that names this project and Unit. Push it. |
| `NoDefaultBranch` | The repository has no branch `main`. Rename its default branch. |
| `NothingToAdopt` | The operator found an empty repository. Either its name is not the Unit's, and the operator made a new one, or it is on [thopus's own Gitea](#on-the-gitea-that-comes-with-thopus). |
| `NoMatchingCheck` | `main` reports other checks, or none. The message lists them: see [step 3](#3-apply-the-model). |
| `UnitNotProtected`, on the Crew | The same: the Crew waits for the checks. |

After you change something on the Git host, have the Unit look again:

```bash
kubectl -n webshop annotate unit invoices factory.thopus.io/retry=$(date +%s) --overwrite
```

## Undo it

Pause the Crew, or delete it with the Unit and the Problem:

```bash
kubectl -n webshop delete crew/invoices unit/invoices problem/invoices
```

The repository stays, with all its work. The operator doesn't take the rule on `main` away, so
delete it yourself: on GitHub it is the ruleset `thopus: main (rule …)`. Remove `.thopus.yaml`
too.

## On the Gitea that comes with thopus

Give `--git-provider gitea` in step 1, and keep the names `ci / test*` as they are. Two things
differ.

**The repository has to move there.** Apply the model first. The operator makes an empty
repository, and the Unit fails with `NothingToAdopt`. Push your history to it as Gitea's admin,
with [the port open](getting-started/first-app.md#3-the-model-and-the-crew), and then have the
Unit look again, as above:

```bash
ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
git push "http://$ADMIN:$PASS@localhost:3000/webshop/invoices.git" HEAD:main
```

**The workflows have to run there.** Gitea reads `.gitea/workflows/`, or `.github/workflows/` when
that is missing. A job runs only when its `runs-on` is a label that the project's runners have:

```bash
kubectl -n webshop get gitprovider gitea -o jsonpath='{.spec.ci}{"\n"}'
```

A job with `runs-on: ubuntu-latest` waits forever unless a runner has that label. Use one from the
list, or add a pool with yours to the GitProvider's `ci`. One workflow with one job that runs your
check command is enough.

## Name a Standard when you want one

A Standard is thopus's rules for a kind of repository: a guide for agents, a `make check` and the
CI that runs it. You don't need one. To take one, change the Unit:

1. Set `spec.standardRef`, and `spec.frameworkRef` to a Framework that the Standard lists
   (`kubectl -n webshop get standards -o yaml`). Nothing is scaffolded from the Framework.
2. Remove `checkCommand` and `checkContexts`. The API refuses them next to a Standard, which
   brings its own check.

The operator opens one pull request, *Bring in the Standard*, with the files that `main` lacks or
has differently. The condition `StandardUpdated` has its address. **Until you merge it, no agent
works on the repository.**

- **Read it like any change.** It replaces files that were there, such as a `Makefile`. Push to its
  branch what you must keep. A file marked `(protected)` has to stay as the Standard has it. Any
  other file that you change there is yours from then on.
- **Merge it yourself.** The operator never does. If `main` has the rule of step 3, that takes an
  administrator of the repository.
- **Or close it** to stay without those files. To let agents work again, take the Standard off the
  Unit and put your checks back.
- **Or name another Standard.** The operator closes this pull request and opens the other one's, once
  that Standard exists and fits.

| `StandardUpdated` says | What to do |
| --- | --- |
| `PullRequestOpen` | Read and merge the pull request. |
| `UnsupportedFramework` | The Standard doesn't fit the Unit's Framework, or the Unit names none. |
| `StandardFilesDiffer` | A protected file on `main` is not as the Standard has it. The message names it; correct it on `main`. |
| `UpdateClosed` | The pull request was closed. The message lists the files that are missing. |
| `NotFound` | The project has no Standard with that name. |

After the merge, [newer versions of the Standard](concepts/scaffolding.md#standards-keep-following)
arrive as ordinary updates.

## Next steps

- [Your first month on your own code](guides/recipe-first-month.md): this page and what comes
  after it, week by week.
- [Get better results](guides/better-results.md): what to put in `AGENTS.md`, and in an issue.
- [Require your approval](getting-started/approvals.md), once you trust the first changes.
- [What an agent can and can't do](concepts/fence.md), to show whoever owns the repository.
