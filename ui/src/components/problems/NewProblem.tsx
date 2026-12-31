// The "Describe an app" form that creates a Problem, in the New problem modal,
// after Figma's frame 05, the new-problem form: the idea in a composer with the autopilot and
// the button that creates it, the name suggested from the idea, the Git host where there are several, the layout, parallel,
// and beside them how a Problem will run.

import { useId, useState, type FormEvent } from 'react'
import { nameFromIdea, type ProblemWriter } from '../../k8s/problems'
import type { Agent, GitProvider, Layout, Problem, ProblemAutopilot } from '../../k8s/types'
import { firstHost } from '../../model/appHost'
import { firstPlanner, USUAL_PLANNER } from '../../model/planners'
import { AUTOPILOT_MODES, DEFAULT_AUTOPILOT_HINT } from '../../model/problem'
import { writeError, type WriteError } from './errors'
import { GitHostField } from './GitHostField'
import { PlannerField } from './PlannerField'
import { FormError } from './PromptForm'
import { RepositoryForm } from './RepositoryForm'
import { isSendKey } from './keys'
import { AgentIcon, ArrowUpIcon, ChevronDownIcon, HumanIcon } from '../icons'
import { Button, Kbd } from '../ui/kit'
import { Segmented } from '../ui/Segmented'

/**
 * The "Describe an app" form: an idea and a name for it, prefilled from the idea.
 * It checks none of the CRD's rules; a create the API server refuses shows its message.
 * It asks for the Git host only when the project has several (#982).
 * With onFrom it asks first whether there is a repository already (#994).
 * `bare` drops its own panel and title, for a modal that has them.
 */
export function NewProblem({ problems = [], from = 'idea', onFrom, onClose, ...props }: IdeaProps & RepositoryProps) {
  const { namespace, writer, hosts, hostsLoading } = props
  const radio = useId()
  const [made, setMade] = useState(false)
  return (
    <>
      {onFrom && !made ? (
        <div className="app-from">
          <Segmented
            legend="What do you start from?"
            name={radio}
            value={from}
            options={[
              { value: 'idea', label: 'I have an idea' },
              { value: 'repository', label: 'I have a repository' },
            ]}
            onChange={onFrom}
          />
        </div>
      ) : null}
      {from === 'repository' ? (
        <RepositoryForm
          {...{ namespace, problems, writer, hosts, hostsLoading, onClose }}
          onMade={() => setMade(true)}
        />
      ) : (
        <IdeaForm {...props} />
      )}
    </>
  )
}

/** What a new app starts from. */
export type AppFrom = 'idea' | 'repository'

interface RepositoryProps {
  /** The project's apps: the one made from a repository says there which file it waits for. */
  problems?: Problem[]
  from?: AppFrom
  /** Unset, only an idea makes an app. */
  onFrom?: (from: AppFrom) => void
  onClose?: () => void
}

interface IdeaProps {
  namespace: string
  taken: string[]
  writer: ProblemWriter
  /** The project's Git hosts; unset when they can't be read. */
  hosts?: GitProvider[]
  /** They are still being read: no app is made until it is known where it goes. */
  hostsLoading?: boolean
  /** The project's agents that can plan (planners.ts); unset while they can't be read. */
  planners?: Agent[]
  bare?: boolean
}

