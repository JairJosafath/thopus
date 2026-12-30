// A demo app stopped by a setup fault, for the tests (#919): the operator waits
// for something nobody but whoever runs thopus can make, and no planner asked
// anything. The phase is NeedsInput, as for a planner's question; the
// condition's reason is NotFound (operatorNeedsInput, internal/controller/problem_round.go).

import type { StoryData } from '../k8s/sources'

/** What the operator says of the things it waits for, as its errNeedsInput sentences have it. */
export const SETUP_FAULTS = [
  'Secret claude-credentials of Agent planner is missing: make it in namespace thopus-system with the token its agents use',
  'Agent planner is missing: make it in namespace webshop',
  'GitProvider git is missing: make it in namespace webshop',
  'No Framework is installed in namespace webshop: install the catalog',
]

/** Puts one of the demo's apps in the operator's own wait, as before its first round. */
export function setupFault(data: StoryData, app: string, message: string): void {
  const problem = data.problems.find((p) => p.metadata.name === app)!
  problem.status = {
    ...problem.status,
    phase: 'NeedsInput',
    conditions: [{ type: 'NeedsInput', status: 'True', reason: 'NotFound', message }],
  }
}

/** What the operator says while a name the app needs is being freed (inTheWay, internal/controller/problem_workspace.go). */
export const REMOVAL_WAIT =
  'Task loyalty-points-plan-1 has a name the Problem needs and is being removed: the Problem goes on by itself once it is gone'

/** Puts one of the demo's apps in a wait that ends by itself (#922): made again under the name of one just deleted. */
export function removalWait(data: StoryData, app: string): void {
  const problem = data.problems.find((p) => p.metadata.name === app)!
  problem.status = {
    phase: 'Planning',
    round: 1,
    conditions: [{ type: 'NeedsInput', status: 'False', reason: 'WaitsForRemoval', message: REMOVAL_WAIT }],
  }
}
