# What only a maintainer runs

The checks and tools that take a Kind cluster, a GitHub organization or the project's own accounts. A
contributor needs none of them: [Tests](testenv.md) has what every change runs.

| To | Go to |
| --- | --- |
| run the factory in Kind | [The Kind cluster](#the-kind-cluster) |
| test the GitHub adapter against GitHub | [A real GitHub organization](#a-real-github-organization) |
| pick, claim and merge an issue with the scripts | [GitHub issues by hand](#github-issues-by-hand) |
| cut or check a release | [Releases](releases.md) |

## The Kind cluster

It exists only when a person asks to run tests in it. Agents never create, lease or deploy to one, and
never run `make e2e`. It is one of the dedicated clusters of the device's pool (`thopus`, `thopus-2`, ...;
`make cluster`), never a real cluster. Every make target works on `KIND_CLUSTER`, by default the pool
cluster this checkout leased, else `thopus`; kubectl calls name it with `--context kind-<name>`.

```bash
# 1. Regenerate manifests
make manifests generate

# 2. Build, load into Kind, deploy
make deploy            # builds thopus/operator:dev-<checkout>, kind-loads it as :dev, applies config/default, restarts

# 3. Try it (kubectl names the cluster: kind-thopus, or the one you leased)
make sample            # the webshop story
kubectl --context kind-thopus get thopus -n webshop

# 4. Debug
kubectl --context kind-thopus logs -n thopus-system deployment/thopus-controller-manager -c manager -f
make gitea-forward     # then open http://localhost:3000
```

The webshop's Units deploy to the Argo CD of `make argocd`, in the same
cluster. The nodes pull their images from the Gitea in the cluster, which a node
can't resolve by its Service name, so `make cluster` maps it for containerd
(`hack/kind.sh registry-hosts`) to the Service's fixed ClusterIP, over plain
HTTP. The organization is public, so the pull and the clone need no credential.
That is the test cluster's shortcut: elsewhere the nodes pull from Gitea's
address ([Deploy to this cluster from Gitea's
registry](../operate/gitea.md#deploy-to-this-cluster-from-giteas-registry)).

The Kind test environment installs with kustomize. Devices install the Helm
chart in `dist/chart/` instead ([its README](../../dist/chart/README.md)).
After a change under `config/` or `api/`, `make chart` regenerates it from the kustomize
output (`make manifests` alone keeps its CRDs and manager role in step) and `make
helm-lint` checks it, offline, in `make validate-yaml` and so in `make check`. `make chart` keeps `templates/manager/manager.yaml`, which the plugin would
regenerate without the `/tmp` mount, `POD_NAMESPACE` and the shared Secrets; it
writes what the plugin would change to `bin/chart/manager.plugin.diff`, outside the
`bin/yaml/` that `make validate-yaml` parses, to port by hand,
and `hack/chart-manager.sh` fails `make validate-yaml` when the render lacks them; the *Test Chart* workflow, weekly and by hand, installs it into a
fresh Kind cluster on GitHub. Don't `helm install` it into the shared
`thopus` cluster: `make deploy` owns the CRDs there.

### Sharing the clusters between checkouts

A human who runs Kind leases a cluster of the device's pool around the steps
that touch it (`THOPUS_HUMAN_CLUSTER=1 hack/lib/github.sh cluster acquire`, then
`cluster release`); agents never do. The pool and its leases are in
[devices.md](devices.md#sharing-the-kind-clusters-between-checkouts).

## A real GitHub organization

The GitHub adapter passes the six contract suites (GitHost, Issues, CI,
AgentAccess, Registry and Events) against the fake GitHub
(`internal/adapters/github/githubtest`) in `make test`. `make test-github`
runs the same suites against GitHub itself (#82 built it; the run is #362), so what the fake encodes is
checked against GitHub's own answers. A person runs it with an organization
of their own; agents never hold a GitHub credential, and no pull request
waits for it. What a token that only reads can show runs by itself, in this
repository's own Actions: [On GitHub](testenv.md#on-github).

`hack/manual.sh run github` ([Checks by hand](manual-checks.md)) runs it for you, with the other checks that
need GitHub itself: releases, the required check, adoption and the guide's path. On its own:

```bash
export THOPUS_GITHUB_ORG=your-test-org      # holds no repository; make one for this
export THOPUS_GITHUB_TOKEN=...              # classic: repo, workflow, delete_repo, admin:org_hook
make test-github
```

GitHub makes no organization through its API, so every subtest runs in the
one organization: it must hold no repository when a subtest starts, and each
subtest deletes every repository of the organization when it ends, and every
webhook it made. Never point it at an organization that holds real work. The
organization needs GitHub Team or Enterprise, since the suites fence a
private repository's `main` with a ruleset. A run cut short leaves its
repositories; the next run names them and stops, and you delete them.

What each suite needs beyond the token, and skips, saying why, without:

| Variable | For |
| --- | --- |
| `THOPUS_GITHUB_URL` | a GitHub Enterprise Server's address; github.com without it |
| `THOPUS_GITHUB_APP_ID`, `THOPUS_GITHUB_APP_KEY_FILE` (`THOPUS_GITHUB_APP_INSTALLATION_ID` optional) | AgentAccess: the agents' App installed on the organization on all repositories, made as [docs/guides/github.md](../guides/github.md#use-github-as-the-git-host) makes it, its private key's PEM file |
| `THOPUS_GITHUB_OUTSIDE_LOGIN`, `THOPUS_GITHUB_OUTSIDE_TOKEN` | GitHost's account subtests: an account outside the organization and its token (`repo`), which accepts the invitations |
| `THOPUS_GITHUB_HOOK_BASES`, `THOPUS_GITHUB_HOOK_PORT` | Events' delivery subtests: two public base URLs, space-separated, with different hosts, that both forward to the local port where the suite listens (two tunnels to one port); without them only "ensures one hook" runs, its URLs on example.com and example.org |

Always skipped on a real organization: CI's two runner subtests (a project's
own runners are optional on GitHub), and GitHost's "reads a level it does not
know as administration", which needs a custom repository role, GitHub
Enterprise Cloud's alone; the fake covers it. A check is a commit status
there, which any token sets, where the fake reports a check run, which only
an App may. The job with no log is one queued for a runner label nobody has.

`TestOrgHarness82` runs the harness itself against the fake GitHub in
`make test`: the Issues, Registry, AgentAccess and Events suites through the
same environment variables, the organization emptied after each subtest. A
difference the real run finds is fixed in the fake, with a contract subtest
that would have caught it. The first run, with its output as evidence, is
[#362](https://github.com/JairJosafath/thopus/issues/362).

## A real GitLab group

`make test-gitlab` does for GitLab what `make test-github` does for GitHub (#369): the
contract suites, and tests on repositories that `hack/render` makes and GitLab CI runs. The *GitLab*
workflow runs the same tests, through the sitting below, on a self-managed GitLab that it starts and
throws away, for a pull request that changes the GitLab adapter, a template's GitLab CI or the sitting.
What only gitlab.com can show, a person runs with a group of their own: its plans and their words, and a
custom role. Agents never hold a credential of anybody's GitLab.

To have that GitLab on a Linux machine with Docker and 6 GB of memory free:

```bash
hack/gitlab-local.sh start                              # about 5 minutes; what it makes is in its first lines
set -a; eval "$(hack/gitlab-local.sh env | sed "s/=\(.*\)/='\1'/")"; set +a
export THOPUS_GITLAB_TOKEN="$(hack/gitlab-local.sh token)"
hack/manual.sh run gitlab
hack/gitlab-local.sh stop
```

The templates of a checkout can need a newer Go than the last release's toolchain image has. Then build
`hack/toolchain-go`, and name it with `hack/gitlab-local.sh image`.

`hack/manual.sh run gitlab` ([Checks by hand](manual-checks.md)) runs the same tests one at a time, and
then the guide's path on a cluster. On its own:

```bash
export THOPUS_GITLAB_GROUP=your-test-group  # its full path
export THOPUS_GITLAB_TOKEN=...              # an owner's personal access token, scope api
make test-gitlab
```

Every test works in a subgroup of its own, `thopus-manual-...`, and removes it. The tests on rendered
repositories use the group's runners: on gitlab.com those take compute minutes, and a new account must
verify itself first.

| Variable | For |
| --- | --- |
| `THOPUS_GITLAB_URL` | your own GitLab's address; gitlab.com without it |
| `THOPUS_GITLAB_OUTSIDE_LOGIN` | the account subtests: an account outside the group |
| `THOPUS_GITLAB_HOOK_BASES`, `THOPUS_GITLAB_HOOK_PORT` | Events' deliveries: two base URLs that GitLab reaches, space-separated, that both forward to the local port |
| `THOPUS_GITLAB_KEEP` | the name of a subgroup, starting with `thopus-manual`, where the rendered repositories stay for the next run |

What the plan doesn't have skips and says so: AgentAccess on a plan without project access tokens, and
the refusal's own test on one that has them. A gitlab.com trial allows one such token, so the AgentAccess
subtest that needs two fails there. `TestGroupHarness369` runs all of it against the fake GitLab in `make test`.

## A real AWS account

`hack/manual.sh run aws` takes the CloudFormation adapter through
[the AWS guide](../guides/aws.md) on a development account and back to nothing (#361):
preflight shows the account, its region and the cost, and refuses one that looks like
production. It makes a bootstrap of its own beside the account's, a user with the guide's
policy, and a key for each check that it deletes after it.
`internal/adapters/cloudformation/account_integration_test.go` holds the Go tests it names;
they skip unless `THOPUS_AWS_ACCOUNT` is set, and `make test` runs them on the fake AWS
(`TestAccountHarness361`).

## GitHub issues by hand

The relay is retired, and its scripts are gone: the factory works
its own issues in Gitea, through the Crew `thopus`. How that runs is in
[docs/plans/done/self-hosting.md](../plans/done/self-hosting.md).

A human who works an issue by hand still finds it on GitHub
(`JairJosafath/thopus`), and `hack/lib/github.sh` does every GitHub call,
with the token from the git credential helper. Sessions hand off through issue
comments (the `handoff` skill).

```bash
hack/lib/github.sh pick            # the issue to work next
hack/lib/github.sh show 14         # an issue, its newest handoff comment and what came after
hack/lib/github.sh take 14         # claim it for this checkout; prints the agent's name and branch
hack/lib/github.sh claims          # who holds which issue, with heartbeat age and branch
THOPUS_HUMAN_CLUSTER=1 hack/lib/github.sh cluster acquire # a human only: lease a pool cluster; prints its name (waits up to 30m; exit 4 names the holders, exit 5 without the opt-in)
hack/lib/github.sh cluster acquire --fresh # the same, on a clean cluster: deletes and recreates the one it leased
hack/lib/github.sh cluster acquire --fresh --bare # the same, with nothing installed: for a release install (getting-started)
hack/lib/github.sh cluster name    # the cluster make uses in this checkout: its lease's, else thopus
hack/lib/github.sh cluster release # drop it once verification is done
hack/lib/github.sh cluster holder  # who holds which cluster
hack/lib/github.sh cluster pool    # each pool cluster: leased, free or not created yet
hack/lib/github.sh labels          # create the status/priority/kind/source labels (safe to repeat)
hack/lib/github.sh yolo on|off|status  # yolo mode: a pull request merges once made (no make check, review or merge turn) until only the Maintainer report is open
```

`pick` chooses by `priority/N`, 1 first: an issue with no priority label counts
as 5, and of several labels the lowest counts. 1 is something broken now, 3 what
makes development itself faster
([docs/plans/done/velocity.md](../plans/done/velocity.md)), 10 last. Within a
number, the oldest `status/in-progress` issue nobody holds goes first, else the
oldest `status/ready` one, skipping issues with a live claim or an open
`Depends on #M`.

`hack/lib/github.sh create --next TITLE FILE kind/<bug|chore|docs>` outside a
worker's session files the issue `status/ready` and reserves nothing. Follow-ups
that need a decision are filed `status/proposed`.

A claim whose heartbeat stays live but whose work shows no progress for
`THOPUS_CLAIM_STALE` (2h; `0` turns it off) is stale: `hack/lib/github.sh stale`
lists such claims, and `stale --apply` sets the issue to
`status/needs-maintainer` with one comment naming the last progress, the holder
and the branch. The claim is left alone, since the live heartbeat says it may
still be worked.

Yolo mode (#1534) is the owner's switch: while it is on, a pull request merges
once it is made, with no `make check`, no review pass, no merge turn and no
bug-fix-test gate; only the closing-keyword refusals stay, since they guard the
issues' state, not the code. `hack/lib/github.sh yolo on` puts the `mode/yolo`
label on the pinned Maintainer report issue, so every device sees the same
answer, and `yolo off` takes it off; `land` and `merge` ask `yolo status` first
and, while it is on, merge at once from any checkout (a branch behind main gets
main merged in by GitHub first). `yolo status` turns the mode off itself when
the Maintainer report is the only open issue.

The simple path (#1524) needs no switch: a pull request that changes only files
nothing but the docs read (`docs/` but `docs/getting-started.md` and its pages,
`.claude/skills/`, and `*.md` anywhere but the root README.md and under
`templates/`, `dist/` or `ui/`), under 200 lines in all, merges through `land`
without a heavy-job slot or the merge turn, with `make test-hack` only when one
of them is `docs/dev/testenv.md` or under `.claude/skills/`; `land` says it took
the simple path, and a move of main by such files under the turn is merged in
unchecked the same way.
