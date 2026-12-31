// Projects & budgets in Settings (#945): each project, how far thopus is with setting up a new one, and
// what it and each of its apps may cost a day; the forms that make a project and set a budget; the house rules
// (#994, HouseRules.tsx); and the removal of a whole project, with how far it is.

import { useContext, useEffect, useRef, useState } from 'react'
import { whyKept } from '../../../settings-uses.mjs'
import type { ProblemWriter } from '../../k8s/problems'
import { canWrite } from '../../k8s/session'
import { SettingsError, type NewProject } from '../../k8s/settings'
import { readOf, troublesOf } from '../../k8s/sources'
import { RESOURCES, type Problem, type Project } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { hrefFor, SessionContext, UrlContext } from '../../lib/hooks'
import { useAdvanced } from '../../lib/prefs'
import { budgetCells } from '../../model/dailyBudget'
import { titleOf } from '../../model/describe'
import { removeProject } from '../../model/removal'
import { REMOVING_STATE, removingSince } from '../../model/removing'
import { projectRow, SECTION_GUIDES } from '../../model/settings'
import { failureOf, type Failure } from '../../model/settingsFailure'
import { starterState } from '../../model/settingsState'
import { PanelState } from '../PanelState'
import { FormError } from '../problems/PromptForm'
import { Button } from '../ui/kit'
import { StateOf, WhoChanges } from './entries'
import { HouseRules } from './HouseRules'
import { SettingsCard } from './layout'
import { projectTitle, Table, type SectionProps } from './Lists'
import { ProjectRemoval } from './ProjectRemoval'
import { RemoveFacts } from './RemoveFacts'
import { SettingForm, type SettingField, type Values } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

type Budget = { act: 'project'; project: Project } | { act: 'app'; app: Problem }
/** A removal holds the apps that were there when it opened: a yes counts for what the person read, not for one that came since. */
type Open = Budget | { act: 'remove'; project: Project; apps: Problem[] }

/** Whole dollars, or null for an empty field; anything else is refused here, so that it can't read as no limit. */
function dollarsOf({ budget }: Values): number | null {
  if (!budget) return null
  if (!/^\d{1,7}$/.test(budget))
    throw new SettingsError(422, 'The daily budget is whole US dollars, such as 20', 'form')
  return Number(budget)
}

const budgetField = (hint: string): SettingField => ({
  key: 'budget',
  label: 'At most a day, US dollars',
  type: 'number',
  optional: true,
  placeholder: '20',
  hint,
})

