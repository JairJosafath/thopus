// The house rules of each project in Settings (#994): how its code is written, the licence, one repository or one
// each, and whether a missing template is drafted. Everybody sees them; the form is for who may change the project's
// settings. It sends only what was changed.

import type { Problem, Project } from '../../k8s/types'
import { titleOf } from '../../model/describe'
import {
  appsApart,
  formOf,
  houseRulesChange,
  houseRulesOf,
  licenceOptions,
  rulesInWords,
  SENTENCES,
  sentencesOf,
} from '../../model/houseRules'
import { removingSince } from '../../model/removing'
import { Button } from '../ui/kit'
import { SettingsCard } from './layout'
import { SettingForm } from './SettingForm'
import { useOpenForm } from './useOpenForm'
import type { SettingsAccess } from './useSettings'

export function HouseRules({
  projects,
  problems,
  access,
}: {
  projects: Project[]
  problems: Problem[]
  access: SettingsAccess
}) {
  // The project as it was when the form opened: what a person read is what their change is to.
  const { open, done, doneRef, show, close } = useOpenForm<Project>()
  const now = open && projects.find((p) => p.metadata.uid === open.metadata.uid)
  return (
    <>
      <SettingsCard
        small
        title="House rules"
        about="How the apps of a project are built. What is there already stays as it is: a change counts for what is planned and made from now on."
      >
        {projects.map((p) => {
          const { namespace, uid } = p.metadata
          const rules = houseRulesOf(p)
          const title = titleOf(p)
          const apart = appsApart(p, problems)
          return (
            <div key={uid ?? namespace} className="settings-entry" role="group" aria-label={`House rules of ${title}`}>
              <h3 className="panel-title small-title">{title}</h3>
              <dl className="settings-removal settings-rules">
                <div>
                  <dt>How code is written here</dt>
                  <dd>
                    {rules.preferences ? <Sentences list={rules.preferences} /> : 'Nothing is said, so thopus chooses.'}
                    {apart.list.length ? <p className="settings-apart">{ownList(apart.list)}</p> : null}
                  </dd>
                </div>
                {rulesInWords(rules).map((r) => (
                  <div key={r.label}>
                    <dt>{r.label}</dt>
                    <dd>
                      {r.text}
                      {r.label === 'Repositories' && apart.layout.length ? (
                        <p className="settings-apart">{ownLayout(apart.layout)}</p>
                      ) : null}
                    </dd>
                  </div>
                ))}
              </dl>
              {access.may(namespace) === 'act' && !removingSince(p) ? (
                <div className="settings-form-actions">
                  <Button variant="secondary" size="s" onClick={() => show(p)}>
                    Change the house rules<span className="visually-hidden"> of {title}</span>
                  </Button>
                </div>
              ) : null}
            </div>
          )
        })}
        {done ? (
          <p ref={doneRef} className="form-done" role="status" tabIndex={-1}>
            {done}
          </p>
        ) : null}
      </SettingsCard>
      {open && now && !removingSince(now) ? (
        <RulesForm
          key={open.metadata.uid}
          project={open}
          apart={appsApart(open, problems).list}
          access={access}
          onClose={close}
        />
      ) : null}
    </>
  )
}

export function Sentences({ list }: { list: string[] }) {
  return (
    <ul className="settings-uses settings-sentences">
      {list
        .filter((s) => s.trim())
        .map((s, i) => (
          <li key={i}>{s}</li>
        ))}
    </ul>
  )
}

const names = (apps: Problem[]) => {
  const all = apps.map(titleOf)
  return all.length > 1 ? `${all.slice(0, -1).join(', ')} and ${all.at(-1)}` : all[0]
}
const ownList = (apps: Problem[]) =>
  apps.length > 1
    ? `${names(apps)} have lists of their own, which replace this one.`
    : `${names(apps)} has a list of its own, which replaces this one.`
const ownLayout = (apps: Problem[]) => `For ${names(apps)} somebody chose this apart, and that counts there.`

function RulesForm({
  project,
  apart,
  access,
  onClose,
}: {
  project: Project
  /** The apps with a list of their own. */
  apart: Problem[]
  access: SettingsAccess
  onClose: (said?: string) => void
}) {
  const title = titleOf(project)
  const was = houseRulesOf(project)
  const { byHand } = sentencesOf(was.preferences)
  return (
    <SettingForm
      title={`The house rules of ${title}`}
      initial={{ ...formOf(was) }}
      fields={() => [
        {
          key: 'preferences',
          label: 'How code is written here',
          type: 'prose',
          optional: true,
          placeholder: 'TypeScript for anything with a UI\nKeep dependencies few',
          hint: `A sentence a line, up to ${SENTENCES.most}. thopus follows them from the next plan of each app on.${apart.length ? ` ${ownList(apart)}` : ''}`,
          above: byHand.some((s) => s.trim()) ? (
            <div className="settings-needs">
              <p>These were written by hand, over several lines. They stay as they are:</p>
              <Sentences list={byHand} />
            </div>
          ) : undefined,
        },
        {
          key: 'license',
          label: 'Licence, for new repositories',
          options: licenceOptions(was.license),
          optional: true,
          hint: 'Each new repository gets its text. Those that exist stay as they are.',
        },
        {
          key: 'layout',
          label: 'Where code goes, for new repositories',
          options: [
            { value: 'monorepo', label: 'One shared repository' },
            { value: 'multirepo', label: 'One for each part' },
          ],
          hint: 'In a shared one each part has its own folder. A part that exists keeps its place.',
        },
        {
          key: 'templateDrafts',
          label: 'When no template fits an idea',
          type: 'checks',
          options: [{ value: 'On', label: 'Draft a missing template' }],
          optional: true,
          hint: 'An agent writes it, in up to three tries that count in the daily budget. It is installed only once you say yes. Without this, the app stops and asks you.',
        },
      ]}
      send={async (values) => {
        const change = houseRulesChange(was, values)
        if (change) await access.writer.setHouseRules(project, change)
      }}
      sendLabel="Save"
      sendingLabel="Saving…"
      onDone={() => onClose(`The house rules of ${title} are saved.`)}
      onCancel={() => onClose()}
    />
  )
}
