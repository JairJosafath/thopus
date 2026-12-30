# Tests

`make check` gates every change. It needs no cluster and no Docker, and runs only the steps that your change
can have broken:

```bash
./dev run make check
```

What a person runs beside it, in a Kind cluster or against GitHub, is in [What only a maintainer
runs](maintainer.md).

## Test tiers

Test a rule at the lowest tier that can see it ([design](../design.md#test-tiers)):

| Tier | Runs | Verifies |
| --- | --- | --- |
| 1. Table tests | `make test`, no API server | `internal/model` decisions, `internal/scaffold` rendering of every template, the Agent Sandbox and pod specs and the fence's NetworkPolicy (`sandbox_fence_unit_test.go`), the generated RBAC role naming only CRD plurals and subresources they have (`rbac_unit_test.go`) |
| 2. Offline YAML | `make validate-yaml`, in `make check` | samples, e2e fixtures, kustomize builds, the chart, rendered manifests, against the CRDs: valid YAML passes their create-time CEL rules |
| 3. Local Gitea | `make test-gitea`, `make seed-local` | the Gitea API's real behaviour, the seed, template tags |
| 3a. A throwaway Synapse | `make test-synapse` | the Matrix API's real behaviour: the ChatHost contract and what an invite is answered |
| 3b. A real GitHub organization | `make test-github`, only a person with a test organization | the GitHub API's real behaviour: the six contract suites the fake GitHub passes in `make test` |
| 3c. A real GitLab group | the GitLab workflow, on a GitLab of its own; `make test-gitlab`, a person with a test group | GitLab's real behaviour, GitLab CI on rendered repositories included: what the fake GitLab passes in `make test` |
| 3d. The pinned agent CLIs | the *Codex CLI* workflow, or [by hand](#the-real-codex-cli) | that Codex, run as the harness runs it, reaches its model through the real model proxy, on a stand-in for OpenAI (#789); the same for OpenCode and the Gemini CLI (#787) |
| 3e. A real model | `make test-real-model`, the *Real model* workflow | what the pinned Claude Code does with the runner's flags: the tools, MCP servers and settings a lean role gets, and a resumed session that keeps its context |
| 4. envtest | `make test` | reconcilers, status, ownerReferences, the admission policy, every CEL rule's failing case (create-time and on `oldSelf`), the reaction to faked Sandbox and pod status, the generated RBAC, for the calls the specs make: the reconcilers run as the operator's ServiceAccount bound to `config/rbac/role.yaml`, so a call no spec makes is not checked |
| 5. Kind | `make e2e`, factory-ops, only when a human asks | the whole loop on stand-in agents: four specs on the `hello-html` app in `test/e2e/testdata/apps` |

Tiers 1 to 4 run on any device, lite ones included, with no lease; `make
check` runs 1, 2 and 4, and they are the gate. Tier 5 is a human's: no issue
needs it, no agent runs it, and no workflow starts Kind except on
`workflow_dispatch`, but for two on GitHub's hosted runner: *Quickstart* and
*GitLab*. What only a real node would catch (Agent Sandbox pods
running, the fence enforced by a CNI, node and kubelet behaviour, the Gitea
Actions runner itself) is not tested before release; a customer's issue
reports it. More than one node is: Verify Release's multinode check
(`hack/kind-multinode.yaml`, `hack/multinode.sh`, #125) runs the stand-in
loop on one control-plane and two workers and drains a node under a Task.
Test output is the evidence.

The e2e suite runs only stand-in agents and needs no model keys: its
`BeforeSuite` fails if any Agent's harness isn't `stand-in` or any Agent
references a model credential Secret, and a unit test (no build tag) shows
that guard failing. `go vet -tags=e2e ./test/e2e/...` checks the suite
compiles without a cluster.

The scripts in `hack/` (the heavy-job slots, the check cache, the cluster
pool, the seed) have shell tests of their own, `hack/**/*_test.sh`.
Each fakes what it calls (docker, kind, kubectl, gh, claude, curl), so none
needs a cluster or the network; `make test-hack` runs them all at once
(`hack/test-hack.sh`), and `make check` runs that. A new `*_test.sh` under
`hack/` joins it by its name alone; keep it free of a real cluster and the
network.

## Every test runs in parallel

Every Go test and subtest calls `t.Parallel()`, and the `paralleltest`
linter in `make lint` keeps it so (#537). A test stays sequential only when
it checks a sequence where order matters, or when it needs process-wide state
that can't be made its own without a large change to the code it tests (a
working directory, an environment variable a library reads); then a
`//nolint:paralleltest // <why>` above it says which. A seam a test needs (a
clock, a retry delay, a config directory, a metric) is a field or argument
the test sets, not a package variable it swaps. Parallel subtests run after
their parent returns: what the parent checks once they ran goes in
`t.Cleanup`, and what it closes or cancels for them too, never in a `defer`.

## Testing & Development

```bash
make test                # Unit and envtest tests of the packages the change affects (real K8s API + etcd, no cluster needed)
make test TEST_ALL=1     # The same, every package
make check               # license-headers, names, doc-links, manifests, generate, fmt, vet, lint, validate-yaml, test-hack, readers, ui-test and test, each only when the change can have broken it
make check FORCE=1       # The same, every step, past every cache: what a release runs, and the weekly check of main
make check CHECK_STEPS="lint validate-yaml"  # A part of the steps, selected the same way: what a workflow's job runs
make validate-yaml       # The YAML against the built-in schemas and our CRDs, offline
make test-hack           # The shell tests of hack/ (hack/**/*_test.sh), all at once, about a minute
make test-templates-operator  # The operator combo's make check before and after kubebuilder create api, then its make dist; not in make check
make test-templates           # The webshop's, go cli's, vscode extension's and AWS template combos' make check, kustomize build and make dist, some also in folders of a shared repository (COMBO=... for one); fetches from npm, PyPI and the Go proxy, never calls AWS; not in make check, the Templates workflow runs it (ROWS=frameworks, JOBS=3)
make cluster gitea seed  # Kind cluster, Gitea, and the seeded templates
make deploy sample       # Build and deploy the operator into Kind, apply the webshop sample
make session             # Run the test Session pod; make session-kill kills its client
make gitea-local seed-local  # A Gitea of this checkout's own, seeded like Kind's (no kubectl)
make test-gitea          # the Gitea adapter against a local Gitea (make gitea-local), or THOPUS_GITEA_URL if set
make test-gitea-kind     # the Gitea adapter against the seeded Gitea of the Kind cluster
make test-synapse        # the Matrix adapter against a throwaway Synapse in a virtual environment (needs uv)
make test-backup-gitea   # deploy/dedicated's Gitea round trip: a local Gitea dumped as backup.sh does, loaded into a fresh one as restore.sh does, the same after (#615); the Backup workflow runs it
make test-backup-matrix  # the same of the chart's chat homeserver, from its pinned image (#754; TUWUNEL=path for a binary of your own)
make test-github         # the six contract suites against a real GitHub organization (a person's; THOPUS_GITHUB_ORG and THOPUS_GITHUB_TOKEN)
make test-gitlab         # the contract suites and rendered repositories against a real GitLab group (a person's; THOPUS_GITLAB_GROUP and THOPUS_GITLAB_TOKEN)
make toolchain-base runner-base agent-sandbox agent-image-base  # Minimal toolchain (with uv), CI runner (label base), Agent Sandbox, agent image
make argocd              # Argo CD core (config/argocd), where the webshop's Units deploy to
make e2e-apps            # The e2e fixture project apps: one hello-world Unit (test/e2e/testdata/apps)
make toolchain-go runner-go agent-image-go  # Go, Node, uv and kubebuilder toolchain, CI runner (label go) and agent image
make runner-image        # CI runner (label image): rootless BuildKit, which builds release images
make claude-secret       # The real agent's token, once for every project, from .dev/secrets/claude-token (devices.md) or CLAUDE_TOKEN=...
make e2e                 # Only when the user asks: all of the above but the Go images, then check the whole loop in Kind
make down / make up       # Stop the factory to free the machine; bring it back healthy
make doctor              # Check every part of the factory and say what is wrong
```

Controller tests use **Ginkgo + Gomega** (BDD style) with the real manager and every
reconciler; see `internal/controller/suite_test.go`. A fake Git host serves the real
`templates/`, so envtest also proves some templates render together. Business-rule tests
use the standard `testing` package with table tests; `internal/scaffold/templates_test.go`
renders every folder in `templates/` in a realistic combination, without envtest, and
fails on a render error, a path two layers write, or YAML that doesn't parse. A new
template needs a row there. In tests, write with merge patches
(`patch(obj, func(){...})`), not `Update`: the operator may adopt the object meanwhile.

`make check` runs each of its steps only when the change since `origin/main`
(its merge base, with uncommitted and untracked files) can have broken it
(`hack/check.sh`, #127; [the plan](../plans/done/selective-check.md)):

| Step | Runs when |
| --- | --- |
| `license-headers`, `names`, `doc-links` | three scans of the whole repository, first because they take seconds, so a missing license header shows before the minutes of the linter (#886). `license-headers`: a Go file changed (`hack/check-license-headers.sh`). `names`, the rename's ratchet (`hack/check-names.sh`, #395, [the plan](../plans/done/rename-thopus.md)): any file changed. The old name, in any case and as a whole word, in a file's text or path outside the prefixes of `hack/names-allowlist.txt` fails, and so does a line of the list that no longer names a file with it: each step of the rename removes the lines of the files it cleared. *Secrets*, the one workflow every change starts, runs `make names` too. It also fails on a new picture in `docs/screenshots/` (`hack/check-pictures.sh`, #880, [where it goes](evidence.md)); with `FORCE=1` there is no change to compare, so it looks for none and passes. `doc-links`: a Markdown file changed, or a file is gone, which a link may name (`hack/check-doc-links.sh`) |
| `manifests`, `generate` | a Go file under `api/`, `cmd/` or `internal/` changed, `go.mod`, `go.sum`, a file they write (`config/crd`, `config/rbac`, the chart's copies) or a script they run |
| `fmt`, `vet`, `lint` | on the packages [gta](https://github.com/digitalocean/gta) says the change affects: those a changed file lies in and those that depend on them. On none after a change to `go.mod` or `go.sum` alone, which lie in no package. `lint` on every package after a change to `.golangci.yml` or `.custom-gcl.yml` |
| `validate-yaml`, `test-hack`, `ui-test` | a file among the tier's inputs changed ([devices.md](devices.md#memory-on-the-cluster-device) lists them), unless those inputs already passed on this device |
| `readers` | a fourth scan: a Go test or the readers table changed (`hack/check-readers.sh`), and the shell tests, which make all four scans too, didn't just run |
| `test` | on the packages `make test` selects, below |

So a docs-only change runs the link check, the names and nothing else, in two seconds,
on a device that never ran `make
check` too, and takes no heavy-job slot; a UI-only change runs the UI's check
and nothing of Go; a change to one Go package runs `vet`, `lint` and the tests
on that package and its dependents. The shell tests' own inputs leave out the
Go and docs trees, which the scans read: without the scans a docs-only
change with a dead link, or a Go file with no license header, passed. What `make
manifests` writes counts for the steps after it: a regenerated CRD selects
`validate-yaml` and the tests that load it.

**Every check is partial, against main; only a release and the weekly check of
main run every step** (#127, #886). That holds on a device, on the branch `main` too (there the change is
what main holds that `origin/main` doesn't), on a pull request and on a push
to main ([the workflows](#what-ci-runs) below). A release is the one
place everything must pass: the *Release* workflow's first job is `make check
FORCE=1`, and nothing is built or published unless it passes. So that a
wrong selection doesn't wait for release day, the *Weekly full check* workflow
(`.github/workflows/weekly-check.yml`) runs the same on main every
Wednesday, on GitHub's own machine, and by hand (Actions → *Weekly full
check* → *Run workflow*). No change waits for it, and it can only read the
repository, so it opens no issue when it fails: look under Actions → *Weekly full
check*. GitHub mails a failed scheduled run to whoever last changed the
schedule's `cron` line, and that of a manual run to who started it. It is
the one workflow beside *Release* that `hack/check-workflows.sh` lets ask for
every step. Apart from those two, every step runs only when someone asks by hand (`TEST_ALL=1` selects
every step; `FORCE=1` also passes by every cache) or when the change can't
be known (no merge base: a shallow clone, a base that was never fetched).

No file selects every step. The Makefile selects the steps whose tools it
pins or whose flags it holds (`manifests`, `generate`, and `vet` and `lint`
on every package) and the three tiers,
whose inputs list it, and no Go test: none reads it. A `*.mk` selects `vet`
and `lint` on every package too. A `*.mk` and
`hack/check-cache.sh` select the tiers; the other scripts that select the
steps (`hack/check.sh`, `hack/test-packages.sh`, `hack/lib/change.sh`) the
shell tests, which test them; `hack/gta/` its own package besides.
`go.mod` and `go.sum` select `manifests` and `generate` and the two tiers
whose inputs list them, and no Go package.

`CHECK_STEPS` takes a part of the check, by the steps' names:
`license-headers`, `names`, `doc-links`, `generate`
(`manifests` and `generate`), `fmt`, `vet`, `lint`, `validate-yaml`,
`test-hack`, `readers`, `ui-test`,
`test`, and two that run only when named: `test-gitea`,
the Gitea adapter against a local Gitea, when `make test` tests
`internal/adapters/gitea` or `hack/seed/` or `hack/gitea-local.sh` changed, and
`test-synapse`, the Matrix adapter against a throwaway Synapse, when `make test`
tests `internal/adapters/matrix` or `hack/synapse-local.sh` or `hack/synapse/` changed.
A workflow's job runs its part that way; such a run records no pass of the
tree. The run ends with one block, which is what a pull request pastes:

```
make check: passed. 1 file changed since origin/main (fc9adcb1d2e3); the steps that change selects:
  license-headers     skipped  none of its inputs changed: the Go files
  names               ran      1s; ui/src/model/loop.ts changed
  doc-links           skipped  none of its inputs changed: the Markdown
  manifests generate  skipped  no Go file under api/, cmd/ or internal/ changed, nor go.mod, go.sum or a generated file
  fmt                 skipped  no changed file lies in a Go package
  vet                 skipped  no changed file lies in a Go package
  lint                skipped  no changed file lies in a Go package, and no linter configuration changed
  validate-yaml       skipped  none of its inputs changed: the YAML, api/, templates/ and hack/render
  test-hack           skipped  none of its inputs changed: hack/ and the rest outside the Go, UI and docs trees
  readers             skipped  none of its inputs changed: the Go tests and the readers table
  ui-test             ran      42s; ui/src/model/loop.ts changed
  test                skipped  no Go package changed since origin/main (fc9adcb1d2e3)
```

A step is `ran`, `skipped`, `cached` (selected, and answered from this
device's cache), `FAILED` or `not run` (a step before it failed, which ends
the check). `make vet`, `make lint` and `make fmt` by themselves read every
package; `make check` names the affected ones (`GO_PACKAGES`,
`LINT_PACKAGES`). `hack/check_test.sh` tests the selection on a throwaway
module.

`make test` tests only the packages the change since `origin/main` (its merge
base, with uncommitted and untracked files) can affect, as gta selects them
(`hack/gta`, our command on its library): a package with a changed file (its
directory or one below it, so embedded files and fixtures count) and every
package that depends on one, through its tests too (`hack/test-packages.sh`,
#1295, #127). A package whose `_test.go` files alone changed is tested alone,
since no other package links them. It
prints which ran and why: `make test: testing 2 of 21 packages, ...; changed:
internal/model`, or `testing every package (21): <reason>`. A changed non-Go
file in a package, or a changed `//go:embed` line, also tests `cmd`: its
`TestDockerContextHasEmbeddedFiles` checks the embeds of every package a
Dockerfile builds without linking them (#1321). A file directly under
`test/e2e/` (the e2e suite) tests nothing; one in `test/e2e/standin/` tests
that package. A file below a package's `testdata` tests that package alone.
On the branch `main` it selects as anywhere else, against
`origin/main` (#127; it used to test every package there). It tests every
package only without a merge base, with `TEST_ALL=1` or `FORCE=1`.

A change to `go.mod` or `go.sum` alone tests no package
([the plan](../plans/done/go-mod-tests-nothing.md)): gta places the two files
in none, and that is how
[mcvs-golang-action](https://github.com/schubergphilis/mcvs-golang-action)
runs gta for its partial testing. They used to test every package, which
made a run of twenty minutes of a bump of one module or of the toolchain,
the controller suite alone being a quarter of an hour. What such a bump
breaks shows in the weekly full check, or at the next release, whose full check tests every package;
before that, the *Vulnerabilities* and *CodeQL* workflows, which start for
`go.mod` and build the module, show a bump it no longer compiles with.

A file some Go tests read without importing it tests the packages whose
tests read it, the readers table in `hack/test-packages.sh`: `templates/`,
`config/` (the CRDs and RBAC envtest loads), `api/`, `dist/`, `test/crds/`,
`test/e2e/testdata/`, the CloudFormation adapter's `testdata/`, the report
fixture the UI's tests share with `internal/model`'s
(`ui/src/model/testdata/`, #66), the workflows
and `docs/getting-started.md` with its pages under `docs/getting-started/`
(`test/chart`), every Dockerfile and
`.dockerignore` (`cmd`), every Go file (`internal/ports`, whose
`TestHostNeutral` reads them all), and the `hack/` files Go tests read
(`hack/seed/`, `hack/boilerplate.go.txt`, `hack/release.sh`,
`hack/go-test.sh`). The table is what the tests really open:
it was checked against Go's own test log of every package (#127; the
[plan](../plans/done/selective-check.md) says how). A change to a file no Go
test reads tests no package: `docs/`, `.claude/`, `.vscode/`, `ui/`, the rest
of `.github/`, a top-level `*.md`, the Makefile, the rest of `hack/` outside
its Go packages, and a file in no listed path. Before #127 the Makefile, a
workflow, a Dockerfile, `README.md`, any `testdata/` and a file in no listed
path tested every package, in case a test read them; `make test-hack` gates
the shell scripts (#1318). A Go test
that names a new `hack/` path, or climbs to a path of the table from a
package the table doesn't list for it, fails `hack/test-packages_test.sh`
until the table has it. In the factory's own CI (`.gitea/workflows/check.yaml`,
#2058) the checkout has `origin/main` and the commit's history without blobs, so
a pull request selects against `origin/main` as on a device; a push to main
sets `TEST_BASE` to main's previous head (`TEST_ALL=1` when that head is zeros
or can't be fetched), since its detached HEAD is no branch. The workflow also
sets `LINT_CHANGED_ONLY=1`, which nothing reads any more: every `make check`
now selects `lint`, and each other step, by the change since the same base
(#127). `land`'s `make check` selects
the same way, and so do the workflows on GitHub, each job with its part of
`make check`: *Tests* runs `CHECK_STEPS="generate fmt vet test"` and then
`CHECK_STEPS=test-gitea` and `CHECK_STEPS=test-synapse`, *Lint* `CHECK_STEPS="generate lint validate-yaml"`
and, in its *Shell tests* job, `CHECK_STEPS="test-hack doc-links
license-headers readers names"`. *Lint* starts for a push to main or a pull request
that changes one of its `paths`: Go, the linter's configuration, the YAML,
the chart, templates, `hack/`, and every Markdown file and `docs/**`, so a
change to documents alone starts it too: its *Lint* job's `make check` steps
select nothing (its `lint-config` and `check-generated` steps still run), and
*Shell tests* selects `doc-links` alone and fails on a dead link
(#148; `hack/check-workflows.sh` requires both patterns). They set `TEST_BASE`:
a pull request is compared with its base branch, a push to main with main's
head before the push (`github.event.before`), a manual run with main. Each
push to main gets its own run, none cancelled or dropped for a newer one,
since a run now covers only its own push (`hack/check-workflows.sh` holds
the workflows to all of this). *Tests*' `paths` filter skips a pull request
that changes only
`*.md`, `docs/` (but `docs/examples/`, whose Go tests read what lies beside
them, #867), `ui/` (but `ui/src/model/testdata/`, the fixtures the UI's
tests share with Go's, #66), `config/ui/`, `config/samples/`, `test/e2e/`, the
linter configs, `hack/` (but the files it names: what Go tests read, and the
scripts that select and run them), `dev`, `.vscode/` or
`.github/` (but its own workflow) files. Main's run is the one that shows a
red main while yolo mode merges a pull request unchecked (#1556). No workflow
tests every package but *Weekly full check* and *Release*, whose first job runs
every step: what a selection missed shows there, before anything ships
(it replaces the run of every package *Tests* made on a tag, #1522).

On GitHub's runners the *Lint* job and *Tests* keep the tools they build or
download (`.dev/make/bin`) with `actions/cache`, keyed on `go.mod`, the `Makefile`
and `.custom-gcl.yml` (#875). A run that finds no cache under its key builds
every tool its job uses and saves them at once. GitHub gives main no cache that
a pull request saved.

With `COVER=1`,
`cover.out` covers the packages that ran (`mode: set` and nothing else when none
did); run `make test TEST_ALL=1 COVER=1` for the whole module's coverage.
`make test TEST_PACKAGES=./internal/model` tests the packages it names
instead; `make check` passes the selection its last block reports.

gta's own command can't run here: it loads every package of every module in
the build list (`...`), which this module's `go.mod` can't (`go: updates to
go.mod needed`), and its git differ reads commits only. `hack/gta` uses its
library on this module's packages alone, with the changed files the scripts
list (`hack/lib/change.sh`), and adds what gta v0.2.0 leaves out: a package
owns every file in its directory and below, down to the next package, and a
package of tests alone (`test/chart`) that imports an affected package is
selected too. `hack/gta/main_test.go` holds it to that. When gta fails, every
package is tested.

`make test` bounds each package at `TEST_TIMEOUT` (20m; the Makefile says why;
the *Tests* workflow gives its loaded self-hosted runners 60m, #1504). The
controller suite ends itself 30 s before that, failing the spec that was running by
name. With `THOPUS_SLOWEST_SPECS=FILE` it writes its 10 slowest specs to FILE; the
*Tests* workflow prints them, so a slow run's log says which specs to speed up.

The controller suite runs its specs one after another, so `make test` runs it
as `THOPUS_TEST_PROCS` go tests at once (default 2), beside one go test of the
other packages (`hack/go-test.sh`, #1283). Each part gets
`THOPUS_TEST_SHARD=i/n` and runs its share of the suite's top-level containers
against its own control plane and manager; a container is never split, since
Ginkgo already runs them in random order but the specs inside one may share
state. The split is the same in every part, and a part that ran another
number of specs than its containers hold fails. Go's test cache answers each
part on its own, and their profiles (`COVER=1`) and slowest specs
(`THOPUS_SLOWEST_SPECS`) are merged into one. With `THOPUS_TEST_PROCS` unset and less
than `THOPUS_TEST_MIN_MEM_GIB` (default 4) of `MemAvailable`, the suite runs in
one process; `THOPUS_TEST_PROCS=1` always does. The *Tests* workflow sets 8
on GitHub's runners, which have 4 CPUs and 16 GiB to themselves; a
self-hosted runner shares its device and keeps the default. Before the parts
start, one go test that runs no test builds the suite for them: go commands
that run at once don't share what they compile. A spec run outside `make test`
(an IDE, `go test` by hand) runs the whole suite in one process, as before.

A reconciler reads the catalog (a Framework, a Compute, ...) from its cache, which
gets a write a moment after the API server has it. So make a catalog object with
`mustCreate` and change it with `patch`: both return once the cache has it.
`THOPUS_TEST_CACHE_LAG=1s` makes the cache that much later, so that a spec that
doesn't wait fails each time and not now and then (#875).
What it costs is under [Memory on the cluster device](devices.md#memory-on-the-cluster-device).

The specs of a part share its operator's workers, and an object a spec leaves
behind is work the later specs wait for. A spec that only asks whether the API
server refuses an object takes `newNamespace`, which makes no Project; one that
waits for a reconciler takes `newProjectNamespace` (#992).

`make validate-yaml` checks the YAML without a cluster or a network, with
`kubectl-validate` and `helm` from the device's tool directory: the samples, the e2e fixtures, the
`kustomize build` of `config/default`, `config/gitea` and `config/ui`,
`config/runner`, `hack/seed/job.yaml`, `hack/session/pod.yaml`, the chart
(`make helm-lint`, Gitea on and off) and the webshop's `orders-api` repository
rendered with `hack/render`. Built-in kinds are checked against the schemas of
the envtest Kubernetes release, downloaded once next to the tools (`k8s-openapi-*`); our
kinds against `config/crd/bases` and `test/crds/agent-sandbox`, create-time CEL
rules included, so it shows that valid YAML passes them; it holds no YAML that
breaks a rule. Rules on `oldSelf` need an update, so envtest covers them.
It also fails when a CRD in `dist/chart/templates/crd` differs from
`config/crd/bases` beyond the chart's `crd.enabled` and `crd.keep` guard
(`hack/chart-crds.sh`), or when the chart's manager role's rules differ from
`config/rbac/role.yaml` (`hack/chart-role.sh`): `make manifests` writes both
copies, and an API change commits them. The chart's `catalog.bundles` are
checked too (`hack/chart-bundles.sh`): each Bundle names entries the chart
installs in its namespace that share a Unit type, with a Standard that
supports the Framework. In CI, *Lint* runs `make check-generated`
after it: a generated file that differs from what is committed fails the job (#1689).
Every CEL rule has an envtest spec that expects its message: a create-time rule's
spec creates an object that breaks it, a rule on `oldSelf` creates, patches and
expects the message. A new rule adds one.
`config/agent-sandbox`, `config/argocd` and `config/metrics-server` fetch remote
URLs and are skipped. What it rendered is in `bin/yaml/`.

How `make test` reuses the build and test caches every checkout on a device
shares, and the agents' Claude token `make claude-secret` stores, are in
[devices.md](devices.md#caches-every-checkout-shares).

`make run` runs the operator on your machine, but it can't reach Gitea's in-cluster
address; use `make deploy` for anything that scaffolds.

## Local Gitea

`make gitea-local` runs a Gitea of this checkout's own, with no Kubernetes or
Docker, so the Gitea tests run on any device, lite ones included:

- It downloads the Gitea binary `config/gitea` runs (`GITEA_VERSION`, linux
  amd64 or arm64) into `bin/` and checks its sha256.
- It starts it from `.gitea-local/` (gitignored): SQLite, `INSTALL_LOCK`,
  offline, listening on 127.0.0.1 only, with mail, SSH and LFS off, and Actions on
  with no runner, so a pushed workflow's run stays queued.
- The first start picks a free port in 13000-13999 near one derived from the
  checkout's path, so worktrees don't collide, and keeps it in
  `.gitea-local/app.ini`. There is no lease.
- It also creates admin `c4admin` with a random password and an access token
  (the seed's scopes) and writes them to `.gitea-local/credentials.env`
  (mode 0600; `THOPUS_GITEA_URL`, `THOPUS_GITEA_USERNAME`, `THOPUS_GITEA_PASSWORD`,
  `THOPUS_GITEA_TOKEN`). Nothing prints them; source the file to use them.
- Starting again while it runs is a no-op. `make gitea-local-stop` stops it
  and keeps its data; after a stop, `rm -rf .gitea-local` starts over with a
  new port and new credentials.

`make test-gitea` starts it, seeds the templates (`hack/gitea-local.sh
fixtures`: `hack/seed/seed.sh` with no projects, so no Secrets, plus the
`webshop` organization) and runs the `Integration` tests in
`internal/adapters/gitea` and `test/gitea`. `test/gitea` signs a person in
to Gitea through a fake OpenID Connect issuer on localhost, with the seed's
teams and the chart's sign-in step (`hack/gitea-local.sh oidc`, #613); it
needs the local Gitea's CLI, and the test of which organizations the seed uses
needs its admin's password, so against another `THOPUS_GITEA_URL` both skip. The local Gitea signs people up as the chart's does with
`gitea.auth.oidc`: through a sign-in only, never with a password. A first run takes about three minutes, mostly
pushing the templates; later runs take about half a minute. The packages
test (`TestGiteaPackagesIntegration`) installs what it publishes with the
real tools, so it wants `npm` and `uv` on PATH, and skips, saying which one
is missing, when either isn't. With
`THOPUS_GITEA_URL` set (and `THOPUS_GITEA_USERNAME`, `THOPUS_GITEA_TOKEN`) it tests that
Gitea instead, for example the Kind one behind `make gitea-forward`;
`make test-gitea-kind` does that forward and reads the token from the cluster.
Sourcing `credentials.env` into your shell exports `THOPUS_GITEA_URL` too, so
`make test-gitea` then skips starting the local Gitea; unset it after a stop.

`make seed-local` starts it and seeds it as `make seed` seeds Kind's, with no
kubectl: the `templates` organization with every tag in
`templates/versions.txt`, and the `webshop` organization. The seed's file mode
(`CREDENTIALS_DIR` in `hack/seed/seed.sh`) writes webshop's token to
`.gitea-local/webshop.env` (mode 0600; `THOPUS_GITEA_URL`, `THOPUS_GITEA_USERNAME`,
`THOPUS_GITEA_TOKEN`) instead of Secret `gitea-credentials`, and skips the runner
token. Use it to check template work on any device: a wording fix, a new tag in
`versions.txt`, or how the seed pushes and tags. A second run changes nothing,
and warns when a template no longer matches its tag. `hack/seed_test.sh`
covers the file mode, and which organizations the seed uses, against a stand-in Gitea.

The Tests workflow runs `make test-gitea` on pull requests to main and on
main, with node and uv set up in its job, so the tests that install the
packages they publish run there in full; run it yourself while you change
`internal/adapters/gitea` or the seed. Without `npm` or `uv` on PATH only the
install subtests skip, and say so; the publish still runs (#1702).

## A throwaway Synapse

`make test-synapse` runs the Matrix adapter against a real homeserver (#254), with no
Kubernetes and no Docker. It takes about half a minute and needs `uv`, `openssl`, `jq` and
Linux. `hack/synapse-local.sh`:

- installs two Synapses from PyPI, each in a virtual environment under `.synapse-local/`
  (gitignored). `hack/synapse/*.lock` pins every package and its sha256;
- starts them with SQLite on free ports of 127.0.0.1, with secrets and an admin made for the run,
  whose tokens are in `.synapse-local/credentials.env` (mode 0600);
- removes it all when the tests pass. A failed run stops the servers and keeps their logs.

The bot is on the first, the current release. The second is from before room version 12 and
federates with it, so that an invite meets a homeserver that can't take the room.

The tests are the ChatHost contract (`TestChatHostContractIntegration`) and a table of what
Synapse answers to an invite and what the adapter makes of it (`TestInviteCodesIntegration`).
When they fail after an update, Synapse changed: the adapter and its fake, `matrixtest`, follow
it. To update, set `SYNAPSE_VERSION` in the script, run `hack/synapse-local.sh lock`, then the
tests.

The Tests workflow runs it when the change reaches the adapter, the script or the pins. It has
no schedule: the versions are pinned, so a weekly run would repeat the last one.

## A real model

`make test-real-model` runs `thopus-agent` with the real, pinned Claude Code on a real model
(#601), with no key, no Kubernetes and no person. `hack/real-model.sh`:

- downloads Ollama, a small open model and the agent image's Claude Code into `bin/real-model/`
  (gitignored, about 4 GB), each checked against its pin: a sha256, the model's manifest digest,
  and `hack/agent/harnesses/package-lock.json`;
- serves the model on this machine's CPUs, at temperature 0, and stops it when the tests end;
- runs `test/realmodel`. A run goes the way a sandbox's does: the runner, Claude Code, thopus's
  own model proxy with a named upstream, then Ollama, with a recorder before Ollama that keeps
  each request. Only three things differ from a sandbox: the model doesn't think first, an answer
  ends after 1500 tokens and a session after 20 turns, since a small model can go round in circles.

It needs Linux on x86-64, 4 CPUs, 8 GB of memory, `zstd`, `jq` and `npm`, and takes about half an
hour. The model runs shell commands as you, with no sandbox round it and the network open, as it
does on the runner's throwaway machine: use a machine or a container you don't mind it touching. To
run a part, name it: `hack/real-model.sh -run 'Integration/a_triager$'`.

The tests hold what thopus and Claude Code do, never what the model makes of its Task:

| What | How it is judged |
| --- | --- |
| A lean role gets only its tools, no MCP server and no settings but the repository's | The `init` line of each session. The user's settings, an agent and MCP servers are planted, and the same run under `default` must load them, so a plant that never worked can't pass |
| The run records its context | `context` is what the stream said: the first turn, tools, MCP servers and version |
| A fix session, and one a `Blocked:` answer is sent back to, goes on with the session before it | The same session id, and its first request to the model holds every turn of the session before it, that session's answer, and the new prompt last |

A small model may not get as far as a check needs, such as to a `Blocked:` line: that run is tried
again, four times at most. The log also says whether the resumed session used a code word it was
told only once. That depends on the model, so it fails nothing.

It says nothing on how well a lean Agent works, nor on what a Claude model does: Claude Code may
offer another model other tools and another system prompt, tokens are the model's own tokenizer's,
and Ollama's stream estimates the first turn's tokens (the log has the server's exact count too).

To take another version or model, change the pins at the top of the script. A new Claude Code comes
with the agent image's lockfile, and the *Real model* workflow then runs, as it does for a change
to the runner or the model proxy.

## The real Codex CLI

`TestCodexCLIThroughTheModelProxy` runs the Codex CLI as the `codex` harness does, through the real model
proxy, to a stand-in for OpenAI on the loopback (#789). It needs no key and
reaches no network. Install the version `hack/agent/harnesses/package.json` pins in a folder of your
own, and name it:

```sh
npm install --prefix ~/codex-cli @openai/codex@0.180.0
THOPUS_TEST_CODEX_CLI="$HOME/codex-cli/node_modules/.bin/codex" \
  go test -count=1 -v ./internal/agentrunner/ -run TestCodexCLIThroughTheModelProxy
```

The *Codex CLI* workflow runs it when the pin, the harness or the proxy changes. `make check`
skips it: a device may not have the CLI.

`TestCLIsThroughTheModelProxy` does the same for OpenCode and the Gemini CLI (#787), and the same workflow
runs it. By hand, `npm ci` in a copy of `hack/agent/harnesses` installs all three, and
`THOPUS_TEST_HARNESS_CLIS` names its `node_modules/.bin`. `TestCLIsCallNothingButTheModel` runs with
it too: with the agent image's settings no CLI calls anything but the model.

## What CI runs

Lint, Tests, UI and Vulnerabilities run on pull requests to main and after a
merge to main, each only when its paths change, or on demand; the jobs a pull
request waits for are listed in `.github/required-checks`. A change to the docs
runs *Docs site* ([docs/site/README.md](../site/README.md)), and one to the
runner, the model proxy or Claude Code's pin *Real model*
([A real model](#a-real-model)), on GitHub's own runner. No
pull request waits for the Kind cluster of these three: *Test Chart* runs every
Thursday and on demand, *E2E Tests* only when a human dispatches it, and
*Verify Release* when a human does or *Release* has published a minor. A pushed tag runs *Release*, which runs
every step of `make check` and then builds and publishes. Lint and Tests are
partial, each run its part of `make check` against main; `make check` on a
device is the gate before a merge; it runs
`make ui-test` (the UI workflow's `npm run check`: typecheck, eslint, Prettier
and its tests) too, so a UI change can't merge with what would turn *UI* red
(#1006). *UI* then runs `npm run test:e2e` as well, the built UI in Chromium
against a fake API, which `make check` leaves out as a device may have no
Chromium (thopus#31): run `cd ui && npm run test:e2e` for a change to the UI's
pages, its fixture or its server, and for an update of its packages: the
accessibility rules the pages are held to come with axe-core, so a bump can
turn *UI* red with no page changed (#109).

## On GitHub

*On GitHub* (`.github/workflows/on-github.yml`) shows what only GitHub itself can: what it answers, and what
its hosted runner makes of the workflows thopus scaffolds. It runs when the templates, the GitHub or Git adapter or
its own tools change, and every Tuesday. Its jobs hold their own short-lived token, which reads this repository and
nothing else, and make no tag, release or package.

| Job | Shows | Issue |
| --- | --- | --- |
| *Answers* | What GitHub's Git and API answer for a repository that isn't there and one out of sight, with the job's token, a wrong one and none, and that thopus tells them apart. What the contract suites read, on this repository | #372, #362 |
| *Check* | The required check of a repository each kind of template makes, in the image its workflow names. One row changes only `docs/`, and must pass without `make check` | #369 |
| *Image*, *Release* | The release workflows' jobs, twice: both platforms built, the archive and the files with `SHA256SUMS` attached and replaced, the image pushed by thopus's own code and pulled by docker, and `install.yaml` naming the image the registry holds | #375 |

- **A release's bump** names a release that isn't there yet: its pull request asks for the newest published one, and
  says so ([The checks of the bump](releases.md#the-checks-of-the-bump), #896).
- **The steps are the render's own.** `hack/job-action` makes each job of a rendered workflow an action, and the
  job uses it. GitHub's runner reads the steps, conditions and expressions from the render, so no copy can drift, and
  a key it can't carry over fails the run. Its [doc comment](../../hack/job-action/main.go) lists what differs: the checkout is followed by
  the rendered repository in place of this one, and variables and secrets are empty.
- **The releases go to a stand-in.** `hack/github-standin` serves the tests' fake GitHub as an Enterprise
  Server, over TLS, in the job, with a real registry behind it.
- **What it can't show** needs an organization, and stays a person's ([Checks by hand](manual-checks.md)): a tag
  that starts the workflow, a release and a package on GitHub itself, a branch rule that waits for the check,
  a personal access token, and every write of the contract suites.
- **To run it by hand**, choose *On GitHub* under *Actions*, or `hack/on-github.sh bundle DIR` for the
  renders and the actions alone.

## A real GitHub organization

`make test-github` and `make test-gitlab` are [a maintainer's](maintainer.md#a-real-github-organization).

## Checking a release

How a release is cut, and checked after it, is in [Releases](releases.md#check-a-release).

## The GHCR packages

What to do when GHCR refuses a push is in [Releases](releases.md#the-ghcr-packages).

## Devices

The device's limits (memory, workers, `HEAVY_JOBS`, disk, CPU) and the
self-hosted GitHub runners are in [devices.md](devices.md).
