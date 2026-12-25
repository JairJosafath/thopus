# Two gaps in the fence

**Goal:** An install closes more private ranges than the four, and a change
GitHub lets no agent make reaches a person at once. Issue #756. It only
tightens: nothing closed before opens.

## What was so

- **Ranges.** `model.PrivateRanges` was a fixed list of four. A pod, a service
  or the cluster's API at another private address, such as 100.64.0.0/10, was
  reachable from a sandbox, a CI job and a test environment on port 443.
- **GitHub workflows.** GitHub refuses a push that changes
  `.github/workflows/` from a token without the `workflows` permission, which
  the agents' App doesn't ask for. The runner pushes the proposal of a
  protected file first, so the round failed before any work was pushed, and
  the next round, told only of the push error, failed the same way: every
  round of the Task was lost (`maxRounds`, 3 by default), and that again on
  each try of the issue.

## Decisions

- **`closedRanges` only adds.** The four stay in code; the value and the flag
  `--closed-range` hold the rest. One list goes to every fence: agents, CI
  jobs, test environments, an `aws` machine's security group and the chart's
  runners.
- **What an entry may be:** an IPv4 block written from its first address,
  inside the four or the ranges that are never public sites (100.64.0.0/10,
  192.0.0.0/24, 192.0.2.0/24, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24,
  240.0.0.0/4). A public one is refused: it is a mistyped private range more
  often than a wish, and 0.0.0.0/0 would stop every agent. The chart and the
  manager refuse the same entries, with the same words.
- **100.64.0.0/10 is in the default.** Some clusters give pods and services
  these addresses, and no public site has one, so a new install is closed
  without knowing the setting. It is the chart's default and not the code's,
  so that `closedRanges: []` opens it again.
- **An upgrade keeps what works in the cluster.** The ranges are the
  exceptions of the one HTTPS rule. DNS (port 53), the model proxy and a Git
  host in the cluster have rules of their own, and NetworkPolicy rules add up.
  What an upgrade does cut is a Git host or registry outside the cluster at a
  100.64.0.0/10 address (Tailscale's), as one at a 10.0.0.0/8 address always
  was. The install guide says how to open it.
- **`clusterDNS` takes no more than before.** An address there opens port 53,
  so it stays inside the four.
- **A path only a person changes is a row of `model.CI`** (`PersonPaths`),
  set for GitHub Actions alone. Gitea and GitLab stay as they are.
- **The App doesn't get the `workflows` permission.** With it an agent's
  branch could run any workflow, with the repository's secrets, before a
  review.
- **Told first, then held.** problem.md and the implementer's prompt name the
  paths. The plan check refuses an agents' issue whose title or criteria name
  such a file. If an agent changes one anyway, the runner ends the round as
  `Blocked`, naming the files and the agent's reason, and pushes nothing: a
  half change would pass for the whole.

## Done when

- [x] No list of ranges leaves one of the four open, and DNS, the proxy and
  the Git host keep their rules: `TestPrivateRangesOnlyGrow756`,
  `TestClosedRangesReachEveryFence756`, `TestPublicRanges`,
  `TestSecurityGroupKeepsClosedRanges756`.
- [x] The chart and the manager take and refuse the same entries:
  `TestClosedRanges756`, `hack/chart-closed-ranges_test.sh`.
- [x] A round that changes a workflow on GitHub ends its Task and names the
  file: `TestRunImplementAsksAPersonForAWorkflow756`,
  `TestPersonPathsNote756`.
- [x] The planner and the implementer know before the work:
  `TestProblemWorkspaceProblemNamesWhatOnlyAPersonChanges756`, the #756 rows
  of `TestCheckPlan`, `TestImplementPromptNamesPersonPaths756`.
