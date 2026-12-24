# No designer (#737)

**Goal:** nothing in the product promises a designer that no Crew has.

**Why not build it:** the v5 [design team](design-team.md) was planned in October and never built.
The only part that landed was the Problem's `spec.agents.designer`, ahead of the rest, and the chart's
Agent for it. No Crew ever had the field, so nothing was taken out that could come back. Specs
came later and do the job: `status/needs-spec` has a `specWriter` write the design, and the
approved spec's criteria make the issue `status/ready`.

| Part | Now | After an upgrade |
| --- | --- | --- |
| The chart's `designer` Agent and `agents.designer` values | gone | the Agent an older chart made stays, on its old image: a Crew may name it. [Upgrade](../../install/upgrade.md#an-agent-designer-left-behind) says how to delete it. Values that still set it do nothing |
| `spec.agents.designer` on a Problem | unused, and says so; the default stays | a Problem that sets it stays valid: `v1beta1` loses no field and no default |
| `status/design` on a plan's issue | an ordinary issue: it needs acceptance criteria and is filed `status/ready` | a plan refused only for the label passes |
| `status/design` on an issue you file | left alone, as before; [Issue labels](../../reference/labels.md) says so and names `status/needs-spec` | the same |

**Done when:** `TestCheckPlan`'s two #737 cases and `TestSeedAppliesTheCatalogInPlace` (the chart's
Agents, and the old one kept) pass; both failed before. `test/compat` passes unchanged.