export function ProjectsSection({
  data,
  connection,
  pageHref,
  access,
  problemWriter,
  onMade,
}: SectionProps & {
  access: SettingsAccess
  problemWriter: ProblemWriter
  /** The project is made: it becomes the open one, and its form closes. */
  onMade: (name: string) => void
}) {
  const session = useContext(SessionContext)
  const [url, setUrl] = useContext(UrlContext) ?? [undefined, () => undefined]
  const { open, done, doneRef, show, close } = useOpenForm<Open>()
  const { again, trying, failure } = useAgain(access)
  const [advanced] = useAdvanced()
  const newButton = useRef<HTMLSpanElement>(null)
  const { projects, problems } = data
  const canMake = access.mayMake === 'act'
  // The form for a new project is in the address: the project switcher and Set up open it.
  const making = Boolean(url?.make) && canMake
  const canSetApp = canWrite(session, 'setting') === 'act'
  const appsOf = (p: Project) => problems.filter((app) => app.metadata.namespace === p.metadata.namespace)
  const going = projects.filter(removingSince)
  const gone = useGone(projects, going, readOf(connection, RESOURCES.projects))
  const openForm = (next: Open) => {
    if (making) setUrl({ make: undefined }, true)
    show(next)
  }
  return (
    <>
      <SettingsCard
        title="Projects & budgets"
        about="A project holds apps, their agents and their Git host. Its daily budget is for all its apps together; once it is spent, no new work starts until the next day (UTC)."
      >
        <PanelState
          small
          loaded={readOf(connection, RESOURCES.projects, RESOURCES.problems)}
          troubles={troublesOf(connection, RESOURCES.projects, RESOURCES.problems)}
          empty={!projects.length}
          loading="Loading the projects…"
          emptyText="No projects yet."
        >
          <Table heads={['Project', 'State', 'Apps', 'Spent today', 'At most a day']}>
            {projects.map((p) => {
              const r = projectRow(p, data)
              const removing = Boolean(removingSince(p))
              const starting = starterState(p)
              const state = removing ? REMOVING_STATE : starting
              const mine = access.may(r.key) === 'act'
              const kept = whyKept('projects', p)
              return (
                <tr key={r.key}>
                  <th scope="row">
                    <a href={hrefFor({ area: 'problems', tab: undefined, project: r.key })}>{r.title}</a>
                    <span className="op-agents-project">{r.about}</span>
                    {mine && !removing ? (
                      <span className="settings-entry-actions">
                        {starting?.again ? (
                          <Button
                            variant="primary"
                            size="s"
                            disabled={trying !== undefined}
                            onClick={() => void again(r.key)}
                          >
                            {trying === r.key ? 'Trying…' : 'Try again'}
                            <span className="visually-hidden"> to set up {r.title}</span>
                          </Button>
                        ) : null}
                        <Button variant="secondary" size="s" onClick={() => openForm({ act: 'project', project: p })}>
                          {p.spec?.dailyBudgetUSD ? 'Change the daily budget' : 'Set a daily budget'}
                          <span className="visually-hidden"> of {r.title}</span>
                        </Button>
                        {kept ? null : (
                          <Button
                            variant="ghost"
                            size="s"
                            onClick={() => openForm({ act: 'remove', project: p, apps: appsOf(p) })}
                          >
                            Remove<span className="visually-hidden"> {r.title}</span>
                          </Button>
                        )}
                      </span>
                    ) : null}
                  </th>
                  <td data-label="State">
                    {/* Not a status role: the row would lose these words from its name. */}
                    <div aria-live="polite">
                      {state ? <StateOf state={state} /> : <span className="muted">Came with the install</span>}
                    </div>
                  </td>
                  <td data-label="Apps">{r.apps}</td>
                  <td data-label="Spent today">{r.spent}</td>
                  <td data-label="At most a day">
                    {r.limit}
                    {r.note ? <span className="op-agents-project">{r.note}</span> : null}
                  </td>
                </tr>
              )
            })}
          </Table>
        </PanelState>
        {failure ? (
          <>
            <FormError error={failure} />
            {advanced && failure.detail ? <p className="field-hint mono settings-detail">{failure.detail}</p> : null}
          </>
        ) : null}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
        {gone ? (
          <p className="form-done" role="status">
            {gone}
          </p>
        ) : null}
        {projects.some((p) => access.may(p.metadata.namespace) === 'act' && whyKept('projects', p)) ? (
          <p className="settings-how">
            A project that wasn’t made on this page has no Remove here: whoever installed thopus removes it, as an
            upgrade may bring it back. You can remove its apps, each on its own page.
          </p>
        ) : null}
        {canMake ? (
          <span ref={newButton} className="settings-form-actions">
            <Button
              variant={projects.length ? 'secondary' : 'primary'}
              size="s"
              onClick={() => {
                close()
                setUrl({ make: true })
              }}
            >
              New project
            </Button>
          </span>
        ) : null}
        <WhoChanges
          access={access}
          projects={projects}
          guide={SECTION_GUIDES.projects}
          what="make or remove a project, or set its budget or house rules"
        >
          Whoever installed thopus adds or removes a project.
        </WhoChanges>
        {access.mayMake === 'refused' && !projects.some((p) => access.may(p.metadata.namespace) === 'refused') ? (
          <p className="settings-how">You may not make a project here. Whoever installed thopus gives that right.</p>
        ) : null}
      </SettingsCard>
      {going.map((p) => (
        <ProjectRemoval
          key={p.metadata.uid}
          project={p}
          apps={appsOf(p)}
          units={data.units}
          access={access}
          onAgain={() => openForm({ act: 'remove', project: p, apps: appsOf(p) })}
          onKept={close}
        />
      ))}
      {making ? (
        <NewProjectForm
          make={access.writer.makeProject}
          onDone={(name) => {
            onMade(name)
            close(`${name} is made, and thopus sets it up now. The list says how far it is.`)
          }}
          onCancel={() => {
            setUrl({ make: undefined }, true)
            newButton.current?.querySelector('button')?.focus()
          }}
        />
      ) : open?.act === 'remove' ? (
        <RemoveFacts
          key={`remove/${open.project.metadata.uid}`}
          facts={removeProject(open.project, open.apps, data.units, data.tasks)}
          name={open.project.metadata.name}
          send={async (typed) => {
            await access.writer.removeProject(open.project, typed, open.apps)
          }}
          onClose={close}
        />
      ) : open ? (
        <BudgetForm
          key={(open.act === 'app' ? open.app : open.project).metadata.uid}
          open={open}
          access={access}
          problemWriter={problemWriter}
          onClose={close}
        />
      ) : null}
      {projects.length ? <HouseRules projects={projects} problems={problems} access={access} /> : null}
      {problems.length ? (
        <SettingsCard
          small
          title="What one app may spend"
          about="An app can have a budget of its own, inside its project’s: the one that is spent first holds."
        >
          <Table heads={['App', 'Spent today', 'At most a day']}>
            {problems.map((app) => {
              const { name, namespace = '' } = app.metadata
              const cells = budgetCells(app)
              const href = pageHref(namespace, 'Problem', name)
              return (
                <tr key={`${namespace}/${name}`}>
                  <th scope="row">
                    {href ? <a href={href}>{name}</a> : name}
                    <span className="op-agents-project">{projectTitle(data, app)}</span>
                    {canSetApp ? (
                      <span className="settings-entry-actions">
                        <Button variant="secondary" size="s" onClick={() => openForm({ act: 'app', app })}>
                          {app.spec.dailyBudgetUSD ? 'Change the daily budget' : 'Set a daily budget'}
                          <span className="visually-hidden"> of {name}</span>
                        </Button>
                      </span>
                    ) : null}
                  </th>
                  <td data-label="Spent today">{cells.spent}</td>
                  <td data-label="At most a day">
                    {cells.limit}
                    {cells.note ? <span className="op-agents-project">{cells.note}</span> : null}
                  </td>
                </tr>
              )
            })}
          </Table>
        </SettingsCard>
      ) : null}
    </>
  )
}

