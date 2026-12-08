// The product's words (docs/plans/ui-v2-roles.md, decision 8; epic #566): one
// table from the factory's kinds and fields to the words a person reads. A
// Problem is an app, a Unit a part of it, a Problem's open context what thopus
// knows, and Needs you is Decisions. Kind names, condition reasons and spec. or
// status. fields show only in Advanced mode (D1), so every page outside it asks
// this table, and a later rename is one change here.

/** A thing's word, for one and for many. */
export interface Noun {
  one: string
  many: string
}

/**
 * The kinds a person meets outside Advanced, by kind name. Later steps add rows.
 * A crew of agents, its tasks and a person's session are the product's own
 * words (design.md); the other kinds show only in Advanced.
 */
export const KIND_WORDS: Readonly<Record<string, Noun>> = {
  Problem: { one: 'app', many: 'apps' },
  Unit: { one: 'part', many: 'parts' },
  // The operator's homes (#571): crews and agents are the product's own words.
  Crew: { one: 'crew', many: 'crews' },
  Agent: { one: 'agent', many: 'agents' },
  // Search or jump (#575): a crew's tasks and a person's session too.
  Task: { one: 'task', many: 'tasks' },
  Session: { one: 'session', many: 'sessions' },
}

/** Fields a person meets outside Advanced, by `Kind.path`. */
export const FIELD_WORDS: Readonly<Record<string, string>> = {
  'Problem.status.context': 'what thopus knows',
}

/** The places and controls of the shell: the roles, their navigation and Advanced mode. */
export const WORDS = {
  decisions: 'Decisions',
  myApps: `My ${KIND_WORDS.Problem.many}`,
  // What of each app is live and what changed (#573).
  shipped: 'Shipped',
  newApp: `New ${KIND_WORDS.Problem.one}`,
  health: 'Health',
  agentsAndModels: 'Agents & models',
  costAndPerformance: 'Cost & performance',
  advanced: 'Advanced',
  kubernetes: 'Kubernetes',
  advancedMode: 'Advanced mode',
  role: 'Role',
  roles: {
    owner: 'Idea owner',
    approver: 'Approver',
    operator: 'Operator',
  },
} as const

/**
 * The kinds of decision (decisions.ts), as the approver's Decisions names them:
 * a row's chip says one, a filter chip many (#569). Keyed by DecisionKind.
 */
export const DECISION_WORDS: Readonly<Record<string, Noun>> = {
  question: { one: 'Question', many: 'Questions' },
  specReview: { one: 'Spec', many: 'Specs' },
  heldChange: { one: 'Held change', many: 'Held changes' },
  deploy: { one: 'Deploy', many: 'Deploys' },
  suggestion: { one: 'Suggestion', many: 'Suggestions' },
  failedIssue: { one: 'Failed issue', many: 'Failed issues' },
  preference: { one: 'Preference', many: 'Preferences' },
  reshape: { one: 'Reshape', many: 'Reshapes' },
  request: { one: 'Request', many: 'Requests' },
  problemItem: { one: 'Question', many: 'Other questions' },
  trouble: { one: 'To fix', many: 'To fix' },
}

/** A kind's word, one or many by `count`; undefined for a kind that has none yet, which only Advanced shows. */
export function kindWord(kind: string, count = 1): string | undefined {
  const noun = KIND_WORDS[kind]
  if (!noun) return undefined
  return count === 1 ? noun.one : noun.many
}

/** A field's word, such as `fieldWord('Problem', 'status.context')`; undefined for one only Advanced shows. */
export function fieldWord(kind: string, path: string): string | undefined {
  return FIELD_WORDS[`${kind}.${path}`]
}

/** The word with its first letter in capitals, to start a sentence or a label. */
export function capitalized(word: string): string {
  return word.charAt(0).toUpperCase() + word.slice(1)
}
