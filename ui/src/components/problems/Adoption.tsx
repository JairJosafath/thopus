// The repository an app was made from (#994, model/adoption.ts): what its page says a person does next. Above all the
// one file to commit, which is the repository's own yes, and then which of its checks guard main. The head of the page
// says how far it is; this says how to go on.

import { useState, type FormEvent, type ReactNode } from 'react'
import type { SettingsWriter } from '../../k8s/settings'
import type { GitProvider, Problem, Project, Unit } from '../../k8s/types'
import type { UnitWriter } from '../../k8s/units'
import { ApiError } from '../../k8s/watch'
import { adoptedPart, adoptionStage, adoptionWords, proposedChecks, repositoryOf } from '../../model/adoption'
import { newFilePage, USUAL_HOST, YES_FILE } from '../../model/appHost'
import { titleOf } from '../../model/describe'
import { docs } from '../../model/versions'
import { isInClusterURL } from '../../lib/gitLinks'
import { ExternalLinkIcon } from '../icons'
import { pageHref, settingsHref } from '../objects/links'
import { MayChange } from '../settings/MayChange'
import { useSettingsAccess } from '../settings/useSettings'
import { Button, ButtonLink } from '../ui/kit'
import { writeError, type WriteError } from './errors'
import { FormError } from './PromptForm'
import './adoption.css'

const GUIDE = docs('guides/adopt.md')

/** The project's Git host that the app names, or the one it gets when it names none. */
const hostOf = (problem: Problem, hosts: GitProvider[]) =>
  hosts.find((h) => h.metadata.name === (problem.spec.gitProviderRef?.name ?? USUAL_HOST))

export function Adoption({
  problem,
  units,
  hosts,
  project,
  writer,
  settings,
}: {
  problem: Problem
  /** The project's parts: one of another app may have the repository. */
  units: Unit[]
  hosts: GitProvider[]
  project: Project | undefined
  writer: UnitWriter
  settings: SettingsWriter
}) {
  const ns = problem.metadata.namespace ?? ''
  const name = repositoryOf(problem)
  const part = adoptedPart(problem, units)
  const stage = adoptionStage(problem, part)
  if (!name || !stage || problem.metadata.deletionTimestamp) return null
  const mono = <span className="mono">{name}</span>
  const page = part ? pageHref(ns, 'Unit', name) : undefined
  let title = adoptionWords(problem, stage).decide?.title ?? 'Its repository'
  let body: ReactNode
  switch (stage) {
    case 'file':
      body = <AddFile problem={problem} host={hostOf(problem, hosts)} />
      break
    case 'starting':
      body = <WhatItDoes />
      break
    case 'taken': {
      const other = units.find((u) => u.metadata.name === name)?.spec.problemRef.name
      body = (
        <>
          <p>A repository belongs to one app. Use the one that has {mono}, and remove this one in its Settings.</p>
          <div className="form-row where-buttons">
            {other && other !== problem.metadata.name ? (
              <ButtonLink variant="secondary" size="s" href={pageHref(ns, 'Problem', other)}>
                Open the app that has it
              </ButtonLink>
            ) : null}
            <RemoveIt problem={problem} />
          </div>
        </>
      )
      break
    }
    case 'removed':
      body = (
        <>
          <p>Remove this app too. To work in {mono} again, add it anew with New idea. Its file can stay.</p>
          <div className="form-row where-buttons">
            <RemoveIt problem={problem} />
          </div>
        </>
      )
      break
    case 'stuck':
      body = (
        <>
          <p>Settings says whether the Git host works. {page ? 'The part’s page says what else is missing.' : ''}</p>
          <div className="form-row where-buttons">
            <ButtonLink variant="secondary" size="s" href={settingsHref('git')}>
              See the Git host
            </ButtonLink>
            {page ? (
              <ButtonLink variant="secondary" size="s" href={page}>
                Open its part
              </ButtonLink>
            ) : null}
          </div>
        </>
      )
      break
    case 'choose':
      body = part ? (
        <ChooseChecks
          key={part.metadata.uid}
          part={part}
          proposed={proposedChecks(problem)}
          project={project}
          writer={writer}
          settings={settings}
        />
      ) : null
      break
    case 'noChecks':
      body = <NoChecks problem={problem} />
      break
    case 'looking':
    case 'saving':
      body = <Guarded />
      break
    case 'works':
      title = 'Its repository'
      body = (
        <>
          <p>
            The first change you get is an <span className="mono">AGENTS.md</span>, a note for later agents: correct it,
            then approve it.
          </p>
          <p>
            For anything else, write an issue in {mono} and give it the label <span className="mono">status/ready</span>
            . Each change waits for you in Decisions.
          </p>
          <Guarded now />
        </>
      )
  }
  const url = problem.status?.adoption?.repositoryURL
  // Its address comes from its name alone, so before thopus works there it may lead nowhere.
  const known = ['looking', 'choose', 'saving', 'noChecks', 'works'].includes(stage) && url && !isInClusterURL(url)
  return (
    <section className="panel adoption" aria-label={`The repository of ${titleOf(problem)}`} data-stage={stage}>
      <h2 className="panel-title small-title">{title}</h2>
      {body}
      {known ? (
        <p>
          <a href={url} target="_blank" rel="noreferrer">
            Open the repository <ExternalLinkIcon size={11} />
          </a>
        </p>
      ) : null}
    </section>
  )
}

