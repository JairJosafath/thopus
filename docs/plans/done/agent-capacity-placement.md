# Agent capacity follows the nodes, and sandboxes can be placed (#123)

## Goal

A fresh install's defaults suit a cluster with its own control plane, and
the one-node rig's tuning is the rig's own. How many agents work at once
follows the cluster's nodes, and an Agent (or the install) says which nodes
its sandboxes run on; the sandbox pod carries it, and the UI's agent slots
show the capacity in use.

## What was there

- `dist/chart/values.yaml` `manager.args` shipped `--max-agent-sandboxes=4`
  and `--sandbox-workspace-memory=3Gi`: one number for the whole install,
  and every workspace in memory, because on the Kind node checks writing to
  etcd's disk stall the API server.
- An Agent had `resources` and nothing else about where it runs; the sandbox
  pod (`internal/controller/task_sandbox.go`) had no node selector,
  tolerations, affinity or runtime class. A local TestEnvironment and the
  manager have all of them.

## Decisions

1. **Slots per node.** A new operator flag, `--agent-sandboxes-per-node`,
   gives each node a sandbox may run on that many agent slots; the cap is
   their sum (`model.AgentSlots`). `--max-agent-sandboxes` keeps its meaning
   and, set too, caps the sum. Why per node and not "no limit": an
   unschedulable sandbox waits Pending with its run's deadline ticking, and
   the operator has nothing that notices it, so the slot gate stays the place
   a Task waits, with `WaitingForSlot`, longest waiter first. A per-node
   number is one a user can size from a node's size and an Agent's requests.
2. **Which nodes count.** Ready, not cordoned, the install placement's
   nodeSelector matching its labels, and every NoSchedule or NoExecute taint
   tolerated by the install placement's tolerations
   (`SandboxPlacement.fits`). Affinity and the RuntimeClass are not weighed:
   counting them right is the scheduler's job, and a slot too many only means
   a sandbox waits Pending a little. An Agent's own placement is not counted
   apart: slots are the install's, shared across Agents and projects. A node
   added adds slots, a node lost or cordoned takes its own away (#124).
   The operator reads Nodes (get, list, watch) through its cache for this.
3. **Placement on the Agent and the install.** `AgentSpec` gets
   `nodeSelector` (at most 16), `tolerations` (at most 16), `affinity` and
   `runtimeClassName`, as a local TestEnvironment spells them; an external
   Agent may set none (a new CEL rule; no stored object has the fields, so
   no object that validated before fails). The install's default is the
   operator's `--sandbox-placement`, a JSON object of the same four fields,
   parsed strictly so a typo stops the operator instead of putting sandboxes
   anywhere. Each field an Agent sets replaces the install's field, whole:
   tolerations are not merged, so an Agent can drop a toleration the install
   gives.
4. **The chart.** A top-level `agentSandboxes` block: `perNode: 2`, `max: 0`,
   `workspaceMemory: ""` and `placement`, rendered as flags before
   `manager.args`, so a flag an existing install keeps in `manager.args`
   still wins (Go's flag package takes the last). Two per node: the chart's
   implementer asks for one CPU and 2Gi, and a node of four CPUs and 16GiB
   holds two with room for its other pods. Workspaces are on the node's disk.
5. **The rig keeps its tuning where it sets it.** `config/manager` (the
   rig's `make deploy`) already sets `--max-agent-sandboxes=4` and
   `--sandbox-workspace-memory=3Gi` itself. `hack/quickstart.sh`, which
   installs the chart on one Kind node, sets
   `agentSandboxes.perNode=0,agentSandboxes.max=4,agentSandboxes.workspaceMemory=3Gi`.
6. **The UI.** `ui/health.mjs` reads the three flags from the operator's
   pod and counts the nodes it already lists the same way, returning
   `maxSandboxes`, and `perNode` and `slotNodes` when slots are per node, or
   `unlimited`. The Agent slots panel says how many and why; the stat shows
   `running/slots`, or just running when nothing limits them.

## Steps and how we know they're done

- [x] API fields and the CEL rule; `make manifests generate`, the chart's CRD
      and role regenerated. Envtest: each field on an external Agent is
      refused (`agent_external_test.go`).
- [x] The sandbox pod carries the placement, the Agent's fields replacing
      the install's (`TestBuildSandboxPlacement`); `--sandbox-placement`
      parsing (`TestParseSandboxPlacement`); which nodes count
      (`TestSandboxPlacementFits`).
- [x] Slots per node: `model.TestAgentSlots`; envtest under the generated
      role, with Nodes added, tainted, not ready and cordoned
      (`task_slots_test.go`).
- [x] The chart's defaults and flags (`test/chart/agent_sandboxes_test.go`),
      the quickstart's tuning (`hack/quickstart_test.sh`).
- [x] The UI's count (`ui/test/health.test.mjs`) and caption
      (`ui/src/model/slots.test.ts`).
- [x] Evidence: `docs/screenshots/123-agent-capacity-placement.txt`.

## Left for a person

Only a cluster of more than one node shows sandboxes landing on the labelled
pool and the slots following nodes as they come and go; that check belongs
with the multi-node release check (#125, #363). CI runner pods keep their own
placement (a local TestEnvironment's, and the pools'); this change places
agent sandboxes only.
