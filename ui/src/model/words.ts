// The product's words (docs/plans/done/ui-v2-roles.md, decision 8; epic #566): one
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

/**
 * The kinds only Advanced shows a page of (#572, D1), in the plain words a
 * sentence outside Advanced uses when it has to mention one: a Unit's Standard
 * is its quality standard, its DeployTargets where it ships. Lower case, as a
 * common noun; never a link or a heading of its own outside Advanced.
 */
export const PLAIN_WORDS: Readonly<Record<string, Noun>> = {
  Project: { one: 'project', many: 'projects' },
  Standard: { one: 'quality standard', many: 'quality standards' },
  Framework: { one: 'tech stack', many: 'tech stacks' },
  Connector: { one: 'service it connects to', many: 'services it connects to' },
  Compute: { one: 'machine size', many: 'machine sizes' },
  Deployment: { one: 'way to deploy', many: 'ways to deploy' },
  Bundle: { one: 'starter kit', many: 'starter kits' },
  Domain: { one: 'industry template', many: 'industry templates' },
  GitProvider: { one: 'Git host', many: 'Git hosts' },
  DeployTarget: { one: 'environment', many: 'environments' },
  TestEnvironment: { one: 'test environment', many: 'test environments' },
  Benchmark: { one: 'agent comparison', many: 'agent comparisons' },
  Chat: { one: 'chat', many: 'chats' },
  Sandbox: { one: 'agent sandbox', many: 'agent sandboxes' },
  Secret: { one: 'secret', many: 'secrets' },
}

/**
 * Whether a kind's page shows outside Advanced (#572): the kinds with a word
 * (an app, a part, a crew, an agent, a task, a session). Every other kind's
 * page, its object link and its name are Advanced's alone.
 */
export function hasPage(kind: string): boolean {
  return kind in KIND_WORDS
}

/** A kind as a person reads it outside Advanced: its word, else its plain words; the kind itself for a kind neither table has. */
export function plainKind(kind: string, count = 1): string {
  const noun = KIND_WORDS[kind] ?? PLAIN_WORDS[kind]
  if (!noun) return kind
  return count === 1 ? noun.one : noun.many
}

/** Every kind either table words, longest first so GitProvider wins over a shorter name. */
const WORDED = [...Object.keys(KIND_WORDS), ...Object.keys(PLAIN_WORDS)].sort((a, b) => b.length - a.length)
const KIND_IN_TEXT = new RegExp(`(\\b[Aa]n? )?\\b(${WORDED.join('|')})(s|es)?\\b`, 'g')

/**
 * A sentence the factory's model wrote with kind names (lifecycle.ts' next
 * steps, a timeline, a hint), in the product's words for a page outside
 * Advanced (#572): "Its Problem webshop is paused" reads "Its app webshop is
 * paused". A kind name that starts the sentence keeps its capital. Only a
 * capitalised kind name is one: "a problem" and "a standard" are English.
 */
export function plain(text: string): string {
  return text
    .replace(FIELD_IN_TEXT, (_match: string, path: string, at: number) => {
      const words = fieldWords(path)
      // "in its spec.deploy entry" or "the Problem’s spec.releases" already say whose.
      const owned = /(?:\b(?:its|the|their|this|that|a|an)|’s|'s)\s$/.test(text.slice(Math.max(0, at - 8), at))
      return owned ? words : `its ${words}`
    })
    .replace(
      KIND_IN_TEXT,
      (_match: string, article: string | undefined, kind: string, plural: string | undefined, at: number) => {
        const word = plainKind(kind, plural ? 2 : 1)
        // "a Problem" is "an app": the article follows the word.
        const a = article ? `${article[0]}${/^[aeio]/.test(word) ? 'n' : ''} ` : ''
        return a ? a + word : startsSentence(text, at) ? capitalized(word) : word
      },
    )
}

/** A spec. or status. field as a sentence names one, such as spec.releases[].requests or status.lastRelease. */
const FIELD_IN_TEXT = /\b((?:spec|status)(?:\.[a-zA-Z]+(?:\[\])?)+)/g

/** A field's last name in words: spec.sessionTokenLimit is "session token limit". */
function fieldWords(path: string): string {
  const last = path.split('.').pop()!.replace('[]', '')
  return last.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase()
}

/** Whether `at` starts a sentence of `text`: its start, or after a full stop, a colon or a line break. */
function startsSentence(text: string, at: number): boolean {
  return at === 0 || /[.!?:]\s+$|^\s+$|\n\s*$/.test(text.slice(Math.max(0, at - 3), at))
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
  // The factory's page and the person's (#933).
  settings: 'Settings',
  accountSettings: 'Account settings',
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
  planReview: { one: 'Plan', many: 'Plans' },
  specReview: { one: 'Spec', many: 'Specs' },
  heldChange: { one: 'Held change', many: 'Held changes' },
  deploy: { one: 'Deploy', many: 'Deploys' },
  suggestion: { one: 'Suggestion', many: 'Suggestions' },
  failedIssue: { one: 'Failed issue', many: 'Failed issues' },
  preference: { one: 'Preference', many: 'Preferences' },
  reshape: { one: 'Reshape', many: 'Reshapes' },
  template: { one: 'Template', many: 'Templates' },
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

/**
 * A word the planner wrote as one, such as a context file's kind
 * ExternalSystem, as a person reads it: "External system" (#572).
 */
export function spaced(word: string): string {
  return word.replace(/([a-z0-9])([A-Z])/g, (_m, a: string, b: string) => `${a} ${b.toLowerCase()}`)
}

/** The word with its first letter in capitals, to start a sentence or a label. */
export function capitalized(word: string): string {
  return word.charAt(0).toUpperCase() + word.slice(1)
}