const RemoveIt = ({ problem }: { problem: Problem }) => (
  <ButtonLink
    variant="secondary"
    size="s"
    href={pageHref(problem.metadata.namespace ?? '', 'Problem', problem.metadata.name, 'settings')}
  >
    Remove this app
  </ButtonLink>
)

/** What thopus does in the repository once it may, and who merges. */
export function WhatItDoes() {
  return (
    <ul className="adoption-list">
      <li>
        thopus never writes to a repository without this file: <span className="mono">{YES_FILE}</span> on its main
        branch. With it, agents start once a check guards main.
      </li>
      <li>An agent works on a branch of its own and opens a pull request. Another agent reviews it.</li>
      <li>
        Each change waits for your yes, and then thopus merges it. Only a separate fix to a protected file, such as{' '}
        <span className="mono">.devcontainer/</span>, goes on without you.
      </li>
      <li>
        A check named <span className="mono">check…</span> guards main at once. Otherwise you choose from the checks
        thopus finds.
      </li>
    </ul>
  )
}

/** What the rule on main means for the people of the repository (docs/guides/adopt.md). */
const Guarded = ({ now = false }: { now?: boolean }) => (
  <p className="field-hint">
    {now ? 'A check guards main now:' : 'Once main is guarded,'} only thopus or an administrator merges to it, and only
    they make tags that begin with v. Tell the people who push there.
  </p>
)

/** The one file to commit: its text, the Git host's page for it, and what it may be when nothing happens. */
export function AddFile({ problem, host }: { problem: Problem; host: GitProvider | undefined }) {
  const { identity, repositoryURL } = problem.status?.adoption ?? {}
  const page = newFilePage(host, repositoryURL)
  const owner = host?.spec.owner
  if (!identity) return <p role="status">thopus writes the text of the file. It shows here in a moment.</p>
  return (
    <>
      <p>
        With this file the repository itself says that thopus may work there. Whoever may write to its main branch adds
        it.
      </p>
      <ol className="adoption-steps">
        <li>
          <div>Copy this text.</div>
          <FileText text={identity} />
        </li>
        <li>
          <div>
            Put it in a new file named <span className="mono">{YES_FILE}</span>, at the top of the branch{' '}
            <span className="mono">main</span>.
          </div>
          {page ? (
            <ButtonLink variant="secondary" size="s" href={page} target="_blank" rel="noreferrer">
              Add it on the Git host <ExternalLinkIcon size={11} />
            </ButtonLink>
          ) : null}
        </li>
        <li>
          <div>Wait a minute. thopus looks again by itself, and this page goes on.</div>
        </li>
      </ol>
      <details>
        <summary>The file is there, and nothing happens?</summary>
        <p>thopus says no more than that it doesn’t see the file. Look whether:</p>
        <ul className="adoption-list">
          <li>the file has exactly this text, and is on main, not on another branch;</li>
          <li>
            the repository is{' '}
            <span className="mono">
              {owner ? `${owner}/` : ''}
              {repositoryOf(problem)}
            </span>
            ;
          </li>
          <li>the account that thopus has on the Git host may open it.</li>
        </ul>
        <p>
          Is there a <span className="mono">{YES_FILE}</span> with other names in it? Then another project may work
          there: ask its people before you replace it.
        </p>
      </details>
      <h3 className="panel-title small-title">What it says yes to</h3>
      <WhatItDoes />
      <p className="field-hint">To end it later, remove this app. Taking the file away alone stops nothing.</p>
    </>
  )
}

