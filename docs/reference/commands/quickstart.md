# quickstart.sh

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

Puts thopus on your machine, in a cluster of its own, and lets it build a first app.
[The quickstart](../../getting-started/quickstart.md) is the guide. On a cluster you have,
[install with Helm](../../getting-started.md) instead. [The script](../../../hack/quickstart.sh)
names the versions that it downloads.

## Options

| Command | What it does |
| --- | --- |
| `bash quickstart.sh` | bring the factory up, on the stand-in Agent |
| `bash quickstart.sh --key` | the same with real agents: asks for a model key |
| `bash quickstart.sh --open` | open the UI in your browser; installs first if nothing is here |
| `bash quickstart.sh --open git` | the built-in Git host's address and sign-in |
| `bash quickstart.sh --new-code` | a new setup link, for a lost password or an old code |
| `bash quickstart.sh --upgrade` | move the factory to this script's release |
| `bash quickstart.sh --status` | what the factory is doing |
| `bash quickstart.sh --down` | remove the cluster and the port-forwards |
| `bash quickstart.sh --dry-run` | print the commands instead of running them |

## Variables

Set one before the command, as in `THOPUS_UI_PORT=8090 bash quickstart.sh`.

| Variable | What it is | Default |
| --- | --- | --- |
| `THOPUS_VERSION` | the release to install | the one this script shipped with |
| `THOPUS_HOME` | where its files go | `~/.thopus` |
| `THOPUS_CLUSTER_NAME` | the Kind cluster's name | `thopus-quickstart` |
| `THOPUS_PROJECT` | the project's namespace | `webshop` |
| `THOPUS_UI_PORT` | the UI's port on localhost | `8080` |
| `THOPUS_GIT_PORT` | the built-in Git host's port on localhost, for `--open` git | `3000` |
| `THOPUS_REGISTRY` | where the chart and images are | `ghcr.io/jairjosafath/thopus` |
| `THOPUS_MODEL_KEY` | the model key, instead of asking for it; set, it means `--key` |  |
| `THOPUS_WAIT_MINUTES` | how long it waits for the images, the plan and the merge, each | 20, and 45 with a model key: a real planner takes 10 to 30 |
| `GHCR_USER`, `GHCR_TOKEN` | a user and a token for `THOPUS_REGISTRY`'s host, only for a registry of your own that wants a login (the published packages on GHCR need none): they log helm in and become the pull secret (`docs/getting-started/dedicated.md`) |  |

## What it does

One command from a machine with Docker to a factory that has taken an idea to a merged change, with no model and no token: a Kind cluster of its own, Agent Sandbox, the published chart with Gitea and its runners, and a Problem the stand-in Agent plans, implements and reviews; it ends when the first change is merged, and says how long that took. Given a model key, the same command does it with the chart's real Agents. It follows `docs/getting-started.md`, sections 1 and 2, and `docs/getting-started/quickstart.md`, step for step, after one question the guide doesn't ask: can the release's chart be pulled at all? A release that isn't published, or a registry that wants a login it wasn't given, end it there. So does a UI port that something else already uses.

To change anything in the UI you sign in. The first time that takes the setup link, `http://localhost:8080/#setup=CODE`, whose code works once, for 24 hours. The script prints the link on a terminal only, since other output may be kept in a file, and puts the code in no argument of a program: `--open` gives it to the browser in a page that only you can read, and removes that page at once. `--new-code` ends every sign-in, and nothing else is lost. `--upgrade` keeps your apps and what you set with Helm, except what this script sets for one machine; for a newer release, run `--upgrade` of that release's script.

The key, a Claude token from `claude setup-token` or an Anthropic API key, goes on stdin into Secret claude-credentials in thopus-system, which only the model proxy reads: the agents' sandboxes never hold it, and it is never in an argument or printed. Asked for without echo, or `THOPUS_MODEL_KEY`.

It touches nothing of yours: the cluster's kubeconfig is its own file (`THOPUS_HOME`/kubeconfig, never \~/.kube/config), what helm and kubectl keep goes into `THOPUS_HOME` too, helm never reads your Docker login, and kind, kubectl and helm are used from PATH when they are there, else downloaded once into `THOPUS_HOME`/bin at the versions that the script names and checked against their sha256. Docker keeps Kind's node image and its network, kind, after `--down`. Runs on Linux, macOS and WSL with bash 3.2 or later.
