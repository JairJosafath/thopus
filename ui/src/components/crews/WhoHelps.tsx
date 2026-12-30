// Who helps a crew beside the agent that builds and the one that reviews (#994): who sorts new issues, who writes a
// plan first and who approves it, and who tries the result. For one crew on its page, or all of an app's at once
// (AppCrews.tsx). Each is one more paid run, so the form says of what.

import { useId, useState, type FormEvent, type ReactNode } from 'react'
import type { CrewWriter } from '../../k8s/crews'
import type { Agent, Crew, Task } from '../../k8s/types'
import { agentRole } from '../../model/factory'
import { AS_IS, helpersChange, helpersOf, NOBODY, plansLetGo, type HelpersText } from '../../model/crewHelpers'
import { verifierOutlook, type Guard } from '../../model/changeRules'
import { plural } from '../../model/describe'
import { AgentName } from '../bits'
import { pageHref } from '../objects/links'
import { Lets } from '../problems/ApprovalRules'
import { AgentSelect } from './AgentSelect'
import { FormEnd } from './FormEnd'
import { useCrewForm } from './useCrewForm'
import '../problems/whereItGoes.css'
import './crews.css'

const JOBS = {
  triager: {
    title: 'Sorts new issues',
    nobody: 'Nobody: you do it',
    what: 'It reads each issue you propose, and says whether it can start, needs a plan first or needs you. It also marks what is risky.',
    cost: 'One more paid run for each new issue.',
  },
  specWriter: {
    title: 'Writes a plan first',
    nobody: 'Nobody: you do it',
    what: 'For an issue with the label status/needs-spec it writes down what will be built, before anything is.',
    cost: 'For such an issue one more paid run, and one of the reviewer.',
  },
  verifier: {
    title: 'Tries the result',
    nobody: 'Nobody: the reviewer is enough',
    what: 'It starts what was built and tries each point of the issue, before the change goes in.',
    cost: 'One more paid run each time the reviewer approves a change.',
  },
} as const
type Helper = keyof typeof JOBS
const HELPERS = Object.keys(JOBS) as Helper[]

/** Who helps, in words: what everybody sees. */
export function HelpersInWords({ crew, agents }: { crew: Crew; agents: Agent[] }) {
  const ns = crew.metadata.namespace ?? ''
  return (
    <dl className="facts">
      {HELPERS.map((job) => {
        const named = crew.spec[job]
        return (
          <div className="facts-row" key={job}>
            <dt>{JOBS[job].title}</dt>
            <dd>
              {named ? (
                <AgentName role={agentRole(agents, ns, named.name)} href={pageHref(ns, 'Agent', named.name)} />
              ) : (
                <span className="muted">{JOBS[job].nobody}</span>
              )}
              {named && job === 'specWriter' ? (
                <div className="field-hint">
                  {crew.spec.specApproval === 'Reviewer'
                    ? 'The reviewer approves its plans.'
                    : 'You approve its plans.'}
                </div>
              ) : null}
            </dd>
          </div>
        )
      })}
    </dl>
  )
}

/** The form, on one crew or on all that an app has. */
export function HelpersForm({
  crews,
  guard,
  agents,
  tasks,
  writer,
  onDone,
  onCancel,
  onAgain,
}: {
  crews: Crew[]
  /** What guards their parts. */
  guard: Guard
  agents: Agent[]
  /** Unset where the work under way can't be read. */
  tasks: Task[] | undefined
  writer: CrewWriter
  onDone: (said: string) => void
  onCancel: () => void
  /** Opens the form anew, on how things are now. */
  onAgain: () => void
}) {
  const id = useId()
  const form = useCrewForm(crews, writer, ['triager', 'specWriter', 'specApproval', 'verifier'])
  const [was] = useState(() => helpersOf(form.was))
  const [now, setNow] = useState(was)
  const [shown, setShown] = useState<string>()
  const namespace = crews[0]?.metadata.namespace ?? ''
  const many = form.was.length > 1
  const change = helpersChange(was, now)
  const changed = form.changed(change)
  const goes = plansLetGo(changed, change, tasks ?? [])
  const unread = !tasks && change.specApproval === 'Reviewer'
  const after = verifierOutlook(changed, change, guard, tasks)
  const merges = after.merges.length + after.maybe.length > 0 || after.unread
  const lets = Boolean(goes.length) || unread || merges
  const names = [goes, after.merges, after.maybe].map((list) => list.map((t) => t.metadata.name))
  const what = JSON.stringify([change, names, unread, after.unread])
  const sure = lets && shown === what
  const set = (field: keyof HelpersText) => (value: string) => setNow({ ...now, [field]: value })
  const approves = now.specWriter !== NOBODY && (now.specWriter !== AS_IS || form.was.some((c) => c.spec.specWriter))

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (form.sending || form.moved || !changed.length) return
    if (lets && !sure) return setShown(what)
    if (await form.save(change)) onDone('Saved. It counts for what starts from now on.')
  }

  const field = (job: Helper, under?: ReactNode) => (
    <div className="rules-field">
      <label className="field-label" htmlFor={`${id}-${job}`}>
        {JOBS[job].title}
      </label>
      <AgentSelect
        id={`${id}-${job}`}
        describedBy={`${id}-${job}-hint`}
        job={job}
        agents={agents}
        namespace={namespace}
        value={now[job]}
        now={was[job]}
        none={{ value: NOBODY, words: JOBS[job].nobody }}
        asIs={was[job] === AS_IS ? { value: AS_IS, words: 'As it is now in each' } : undefined}
        onChange={set(job)}
      />
      <p className="field-hint" id={`${id}-${job}-hint`}>
        {JOBS[job].what} {JOBS[job].cost}
      </p>
      {under}
    </div>
  )

  return (
    <form className="where-form" onSubmit={(e) => void submit(e)} aria-label="Who helps">
      <fieldset disabled={form.sending} className="crew-fields">
        {field('triager')}
        {field(
          'specWriter',
          approves ? (
            <div className="rules-field crew-under">
              <label className="field-label" htmlFor={`${id}-approves`}>
                Who approves its plan
              </label>
              <select
                id={`${id}-approves`}
                className="input"
                value={now.specApproval}
                onChange={(e) => set('specApproval')(e.target.value)}
              >
                {was.specApproval === AS_IS ? <option value={AS_IS}>As it is now in each</option> : null}
                <option value="Person">You: it waits for you</option>
                <option value="Reviewer">The reviewer is enough</option>
              </select>
            </div>
          ) : null,
        )}
        {field('verifier')}
      </fieldset>
      <div aria-live="polite">
        {goes.length ? (
          <div className="where-fault rules-lets">
            <p>
              <strong>
                {plural(goes.length, 'plan that waits', 'plans that wait')} for you now will go ahead without you:
              </strong>
            </p>
            <ul>
              {goes.map(({ metadata, spec, status }) => (
                <li key={metadata.name}>
                  <a href={pageHref(namespace, 'Task', metadata.name)}>
                    {spec.issue ? `#${spec.issue} ` : ''}
                    {status?.issueTitle?.trim() || metadata.name}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        ) : unread ? (
          <p className="where-fault">Which plans wait for you now can’t be read. They will go ahead without you.</p>
        ) : null}
        {merges ? <Lets after={after} /> : null}
      </div>
      <FormEnd
        form={form}
        crews={form.was}
        same={!changed.length}
        label={
          sure
            ? 'Save anyway'
            : many && changed.length
              ? `Save for ${changed.length} ${changed.length === 1 ? 'crew' : 'crews'}`
              : 'Save'
        }
        onAgain={onAgain}
        onCancel={onCancel}
      />
    </form>
  )
}
