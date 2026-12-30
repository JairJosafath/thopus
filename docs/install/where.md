# Where can I run it?

thopus runs on a Kubernetes cluster, and you don't need to have one or know one. Your own
machine will do for a start.

![Three places to run thopus. On your machine, the quickstart makes a small cluster in Docker with one command. At your company, a colleague runs it and you only open its address. On a rented cluster, one script installs it, and someone who knows Kubernetes or your coding agent looks after it.](../drawings/three-places.svg)

## Choose

| | On your machine | Someone runs it for you | A rented cluster |
| --- | --- | --- | --- |
| Good for | Trying it, and apps of your own | A team | A team, when nobody has a cluster |
| You need | Docker, 4 CPUs, 8 GiB | An address and an account | A cloud account, a domain, a sign-in provider |
| Know Kubernetes? | No | No | Someone has to |
| It works | While the machine is on | Always | Always |
| It costs | The model | The model, and their cluster | The model, and the cluster's rent |
| Start with | [Quickstart](../getting-started/quickstart.md) | [Set up](../getting-started/set-up.md#2-make-a-project), step 2 | [Production install](../getting-started/dedicated.md) |

How far each is tested is in [Feature status](../reference/status.md).

## On your machine

One command brings everything along, and one takes it away again. It works on Linux, on a Mac and
on Windows with WSL, and nobody else can reach it. When the machine sleeps, so do the agents. After a restart,
`bash quickstart.sh --open` brings the UI back ([`after v0.34.1`](../reference/status.md)).

The apps are real, and their code can be [on GitHub](../guides/github.md) from the start. But a laptop is no
backup: what is only on the Git host inside goes with the cluster.

## Someone runs it for you

Ask whoever looks after your company's clusters. Send them [the requirements](requirements.md) and the
[production install](../getting-started/dedicated.md): one file to fill in and one command. You get an address, sign
in with your company's account, and do the rest in the browser.

## A rented cluster

Any managed Kubernetes that meets [the requirements](requirements.md) should do. Only Kind is on record: no
install on a cloud's own cluster is ([Feature status](../reference/status.md#installing-and-operating)).

Installing takes one command. Afterwards somebody updates the cluster, watches its bill and makes backups. If
nobody around you does that, a coding agent can help: [paste it the prompt](../getting-started/quickstart.md#let-your-own-agent-do-it)
and name your cluster. It shows its plan and asks before it changes anything. The cluster stays
[your responsibility](responsibility.md).

## What there isn't

| You might look for | Instead |
| --- | --- |
| thopus as a website where you sign up | There is none. Your code and keys stay with you |
| Docker alone, without a cluster | The quickstart: its cluster is inside Docker, and you never touch it |
| Your company's production cluster | [A cluster of its own](requirements.md#what-the-factory-trusts): whoever can make an app can run code there |

## Next steps

- [Quickstart](../getting-started/quickstart.md): four minutes, no key.
- [Why Kubernetes](../concepts/where-it-runs.md), if you wonder what it is for.
