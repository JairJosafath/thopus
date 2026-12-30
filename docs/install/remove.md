# Uninstall

One command removes thopus. You choose whether your projects and repositories go with it.

![Two ways to uninstall. One takes away thopus, its UI and the running Git host, and keeps projects, repositories and keys, so that installing again brings all back. The other deletes those too, and only a backup brings them back.](../drawings/what-stays.svg)

Feature status: [Not tested](../reference/status.md).

## What you need

Clone each repository you want to keep, or [back up](../operate/backup.md#back-up). A backup holds
no keys.

## After the quickstart

> [!CAUTION]
> This deletes the cluster with every app and repository in it, and doesn't ask.

```sh
bash quickstart.sh --down
```

The downloaded tools stay in `~/.thopus`, and Docker keeps the image `kindest/node` and the network `kind`. You can
delete all three.

## With one command

[`after v0.34.1`](../reference/status.md) For an install on a cluster. Press *Pause* on each app first: agents at work
would go on with nothing to look after them. Then, in your clone:

```bash
deploy/dedicated/uninstall.sh
```

It says what goes, what can't be made again and what stays. Then it asks, and does nothing without the word it
names. `install.sh` with the same file and version brings thopus back.

To delete the projects, repositories and keys too:

> [!CAUTION]
> Only a backup brings them back.

```bash
deploy/dedicated/uninstall.sh --delete-data
```

On v0.34.1 or older, or without a clone, [uninstall by hand](uninstall.md).

## What goes and what stays

| | Plain | With `--delete-data` |
| --- | --- | --- |
| thopus, the UI, the built-in Git host as a program | go | go |
| Projects, and their apps and crews | stay | go |
| Repositories, issues and packages on the built-in Git host | stay | go |
| Model keys, tokens and the UI's password | stay | go |
| Repositories on GitHub or GitLab | stay | stay |
| Apps that you deployed | stay | stay |
| [Agent Sandbox](uninstall.md#4-remove-agent-sandbox), which other programs may use | stays | stays |

## Clean up elsewhere

Whatever thopus could reach, it can still reach until you take it back:

| Where | What |
| --- | --- |
| The model's provider | revoke the key |
| GitHub, GitLab | delete the tokens, the webhooks and the agents' app |
| Your sign-in provider and DNS | delete the two clients and the host names |
| Slack, Linear, Jira, your cloud | delete the apps and keys, and look for rented machines |

## When it doesn't work

The script names what is left, and running it again is safe. If a project never finishes going away,
[look here](uninstall.md#a-namespace-stays-in-terminating).
