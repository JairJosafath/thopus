// The panels of one crew's own page (#994): what waits for you, who helps, who takes which label, and the money. A
// crew that an app made has the app's rules and limit until it gets its own: "Choose something else here" gives it
// those, "Use the app's again" takes them away.

import { useState, type ReactNode } from 'react'
import type { CrewWriter } from '../../k8s/crews'
import type { SettingsWriter } from '../../k8s/settings'
import type { Agent, Crew, Problem, Project, Task, Unit } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { dependencyFiles } from '../../model/approvalRules'
import { crewOutlook, type Guard } from '../../model/changeRules'
import { appOf, crewRules, hasOwnBudget, hasOwnRules, rulesAppOf } from '../../model/crewHelpers'
import { plural, titleOf } from '../../model/describe'
import { findAgent } from '../../model/factory'
import { docs } from '../../model/versions'
import { pageHref, settingsHref } from '../objects/links'
import { ApprovalRules, Lets, RulesInWords } from '../problems/ApprovalRules'
import { writeError, type WriteError } from '../problems/errors'
import { GiveTriager } from '../problems/GiveTriager'
import { FormError } from '../problems/PromptForm'
import { riskWords } from '../problems/riskWords'
import { MayChange } from '../settings/MayChange'
import { useOpenForm, type OpenForm } from '../settings/useOpenForm'
import { useSettingsAccess, type MayChange as May } from '../settings/useSettings'
import { Button } from '../ui/kit'
import { AttemptCost } from './AttemptCost'
import { HelpersForm, HelpersInWords } from './WhoHelps'
import { LabelsForm, LabelsInWords } from './WhichLabel'
import './crews.css'

const RULES_GUIDE = docs('guides/approvals.md')
const AGENTS_GUIDE = docs('guides/models.md')

export interface CrewChoicesProps {
  crew: Crew
  /** All of the project's, for the others that its part may have. */
  crews: Crew[]
  agents: Agent[]
  units: Unit[]
  problems: Problem[]
  project: Project | undefined
  /** Unset where the work under way can't be read. */
  changes: Task[] | undefined
  writer: CrewWriter
  settings: SettingsWriter
}

export function CrewChoices(props: CrewChoicesProps) {
  const { crew, project, settings } = props
  const can = useSettingsAccess(settings, project ? [project] : []).may(crew.metadata.namespace)
  return (
    <>
      <CrewWaits {...props} can={can} />
      <CrewHelpers {...props} can={can} />
      <CrewLabels {...props} can={can} />
    </>
  )
}

/** What a form did, said where it was. */
export function Done({ form: { done, doneRef } }: { form: Pick<OpenForm<number>, 'done' | 'doneRef'> }) {
  return done ? (
    <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
      {done}
    </p>
  ) : null
}

function CrewWaits({
  crew,
  crews,
  agents,
  units,
  problems,
  project,
  changes,
  writer,
  can,
}: CrewChoicesProps & { can: May }) {
  const { namespace: ns = '', name } = crew.metadata
  const { open, show, close, done, doneRef } = useOpenForm<number | 'back'>()
  const app = rulesAppOf(crew, units, problems)
  const apps = app?.spec.crewDefaults?.approval ?? []
  const own = hasOwnRules(crew)
  // A crew that has none goes by the app's.
  const rules = crew.spec.approval?.length ? crew.spec.approval : apps
  const guard = { crews, app: apps }
  const unit = units.filter((u) => u.metadata.name === crew.spec.unitRef.name)
  const link = app ? <a href={pageHref(ns, 'Problem', app.metadata.name, 'settings')}>{titleOf(app)}</a> : null
  return (
    <section className="panel what-waits crew-panel" aria-labelledby="crew-approval">
      <h2 className="panel-title small-title" id="crew-approval">
        What waits for you
      </h2>
      {app ? (
        <p className="field-hint">
          {own ? (
            <>These are this crew’s own. What {link} says doesn’t count here.</>
          ) : (
            <>As in the whole app: {link}.</>
          )}
        </p>
      ) : null}
      {typeof open === 'number' ? (
        <ApprovalRules
          key={open}
          rules={rules}
          dependencies={dependencyFiles(unit)}
          risk={riskWords([crew])}
          riskMore={<GiveTriager crews={[crew]} agents={agents} writer={writer} />}
          outlook={(next) => crewOutlook(crew, crewRules(next, apps), guard, changes)}
          save={(_, next) => writer.setApproval(ns, name, crew.spec.approval ?? [], crewRules(next, apps))}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      ) : (
        <RulesInWords rules={rules} />
      )}
      {crew.spec.inheritedApproval?.map((from) => (
        <div key={from.crew}>
          <p className="field-hint">
            This part was split from the one of crew {from.crew}, so the rules that crew had then hold too. The
            strictest answer counts:
          </p>
          <RulesInWords rules={from.approval} />
        </div>
      ))}
      {open === 'back' && app ? (
        <UseTheApps
          crew={crew}
          guard={guard}
          changes={changes}
          writer={writer}
          onDone={close}
          onCancel={() => close()}
        />
      ) : null}
      {open === undefined ? (
        <MayChange
          can={can}
          project={project}
          to="change what waits for you"
          why="This decides who guards the app."
          also="You may still approve a change."
          guide={RULES_GUIDE}
          onOpen={() => show(0)}
          more={
            app && own ? (
              <Button variant="secondary" size="s" onClick={() => show('back')}>
                Use the app’s again
              </Button>
            ) : null
          }
        >
          {app && !own ? 'Choose something else here' : 'Change what waits'}
        </MayChange>
      ) : null}
      <Done form={{ done, doneRef }} />
    </section>
  )
}