/** Says that a project which was on its way out is gone: nothing else on the page is left to say it. */
function useGone(projects: Project[], going: Project[], loaded: boolean): string | undefined {
  const [url, setUrl] = useContext(UrlContext) ?? [undefined, () => undefined]
  const [gone, setGone] = useState<string>()
  const before = useRef<Project[]>([])
  useEffect(() => {
    if (!loaded) return
    const left = before.current.find((b) => !projects.some((p) => p.metadata.uid === b.metadata.uid))
    before.current = going
    if (!left) return
    setGone(`${titleOf(left)} is removed. Its repositories stay as they are.`)
    // The other pages would look for its apps still.
    if (url?.project === left.metadata.namespace) setUrl({ project: undefined }, true)
  }, [projects, going, loaded, url, setUrl])
  return gone
}

/** Another try of a project's setup, one at a time. */
function useAgain(access: SettingsAccess) {
  const [trying, setTrying] = useState<string>()
  const [failure, setFailure] = useState<Failure>()
  const again = async (project: string) => {
    setTrying(project)
    setFailure(undefined)
    try {
      await access.writer.retryProject(project)
    } catch (err) {
      setFailure(failureOf(err, false))
    } finally {
      setTrying(undefined)
    }
  }
  return { again, trying, failure }
}

function NewProjectForm({
  make,
  onDone,
  onCancel,
}: {
  make: (project: NewProject) => Promise<void>
  onDone: (name: string) => void
  onCancel: () => void
}) {
  const name = useRef('')
  return (
    <SettingForm
      key="new"
      title="New project"
      about="thopus gives it a place on the Git host, its agents and what new apps start from."
      fields={() => [
        {
          key: 'name',
          label: 'Its name',
          placeholder: 'bakery',
          hint: 'Small letters, digits and -, at most 40. It is part of the addresses of its code, and stays.',
        },
        { key: 'displayName', label: 'The name to show', optional: true, placeholder: 'The bakery' },
        budgetField('For all its apps together. Leave it empty for no limit; you can set it any time.'),
      ]}
      send={async (values) => {
        const budget = dollarsOf(values)
        name.current = values.name
        await make({
          name: values.name,
          ...(values.displayName ? { displayName: values.displayName } : {}),
          ...(budget === null ? {} : { dailyBudgetUSD: budget }),
        })
      }}
      sendLabel="Make the project"
      sendingLabel="Making it…"
      sendingNote="thopus makes a place for the project and opens it for you. That can take half a minute."
      onDone={() => onDone(name.current)}
      onCancel={onCancel}
    />
  )
}

function BudgetForm({
  open,
  access,
  problemWriter,
  onClose,
}: {
  open: Budget
  access: SettingsAccess
  problemWriter: ProblemWriter
  onClose: (said?: string) => void
}) {
  const of = open.act === 'app' ? open.app : open.project
  const { name, namespace = name } = of.metadata
  const title = open.act === 'app' ? name : titleOf(open.project)
  const now = of.spec?.dailyBudgetUSD
  return (
    <SettingForm
      title={`The daily budget of ${title}`}
      about="What waits goes on at once when the budget is raised. Work under way is never cut off."
      initial={{ budget: now ? String(now) : '' }}
      fields={() => [
        budgetField(
          `${open.act === 'app' ? 'For this app alone' : 'For all its apps together'}. Leave it empty for no limit.`,
        ),
      ]}
      send={async (values) => {
        const budget = dollarsOf(values)
        if (budget === (now ?? null)) return
        if (open.act === 'project') return access.writer.setProjectBudget(namespace, budget)
        try {
          await problemWriter.setSettings(namespace, name, { dailyBudgetUSD: budget })
        } catch (err) {
          // An answer says that nothing was saved; without one that isn't known.
          if (err instanceof ApiError && err.code !== 502) throw new SettingsError(err.code, err.message, 'entry')
          throw err
        }
      }}
      sendLabel="Save"
      sendingLabel="Saving…"
      onDone={() => onClose(`The daily budget of ${title} is saved.`)}
      onCancel={() => onClose()}
    />
  )
}
