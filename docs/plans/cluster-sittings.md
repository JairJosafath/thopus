# The checks on a cluster: what CI takes, and what stays a person's

Part of #361, with #363, #367, #370, #371 and #601. Written 2026-12-24.

**Status: built, and run on no cluster yet.** The scripts pass on faked `kubectl`, `helm`, `docker`, `curl`
and `claude`. The first run of *Cluster Checks* on a release is their real test.

## Goal

Every check of these issues that needs no person runs on GitHub's runners. The rest are sittings of
`hack/manual.sh`, split by what a person must have, each done in one go.

## Who does what

| Check | Where |
| --- | --- |
| Accept and Decline on a label with `&` (#370) | CI, `requests`: a fake Linear, and a browser that clicks in the UI |
| An external Agent from offer to merge (#371) | CI, `outside`, with the release's client, and `outside-claude`, with the real Claude Code on a scripted model; sitting `cluster`, with a real model |
| `crewDefaults` and approval (#747) | CI, `approval`, on a new app; sitting `model`, on a part a planner adds later |
| The chart's homeserver (#361) | CI, `matrix`, over its API; sitting `cluster`, in Element |
| An image runner and `ImageRunner` (#751) | CI, `image-runner`, with the guide's own Deployment |
| Backup and restore on a second cluster (#745), the chat homeserver with it (#754) | CI, `backup` and `restore` |
| The chart refuses an upgrade across an API break (#754) | CI, `across-break` |
| Uninstall leaves nothing in Terminating | CI, `uninstall` |
| The chart's old Agent `designer` (#750), `helm rollback` | CI, `upgrade` and `rollback` |
| Drained Gitea, Go cache and Pod Security, a deleted project (#363) | CI, `gitea-moves`, `go-cache`, `project-gone` |
| A public Git host (#363), the first report (#367) | Sitting `factory`: only a real factory has them |
| The lean approach on a real model (#601) | Sitting `model` |
| "Set up with an AI agent" (#361) | Sitting `setup` |

## Decisions

- **A workflow beside Verify Release, not steps in it.** `cluster-checks.yml` has five jobs of its own. They run at
  the same time as the release's other checks, and need no permission but to read the code.
- **It checks code that no release has yet.** Else no check would run before the next release, and a mistake in
  one would show only then. Without a tag, `hack/checkout-release.sh` makes the next release for the run alone: the
  images and the chart, under their real names, in a registry on the runner that the Kind nodes ask before
  ghcr.io. So `hack/quickstart.sh`, helm and the operator do what they do for a user, and a release before it
  still comes from ghcr.io. Loading images into each node instead would leave the chart and the pulls untested.
  Its version is the next patch, so `rollback` runs, or the API break that waits in `test/compat/breaks.txt`.
- **Shared storage is a folder of the runner.** Each Kind node mounts it, and static volumes with no node of
  their own point at it. To a pod that is what a network StorageClass gives: the volume follows it to
  another node. How a real network disk detaches and attaches is not seen.
- **The fake tracker is the adapter tests' own**, `lineartest`, served by `hack/fake-linear`. A
  headless Chromium clicks Accept and Decline, and the check then reads what the page wrote.
- **Claude Code is real, its model is a script (#371).** `outside-claude` runs the version the agents' image pins,
  with the guide's MCP server, against `hack/fake-model`, so the job holds no key. It shows that Claude Code finds
  the server, calls its tools and reads their answers, not that a model would choose them.
- **A check says skip when the release lacks the field**, so an older release can still be checked.
- **The codeword (#601).** A resumed session is proved by what it knows: the first turn says a random word
  that is in no file, and the second must write it. The runner's log says whether it resumed or fell back.
- **The restored chat is proved by a person's old password (#754).** The check signs in with it on the new
  cluster, in the old room, and only an answer newer than its question counts.
- **`across-break` starts at the release under the newest break**, not at the one before the release: the guard
  is about that install. It has a cluster of its own, since nothing is left to use after it.
- **`setup` makes no cluster.** The person's agent does, and is asked to remove it, since that is the thing tested.

## How we know it's done

*Cluster Checks* is green on a release, and each sitting's evidence is in `docs/screenshots/manual/`. Until then
[status.md](../reference/status.md) says no more than it does today.
