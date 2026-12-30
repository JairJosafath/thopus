# Try an install with the stand-in

For people who know Kubernetes, at your own risk. The stand-in is an agent that follows a script. It takes an idea to a
release without a model key, so it shows that an [install with Helm](../getting-started.md) works.

The [quickstart](quickstart.md) runs it for you. You don't need this page after it.

## What you need

`kubectl`, pointing at the cluster, and the clone that the install made.

## Without a token

[stand-in.yaml](../../config/samples/problem/stand-in.yaml) names Agent
`stand-in` for every role. It adds one Unit, `stand-in-demo`, on `go-cli` with
`gitea-release`, and files one issue:

```bash
kubectl apply -f config/samples/problem/stand-in.yaml
kubectl -n webshop wait problem/stand-in-demo --for=jsonpath='{.status.phase}'=Planned --timeout=15m
kubectl -n webshop get thopus
```

Once the change is merged, the crew tags `stand-in-demo/v0.1.0`, and CI puts
the program and its `SHA256SUMS` on the Gitea release. That takes about half an
hour:

```bash
kubectl -n webshop wait crew/stand-in-demo --for=jsonpath='{.status.lastRelease.run}'=Succeeded --timeout=60m
kubectl -n webshop get problem stand-in-demo
kubectl -n webshop get problem stand-in-demo -o jsonpath='{range .status.apps[*]}{.unit}: {.message}{"\n"}{end}'
```

Deleting the Problem removes its Unit and Crew. The repository stays:

```console
$ kubectl -n webshop delete problem stand-in-demo
```

## Next steps

- [Give the agents a model](../getting-started.md#2-the-agents-token).
- [Build an app by hand](first-app.md).
