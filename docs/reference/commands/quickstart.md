# quickstart.sh

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

The script behind the [quickstart](../../getting-started/quickstart.md). This is what
`--help` prints. On a cluster of your own, [install with Helm](../../getting-started.md) instead.
[The script](../../../hack/quickstart.sh) has the versions it downloads.

One command from a machine with Docker to a factory that has taken an idea to a merged change, with no model and no token (#53, #610): a Kind cluster of its own, Agent Sandbox, the published chart with Gitea and its runners, and a Problem the stand-in Agent plans, implements and reviews; it ends when the first change is merged, and says how long that took. Given a model key, the same command does it with the chart's real Agents. It follows `docs/getting-started.md`, sections 1 and 2, and `docs/getting-started/quickstart.md`, step for step, after one question the guide doesn't ask: can the release's chart be pulled at all? A release that isn't published, or a registry that wants a login it wasn't given, end it there.

- `hack/quickstart.sh`: bring the factory up, on the stand-in Agent
- `hack/quickstart.sh --key`: the same with real agents: asks for a model key
- `hack/quickstart.sh --status`: what the factory is doing
- `hack/quickstart.sh --down`: remove the cluster and the port-forward
- `hack/quickstart.sh --dry-run`: print the commands instead of running them

The key, a Claude token from `claude setup-token` or an Anthropic API key, goes on stdin into Secret claude-credentials in thopus-system, which only the model proxy reads: the agents' sandboxes never hold it, and it is never in an argument or printed. Asked for without echo, or `THOPUS_MODEL_KEY`.

It touches nothing of yours: the cluster's kubeconfig is its own file (`THOPUS_HOME`/kubeconfig, never \~/.kube/config), and kind, kubectl and helm are used from PATH when they are there, else downloaded once into `THOPUS_HOME`/bin at the versions below and checked against their sha256. Runs on Linux, macOS and WSL with bash 3.2 or later.

- `THOPUS_VERSION`: the release to install (default: the one this script shipped with)
- `THOPUS_HOME`: where its files go (default \~/.thopus)
- `THOPUS_CLUSTER_NAME`: the Kind cluster's name (default thopus-quickstart)
- `THOPUS_PROJECT`: the project's namespace (default webshop)
- `THOPUS_UI_PORT`: the UI's port on localhost (default 8080)
- `THOPUS_REGISTRY`: where the chart and images are (default ghcr.io/jairjosafath/thopus)
- `THOPUS_MODEL_KEY`: the model key, instead of asking for it; set, it means `--key`
- `THOPUS_WAIT_MINUTES`: how long it waits for the plan and for the merge (default 20, and 45 with a model key: a real planner takes 10 to 30)
- `GHCR_USER, GHCR_TOKEN`: a user and a token for `THOPUS_REGISTRY`'s host, only for a registry of your own that wants a login (the published packages on GHCR need none): they log helm in and become the pull secret, as the chart's README says
