// The shell's Needs you area (docs/plans/done/ui-lifecycle.md, decision 5;
// restyled after the Figma file's 01 Inbox and 12 Inbox — all clear, #487):
// what waits on a person across projects, as a queue on the left and a review
// pane on the right for the item selected. The pane says why in status's own
// words, since when, and where it is done: an answer the UI sends with actions
// on, else a link out or a kubectl line to copy. Rows don't repeat its buttons.
//
// The queue is grouped per project (each group folds, remembered in this
// browser) and filtered by the kind chips. ↑/↓ or j/k move the selection and
// Enter opens the item's object page. Where the pane has no room beside the
// queue (below 1024px, a phone included) a row opens the object page instead.
// With nothing waiting, the all-clear state says how much is running.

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
import type { UnitWriter, StandardAnswer } from '../k8s/units'
import type { Trouble } from '../k8s/sources'
import type { Crew, Project, Task } from '../k8s/types'
import { hrefFor, SessionContext, type UrlState } from '../lib/hooks'
import { STORED_KEYS, useStoredSet } from '../lib/prefs'
import { needLook, runningLine, type NeedGlyph, type NeedTone } from '../model/needlook'
import { byProject, kindCounts, type Need, type NeedKind, type Place } from '../model/needs'
import { SignInLink } from './Account'
import { LeftOutFiles, When } from './bits'
import { writeError, type WriteError } from './problems/errors'
import { FormError } from './problems/PromptForm'
import {
  AlertIcon,
  BoardIcon,
  CheckIcon,
  ChevronDownIcon,
  ClockIcon,
  ExternalLinkIcon,
  EyeIcon,
  MessageIcon,
  PauseIcon,
  PlusIcon,
} from './icons'
import { PanelState } from './PanelState'
import './needs.css'
import { Badge, Button, ButtonLink, Kbd } from './ui/kit'

/** Leaves an object page. */
const PLACE_ONLY = { ns: undefined, kind: undefined, name: undefined }

/** Below this width the pane has no room beside the queue, and a row opens the object page (needs.css agrees). */
const NARROW_QUERY = '(max-width: 1023px)'