function IdeaForm({ namespace, taken, writer, hosts, hostsLoading = false, planners, bare }: IdeaProps) {
  const id = useId()
  const [idea, setIdea] = useState('')
  // Until the person types a name, it follows the idea.
  const [typedName, setTypedName] = useState<string>()
  // Empty leaves spec.autopilot unset: the factory's default.
  const [autopilot, setAutopilot] = useState<ProblemAutopilot | ''>('')
  // Empty leaves spec.parallel unset: the factory's default.
  const [parallel, setParallel] = useState('')
  // Empty leaves spec.layout unset: the Project's.
  const [layout, setLayout] = useState<Layout | ''>('')
  // Until the person picks one that is still there, it follows the project's first choice.
  const [pickedHost, setPickedHost] = useState<string>()
  const host = hosts?.find((h) => h.metadata.name === pickedHost) ?? firstHost(hosts ?? [])
  // Who plans follows the project's first choice in the same way.
  const [pickedPlanner, setPickedPlanner] = useState<string>()
  const planner = planners?.find((a) => a.metadata.name === pickedPlanner) ?? firstPlanner(planners ?? [])
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [created, setCreated] = useState<string>()
  const name = typedName ?? (idea.trim() ? nameFromIdea(idea, taken) : '')

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!idea.trim() || !name || hostsLoading) return
    setSending(true)
    setError(undefined)
    try {
      await writer.create(namespace, name, idea.trim(), {
        autopilot: autopilot || undefined,
        parallel: parallelValue(parallel),
        layout: layout || undefined,
        gitHost: host?.metadata.name,
        // The usual one is who plans when nothing is said.
        planner: planner?.metadata.name === USUAL_PLANNER ? undefined : planner?.metadata.name,
      })
      setCreated(name)
      setIdea('')
      setTypedName(undefined)
      setAutopilot('')
      setParallel('')
      setLayout('')
      setPickedHost(undefined)
      setPickedPlanner(undefined)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  return (
    <form className={bare ? 'problem-new problem-new-bare' : 'panel problem-new'} onSubmit={submit}>
      {bare ? null : <h3 className="panel-title small-title">Describe an app</h3>}
      <div className="problem-new-layout">
        <div className="problem-new-fields">
          <label className="field" htmlFor={`${id}-idea`}>
            <span className="field-label">What is it for, and who uses it?</span>
          </label>
          {/* Figma's Composer: the idea, the autopilot under it, and the button that creates it. */}
          <div className="composer">
            <textarea
              id={`${id}-idea`}
              className="composer-input"
              rows={4}
              placeholder="A place where neighbours lend each other tools, with a calendar for who has what."
              value={idea}
              onChange={(e) => {
                setIdea(e.target.value)
                setCreated(undefined)
              }}
              onKeyDown={(e) => {
                if (isSendKey(e)) {
                  e.preventDefault()
                  e.currentTarget.form?.requestSubmit()
                }
              }}
              disabled={sending}
              data-autofocus={bare || undefined}
            />
            <div className="composer-foot problem-new-foot">
              <label className="composer-label" htmlFor={`${id}-autopilot`}>
                Autopilot
              </label>
              <span className="select-wrap">
                <select
                  id={`${id}-autopilot`}
                  className="select-chip"
                  value={autopilot}
                  aria-describedby={`${id}-autopilot-hint`}
                  onChange={(e) => setAutopilot(e.target.value as ProblemAutopilot | '')}
                  disabled={sending}
                >
                  <option value="">The factory’s default</option>
                  {(Object.keys(AUTOPILOT_MODES) as ProblemAutopilot[]).map((mode) => (
                    <option key={mode} value={mode}>
                      {AUTOPILOT_MODES[mode].label}
                    </option>
                  ))}
                </select>
                <ChevronDownIcon size={14} className="select-chevron" />
              </span>
              <span className="composer-spacer" />
              <Kbd hidden>⌘↵</Kbd>
              <Button
                type="submit"
                size="s"
                icon={<ArrowUpIcon size={14} />}
                loading={sending}
                disabled={!idea.trim() || !name || hostsLoading}
              >
                {sending ? 'Creating…' : 'Create app'}
              </Button>
            </div>
          </div>
          <p className="composer-hint" id={`${id}-autopilot-hint`}>
            Autopilot: {autopilot ? AUTOPILOT_MODES[autopilot].explanation : DEFAULT_AUTOPILOT_HINT}
          </p>
          {error ? <FormError error={error} /> : null}
          {created && !error ? (
            <p className="form-done" role="status">
              Created <span className="mono">{created}</span>
            </p>
          ) : null}

          <label className="field" htmlFor={`${id}-name`}>
            <span className="field-label">Name</span>
          </label>
          <input
            id={`${id}-name`}
            className="input mono"
            value={name}
            placeholder="from the idea"
            spellCheck={false}
            autoComplete="off"
            aria-describedby={`${id}-name-hint`}
            onChange={(e) => setTypedName(e.target.value)}
            disabled={sending}
          />
          <p className="field-hint" id={`${id}-name-hint`}>
            Suggested from the idea · names the app and its repository,{' '}
            <span className="mono">problem-{name || '…'}</span>
          </p>
          {hostsLoading ? null : <GitHostField hosts={hosts} host={host} onPick={setPickedHost} disabled={sending} />}
          <PlannerField planners={planners} planner={planner} onPick={setPickedPlanner} disabled={sending} />
          <label className="field" htmlFor={`${id}-layout`}>
            <span className="field-label">Repositories</span>
          </label>
          <span className="select-wrap">
            <select
              id={`${id}-layout`}
              className="select-chip"
              value={layout}
              aria-describedby={`${id}-layout-hint`}
              onChange={(e) => setLayout(e.target.value as Layout | '')}
              disabled={sending}
            >
              <option value="">The project’s layout</option>
              <option value="monorepo">One shared repository</option>
              <option value="multirepo">One for each unit</option>
            </select>
            <ChevronDownIcon size={14} className="select-chevron" />
          </span>
          <p className="field-hint" id={`${id}-layout-hint`}>
            Where its units’ code goes. Each unit keeps the place its first plan gives it.
          </p>
          <label className="field" htmlFor={`${id}-parallel`}>
            <span className="field-label">Parallel</span>
          </label>
          <input
            id={`${id}-parallel`}
            className="input"
            inputMode="numeric"
            value={parallel}
            placeholder="the factory’s default"
            aria-describedby={`${id}-parallel-hint`}
            onChange={(e) => setParallel(e.target.value)}
            disabled={sending}
          />
          <p className="field-hint" id={`${id}-parallel-hint`}>
            How many issues each of its crews works on at once.
          </p>
        </div>
        <HowItRuns />
      </div>
    </form>
  )
}

