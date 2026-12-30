// The approver's home, Decisions (docs/plans/done/ui-v2-roles.md, step 3, #569;
// sketches: the Figma page UX v2 · Intent first, section 07). It took the
// place of Needs you, whose address opens it. One queue of every decision that
// waits on a person, from decisions.ts (the list every view counts), grouped
// by app and filtered by the kind of decision; beside it a pane with the
// selected decision's evidence and one primary action named for what it does,
// with at most one secondary.
//
// With the UI's actions off (the default) nothing is decided here: the
// primary says in words where it is done and links there, the Git host's pull
// request or the app's page (decision 10). With actions on and a person
// signed in with OIDC, a spec or a held change is decided in place (step 8,
// #574): Approve writes the person's approval of the commit it waits at, Ask
// for changes their words, as chat does, and the server writes it as them.
// With OIDC and nobody signed in the pane links to the Git host and asks them
// to sign in. A production deploy looks different (principle P10) and says
// who it affects. Kubernetes words, condition reasons and kubectl lines show only in
// Advanced mode (D1).
//
// j/k or ↑/↓ move the selection and Enter opens the decision's page. The
// selection is the address's tab=, so a decision can be linked to. Where the
// pane has no room beside the queue (below 1024px, a phone included) a row
// opens the pane as a page of its own, and Back returns to the queue.