export function NeedsArea({
  items,
  projects,
  loaded,
  troubles,
  setUrl,
  writer,
  tasks = [],
  crews = [],
  onNewProblem,
}: {
  items: Need[]
  projects: Project[]
  loaded: boolean
  /** The failed reads: any of them may hide an item. */
  troubles: Trouble[]
  setUrl: (next: Partial<UrlState>) => void
  /** Sends the answers items offer, with actions on. */
  writer: UnitWriter
  /** Every Task and Crew, for how much runs when nothing waits. */
  tasks?: Task[]
  crews?: Crew[]
  /** Opens the New problem form, where the page has a project to make one in. */
  onNewProblem?: () => void
}) {
  const [kind, setKind] = useState<NeedKind>()
  const [folded, fold] = useStoredSet(STORED_KEYS.needsFolded)
  const [picked, setPicked] = useState<string>()
  const narrow = useMedia(NARROW_QUERY)
  const counts = kindCounts(items)
  // A kind whose items are gone shows them all again.
  const filter = counts.some((c) => c.kind === kind) ? kind : undefined
  const groups = byProject(filter ? items.filter((i) => i.kind === filter) : items, projects)
  // The items the keys move through: those of the open groups, in the order shown.
  const shown = groups.filter((g) => !folded.has(g.namespace)).flatMap((g) => g.items)
  // The one picked while it is shown, else the first: an item that clears hands the pane on.
  const selected = shown.find((i) => i.key === picked) ?? shown[0]
  const queueRef = useRef<HTMLDivElement>(null)

  function open(item: Need) {
    setUrl({ ...PLACE_ONLY, ...placeUrl(item.place.to) })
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
    let next: Need | undefined
    if (e.key in step) next = shown[Math.min(shown.length - 1, Math.max(0, at + step[e.key]))]
    else if (e.key === 'Home') next = shown[0]
    else if (e.key === 'End') next = shown.at(-1)
    else if (e.key === 'Enter') {
      e.preventDefault()
      open(selected)
      return
    } else return
    e.preventDefault()
    if (next) {
      setPicked(next.key)
      focusOption(next.key)
    }
  }

  const count = items.length
  return (
    <section className="shell-page needs" aria-labelledby="needs-title">
      <header className="area-head needs-head">
        <div>
          <h1 className="area-title" id="needs-title">
            Needs you
          </h1>
          <p className="area-caption">
            Across all projects · {loaded ? (count ? `${count} waiting` : 'nothing waiting') : 'reading…'}
          </p>
        </div>
        {count ? (
          <div className="needs-tools">
            <div className="chips" role="group" aria-label="Show the items of a kind">
              <Chip label="All" count={count} on={!filter} onClick={() => setKind(undefined)} />
              {counts.map((c) => (
                <Chip
                  key={c.kind}
                  label={c.kind}
                  count={c.count}
                  on={filter === c.kind}
                  onClick={() => setKind(filter === c.kind ? undefined : c.kind)}
                />
              ))}
            </div>
            {/* The keys the queue takes; on a narrow screen a row opens its page, so there is nothing to move. */}
            <p className="needs-keys" aria-hidden="true">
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
          <div className="needs-split">
            <div className="needs-queue" ref={queueRef} onKeyDown={onKeyDown}>
              <p className="visually-hidden" id="needs-keys-help">
                Up and down arrows, or J and K, move the selection; Enter opens the item’s page.
              </p>
              {groups.map((g) => (
                <NeedsGroup
                  key={g.namespace}
                  group={g}
                  folded={folded.has(g.namespace)}
                  onFold={(on) => fold(g.namespace, on)}
                  selected={selected?.key}
                  onPick={(item) => (narrow ? open(item) : setPicked(item.key))}
                  onOpen={open}
                />
              ))}
              <p className="needs-note">
                <CheckIcon size={16} className="needs-note-icon" />
                Items clear themselves when the condition that raised them is gone: a merged pull request, an answered
                question, a run that passed.
              </p>
            </div>
            {selected ? <ReviewPane key={selected.key} item={selected} setUrl={setUrl} writer={writer} /> : null}
            {/* Says which item the pane shows, for a screen reader. */}
            <p className="visually-hidden" role="status" aria-live="polite">
              {selected && !narrow ? `Selected ${selected.kind} ${selected.name}: ${selected.title}` : ''}
            </p>
          </div>
        )}
      </PanelState>
    </section>
  )
}

/** A filter chip: its kind and how many items it has, pressed while it filters. */
function Chip({ label, count, on, onClick }: { label: string; count: number; on: boolean; onClick: () => void }) {
  return (
    <button type="button" className="chip" aria-pressed={on} onClick={onClick}>
      {label}
      <span className="chip-count">{count}</span>
    </button>
  )
}

/** A project's items under a heading that folds them, with their count: a listbox of its own. */
function NeedsGroup({
  group,
  folded,
  onFold,
  selected,
  onPick,
  onOpen,
}: {
  group: ReturnType<typeof byProject>[number]
  folded: boolean
  onFold: (folded: boolean) => void
  selected: string | undefined
  onPick: (item: Need) => void
  onOpen: (item: Need) => void
}) {
  const id = useId()
  return (
    <section className="needs-project" aria-label={`Project ${group.title}`}>
      <h2 className="needs-project-title">
        <button
          type="button"
          className="fold-button"
          aria-expanded={!folded}
          aria-controls={id}
          onClick={() => onFold(!folded)}
        >
          <ChevronDownIcon size={16} className="fold-chevron" />
          {group.title}
          {group.title !== group.namespace ? <code>{group.namespace}</code> : null}
          <span className="chip-count">{group.items.length}</span>
        </button>
      </h2>
      <ul
        className="needs-list"
        id={id}
        hidden={folded}
        role="listbox"
        aria-label={`What waits in ${group.title}`}
        aria-describedby="needs-keys-help"
      >
        {group.items.map((item) => (
          <NeedRow
            key={item.key}
            item={item}
            selected={item.key === selected}
            onPick={() => onPick(item)}
            onOpen={() => onOpen(item)}
          />
        ))}
      </ul>
    </section>
  )
}