/** The file's text, and a button that copies it. */
function FileText({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="adoption-file">
      {/* A long line scrolls; the keyboard reaches it too. */}
      <pre tabIndex={0} aria-label={`The text of ${YES_FILE}`}>
        {text}
      </pre>
      <Button
        variant="secondary"
        size="s"
        onClick={() => {
          void navigator.clipboard?.writeText(text).then(
            () => setCopied(true),
            () => setCopied(false),
          )
        }}
      >
        {copied ? 'Copied' : 'Copy the text'}
      </Button>
    </div>
  )
}

/** Which of the checks found guard main: all of them in one click, or fewer. */
function ChooseChecks({
  part,
  proposed,
  project,
  writer,
  settings,
}: {
  part: Unit
  proposed: string[]
  project: Project | undefined
  writer: UnitWriter
  settings: SettingsWriter
}) {
  const { namespace: ns = '', name } = part.metadata
  const can = useSettingsAccess(settings, project ? [project] : []).may(ns)
  // As the page read them: they don't change under a click.
  const [shown, setShown] = useState({ checks: proposed, was: part.spec.checkContexts })
  const [off, setOff] = useState<string[]>([])
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError & { stale: boolean }>()
  const moved =
    error?.stale || JSON.stringify(shown) !== JSON.stringify({ checks: proposed, was: part.spec.checkContexts })
  const chosen = shown.checks.filter((c) => !off.includes(c))

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    setError(undefined)
    try {
      await writer.setCheckContexts(ns, name, shown.was, chosen)
    } catch (err) {
      setError({ ...writeError(err), stale: err instanceof ApiError && err.code === 409 })
      setSending(false)
    }
  }

  const intro = (
    <p>
      These run on each pull request and on main. A change merges only once the ones you choose pass. No agent starts
      before that.
    </p>
  )
  if (can !== 'act')
    return (
      <>
        {intro}
        <ul className="adoption-list">
          {proposed.map((c) => (
            <li key={c} className="mono">
              {c}
            </li>
          ))}
        </ul>
        <MayChange
          can={can}
          project={project}
          to="choose the checks"
          why="This decides what guards main."
          guide={GUIDE}
          onOpen={() => {}}
        >
          Choose
        </MayChange>
      </>
    )
  return (
    <form className="adoption" onSubmit={(e) => void submit(e)}>
      {intro}
      <fieldset className="adoption-checks" disabled={sending || moved}>
        <legend className="visually-hidden">The checks that guard main</legend>
        {shown.checks.map((c) => (
          <label key={c}>
            <input
              type="checkbox"
              checked={!off.includes(c)}
              onChange={(e) => setOff(e.target.checked ? off.filter((o) => o !== c) : [...off, c])}
            />
            <span className="mono">{c}</span>
          </label>
        ))}
      </fieldset>
      {shown.checks.some((c) => c.endsWith('*')) ? (
        <p className="field-hint">A * stands for any ending: one check may run in more than one version.</p>
      ) : null}
      <Guarded />
      {error ? <FormError error={error} /> : null}
      {moved && !error ? <p role="status">The checks changed since this page showed them.</p> : null}
      <div className="form-row where-buttons">
        {moved ? (
          // Another button than the one below, by its key: else the click that shows the new checks would submit them.
          <Button
            key="again"
            variant="primary"
            size="s"
            onClick={() => {
              setShown({ checks: proposed, was: part.spec.checkContexts })
              setOff([])
              setError(undefined)
            }}
          >
            Look again
          </Button>
        ) : (
          <Button key="take" type="submit" variant="primary" size="s" loading={sending} disabled={!chosen.length}>
            {sending
              ? 'Saving…'
              : chosen.length === 1
                ? 'Guard main with this check'
                : `Guard main with ${chosen.length ? `these ${chosen.length}` : 'the chosen'} checks`}
          </Button>
        )}
      </div>
    </form>
  )
}

/** No check to propose: what a check needs, in the words of the one who writes it. */
function NoChecks({ problem }: { problem: Problem }) {
  return (
    <>
      <p>
        thopus uses a check that runs on each pull request and on each push to main, and that has finished on main at
        least once.
      </p>
      <ul className="adoption-list">
        <li>
          No check yet? Add one that runs{' '}
          <span className="mono">{problem.spec.adopt?.checkCommand ?? 'make check'}</span>.
        </li>
        <li>Is there one? Let it run on pushes to main too.</li>
        <li>
          Still not found? Name the workflow and its job <span className="mono">check</span>: thopus then uses it by
          itself.
        </li>
      </ul>
      <p>thopus looks again by itself, and this page goes on.</p>
      <Guarded />
    </>
  )
}
