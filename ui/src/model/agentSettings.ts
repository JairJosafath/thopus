// What the forms for agents show and send (#942): an agent's fields beside the release's
// choice of them, the work a crew gives an outside agent, and who has to do it once that stops.
// The rules are the server's and the cluster's (ui/settings-agents.mjs); this only says them first.

import type { Agent, Crew, ExternalRole, Task } from '../k8s/types'
import { isFinal } from './factory'
import { toolOf } from './settings'

/** What the release sets of an agent of the chart: its whole spec, as JSON (docs/design.md, #941). */
export const RELEASE_SPEC = 'factory.thopus.io/release-spec'

type Spec = Agent['spec']
export type AgentField =
  'harness' | 'model' | 'upstream' | 'approach' | 'maxRounds' | 'timeoutMinutes' | 'sessionTokenLimit'

/** Right for one tool only, so a new tool or the way back takes them along. */
const WITH_TOOL: readonly AgentField[] = ['harness', 'model', 'upstream', 'approach']

/** The tools an agent can run; the scripted one is the release's alone. */
export const TOOL_OPTIONS = (['claude-code', 'codex', 'gemini-cli', 'opencode'] as const).map((value) => ({
  value,
  label: toolOf({ metadata: { name: '' }, spec: { harness: value } }),
}))

/** The model key a tool uses, by its name in Settings, Model keys. */
export const TOOL_KEY: Record<string, string> = {
  'claude-code': 'a Claude key',
  codex: 'the OpenAI key',
  opencode: 'the OpenAI key',
  'gemini-cli': 'the Google Gemini key',
}

const toolIn = (spec: Spec) => spec.harness ?? 'claude-code'

/** The release's own spec of an agent; undefined for one a person made. */
export function releaseOf(agent: Agent): Spec | undefined {
  try {
    const spec: unknown = JSON.parse(agent.metadata.annotations?.[RELEASE_SPEC] ?? '')
    return typeof spec === 'object' && spec !== null && !Array.isArray(spec) ? spec : undefined
  } catch {
    return undefined
  }
}

const SAYS: Record<AgentField, { label: string; none: string }> = {
  harness: { label: 'Tool', none: 'Claude Code' },
  model: { label: 'Model', none: 'the tool’s own choice' },
  upstream: { label: 'Model service', none: 'the tool’s own' },
  approach: { label: 'Way of working', none: 'the usual' },
  maxRounds: { label: 'Rounds', none: 'the usual' },
  timeoutMinutes: { label: 'Minutes a run', none: 'the usual' },
  sessionTokenLimit: { label: 'Tokens a session', none: 'the usual' },
}

/** One field that isn't the release's: what it is now, and what the release has. */
export interface Changed {
  field: AgentField
  label: string
  now: string
  release: string
}

const said = (spec: Spec, field: AgentField): string => {
  if (field === 'harness') return toolOf({ metadata: { name: '' }, spec })
  const value = spec[field]
  return value === undefined || value === '' ? SAYS[field].none : value.toLocaleString('en-US')
}

/** The API server's own values for what a release leaves out. */
const USUAL: Partial<Record<AgentField, unknown>> = {
  harness: 'claude-code',
  approach: 'default',
  maxRounds: 3,
  timeoutMinutes: 45,
  sessionTokenLimit: 130_000,
}

/** The fields that differ from the release's choice. The tool and what goes with it are one row: an upgrade
 * leaves all four alone while a person holds one, so they go back together. */
export function changedFrom(agent: Agent): Changed[] {
  const release = releaseOf(agent)
  if (!release || agent.spec.harness === 'external') return []
  const value = (spec: Spec, field: AgentField) => spec[field] || USUAL[field]
  const differs = (Object.keys(SAYS) as AgentField[]).filter((f) => value(agent.spec, f) !== value(release, f))
  const row = (field: AgentField, fields: AgentField[]): Changed => {
    const say = (spec: Spec) => fields.map((f) => said(spec, f)).join(', ')
    const label = fields.map((f, i) => (i ? SAYS[f].label.toLowerCase() : SAYS[f].label)).join(' and ')
    return { field, label, now: say(agent.spec), release: say(release) }
  }
  const tool = differs.filter((f) => WITH_TOOL.includes(f))
  return [
    ...(tool.length ? [row('harness', tool)] : []),
    ...differs.filter((f) => !WITH_TOOL.includes(f)).map((f) => row(f, [f])),
  ]
}

/** The release's value of a field the form may not leave empty: the next upgrade would fill it in again. */
export function heldByRelease(agent: Agent, field: AgentField, tool: string): string | undefined {
  const release = releaseOf(agent)
  const value = release?.[field]
  if (!release || value === undefined || value === '') return undefined
  if (WITH_TOOL.includes(field) && tool !== toolIn(release)) return undefined
  return String(value)
}

/** The jobs an outside agent may have, as the forms name them. */
export const JOBS: { value: ExternalRole; label: string }[] = [
  { value: 'implementer', label: 'Build changes' },
  { value: 'specWriter', label: 'Write specs' },
  { value: 'triager', label: 'Triage' },
]

/** A job a crew gives an agent: a whole one, or building the issues with a label. */
export interface GivenWork {
  crew: Crew
  job: ExternalRole
  label?: string
}

const near = (agent: Agent) => (o: { metadata: { namespace?: string } }) =>
  (o.metadata.namespace ?? '') === (agent.metadata.namespace ?? '')

export function workOf(agent: Agent, crews: Crew[]): GivenWork[] {
  const { name } = agent.metadata
  return crews
    .filter(near(agent))
    .flatMap((crew) => [
      ...JOBS.filter((j) => crew.spec[j.value]?.name === name).map((j) => ({ crew, job: j.value })),
      ...(crew.spec.routes ?? [])
        .filter((r) => r.implementer?.name === name)
        .map((r) => ({ crew, job: 'implementer' as const, label: r.label })),
    ])
}

/** "Builds issues labelled jane", "Triages". */
export function workText({ job, label }: GivenWork): string {
  if (label) return `Builds issues labelled ${label}`
  return { implementer: 'Builds changes', specWriter: 'Writes specs', triager: 'Triages' }[job]
}

/** The jobs that somebody else can take when it stops; `needed` where a crew can't go without. */
export function handOvers(work: GivenWork[]): { job: ExternalRole; needed: boolean }[] {
  return JOBS.map((j) => j.value).flatMap((job) => {
    const whole = work.filter((w) => w.job === job && !w.label)
    if (!whole.length) return []
    const needed = job === 'implementer' || (job === 'specWriter' && whole.some((w) => w.crew.spec.specApproval))
    return [{ job, needed }]
  })
}

/** The work an agent has begun and not finished. */
export function underWay(agent: Agent, tasks: Task[]): Task[] {
  return tasks
    .filter(near(agent))
    .filter((t) => t.spec.agentRef?.name === agent.metadata.name && !isFinal(t.status?.phase))
}