/** A row of the queue: what waits and since when, its chip, and nothing to press but itself. */
function NeedRow({
  item,
  selected,
  onPick,
  onOpen,
}: {
  item: Need
  selected: boolean
  onPick: () => void
  onOpen: () => void
}) {
  const look = lookOf(item)
  return (
    <li
      className="need"
      role="option"
      aria-selected={selected}
      // Its name is what it shows (WCAG 2.5.3); data-need tells rows apart in tests.
      data-need={`${item.kind} ${item.name}`}
      tabIndex={selected ? 0 : -1}
      data-key={item.key}
      onClick={onPick}
      onDoubleClick={onOpen}
    >
      <span className={`need-icon tone-${look.tone}`} aria-hidden="true">
        {look.icon}
      </span>
      <span className="need-text">
        <span className="need-head">
          <span className="need-kind">{item.kind}</span> <strong className="need-name">{item.name}</strong> {item.title}
        </span>
        <span className="need-meta">
          <code className="need-reason">{item.reason}</code>
          {item.since ? (
            <>
              {' · '}
              <When at={item.since} />
            </>
          ) : null}
        </span>
      </span>
      <Badge tone={look.tone} className="need-chip">
        {look.chip}
      </Badge>
    </li>
  )
}

/** The selected item: why, since when, and where it is done. A labelled region. */
function ReviewPane({
  item,
  setUrl,
  writer,
}: {
  item: Need
  setUrl: (next: Partial<UrlState>) => void
  writer: UnitWriter
}) {
  const look = lookOf(item)
  const to = { ...PLACE_ONLY, ...placeUrl(item.place.to) }
  const headingId = useId()
  return (
    <section className="needs-pane" aria-label={`Review ${item.kind} ${item.name}`} aria-describedby={headingId}>
      <div className="needs-pane-top">
        <Badge tone={look.tone}>{look.chip}</Badge>
        <a
          className="needs-pane-open"
          href={hrefFor(to)}
          onClick={(e) => {
            if (!plainClick(e)) return
            e.preventDefault()
            setUrl(to)
          }}
        >
          <ExternalLinkIcon size={16} /> {item.place.label}
        </a>
      </div>
      <h2 className="needs-pane-title" id={headingId}>
        <span className="need-name">{item.name}</span> {item.title}
      </h2>
      <p className="needs-pane-meta">
        {item.kind} · <code>{item.namespace}</code>
        {item.since ? (
          <>
            {' · since '}
            <When at={item.since} />
          </>
        ) : null}
      </p>
      <PaneSection title="Why">
        <p className="need-why">
          <code className="need-reason">{item.reason}</code>
          {item.message ? ` ${item.message}` : null}
        </p>
      </PaneSection>
      <PaneSection title="Where it is done">
        {item.links.length ? (
          <ul className="needs-pane-links">
            {item.links.map((l) => (
              <li key={l.url}>
                <a href={l.url} target="_blank" rel="noreferrer">
                  {l.label} <ExternalLinkIcon size={12} />
                </a>
              </li>
            ))}
          </ul>
        ) : null}
        {item.command ? <Command text={item.command} /> : null}
        {!item.links.length && !item.command && !item.standardAnswer ? (
          <p className="need-why">On its page: {item.place.label}, above.</p>
        ) : null}
        {item.standardAnswer ? <Answers item={item} answer={item.standardAnswer} writer={writer} /> : null}
      </PaneSection>
    </section>
  )
}

function PaneSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="needs-pane-section">
      <h3 className="needs-pane-label">{title}</h3>
      {children}
    </div>
  )
}

