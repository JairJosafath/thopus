# Quickstart: the whole loop without a token

[hack/quickstart.sh](../../hack/quickstart.sh) does what this page says in
one command, on a Kind cluster of its own: it installs the release as
[1. Install the factory](../getting-started.md#1-install-the-factory) does, then
runs the stand-in Brief below, and opens the UI. `hack/quickstart.sh --down`
removes all of it. To do it by hand on a cluster of yours, install the
factory first; no token is needed.

## Without a token

To watch the loop before making the token Secret, name Agent `stand-in` for
every role; the install runs without the Secret, and the model proxy's pods
are ready without it. [config/samples/problem/stand-in.yaml](../../config/samples/problem/stand-in.yaml)
does that in `webshop`. The stand-in reads only the catalog: it adds Container
`stand-in-demo` on the first Framework a Deployment ships, `go-cli` with
`gitea-release`, releases it and files one issue for it, and the Container's
Crew picks the issue up. It plans in a minute or so:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait brief/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get thopus
```

The stand-in implements and reviews the issue, and once it is merged the
Crew releases the app as in [Release a Brief's app](briefs.md#release-a-briefs-app): it files "Prepare
v0.1.0", the stand-in does that too, the Crew tags `v0.1.0`, and the release
run puts the binaries and `SHA256SUMS` on the Gitea release of
`webshop/stand-in-demo`. That takes about half an hour. The factory's
*Verify Release* run checks it does for every minor release on its own, and
for a patch when a human dispatches it:

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get brief stand-in-demo
kubectl -n webshop get brief stand-in-demo -o jsonpath='{range .status.apps[*]}{.container}: {.message}{"\n"}{end}'
```

To have its releases on GitHub too, name it in the Brief's `spec.releases`, as
step 2 of [Release a Brief's app](briefs.md#release-a-briefs-app) says, with a repository and token of yours.
Deleting a Brief keeps what it made; `kubectl -n webshop delete brief,container
stand-in-demo` removes the Container and its Crew too.