import {
  useContext,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react'
import type { TaskWord, TaskWriter } from '../k8s/tasks'
import type { UnitWriter } from '../k8s/units'
import type { Trouble } from '../k8s/sources'
import type { Crew, Problem, Project, Task } from '../k8s/types'
import { canWrite, signInState } from '../k8s/session'
import type { ProblemWriter } from '../k8s/problems'
import { hrefFor, SessionContext, type UrlState } from '../lib/hooks'
import { STORED_KEYS, useAdvanced, useStoredSet } from '../lib/prefs'
import { waitingLine, type Decision, type DecisionKind } from '../model/decisions'
import {
  actionsOf,
  byApp,
  inPlaceOf,
  kindFilters,
  kindLabel,
  needsPerson,
  placeLabel,
  runningSentence,
  toneOf,
  type AppGroup,
} from '../model/decisionView'
import { KIND_WORDS } from '../model/words'
import { SignInButton } from './Account'
import { LeftOutFiles, When } from './bits'
import { OwnRisk, WhoMay } from './WhoActs'
import { TakeOrKeep } from './objects/UnitActions'
import { AnswerTemplate } from './problems/AnswerTemplate'
import { writeError, type WriteError } from './problems/errors'
import { FormError } from './problems/PromptForm'
import {
  AlertIcon,
  BoardIcon,
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  ClockIcon,
  ExternalLinkIcon,
  EyeIcon,
  MessageIcon,
  PlusIcon,
} from './icons'
import { PanelState } from './PanelState'
import './decisions.css'
import { placeUrl } from './needItem'
import { Badge, Button, ButtonLink, Kbd } from './ui/kit'

/** Leaves an object page. */
const PLACE_ONLY = { ns: undefined, kind: undefined, name: undefined }

/** Below this width the pane has no room beside the queue, and is a page of its own (decisions.css agrees). */
const NARROW_QUERY = '(max-width: 1023px)'

export function DecisionsArea({
  items,
  problems = [],
  projects,
  loaded,
  troubles,
  selectedKey,
  setUrl,
  writer,
  taskWriter,
  problemWriter,
  tasks = [],
  crews = [],
  onNewProblem,
}: {
  items: Decision[]
  /** Every Problem, for its app's name. */
  problems?: Problem[]
  projects: Project[]
  loaded: boolean
  /** The failed reads: any of them may hide a decision. */
  troubles: Trouble[]
  /** The decision the address selects (tab=), if any. */
  selectedKey?: string
  setUrl: (next: Partial<UrlState>, replace?: boolean) => void
  /** Sends the answers a decision offers, with actions on. */
  writer: UnitWriter
  /** Says a person's word on a spec or a held change, with OIDC (#574); without it the pane links to the Git host. */
  taskWriter?: TaskWriter
  /** Says a person's Yes or No to a template (#935). */
  problemWriter: ProblemWriter
  /** Every Task and Crew, for how much runs when nothing waits. */
  tasks?: Task[]
  crews?: Crew[]
  /** Opens the New problem form, where the page has a project to make one in. */
  onNewProblem?: () => void
}) {
  const [kind, setKind] = useState<DecisionKind>()
  const [folded, fold] = useStoredSet(STORED_KEYS.needsFolded)
  const narrow = useMedia(NARROW_QUERY)
  const [advanced] = useAdvanced()
  const filters = kindFilters(items)
  // A kind whose decisions are gone shows them all again.
  const filter = filters.some((f) => f.kind === kind) ? kind : undefined
  const groups = byApp(filter ? items.filter((d) => d.kind === filter) : items, problems, projects)
  // The decisions the keys move through: those of the open groups, in the order shown.
  const shown = groups.filter((g) => !folded.has(g.key)).flatMap((g) => g.items)
  // The one the address picks while it is shown, else the first: a decision that clears hands the pane on.
  const selected = shown.find((d) => d.key === selectedKey) ?? shown[0]
  const queueRef = useRef<HTMLDivElement>(null)
  const groupOf = (d: Decision) => groups.find((g) => g.items.includes(d))

  function open(d: Decision) {
    setUrl({ ...PLACE_ONLY, ...placeUrl(d.place.to) })
  }

  /** Selects a decision: in place beside the queue; on a narrow screen its pane opens as a page, which Back leaves. */
  function pick(d: Decision) {
    setUrl({ tab: d.key }, !narrow)
  }

  function focusOption(key: string) {
    // Every row is drawn already (tabIndex -1 takes focus), so focus moves with the key.
    queueRef.current?.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`)?.focus()
  }

  function onKeyDown(e: KeyboardEvent) {
    // Only from a row: the fold buttons keep their own keys.
    if (e.metaKey || e.ctrlKey || e.altKey || !selected) return
    if ((e.target as HTMLElement).getAttribute('role') !== 'option') return
    const at = shown.indexOf(selected)
    const step: Record<string, number> = { ArrowDown: 1, j: 1, ArrowUp: -1, k: -1 }
    let next: Decision | undefined
    if (e.key in step) next = shown[Math.min(shown.length - 1, Math.max(0, at + step[e.key]))]
    else if (e.key === 'Home') next = shown[0]
    else if (e.key === 'End') next = shown.at(-1)
    else if (e.key === 'Enter') {
      e.preventDefault()
      if (narrow) pick(selected)
      else open(selected)
      return
    } else return
    e.preventDefault()
    if (next) {
      setUrl({ tab: next.key }, true)
      focusOption(next.key)
    }
  }

  const count = items.length
  // On a narrow screen a selected decision is a page of its own.
  const paneOnly = narrow ? items.find((d) => d.key === selectedKey) : undefined
  if (paneOnly) {
    const all = { ...PLACE_ONLY, tab: undefined }
    return (
      <section className="shell-page decisions decisions-page" aria-labelledby="decisions-title">
        <a
          className="decisions-back"
          href={hrefFor(all)}
          onClick={(e) => {
            if (!plainClick(e)) return
            e.preventDefault()
            // Back to the queue: the history entry the row added, else a new one.
            if (window.history.length > 1) window.history.back()
            else setUrl(all)
          }}
        >
          <ChevronRightIcon size={16} className="decisions-back-icon" /> All decisions
        </a>
        <h1 className="visually-hidden" id="decisions-title">
          Decisions
        </h1>
        <DecisionPane
          decision={paneOnly}
          group={byApp([paneOnly], problems, projects)[0]}
          setUrl={setUrl}
          writer={writer}
          taskWriter={taskWriter}
          problemWriter={problemWriter}
          advanced={advanced}
        />
      </section>
    )
  }

  return (
    <section className="shell-page decisions" aria-labelledby="decisions-title">
      <header className="area-head decisions-head">
        <div>
          <h1 className="area-title" id="decisions-title">
            Decisions
          </h1>
          <p className="area-caption">Across all projects · {loaded ? waitingLine(count) : 'reading…'}</p>
        </div>
        {count ? (
          <div className="decisions-tools">
            <div className="chips" role="group" aria-label="Show one kind of decision">
              <Chip label="All" count={count} on={!filter} onClick={() => setKind(undefined)} />
              {filters.map((f) => (
                <Chip
                  key={f.kind}
                  label={f.label}
                  count={f.count}
                  on={filter === f.kind}
                  onClick={() => setKind(filter === f.kind ? undefined : f.kind)}
                />
              ))}
            </div>
            <p className="decisions-keys" aria-hidden="true">
              <Kbd hidden>J</Kbd>
              <Kbd hidden>K</Kbd> move <Kbd hidden>↵</Kbd> open
            </p>
          </div>
        ) : null}
      </header>
      <PanelState loaded={loaded} troubles={troubles} empty={count === 0} loading="Loading what waits on a person…">
        {count === 0 ? (
          <AllClear tasks={tasks} crews={crews} setUrl={setUrl} onNewProblem={onNewProblem} />
        ) : (
          <div className="decisions-split">
            <div className="decisions-queue" ref={queueRef} onKeyDown={onKeyDown}>
              <p className="visually-hidden" id="decisions-keys-help">
                Up and down arrows, or J and K, move the selection; Enter opens the decision’s page.
              </p>
              {groups.map((g) => (
                <AppQueue
                  key={g.key}
                  group={g}
                  folded={folded.has(g.key)}
                  onFold={(on) => fold(g.key, on)}
                  selected={selected?.key}
                  onPick={pick}
                  onOpen={open}
                  advanced={advanced}
                />
              ))}
              <p className="decisions-note">
                <CheckIcon size={16} className="decisions-note-icon" />A decision clears itself once it is made where it
                is done: a merged pull request, an answered question, an approved deploy.
              </p>
            </div>
            {selected && !narrow ? (
              <DecisionPane
                key={selected.key}
                decision={selected}
                group={groupOf(selected)!}
                setUrl={setUrl}
                writer={writer}
                taskWriter={taskWriter}
                problemWriter={problemWriter}
                advanced={advanced}
              />
            ) : null}
            {/* Says which decision the pane shows, for a screen reader. */}
            <p className="visually-hidden" role="status" aria-live="polite">
              {selected && !narrow ? `Selected: ${selected.title}` : ''}
            </p>
          </div>
        )}
      </PanelState>
    </section>
  )
}

/** A filter chip: its kind of decision and how many there are, pressed while it filters. */
function Chip({ label, count, on, onClick }: { label: string; count: number; on: boolean; onClick: () => void }) {
  return (
    <button type="button" className="chip" aria-pressed={on} onClick={onClick}>
      {label}
      <span className="chip-count">{count}</span>
    </button>
  )
}

/** An app's decisions under a heading that folds them, with their count: a listbox of its own. */
function AppQueue({
  group,
  folded,
  onFold,
  selected,
  onPick,
  onOpen,
  advanced,
}: {
  group: AppGroup
  folded: boolean
  onFold: (folded: boolean) => void
  selected: string | undefined
  onPick: (d: Decision) => void
  onOpen: (d: Decision) => void
  advanced: boolean
}) {
  const id = useId()
  return (
    <section className="decisions-app" aria-label={`${group.title} in ${group.project}`}>
      <h2 className="decisions-app-title">
        <button
          type="button"
          className="fold-button"
          aria-expanded={!folded}
          aria-controls={id}
          onClick={() => onFold(!folded)}
        >
          <ChevronDownIcon size={16} className="fold-chevron" />
          {group.title}
          {group.project !== group.title ? <span className="decisions-app-project">{group.project}</span> : null}
          <span className="chip-count">{group.items.length}</span>
        </button>
      </h2>
      <ul
        className="decisions-list"
        id={id}
        hidden={folded}
        role="listbox"
        aria-label={`What waits in ${group.title}`}
        aria-describedby="decisions-keys-help"
      >
        {group.items.map((d) => (
          <DecisionRow
            key={d.key}
            decision={d}
            selected={d.key === selected}
            onPick={() => onPick(d)}
            onOpen={() => onOpen(d)}
            advanced={advanced}
          />
        ))}
      </ul>
    </section>
  )
}

/** A decision's glyph: the eye of one to approve, a speech bubble of one to answer, an alert of trouble. */
function Glyph({ d }: { d: Decision }) {
  if (d.kind === 'trouble' || d.risk === 'production') return <AlertIcon size={16} />
  if (d.kind === 'specReview' || d.kind === 'heldChange' || d.kind === 'deploy') return <EyeIcon size={16} />
  if (d.kind === 'failedIssue') return <ClockIcon size={16} />
  return <MessageIcon size={16} />
}

/** A decision's chip: Production for a production deploy, else its kind. */
function KindBadge({ d, className }: { d: Decision; className?: string }) {
  return (
    <Badge tone={toneOf(d)} className={className}>
      {d.risk === 'production' && d.kind === 'deploy' ? 'Production' : kindLabel(d.kind)}
    </Badge>
  )
}

/** A row of the queue: what waits and since when, its chip, and nothing to press but itself. */
function DecisionRow({
  decision: d,
  selected,
  onPick,
  onOpen,
  advanced,
}: {
  decision: Decision
  selected: boolean
  onPick: () => void
  onOpen: () => void
  advanced: boolean
}) {
  const tone = toneOf(d)
  return (
    <li
      className={`decision${d.risk === 'production' ? ' decision-production' : ''}`}
      role="option"
      aria-selected={selected}
      data-kind={d.kind}
      data-key={d.key}
      tabIndex={selected ? 0 : -1}
      onClick={onPick}
      onDoubleClick={onOpen}
    >
      <span className={`decision-icon tone-${tone}`} aria-hidden="true">
        <Glyph d={d} />
      </span>
      <span className="decision-text">
        <span className="decision-head">{d.title}</span>
        {d.since || advanced ? (
          <span className="decision-meta">
            {d.since ? <When at={d.since} /> : null}
            {d.since && advanced ? ' · ' : null}
            {advanced ? <code className="decision-reason">{d.advanced.reason}</code> : null}
          </span>
        ) : null}
      </span>
      <KindBadge d={d} className="decision-chip" />
    </li>
  )
}

/** The selected decision: its evidence, its one primary action and where it is done. A labelled region. */
function DecisionPane({
  decision: d,
  group,
  setUrl,
  writer,
  taskWriter,
  problemWriter,
  advanced,
}: {
  decision: Decision
  group: AppGroup
  setUrl: (next: Partial<UrlState>, replace?: boolean) => void
  writer: UnitWriter
  taskWriter?: TaskWriter
  problemWriter: ProblemWriter
  advanced: boolean
}) {
  const session = useContext(SessionContext)
  const to = { ...PLACE_ONLY, tab: undefined, ...placeUrl(d.place.to) }
  const headingId = useId()
  const actions = actionsOf(d)
  const inPlace = taskWriter ? inPlaceOf(d, session) : 'link'
  const signIn = needsPerson(d, session)
  const template = signInState(session) === 'in' && session?.actions ? d.templateAnswer : undefined
  const off = d.done.inUI?.needsActions && canWrite(session, 'setting') === 'off'
  const production = d.risk === 'production' && d.kind === 'deploy'
  const affects = d.evidence.fields.find((f) => f.label === 'Who it affects')?.value
  const fields = d.evidence.fields.filter((f) => f.label !== 'Who it affects' && f.label !== 'Risk')
  const lists = d.evidence.lists ?? []
  return (
    <section
      className={`decisions-pane${production ? ' decisions-pane-production' : ''}`}
      aria-label={`Decide: ${d.title}`}
      aria-describedby={headingId}
      data-key={d.key}
      data-kind={d.kind}
    >
      <div className="decisions-pane-top">
        <KindBadge d={d} />
        <InLink className="decisions-pane-open" to={to} setUrl={setUrl}>
          {placeLabel(d)} <ChevronRightIcon size={16} />
        </InLink>
      </div>
      <h2 className="decisions-pane-title" id={headingId}>
        {d.title}
      </h2>
      <p className="decisions-pane-meta">
        {group.project !== group.title ? `${group.title} · ${group.project}` : group.title}
        {d.since ? (
          <>
            {' · since '}
            <When at={d.since} />
          </>
        ) : null}
      </p>
      {production ? (
        <p className="decisions-production" role="note">
          <AlertIcon size={16} className="decisions-production-icon" />
          <span>
            <strong>Production.</strong> {affects ? `${affects} gets it once you release it.` : 'People use this.'}
          </span>
        </p>
      ) : null}
      <PaneSection title="Evidence">
        {fields.length ? (
          <dl className="decisions-fields">
            {fields.map((f) => (
              <div key={f.label + f.value}>
                <dt>{f.label}</dt>
                <dd>{f.value}</dd>
              </div>
            ))}
          </dl>
        ) : null}
        {lists.map((l) => (
          <div key={l.label} className="decisions-evidence-list">
            <h4>{l.label}</h4>
            <ul>
              {l.items.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          </div>
        ))}
        {d.evidence.links.length ? (
          <ul className="decisions-pane-links">
            {d.evidence.links.map((l) => (
              <li key={l.url}>
                <a href={l.url} target="_blank" rel="noreferrer">
                  {l.label} <ExternalLinkIcon size={12} />
                </a>
              </li>
            ))}
          </ul>
        ) : null}
        {!fields.length && !lists.length && !d.evidence.links.length ? (
          <p className="decision-why">Its page holds the rest: {placeLabel(d).toLowerCase()}, above.</p>
        ) : null}
      </PaneSection>
      <PaneSection title="Decide">
        {inPlace === 'decide' && taskWriter && d.awaitsAt && session?.user ? (
          <DecideInPlace
            key={`${d.key}@${d.awaitsAt}`}
            decision={d}
            commit={d.awaitsAt}
            primary={actions.primary}
            secondary={actions.secondary ?? 'Ask for changes'}
            writer={taskWriter}
            who={session.user.name}
            where={actions.where}
          />
        ) : template ? (
          <AnswerTemplate
            key={`${d.key}@${template.digest}`}
            namespace={d.namespace}
            name={d.subject.name}
            digest={template.digest}
            writer={problemWriter}
          />
        ) : signIn ? (
          // What the UI does takes a person: Sign in stands where the action would be (#935).
          <>
            <div className="decisions-actions">
              <SignInButton variant="primary" />
              <ActionLink target={actions.target} setUrl={setUrl} variant="secondary">
                {'url' in actions.target ? 'Read it' : placeLabel(d)}
              </ActionLink>
            </div>
            <p className="decisions-where">
              Sign in to decide it here, in your own name.{' '}
              <span className="decisions-where-label">Where it is done:</span> {actions.where}.
            </p>
          </>
        ) : (
          <>
            <div className="decisions-actions">
              <ActionLink target={actions.target} setUrl={setUrl} variant={production ? 'danger' : 'primary'}>
                {actions.primary}
              </ActionLink>
              {actions.secondary ? (
                <ActionLink target={actions.target} setUrl={setUrl} variant="secondary">
                  {actions.secondary}
                </ActionLink>
              ) : null}
            </div>
            <p className="decisions-where">
              <span className="decisions-where-label">Where it is done:</span> {actions.where}.
              {off ? ' Changes are turned off here.' : ''} {off || d.templateAnswer ? <WhoMay /> : null}
            </p>
          </>
        )}
        {d.standardAnswer ? (
          <Answers decision={d} answer={d.standardAnswer} writer={writer} advanced={advanced} />
        ) : null}
      </PaneSection>
      {advanced ? (
        <PaneSection title="Advanced">
          <p className="decision-why">
            <code>
              {d.subject.kind} {d.subject.name}
            </code>{' '}
            in <code>{d.namespace}</code>
          </p>
          <p className="decision-why">
            <code className="decision-reason">{d.advanced.reason}</code>
            {d.advanced.message ? ` ${d.advanced.message}` : null}
          </p>
          {d.advanced.command ? (
            <OwnRisk>
              <Command text={d.advanced.command} />
            </OwnRisk>
          ) : null}
        </PaneSection>
      ) : null}
    </section>
  )
}

/**
 * A spec or a held change decided in place, as the person signed in (#574):
 * the primary approves the commit it waits at; the secondary opens a box for
 * the changes asked of it, which then takes the buttons' place, so the pane
 * keeps one primary action. Once the word is said the pane says so; the
 * decision leaves the queue when the factory acts on it.
 */
function DecideInPlace({
  decision: d,
  commit,
  primary,
  secondary,
  writer,
  who,
  where,
}: {
  decision: Decision
  commit: string
  primary: string
  secondary: string
  writer: TaskWriter
  /** The person signed in, whose word it is. */
  who: string
  /** Where else it is done, in words. */
  where: string
}) {
  const id = useId()
  const [asking, setAsking] = useState(false)
  const [changes, setChanges] = useState('')
  const [sending, setSending] = useState<'approve' | 'changes'>()
  const [said, setSaid] = useState<'approve' | 'changes'>()
  const [error, setError] = useState<WriteError>()
  const thing = d.kind === 'specReview' ? 'spec' : 'change'

  async function say(word: TaskWord) {
    const what = 'approve' in word ? 'approve' : 'changes'
    setSending(what)
    setError(undefined)
    try {
      await writer.say(d.namespace, d.subject.name, commit, word)
      setSaid(what)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  if (said) {
    return (
      <p className="form-done" role="status">
        {said === 'approve'
          ? `You approved this ${thing} as ${who}. The factory merges it once it reads your approval.`
          : `You asked for changes as ${who}. The next round starts from your words.`}
      </p>
    )
  }

  return (
    <>
      {asking ? (
        <form
          className="decisions-changes"
          aria-label={`Ask for changes to this ${thing}`}
          onSubmit={(e) => {
            e.preventDefault()
            if (changes.trim()) void say({ changes })
          }}
        >
          <label className="decisions-changes-label" htmlFor={`${id}-changes`}>
            What should change?
          </label>
          <textarea
            id={`${id}-changes`}
            className="input"
            value={changes}
            maxLength={4000}
            placeholder="The changes, in plain words…"
            onChange={(e) => setChanges(e.target.value)}
            disabled={!!sending}
          />
          <div className="decisions-actions">
            <Button type="submit" loading={sending === 'changes'} disabled={!changes.trim()}>
              Send the changes
            </Button>
            <Button variant="secondary" onClick={() => setAsking(false)} disabled={!!sending}>
              Cancel
            </Button>
          </div>
        </form>
      ) : (
        <div className="decisions-actions">
          <Button
            icon={<CheckIcon size={16} />}
            loading={sending === 'approve'}
            onClick={() => void say({ approve: true })}
          >
            {primary}
          </Button>
          <Button
            variant="secondary"
            icon={<MessageIcon size={16} />}
            onClick={() => setAsking(true)}
            disabled={!!sending}
          >
            {secondary}
          </Button>
        </div>
      )}
      <p className="decisions-where">
        <span className="decisions-where-label">Where it is done:</span> here, as {who}; or {lowerFirst(where)}.
      </p>
      {error ? <FormError error={error} /> : null}
    </>
  )
}

/** A sentence's first letter in lower case, to follow "or". */
function lowerFirst(s: string): string {
  return s ? s[0].toLowerCase() + s.slice(1) : s
}

/** The primary or secondary action: a link to where it is done, in the UI or outside it. */
function ActionLink({
  target,
  setUrl,
  variant,
  children,
}: {
  target: ReturnType<typeof actionsOf>['target']
  setUrl: (next: Partial<UrlState>) => void
  variant: 'primary' | 'secondary' | 'danger'
  children: ReactNode
}) {
  if ('url' in target) {
    return (
      <ButtonLink
        variant={variant}
        href={target.url}
        target="_blank"
        rel="noreferrer"
        icon={<ExternalLinkIcon size={16} />}
      >
        {children}
      </ButtonLink>
    )
  }
  const to = { ...PLACE_ONLY, tab: undefined, ...placeUrl(target.place) }
  return (
    <ButtonLink
      variant={variant}
      href={hrefFor(to)}
      onClick={(e) => {
        if (!plainClick(e)) return
        e.preventDefault()
        setUrl(to)
      }}
    >
      {children}
    </ButtonLink>
  )
}

/** A link to a place in the UI that the page follows itself. */
function InLink({
  to,
  setUrl,
  className,
  children,
}: {
  to: Partial<UrlState>
  setUrl: (next: Partial<UrlState>) => void
  className?: string
  children: ReactNode
}) {
  return (
    <a
      className={className}
      href={hrefFor(to)}
      onClick={(e) => {
        if (!plainClick(e)) return
        e.preventDefault()
        setUrl(to)
      }}
    >
      {children}
    </a>
  )
}

function PaneSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="decisions-pane-section">
      <h3 className="decisions-pane-label">{title}</h3>
      {children}
    </div>
  )
}

/** Nothing waits: how much runs, and where to go next. */
function AllClear({
  tasks,
  crews,
  setUrl,
  onNewProblem,
}: {
  tasks: Task[]
  crews: Crew[]
  setUrl: (next: Partial<UrlState>) => void
  onNewProblem?: () => void
}) {
  const work = { ...PLACE_ONLY, area: 'agents' as const, tab: 'work' }
  return (
    <div className="decisions-clear" role="status">
      <span className="decisions-clear-mark" aria-hidden="true">
        <CheckIcon size={24} />
      </span>
      <h2 className="decisions-clear-title">Nothing waits on you</h2>
      <p className="decisions-clear-text">
        {runningSentence(tasks, crews)} A decision shows here when only a person can make it: the planner’s question, a
        spec or a change to approve, a deploy to release, a failed issue.
      </p>
      <div className="decisions-clear-actions">
        <ButtonLink
          variant="secondary"
          icon={<BoardIcon size={16} />}
          href={hrefFor(work)}
          onClick={(e) => {
            if (!plainClick(e)) return
            e.preventDefault()
            setUrl(work)
          }}
        >
          See the work in progress
        </ButtonLink>
        {onNewProblem ? (
          <Button variant="primary" icon={<PlusIcon size={16} />} onClick={onNewProblem}>
            New {KIND_WORDS.Problem.one}
          </Button>
        ) : null}
      </div>
    </div>
  )
}

/**
 * The Standard's files left out, each with what the Standard changed in it,
 * then the take and keep buttons where someone may write; the commands are
 * Advanced mode's.
 */
function Answers({
  decision,
  answer,
  writer,
  advanced,
}: {
  decision: Decision
  answer: NonNullable<Decision['standardAnswer']>
  writer: UnitWriter
  advanced: boolean
}) {
  const can = canWrite(useContext(SessionContext), 'setting')
  return (
    <>
      {answer.files.length ? <LeftOutFiles files={answer.files} className="decision-why" /> : null}
      {can === 'act' ? (
        <TakeOrKeep namespace={decision.namespace} name={decision.subject.name} at={answer.ref} writer={writer} />
      ) : null}
      {advanced && can !== 'act' ? (
        <OwnRisk>
          <Command text={answer.take} />
          <Command text={answer.keep} />
        </OwnRisk>
      ) : null}
    </>
  )
}

/** A command to run, with a button that copies it: Advanced mode only. */
function Command({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="decision-command">
      {/* A long line scrolls; the keyboard reaches it too. */}
      <code tabIndex={0}>{text}</code>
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
        {copied ? 'Copied' : 'Copy'}
      </Button>
    </div>
  )
}

/** Whether a media query matches, following it as the window changes; false where there is no window. */
function useMedia(query: string): boolean {
  const [list] = useState(() => {
    try {
      return typeof window !== 'undefined' && window.matchMedia ? window.matchMedia(query) : undefined
    } catch {
      return undefined
    }
  })
  return useSyncExternalStore(
    (on) => {
      list?.addEventListener?.('change', on)
      return () => list?.removeEventListener?.('change', on)
    },
    () => list?.matches ?? false,
    () => false,
  )
}

function plainClick(e: MouseEvent) {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}
