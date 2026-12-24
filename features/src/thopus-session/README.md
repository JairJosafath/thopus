# thopus-session

This folder shows in thopus that someone is at work in this devcontainer. thopus wrote it when it
scaffolded the code, as `.devcontainer/thopus-session/`, and `devcontainer.json` names it as
`./thopus-session`.

It installs a small program, the Session client, and starts it each time the devcontainer starts. The
client reads the repository's `.thopus.yaml`, registers a Session on the Unit it names, and sends a
heartbeat every 30 seconds.

**It never fails the build.** Without the client the devcontainer works as before; it only doesn't show up
as a Session. If the client wasn't installed, the build log says why, on lines that begin with
`thopus-session feature:`. If it was, and still no Session shows, look in `/tmp/thopus-session.log` in the
container.

## What it needs

The client must reach the cluster: with in-cluster credentials, or with a kubeconfig in `KUBECONFIG` or
`~/.kube/config` for the ServiceAccount `c4-session` of the project. That account can touch any Session in
its project.

## When a Session ends

When you stop the container, the client deletes its Session. That needs the `app` service in
`.devcontainer/compose.yaml`, which passes the stop signal on to it. A devcontainer without Connectors has
no such file. There, and after a crash, thopus marks the Session `Stale` two minutes after its last
heartbeat.

## Options

| Option | Default | Meaning |
| --- | --- | --- |
| `binaryUrl` | empty | Where to download the client for Linux; `${arch}` becomes `amd64` or `arm64`. thopus fills it in from the operator's `--session-binary-url`. |
| `version` | `latest` | The version for `go install`, used when `binaryUrl` is empty and Go is present. |
| `actor` | `human` | Who works here: `human` or `agent`. |
| `summary` | empty | One line about the work, shown on the Session. |
| `signerIdentity` | the Release workflow of thopus, on a `vX.Y.Z` tag | A regular expression for who may sign the checksums. A fork with releases of its own sets it. |
| `signerIssuer` | `https://token.actions.githubusercontent.com` | The OIDC issuer of the signer's certificate. |

## How the download is checked

The folder that serves the client must also serve a `SHA256SUMS` that lists it. Without one, or when the
checksum differs, the download is refused. Both come from the same place, so the checksum guards only the
way here.

The GitHub release signs its `SHA256SUMS` too, in `SHA256SUMS.sigstore.json`. With `cosign` on the
devcontainer's `PATH`, the signature is checked as well, and a wrong one is refused. Without `cosign`, or
from a place that serves no signature, such as the `/downloads/` of the UI, the build log says that the
signature was not checked, and the checksum alone decides.
