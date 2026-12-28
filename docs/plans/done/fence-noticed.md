# Plan: thopus notices a cluster that ignores its fence

Issue [#778](https://github.com/JairJosafath/thopus/issues/778).

## Goal

On a cluster whose network plugin ignores NetworkPolicies, a person sees it without running anything by hand. On one
that enforces them nothing changes and nothing is asked. A check that couldn't run never looks like an open fence.

## What happened before

The API server takes a NetworkPolicy whether or not anything enforces it. The docs asked a person to test the cluster
before the install. Nobody who skipped that ever heard of it, and agents ran with a real credential beside every
service of the cluster.

## Decisions

| # | Topic | Decision | Why |
| --- | --- | --- | --- |
| D1 | How to know | Ask the cluster: one pod listens, one dials it under no policy (the control), one dials it under the agents' own (the fenced one). | Plugins don't say what they enforce, and a list of plugins by name would be wrong the day one gets a setting. |
| D2 | The policy | Built by the functions that build the agents' (`fencePolicySpec`, `fenceEgress`), the install's `closedRanges` included, without the Git host's namespaces. The listener is on port 8080, which that policy opens to nobody. | A policy of its own could be enforced where the agents' isn't. |
| D3 | What proves what | The fenced pod got through: open. It didn't and the control did: enforced. All else: thopus can't tell, and says why. | A refusal alone also comes from a broken network, a slow image or a full node. |
| D4 | Got through | The listener's one-off word came back. | A service mesh's proxy accepts every connection in the pod itself. |
| D5 | A plugin that is late | The pods dial for half a minute and only the last three tries count. | Some apply a policy seconds after a pod starts. Those do enforce it. |
| D6 | The same node | The fenced pod runs on the control's node, through the scheduler. The listener must still run at the end. | Else a broken network between two nodes, or a listener that died, would read as a policy. |
| D7 | The pods | The operator's own image, pull policy and pull Secrets, in its own namespace, placed as agents are. Pod Security `restricted`, no ServiceAccount token, 10m CPU and 32Mi, five minutes at most. Deleted after each check, and owned by the operator's pod. | Nothing new to pull or mirror. The operator already may make pods and policies, so its role gets nothing. |
| D8 | When | At the operator's start, then every hour (`--fence-check-interval`). Ten minutes after a check at the earliest when a node an agent may use joined or its kubelet changed. Every five minutes while the fence is open. A minute after a check that couldn't tell, five from the third on. | Nothing in the API says that a plugin was replaced. A repair should show within minutes. With no node for an agent an answer stands, so the check never makes an autoscaler add one. |
| D9 | A check that couldn't tell | Keeps the last answer. The third in a row turns *enforced* into *couldn't check*. An open fence stays open until a check finds it closed. | One slow pull is no news. Silence must not close a fence. |
| D10 | Where it says it | `FenceEnforced` on every Project, written by the Project reconciler alone: `Enforced`, `NotEnforced`, `Checking`, `CouldNotCheck`, `CheckOff`. The checker reads the last answer back from there after a restart. | The CRDs are the truth. No store of its own. |
| D11 | "Needs you" | One item for the install, first in the list, under *Your cluster*, for `NotEnforced` and, in other words, `CouldNotCheck`. The UI makes it from the Projects. | Ten projects on one cluster are one question. |
| D12 | Agents on an open fence | A setting, `--unfenced-agents`. `run`, the default: they run, and each Task whose agent did gets the condition `Fenced` False, which stays, and a Warning Event. `hold`: none starts or resumes until a check found the policies enforced. | See below. |
| D13 | What `hold` waits for | *Enforced* and nothing else: not checked yet and couldn't check hold too. The gate is in `NextTaskStep`, after a pause and before the budgets. A run under way goes on. | Who chooses `hold` wants proof. One place serves every kind of Task. |
| D14 | Agents outside the cluster | Never held, never marked. | They have no fence to miss. |
| D15 | Turning it off | `--fence-check=false`; the condition says so. With `hold` the operator and the chart refuse it. | A cluster that forbids such pods must be able to. With `hold`, no agent would ever start. |

### Why agents run by default

Both answers can be defended, so it is a setting. Holding by default would stop working installs on the day they
upgrade, Kind clusters of an old version and people who know their cluster among them, and would stop them for a check
that merely couldn't run. The danger isn't new with the upgrade; knowing it is. What must not happen is that it goes
unnoticed, and it can't: the item is first under *Needs you*, and every Task that ran unfenced says so for good. Whoever
runs agents beside things that matter sets `hold`; the production page says so.

## What it doesn't find

- It looks at one node at a time. A plugin that is broken on one node of many can be missed until a check lands there.
- It finds out whether policies are enforced, not whether the agents' names every range it should (#756).
- The seconds between a sandbox's start and a late plugin's policy.
- CI and test environment pods are fenced by policies of the same plugin. The item covers them; `hold` holds agents
  only.

## Steps

1. The rules in `internal/model/fence_check.go`: the verdict, when to look, the words. Table tests.
2. `internal/fenceprobe`, what the pods run, as `/manager fence-probe`.
3. `FenceChecker` in `internal/controller/fence_check.go`, the Project's condition, the Task's gate and record. Envtest
   specs that stand in for the kubelet.
4. The flags, the chart's `fenceCheck`, kustomize, and the checks in `hack/`.
5. The UI's item.
6. The docs.

## Done when

- The specs of *Fence check* and *Fence answer* and the `778` tests pass, and `make check` does.
- Evidence is in [`docs/screenshots/778-*`](https://github.com/JairJosafath/thopus/tree/a7dccf8ef7085bb48115934abb4d82a2232f3fad/docs/screenshots). No real cluster was asked: agents don't touch one.
