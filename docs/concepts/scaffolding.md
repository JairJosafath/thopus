# Your repositories

Every part gets its code in a Git repository, or in a folder of one. thopus writes the
first version from templates, in layers. After that the code is yours.

![The layers of orders-api's folder in the repository webshop. The app, its machine size, its deployment, its database and its Domain are written once. The Standard, the rules for the code, follows the version you choose. thopus brings it by pull request and merges that when the checks are green.](../drawings/layers.svg "Grey layers are written once.")

## What a new repository contains

Each layer is a choice on the part, a `Unit`. These lines choose the layers of the
webshop's `orders-api`:

```yaml {filename="orders-api.yaml"}
spec:
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  connectorRefs: [postgres]
```

| Layer | Files it writes, for example |
| --- | --- |
| Framework | `app/main.py`, `tests/test_main.py` |
| Standard | `Makefile`, `ruff.toml`, `AGENTS.md`, the CI check |
| Compute | `deploy/k8s/compute.yaml` |
| Deployment | `Dockerfile`, `deploy/k8s/deployment.yaml` |
| Connector | `deploy/k8s/connector-postgres.yaml` |
| Domain, which the app names | `docs/agents/domain/webshop/` |

Two layers never write the same file: the part then fails with `LayerConflict`. Each
template has a fixed version, never a branch.

## What is written once

thopus writes these files one time. Add the Connector `postgres` to `payments-worker`
later, and its code doesn't change. The part's status says so:

```yaml
- type: Applied
  status: "False"
  reason: AddedAfterScaffold
  message: "Connectors added after the scaffold: postgres; scaffolding happens once"
```

File an issue instead, and an agent writes the code. [When a change takes
effect](configure-it.md#when-a-change-takes-effect) lists what else is set once.

## Standards keep following

A Standard is your coding rules: the checks, the CI and the guides for agents. Raise its
version in one place, and every part that uses it gets a pull request:

```yaml {filename="standard.yaml"}
spec:
  template:
    ref: v1.17.0
```

```sh
kubectl patch standard python-standard -n webshop --type merge --patch-file standard.yaml
```

| What happens | Then |
| --- | --- |
| The checks pass | thopus merges it, without asking you |
| The checks fail | The part's crew gets an issue to fix the code |
| You edited other lines of a file | Both changes are kept |
| You edited the same lines | Your file stays, and the part says `FilesBehind` until you choose |

To refuse an update, close its pull request. **What overrules it:** an upgrade of thopus sets
its own Standards to the versions it brings.

An agent may also change these files in one repository. That edit goes in a pull request
of its own, and merges once the reviewer approves it.

On AWS, a second set of files follows: [the operations settings](../guides/aws.md).

## Next steps

- [Bring your own repository](../adopt.md): start with code you have.
- [Write a template](../template-authoring.md): make a layer of your own.