/** Takes a crew's own rules away, after saying what the app's are and what they let go. */
function UseTheApps({
  crew,
  guard,
  changes,
  writer,
  onDone,
  onCancel,
}: {
  crew: Crew
  guard: Guard
  changes: Task[] | undefined
  writer: CrewWriter
  onDone: (said: string) => void
  onCancel: () => void
}) {
  const [was] = useState(crew.spec.approval ?? [])
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [stale, setStale] = useState(false)
  const after = crewOutlook(crew, [], guard, changes)
  async function send() {
    setSending(true)
    setError(undefined)
    try {
      await writer.setApproval(crew.metadata.namespace ?? '', crew.metadata.name, was, [])
      onDone('Saved. What the app says counts here too, from now on.')
    } catch (err) {
      setStale(err instanceof ApiError && err.code === 409)
      setError(writeError(err))
      setSending(false)
    }
  }
  const lets = after.merges.length + after.maybe.length > 0 || after.unread
  return (
    <div className="where-form" role="group" aria-label="Use the app’s again">
      <p className="panel-text">Then this counts here, and changes when the app’s does:</p>
      <RulesInWords rules={guard.app} />
      {lets ? <Lets after={after} /> : null}
      <div className="form-row where-buttons">
        <Button variant="primary" size="s" disabled={sending || stale} onClick={() => void send()}>
          {sending
            ? 'Saving…'
            : after.merges.length
              ? `Use the app’s, and merge ${plural(after.merges.length, 'change')}`
              : 'Use the app’s'}
        </Button>
        <Button variant="ghost" size="s" disabled={sending} onClick={onCancel}>
          {stale ? 'Look again' : 'Cancel'}
        </Button>
      </div>
      {error ? <FormError error={error} /> : null}
    </div>
  )
}

function CrewHelpers({
  crew,
  crews,
  agents,
  units,
  problems,
  project,
  changes,
  writer,
  can,
}: CrewChoicesProps & { can: May }) {
  const form = useOpenForm<number>()
  const { open, show, close } = form
  return (
    <section className="panel crew-panel" aria-labelledby="crew-helpers">
      <h2 className="panel-title small-title" id="crew-helpers">
        Who helps
      </h2>
      {open === undefined ? (
        <>
          <HelpersInWords crew={crew} agents={agents} />
          <MayChange
            can={can}
            project={project}
            to="change who helps"
            why="Which agents work here is one of the project’s settings."
            guide={AGENTS_GUIDE}
            onOpen={() => show(0)}
          >
            Change who helps
          </MayChange>
        </>
      ) : (
        <HelpersForm
          key={open}
          crews={[crew]}
          guard={{ crews, app: rulesAppOf(crew, units, problems)?.spec.crewDefaults?.approval ?? [] }}
          agents={agents}
          tasks={changes}
          writer={writer}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      )}
      <Done form={form} />
    </section>
  )
}

function CrewLabels({ crew, agents, writer, can }: CrewChoicesProps & { can: May }) {
  const form = useOpenForm<number>()
  const { open, show, close } = form
  return (
    <section className="panel crew-panel" aria-labelledby="crew-routes">
      <h2 className="panel-title small-title" id="crew-routes">
        Who takes which label
      </h2>
      {open === undefined ? (
        <>
          <LabelsInWords routes={crew.spec.routes ?? []} agents={agents} ns={crew.metadata.namespace ?? ''} />
          {/* Who may is said once, at who helps. */}
          {can === 'act' ? (
            <div className="form-row">
              <Button variant="secondary" size="s" onClick={() => show(0)}>
                {crew.spec.routes?.length ? 'Change the labels' : 'Give a label its own agent'}
              </Button>
            </div>
          ) : null}
        </>
      ) : (
        <LabelsForm
          key={open}
          crews={[crew]}
          agents={agents}
          writer={writer}
          onDone={close}
          onCancel={() => close()}
          onAgain={() => show(open + 1)}
        />
      )}
      <Done form={form} />
    </section>
  )
}

/** The limit of one attempt on a crew's page, and how many rounds its agent gets. */
export function CrewCost({
  crew,
  agents,
  problems,
  act,
  writer,
}: Pick<CrewChoicesProps, 'crew' | 'agents' | 'problems' | 'writer'> & { act: boolean }) {
  const { namespace: ns = '', name } = crew.metadata
  const app = appOf(crew, problems)
  const appUSD = app?.spec.crewDefaults?.taskBudgetUSD
  const own = hasOwnBudget(crew)
  const usd = crew.spec.taskBudgetUSD || (own ? undefined : appUSD)
  const amount: ReactNode = usd ? <strong>${usd}</strong> : 'no limit yet'
  const rounds = findAgent(agents, ns, crew.spec.implementer.name)?.spec.maxRounds || 3
  return (
    <div className="crew-cost">
      <AttemptCost
        says={
          !app ? (
            amount
          ) : own ? (
            <>
              {amount}, this crew’s own. The app has {appUSD ? `$${appUSD}` : 'no limit'}
            </>
          ) : (
            <>{amount}, as in the whole app</>
          )
        }
        current={usd}
        act={act}
        off={
          !own
            ? undefined
            : app
              ? { words: 'Use the app’s again', title: 'This crew follows the app’s limit, from now on' }
              : { words: 'Remove limit', title: 'Its agents work with no limit per attempt, from now on' }
        }
        save={(next) => writer.setTaskBudget(ns, name, next)}
      />
      <p className="field-hint">
        In one attempt the agent that builds gets up to {plural(rounds, 'round')}: one to build, the rest to put right
        what the checks or the reviewer find. <a href={settingsHref('agents')}>Change that in Settings, Agents</a>.
      </p>
    </div>
  )
}