/**
 * Figma's "How it will run": the stages a Problem goes through, as step
 * cards. The person's are drawn with their icon and a dashed border, as the
 * Loop draws the stages that wait on a person.
 */
const STAGES: { title: string; text: string; person?: boolean }[] = [
  {
    title: 'Plan',
    text: 'Its planner agent turns the idea into parts, crews and issues, a round at a time.',
  },
  {
    title: 'You steer',
    text: 'When the planner asks, or you want a change, a prompt answers it; each prompt starts a round.',
    person: true,
  },
  {
    title: 'Build and review',
    text: 'Each unit’s crew works its issues: an agent implements, a reviewer agent checks the pull request.',
  },
  {
    title: 'You decide',
    text: 'Failed issues and reviewers’ suggestions wait for you, unless autopilot settles them; releases follow its settings.',
    person: true,
  },
]

function HowItRuns() {
  return (
    <aside className="how-it-runs" aria-label="How it will run">
      <h3 className="how-it-runs-title">How it will run</h3>
      <ol className="how-it-runs-steps">
        {STAGES.map((s, i) => (
          <li key={s.title} className={s.person ? 'run-step run-step-person' : 'run-step'}>
            <span className="run-step-head">
              {s.person ? <HumanIcon size={14} /> : <AgentIcon size={14} />}
              <span className="run-step-title">
                <span className="visually-hidden">{i + 1}.</span>
                {s.title}
              </span>
            </span>
            <span className="run-step-text">{s.text}</span>
          </li>
        ))}
      </ol>
    </aside>
  )
}

/**
 * spec.parallel as typed: unset when empty, a number when it reads as a whole
 * number, else the text itself, so the API server refuses it with its message.
 */
function parallelValue(typed: string): number | string | undefined {
  const t = typed.trim()
  if (!t) return undefined
  return /^-?\d+$/.test(t) ? Number(t) : t
}
