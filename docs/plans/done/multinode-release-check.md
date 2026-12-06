# A release check on more than one node (#125)

**Status (2026-12-06): built.** Steps 1 to 4 are merged:
`hack/kind-multinode.yaml`, `hack/multinode.sh` and its shell test, and
Verify Release's `multinode` check; #125 is closed. Its run on a release,
and the checks of #120, #121 and #124 on real storage, are a person's, #363.

## Goal

One of a release's checks runs the stand-in loop on a cluster of one
control-plane and two workers, with the sandboxes kept off the node that holds
Gitea, the images pulled by each node from the registry, and a node drained
under a running Task. The run on a release, and the checks only a person can
make (#120, #121, #124 on real storage), are #363.

## Steps

1. `hack/kind-multinode.yaml`: Kind's one control-plane and two workers, with
   `hack/kind.yaml`'s etcd and lease settings (the nodes share the runner's
   disk).
2. `hack/multinode.sh`, tested by `hack/multinode_test.sh` against a faked
   kubectl:
   - `pin-gitea` puts the chart's Gitea on the control-plane while the
     workers are cordoned, then uncordons them;
   - `drain-under-task OUT` drains the node of the first Task's running
     sandbox, waits for the Task to say its run was interrupted (Progressing
     reason `Interrupted`, or `status.reruns` or `status.resumes` above 0),
     and uncordons the node;
   - `placement` lists the sandbox and CI pods and fails on one on Gitea's
     node.
3. Verify Release gets a third check, `multinode`, beside install and
   upgrade: the cluster from step 1, no `kind load`, the chart installed with
   Gitea pinned, the guide's first app and the stand-in Brief to the app's
   release with the drain running beside it, then "Multi-node: the drain",
   whose evidence (`drain.txt`, `placement.txt`, `node-images.txt`, `nodes.txt`)
   is in the run's artifact.
4. `docs/design.md` and `docs/dev/testenv.md` point at the check.

## Decisions

- **Gitea on the control-plane, by a patch, not a chart value.** The check
  installs the *published* chart, so it can use only what a release already
  has; the chart has no placement for Gitea and an Agent none for its
  sandboxes (#123 adds the latter). Kind keeps the control-plane's
  `NoSchedule` taint when a cluster has workers, so a Gitea that tolerates it
  is the only pod there: no sandbox, CI job or reviewer can land on its node,
  and both workers are free for them. Gitea's volume is node-local (Kind's
  StorageClass), so the workers stay cordoned until its first pod is placed.
- **The drained run resumes on its own node.** The checkpoint volume is the
  sandbox's claim on Kind's node-local StorageClass, so a resumed run must
  come back where it was. The check drains, waits for the Task to record the
  interruption, then uncordons, as a node back from maintenance; the Brief
  must still reach the app's release. A drained run moving to another node
  needs a network StorageClass, which is #363's manual item for #124.
- **A third check, not a change to install.** The install check stays the
  one-node path most installs take, with its images loaded; multinode is the
  same steps on three nodes with pulls, and runs as its own matrix job with
  90 minutes for the pulls and the drain.

## How we know it's done

`make check` (the shell test of `hack/multinode.sh`, `hack/check-workflows.sh`)
passes; Verify Release dispatched on a release (`gh workflow run
verify-release.yml -f tag=vX.Y.Z`) runs "Install the release on three Kind
nodes" green, its artifact holding the drain's evidence. That run is #363's.
