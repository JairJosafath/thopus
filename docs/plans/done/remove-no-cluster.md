# Remove the no-cluster mode

GitHub issue #545, written 2026-12-08. The owner's decision, the same day:
thopus runs on Kubernetes only. The no-cluster mode needed a person at
every step, which is nothing like what thopus is for. Claude Code stays the
harness inside the agents' sandboxes (`Agent.spec.harness`).

## Goal

No code, test, doc, plan, Makefile target, workflow or release asset
exists for running thopus without a cluster, and everything the operator
uses stays, whatever its name.

## What goes

- `internal/nocluster`, the lead runtime on the Git host
  (`internal/adapters/hostrun`) and the harnesses that wrote the lead's
  files (`internal/harness`, with `claudecode`, `codex` and `harnesstest`);
  the `thopus` commands `init`, `scaffold`, `protect`, `status`, `agents`,
  `plan`, `update`, `export`, `import` and `merge`, and `thopus_status`.
- What only they used: the no-cluster loss words and `model.NoClusterLosses`,
  the field tables of what a runtime honours (`model.NotHonoured`,
  `LeadCapabilities`), a person's merge (`model.DecidePersonMerge`), the
  start steps of the lead runtime (`model.NextStart`), the address check
  `thopus init` ran (`model.CheckAddressProvider`), the `progress` marker,
  the lead's playbook and boundaries in `internal/method`, the Standard
  history `thopus update` read (`scaffold.StandardAt`), the person's update
  description (`model.PersonStandardUpdateBody`), the embedded CRDs
  (`config/crd/bases/crds.go`), and `modelfacts.Protection`.
- `merge: rules` (#298) from the Git host ports: `BranchRule`'s
  `RequiredApprovals`, `Approvers` and `Mergers`, `ErrRuleNotHeld`, and the
  contract subtest that held them; the operator never set them.
- `contract.NoCluster`, its runs on the fake, GitHub, GitLab and Gitea,
  and the controller specs that held no-cluster scaffolding and export to
  the operator's.
- `docs/no-cluster.md`, `docs/harness-authoring.md`, the no-cluster
  images, the samples `config/samples/no-cluster-export/` and
  `config/samples/webshop/crew.yaml`, and every mention in the guides.

## What stays, and why

- **External Agents** (#260, #305 to #313) are a cluster feature. Their
  client is the `thopus` binary, cut down to `next`, `claim`, `heartbeat`,
  `release`, `done` and `mcp`, in `internal/outside`. It no longer reads
  model files that `thopus import` wrote: it reads the Crews, Units and
  GitProviders straight from what `kubectl get -o yaml` printed
  (`cluster.yaml` under `-C`, or `-f`), and needs `THOPUS_OPERATOR` and
  `THOPUS_GIT_HOST`. The release keeps shipping it for Linux and macOS.
- **The engine** (`internal/engine`) and the runtime ports: the operator's
  Crew and Task loops run on them. `model.Capabilities` keeps one field,
  `Merges`: the engine's tests stop a Task before its merge with it.
- **The claim markers** (`internal/model/claim.go`, `run_markers.go`) and
  `ports.IssueComments`: an external Agent's offers and claims are them.
- **`internal/adapters/localenv`**: the operator's in-cluster test
  environments, not the no-cluster mode.
- **The finished plans** move to `docs/plans/done/` with a line saying
  they were dropped on 2026-12-08: `no-cluster.md`, `no-cluster/` and
  `lead-runtime.md`. Their images stay with them. The evidence of their
  steps stays in `docs/screenshots/`.
- **The GitLab templates' wording** that an image is pushed "as no
  operator does without a cluster" (`k8s-manifests`, `gitea-release`):
  what it describes still holds, and changing it would bump two pinned
  templates for a comment.

## Done when

- The above is gone and `make check` passes, with `hack/check-names.sh`
  and the doc-link check.
- #297, the walk of the no-cluster guide, is closed as not planned.
