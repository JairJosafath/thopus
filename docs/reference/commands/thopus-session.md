# thopus-session

<!-- Made from what the command prints: change it there, then run `go run . commands` in docs/site. -->

`run` and `start` are for a devcontainer. `adopt` and `report` run wherever you are:
[Adopt a repository](../../guides/adopt.md) and [Control cost](../../operate/cost.md) use them.
`THOPUS_SESSION_ACTOR` and `THOPUS_SESSION_SUMMARY` in the environment are the defaults of
`-actor` and `-summary`.

```text
thopus-session registers the work in a devcontainer as a Session on its Unit.

Usage:
  thopus-session run   [flags]   register a Session and keep it alive until stopped
  thopus-session start [flags]   the same, in the background; never fails (for postStartCommand)
  thopus-session adopt [flags]   read a repository you already have and propose the model that adopts it
                                (thopus-session adopt -h; it talks to no cluster)
  thopus-session report [flags]  write the factory's numbers over a period as a page and a JSON document
                                (thopus-session report -h; it reads the cluster and changes nothing there)
```

A flag takes one dash or two: `-name` and `--name` are the same.

## Flags of run and start

### `-actor`

string, default `human`

Who is working: agent or human

### `-heartbeat`

duration, default `30s`

How often to report in

### `-identity`

string

Path to the repository's .thopus.yaml (default: the nearest one above the working directory)

### `-kubeconfig`

string

Paths to a kubeconfig. Only required if out-of-cluster.

### `-log-file`

string, default `/tmp/thopus-session.log`

Where start writes the background client's log

### `-summary`

string

One line about the work

## thopus-session adopt

```text
thopus-session adopt reads a repository you already have and proposes the model
that has the factory adopt it. It applies
nothing and talks to no cluster.

Usage:
  thopus-session adopt --project <namespace> --git-provider <name> [flags] > model.yaml

It prints the model as YAML: a hand-written Problem, the Unit that adopts the
repository with the check command and the CI checks it found, and a Crew that
holds every change for a person. On standard error it says what to do next,
what it could not tell, and the .thopus.yaml to commit to the repository's
main first: that file is how the repository's owner says the project may work
there.
```

### `-dir`

string, default `.`

The repository's clone

### `-git-provider`

string

The project's GitProvider, as kubectl -n `<project>` get gitproviders names it (required)

### `-host`

string

The Git host the factory finds the repository on, which names its CI checks: gitea or github (default: what the GitProvider's name or the clone's origin says)

### `-name`

string

The Unit's name, which is the repository's (default: the clone's folder)

### `-problem`

string

The Problem it is part of (default: the project's name)

### `-project`

string

The project's namespace (required)

### `-write-identity`

boolean

Write .thopus.yaml into the clone, for you to commit and push to main

## thopus-session report

```text
thopus-session report writes the factory's numbers over a period as one page and
one JSON document: the Tasks that merged and
failed, who wrote the code, how long a merged Task took and what it cost, and
what the Scorers found. It reads the Tasks and Units of the cluster your
kubeconfig names, and changes nothing there. Without --namespace that is one
list of each over the whole cluster, which you must be allowed to make.

Usage:
  thopus-session report --name <release tag> [--from <time>] [--to <time>] [flags]

It writes <dir>/<name>.md and <dir>/<name>.json, over a report of that name
if there is one. A release's report runs from the end of the report before
it, so give that report's "to" as --from and no Task is counted twice:

  thopus-session report --name v0.5.0 --from 2026-10-06T12:00:00Z --to 2026-11-05T12:00:00Z

The report is made to be published, so it names nothing of the cluster: no
project, repository, Task, Agent or Scorer, and no model but the public ones.
--names adds the names, with each merged Task and its pull request, so that a
reader can check the numbers. Give it when every project counted is public.
--namespace chooses the projects that count.

The cost per merged Task is set beside the period before's: the
report in --dir whose "to" is this one's --from, which is the report before
when each takes the one before's "to" as its --from. With no such report
there, the period before runs from the first Task; a report with no --from
has none. To judge a change such as a Standard's new version, split at it
instead, and the Tasks that finished up to it are set beside the ones that
began work after it:

  thopus-session report --name v0.6.0 --from 2026-11-05T12:00:00Z \
    --split-at 2026-11-20T09:00:00Z --split-name "Standard go-service v2.1.0"

With --usage it adds what the install used over the period, for its cost:
the nodes' hours by instance
type, the baseline the release's pods request, the agents' sandbox hours from
the Tasks' runs, the CI runners' pod hours and the volumes' GiB. It reads the
nodes, pods, persistent volumes and Services of the whole cluster too. With
--prices, a file of your own prices (deploy/dedicated/prices.example.yaml),
it adds a month's estimate to set beside the bill:

  thopus-session report --name 2026-11 --from 2026-11-01T00:00:00Z --to 2026-12-01T00:00:00Z \
    --usage --prices prices.yaml

The name, the period, the split, the directory and the prices are checked
before the cluster is read: a name that is no name, a period that ends after
now, a split outside the two periods, a directory that can't be one, or a
prices file that can't be read, writes nothing.
```

### `-baseline-namespaces`

string, default `thopus-system,gitea`

The namespaces of the release's own pods, comma-separated: their requests are the baseline

### `-dir`

string, default `docs/results`

The directory the repository keeps its reports in

### `-from`

string

The period's beginning, RFC 3339: the Tasks that finished after it (default: from the first Task)

### `-kubeconfig`

string

Paths to a kubeconfig. Only required if out-of-cluster.

### `-name`

string

What the period is called: the release's tag (required)

### `-names`

boolean

Name the projects, repositories, merged Tasks, Agents, Scorers and models (default: the report names none)

### `-namespace`

string

The projects to count, by namespace and comma-separated (default: the whole cluster, in one list of the Tasks and one of the Units, which needs the right to list both in every namespace)

### `-prices`

string

A YAML file of your own prices, per instance type hour, volume GiB-month and load balancer month, to add a month's estimate (needs `--usage`)

### `-split-at`

string

Compare the cost per merged Task at this time, RFC 3339, such as when a Standard's new version merged, instead of at the period before (needs `--split-name`)

### `-split-name`

string

What `--split-at` is, as the report names it: "Standard go-service v2.1.0"

### `-to`

string

The period's end, RFC 3339, no later than now: the Tasks that finished up to and at it (default: now)

### `-usage`

boolean

Add what the install used over the period, for its cost: node, sandbox and CI runner hours, the baseline's requests, volumes and load balancers (needs `--from`; reads the whole cluster)