/** Nothing waits: how much runs, and where to go next. Figma's Recently cleared needs history status doesn't keep. */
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
  const work = { ...PLACE_ONLY, area: 'work' as const }
  return (
    <div className="needs-clear" role="status">
      <span className="needs-clear-mark" aria-hidden="true">
        <CheckIcon size={24} />
      </span>
      <h2 className="needs-clear-title">Nothing waits on you</h2>
      <p className="needs-clear-text">
        {runningLine(tasks, crews)} The factory adds an item here when a person is needed: a Problem’s question, a Task
        to approve or that failed, a deploy to approve, a release left to you.
      </p>
      <div className="needs-clear-actions">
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
          Open Work
        </ButtonLink>
        {onNewProblem ? (
          <Button variant="primary" icon={<PlusIcon size={16} />} onClick={onNewProblem}>
            New problem
          </Button>
        ) : null}
      </div>
    </div>
  )
}

const GLYPHS: Record<NeedGlyph, (p: { size?: number }) => ReactNode> = {
  alert: AlertIcon,
  eye: EyeIcon,
  pause: PauseIcon,
  message: MessageIcon,
  clock: ClockIcon,
}

/** The look of an item with its glyph drawn. */
function lookOf(item: Need): { tone: NeedTone; chip: string; icon: ReactNode } {
  const { tone, chip, glyph } = needLook(item)
  const Glyph = GLYPHS[glyph]
  return { tone, chip, icon: <Glyph size={16} /> }
}

/**
 * The Standard's files left out, each with what the Standard changed in it,
 * then the take and keep buttons, with actions on
 * and someone to make the write; otherwise the commands, and in OIDC mode with
 * nobody signed in a sign-in link.
 */
function Answers({
  item,
  answer,
  writer,
}: {
  item: Need
  answer: NonNullable<Need['standardAnswer']>
  writer: UnitWriter
}) {
  const session = useContext(SessionContext)
  const [sending, setSending] = useState<StandardAnswer>()
  const [sent, setSent] = useState<StandardAnswer>()
  const [error, setError] = useState<WriteError>()
  const signedOut = session?.mode === 'oidc' && !session.user

  const files = answer.files.length ? <LeftOutFiles files={answer.files} className="need-why" /> : null

  if (!session?.actions || signedOut) {
    return (
      <>
        {files}
        {signedOut ? (
          <p className="need-why">
            Sign in to take or keep them. <SignInLink />
          </p>
        ) : null}
        <Command text={answer.take} />
        <Command text={answer.keep} />
      </>
    )
  }

  async function send(a: StandardAnswer) {
    setSending(a)
    setSent(undefined)
    setError(undefined)
    try {
      await writer.answerStandard(item.namespace, item.name, a, answer.ref)
      setSent(a)
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(undefined)
    }
  }

  return (
    <>
      {files}
      <div className="need-buttons">
        <Button size="s" onClick={() => send('take')} disabled={!!sending}>
          {sending === 'take' ? 'Asking…' : 'Take the Standard’s version'}
        </Button>
        <Button variant="secondary" size="s" onClick={() => send('keep')} disabled={!!sending}>
          {sending === 'keep' ? 'Asking…' : 'Keep ours'}
        </Button>
      </div>
      {sent ? (
        <p className="form-done" role="status">
          Asked the factory to {sent === 'take' ? 'take the Standard’s version' : 'keep the repository’s version'}.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </>
  )
}

/** The place as URL state; a place that names no project keeps the one in view. */
function placeUrl(p: Place): Partial<UrlState> {
  if ('page' in p) return { ...p.page }
  return {
    area: p.area,
    ...(p.project ? { project: p.project } : {}),
  }
}

/** A command to run, with a button that copies it. */
function Command({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="need-command">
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
  const matches = useSyncExternalStore(
    (on) => {
      list?.addEventListener?.('change', on)
      return () => list?.removeEventListener?.('change', on)
    },
    () => list?.matches ?? false,
    () => false,
  )
  return matches
}

function plainClick(e: MouseEvent) {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}
