// The explorer's panel (#818): what is picked, in sentences, and what follows
// from it; what nobody has said yet; and the changes tried here and sent.

import { useContext, useId, useState, type FormEvent, type ReactNode } from 'react'
import { SessionContext, useActs } from '../../lib/hooks'
import type { ProblemWriter } from '../../k8s/problems'
import type { Problem, ProblemContextSighting } from '../../k8s/types'
import type {
  ExplorerAnswer,
  ExplorerBox,
  ExplorerChange,
  ExplorerGap,
  ExplorerPin,
  ExplorerStep,
  ExplorerWord,
  Trace,
} from '../../model/explorer'
import { PROOF_MARK, type ExplorerProof } from '../../model/explorer'
import { absoluteTime } from '../../model/format'
import { CrossIcon } from '../icons'
import { Badge, Button } from '../ui/kit'
import { FormError } from './PromptForm'
import { SignInLink } from '../Account'
import { writeError, type WriteError } from './errors'
import { Glyph } from './ExplorerGlyph'

export type PanelView = 'pick' | 'gaps' | 'changes'

/** How sure it is, as a sentence. */
const SURE: Record<string, string> = {
  stated: 'Someone said so.',
  assumed: 'Assumed: nobody said so.',
  checked: 'Checked.',
}

/** A list that shows its first few and the rest when asked. */
function Rows({ rows, most = 6 }: { rows: { key: string; row: ReactNode }[]; most?: number }) {
  const [all, setAll] = useState(false)
  return (
    <ul className="exp-rows">
      {(all ? rows : rows.slice(0, most)).map((r) => (
        <li key={r.key}>{r.row}</li>
      ))}
      {!all && rows.length > most ? (
        <li>
          <button type="button" className="exp-row exp-row-more" onClick={() => setAll(true)}>
            Show {rows.length - most} more
          </button>
        </li>
      ) : null}
    </ul>
  )
}

/** Where, when and on which commit something was seen, with its run. */
function Sighting({ of }: { of: ProblemContextSighting }) {
  const [kind, unit] = [of.where.split('/')[0], of.where.split('/').slice(1).join('/')]
  return (
    <>
      {kind === 'ci' ? `in the checks of ${unit}` : `in ${of.where}`}, {absoluteTime(of.at)}
      {of.commit ? (
        <>
          , commit <code>{of.commit.slice(0, 7)}</code>
        </>
      ) : null}
      {of.run ? (
        <>
          {' '}
          (
          <a href={of.run} target="_blank" rel="noreferrer">
            the run
          </a>
          )
        </>
      ) : null}
    </>
  )
}

/** What was seen of a link. */
function Proof({ proof }: { proof: ExplorerProof }) {
  return (
    <p className="exp-note" data-proof={proof.is}>
      <span className="exp-proof" aria-hidden="true">
        {PROOF_MARK[proof.is]}
      </span>
      <span>
        {proof.worked ? (
          <>
            {proof.fails ? 'Worked before' : 'Seen working'} <Sighting of={proof.worked} />.
          </>
        ) : (
          'Planned, and nobody has seen it work yet.'
        )}
        {proof.fails ? (
          <>
            {' '}
            Fails now <Sighting of={proof.fails} />.
          </>
        ) : null}
      </span>
    </p>
  )
}

/* Proposing */

type Propose = 'link' | 'right' | 'rename' | 'remove' | `gap:${string}`

/** A name as its file has it. */
const slug = (name: string) =>
  name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

function ProposeForm({
  answer,
  on,
  layer,
  onAdd,
}: {
  answer: ExplorerAnswer
  on: ExplorerBox | ExplorerPin
  layer?: string
  onAdd: (change: ExplorerChange) => void
}) {
  const id = useId()
  const words = answer.words.filter((w) => w.from === layer)
  const gaps = (on.gaps ?? []).filter((g): g is ExplorerGap & { fill: string } => Boolean(g.fill))
  const [what, setWhat] = useState<Propose>(
    gaps.length ? `gap:${gaps[0].fill}` : words.length ? 'link' : on.standing === 'assumed' ? 'right' : 'rename',
  )
  const [value, setValue] = useState('')
  const [as, setAs] = useState(words[0]?.as ?? '')
  const [to, setTo] = useState('')
  const [more, setMore] = useState<Record<string, string>>({})
  const [why, setWhy] = useState('')

  const layerOf = new Map(answer.boxes.map((b) => [b.id, b.layer]))
  const word: ExplorerWord | undefined = words.find((w) => w.as === as && w.to === layerOf.get(to))
  const targets = answer.layers
    .filter((l) => words.some((w) => w.as === as && w.to === l.id))
    .map((l) => ({ ...l, boxes: answer.boxes.filter((b) => b.layer === l.id && b.id !== on.id) }))
  const needs = word?.needs ?? []
  const filled =
    what === 'link'
      ? Boolean(word) && needs.every((n) => more[n.key]?.trim())
      : what === 'right' || what === 'remove'
        ? true
        : what === 'rename'
          ? Boolean(slug(value)) && slug(value) !== on.id
          : Boolean(value.trim())
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!filled || !why.trim()) return
    const base = { on: on.id, why: why.trim() }
    if (what === 'link') {
      const says = Object.fromEntries(needs.map((n) => [n.key, more[n.key].trim()]))
      onAdd({ ...base, verb: 'link', to, as, ...(needs.length ? { more: says } : {}) })
    } else if (what === 'right') onAdd({ ...base, verb: 'set', key: 'standing', value: 'stated' })
    else if (what === 'rename') onAdd({ ...base, verb: 'rename', to: slug(value) })
    else if (what === 'remove') onAdd({ ...base, verb: 'remove' })
    else onAdd({ ...base, verb: 'set', key: what.slice(4), value: value.trim() })
  }
  const field = (name: string, label: string, input: ReactNode) => (
    <div className="field">
      <label className="field-label" htmlFor={`${id}-${name}`}>
        {label}
      </label>
      {input}
    </div>
  )
  return (
    <form className="exp-propose" onSubmit={submit}>
      {field(
        'what',
        'What should change',
        <select
          id={`${id}-what`}
          className="input"
          value={what}
          onChange={(e) => {
            setWhat(e.target.value as Propose)
            setValue('')
          }}
        >
          {gaps.map((g) => (
            <option key={g.key} value={`gap:${g.fill}`}>
              Say what is missing: {g.text}
            </option>
          ))}
          {words.length ? <option value="link">Link it to something</option> : null}
          {on.standing === 'assumed' ? <option value="right">Say that it is right</option> : null}
          <option value="rename">Call it something else</option>
          <option value="remove">Take it away</option>
        </select>,
      )}
      {what === 'link' ? (
        <>
          {field(
            'as',
            on.name,
            <select id={`${id}-as`} className="input" value={as} onChange={(e) => (setAs(e.target.value), setTo(''))}>
              {[...new Set(words.map((w) => w.as))].map((w) => (
                <option key={w}>{w}</option>
              ))}
            </select>,
          )}
          {field(
            'to',
            'What',
            <select id={`${id}-to`} className="input" value={to} onChange={(e) => setTo(e.target.value)}>
              <option value="">Pick one…</option>
              {targets.map((l) => (
                <optgroup key={l.id} label={l.name}>
                  {l.boxes.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.name}
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>,
          )}
          {needs.map((n) => (
            <div key={n.key}>
              {n.oneOf
                ? field(
                    n.key,
                    n.key === 'affects' ? 'When one changes, which changes with it' : n.key,
                    <select
                      id={`${id}-${n.key}`}
                      className="input"
                      value={more[n.key] ?? ''}
                      onChange={(e) => setMore({ ...more, [n.key]: e.target.value })}
                    >
                      <option value="">Pick one…</option>
                      {n.oneOf.map((o) => (
                        <option key={o} value={o}>
                          {o === 'from' ? on.name : o === 'to' ? answer.boxes.find((b) => b.id === to)?.name : o}
                        </option>
                      ))}
                    </select>,
                  )
                : field(
                    n.key,
                    n.key === 'verb' ? 'In what word, such as “belongs to”' : n.key,
                    <input
                      id={`${id}-${n.key}`}
                      className="input"
                      value={more[n.key] ?? ''}
                      onChange={(e) => setMore({ ...more, [n.key]: e.target.value })}
                    />,
                  )}
            </div>
          ))}
        </>
      ) : what === 'rename' || what.startsWith('gap:') ? (
        field(
          'value',
          what === 'rename' ? 'Its new name' : 'What it should say',
          <input id={`${id}-value`} className="input" value={value} onChange={(e) => setValue(e.target.value)} />,
        )
      ) : null}
      {field(
        'why',
        'Why',
        <input id={`${id}-why`} className="input" value={why} onChange={(e) => setWhy(e.target.value)} />,
      )}
      <Button type="submit" size="s" disabled={!filled || !why.trim()}>
        Try it
      </Button>
    </form>
  )
}

function Unlink({ onAdd }: { onAdd: (why: string) => void }) {
  const id = useId()
  const [why, setWhy] = useState('')
  return (
    <form
      className="exp-propose"
      onSubmit={(e) => {
        e.preventDefault()
        if (why.trim()) onAdd(why.trim())
      }}
    >
      <div className="field">
        <label className="field-label" htmlFor={id}>
          Why this link should go
        </label>
        <input id={id} className="input" value={why} onChange={(e) => setWhy(e.target.value)} />
      </div>
      <Button type="submit" size="s" disabled={!why.trim()}>
        Try it
      </Button>
    </form>
  )
}

/* The panel */

export interface ExplorerPanelProps {
  view: PanelView
  problem: Problem
  /** Unset where nothing can be changed. */
  writer?: ProblemWriter
  answer: ExplorerAnswer
  pick?: string
  trace: Trace
  onTrace: (trace: Trace) => void
  gaps: { id: string; name: string; text: string; wrong: boolean }[]
  changes: ExplorerChange[]
  onChanges: (changes: ExplorerChange[]) => void
  onShowChanges: () => void
  onPick: (id: string) => void
  onClose: () => void
  unitHref: (name: string) => string | undefined
  /** Only what it is and what to follow, with a button for the rest. */
  brief?: boolean
  onMore?: () => void
}

export function ExplorerPanel(props: ExplorerPanelProps) {
  const { view, onClose, answer, pick } = props
  const box = answer.boxes.find((b) => b.id === pick)
  const link = answer.links.find((l) => l.id === pick)
  const pin = answer.pins.find((p) => p.id === pick)
  const title =
    view === 'gaps'
      ? 'What is missing'
      : view === 'changes'
        ? 'Your changes'
        : (link?.say ?? box?.name ?? pin?.name ?? '')
  return (
    <>
      <div className="exp-panel-head">
        {view === 'pick' && box ? <Glyph layer={box.layer} /> : null}
        <h2 tabIndex={-1}>{title}</h2>
        <button type="button" className="exp-close" onClick={onClose} aria-label="Close">
          <CrossIcon size={16} />
        </button>
      </div>
      {view === 'gaps' ? (
        <Gaps {...props} />
      ) : view === 'changes' && props.writer ? (
        <Changes {...props} writer={props.writer} />
      ) : (
        <Picked {...props} />
      )}
    </>
  )
}

function Gaps({ gaps, onPick, writer }: ExplorerPanelProps) {
  if (!gaps.length) return <p className="muted">Nothing: everything has been said.</p>
  return (
    <>
      <p className="muted small">
        Nothing waits for these. {writer ? 'Pick one to fill it in.' : 'Pick one to see where it is.'}
      </p>
      <Rows
        most={12}
        rows={gaps.map((g, i) => ({
          key: `${i}`,
          row: (
            <button type="button" className="exp-row" onClick={() => onPick(g.id)}>
              <span className={g.wrong ? 'exp-mark exp-mark-wrong' : 'exp-mark exp-mark-gap'} aria-hidden="true">
                {g.wrong ? '!' : '?'}
              </span>
              <span>
                <strong>{g.name}</strong> {g.text}
              </span>
            </button>
          ),
        }))}
      />
    </>
  )
}

function Picked({
  answer,
  pick,
  trace,
  onTrace,
  onPick,
  changes,
  onChanges,
  onShowChanges,
  unitHref,
  brief,
  onMore,
  writer,
}: ExplorerPanelProps) {
  const box = answer.boxes.find((b) => b.id === pick)
  const link = answer.links.find((l) => l.id === pick)
  const pin = answer.pins.find((p) => p.id === pick)
  const it = link ?? box ?? pin
  if (!it) return null
  const names = new Map([...answer.boxes, ...answer.pins].map((b) => [b.id, b.name]))
  const says = new Map(answer.links.map((l) => [l.id, l.say]))
  const traced = answer.pick?.id === pick ? answer.pick : undefined
  const about = answer.pins.filter((p) => p.about?.includes(it.id))
  const add = (change: ExplorerChange) => {
    onChanges([...changes, change])
    onShowChanges()
  }
  const step = (s: ExplorerStep) => ({
    key: s.id,
    row: (
      <button type="button" className="exp-row" onClick={() => onPick(s.id)}>
        <span>
          <strong>{names.get(s.id) ?? s.id}</strong>
          {s.again ? ' won’t break, but has to be looked at again' : ''}
          {s.when?.length ? `, when ${s.when.join(' and ')}` : ''}
          {s.via ? <span className="muted small exp-via">{says.get(s.via) ?? ''}</span> : null}
        </span>
      </button>
    ),
  })
  const sentences = answer.links
    .filter((l) => !link && (l.from === it.id || l.to === it.id))
    .map((l) => ({
      key: l.id,
      row: (
        <button type="button" className="exp-row" onClick={() => onPick(l.id)}>
          {l.say}
        </button>
      ),
    }))
  const beyond = (n: number | undefined) =>
    n ? <p className="muted small">And {n} further away, past what one change usually reaches.</p> : null
  const isFile = box ? box.layer !== 'unit' : Boolean(pin)
  const href = box?.layer === 'unit' ? unitHref(box.id) : undefined
  const rest = (
    <>
      {trace !== 'links' ? (
        traced ? (
          <>
            {traced[trace].length ? (
              <Rows key={trace} rows={traced[trace].map(step)} />
            ) : (
              <p className="muted small">
                {trace === 'breaks' ? 'Nothing breaks when this changes.' : 'It rests on nothing.'}
              </p>
            )}
            {beyond(trace === 'breaks' ? traced.breaksBeyond : traced.restsBeyond)}
          </>
        ) : null
      ) : link ? (
        <Rows
          rows={[link.from, link.to].map((id) => ({
            key: id,
            row: (
              <button type="button" className="exp-row" onClick={() => onPick(id)}>
                {names.get(id) ?? id}
              </button>
            ),
          }))}
        />
      ) : pin ? (
        <Rows
          rows={(pin.about ?? []).map((id) => ({
            key: id,
            row: (
              <button type="button" className="exp-row" onClick={() => onPick(id)}>
                About: {names.get(id) ?? says.get(id) ?? id}
              </button>
            ),
          }))}
        />
      ) : sentences.length ? (
        <Rows rows={sentences} />
      ) : (
        <p className="muted small">Nothing is linked to it.</p>
      )}
      {about.length ? (
        <Rows
          rows={about.map((p) => ({
            key: p.id,
            row: (
              <button type="button" className="exp-row" onClick={() => onPick(p.id)}>
                <span>
                  <span className="muted small">{p.kind}</span> {p.name}
                </span>
              </button>
            ),
          }))}
        />
      ) : null}
      {!writer ? null : isFile && !it.how ? (
        <details className="exp-more">
          <summary>Propose a change</summary>
          <ProposeForm answer={answer} on={(box ?? pin)!} layer={box?.layer} onAdd={add} />
        </details>
      ) : link && !link.how && answer.boxes.some((b) => b.id === link.from && b.layer !== 'unit') ? (
        <details className="exp-more">
          <summary>Propose to take it away</summary>
          <Unlink
            onAdd={(why) => add({ verb: 'unlink', on: link.from, to: link.to, as: link.as, more: link.tell, why })}
          />
        </details>
      ) : null}
    </>
  )
  return (
    <>
      <p className="muted small">
        {link
          ? 'A link.'
          : box?.layer === 'unit'
            ? 'A part of this app.'
            : `${(box?.kind || pin?.kind) ?? 'A note'}${box?.scope ? `, in ${box.scope.replaceAll('-', ' ')}` : ''}.`}{' '}
        {it.standing ? SURE[it.standing] : ''} {link?.when ? `Only when ${link.when}.` : ''}
      </p>
      {it.how ? <Badge tone="progress">{it.how} by your changes</Badge> : null}
      {box?.wrong || pin?.wrong ? (
        <p className="exp-note">
          <span className="exp-mark exp-mark-wrong" aria-hidden="true">
            !
          </span>{' '}
          {box?.wrong ?? pin?.wrong}
        </p>
      ) : null}
      {(box?.gaps ?? pin?.gaps ?? []).map((g) => (
        <p key={g.key} className="exp-note">
          <span className="exp-mark exp-mark-gap" aria-hidden="true">
            ?
          </span>{' '}
          {g.text}
        </p>
      ))}
      {link?.proof ? <Proof proof={link.proof} /> : null}
      {(answer.unplanned ?? [])
        .filter((s) => s.near?.includes(it.id))
        .map((s) => (
          <p key={s.id} className="exp-note">
            <span className="exp-mark exp-mark-gap" aria-hidden="true">
              ?
            </span>{' '}
            <span>
              Seen, and in no plan: {s.say}, <Sighting of={s} />.
            </span>
          </p>
        ))}
      {link && traced?.means?.length ? (
        <ul className="exp-means">
          {traced.means.map((m) => (
            <li key={m}>{m}</li>
          ))}
        </ul>
      ) : null}
      {href ? (
        <p>
          <a href={href}>Open its page</a>
        </p>
      ) : null}
      {pin ? null : (
        <div className="exp-traces" role="group" aria-label="What to follow">
          {(['breaks', 'rests'] as const).map((t) => (
            <Button
              key={t}
              variant="secondary"
              size="s"
              aria-pressed={trace === t}
              onClick={() => onTrace(trace === t ? 'links' : t)}
            >
              {t === 'breaks' ? 'What breaks' : 'What it rests on'}
              {traced ? ` ${traced[t].length}` : ''}
            </Button>
          ))}
          {brief ? (
            <Button variant="ghost" size="s" onClick={onMore}>
              More
            </Button>
          ) : null}
        </div>
      )}
      {brief && !pin ? null : rest}
    </>
  )
}

const STATE = { Applied: 'made', Refused: 'refused' } as const

function Changes({
  problem,
  writer,
  answer,
  changes,
  onChanges,
  onPick,
}: ExplorerPanelProps & { writer: ProblemWriter }) {
  const acts = useActs()
  const session = useContext(SessionContext)
  const [sending, setSending] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<WriteError>()
  const read = problem.status?.contextCommit
  const plan = changes.length ? answer.plan : undefined
  const came = new Map((problem.status?.contextChanges ?? []).map((c) => [c.id, c]))
  const waiting = (problem.spec.contextChanges ?? []).filter((c) => !came.has(c.id))
  const done = [...came.values()].slice(-5).reverse()

  async function send() {
    if (!plan || !read || sending) return
    setSending(true)
    setError(undefined)
    try {
      const id = `ui-${Date.now().toString(36)}-${Math.floor(Math.random() * 1e6).toString(36)}`
      await writer.addContextChange(problem.metadata.namespace ?? '', problem.metadata.name, {
        id,
        read,
        text: plan.text,
      })
      setSent(true)
      onChanges([])
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }
  const boxId = new Map(answer.boxes.map((b) => [b.name, b.id]))
  const effects = (title: string, all: string[] | undefined) =>
    all?.length ? (
      <>
        <h3>{title}</h3>
        <Rows
          rows={all.map((text) => {
            const id = boxId.get(text)
            return {
              key: text,
              row: id ? (
                <button type="button" className="exp-row" onClick={() => onPick(id)}>
                  {text}
                </button>
              ) : (
                <span className="exp-row-text">{text}</span>
              ),
            }
          })}
        />
      </>
    ) : null
  return (
    <>
      {changes.length ? (
        <ul className="exp-drafts">
          {changes.map((c, i) => (
            <li key={i}>
              <span>
                {plan?.says[i] ?? c.on}
                <span className="muted small exp-via">{c.why}</span>
              </span>
              <Button
                variant="ghost"
                size="s"
                aria-label={`Drop: ${plan?.says[i] ?? c.on}`}
                onClick={() => onChanges(changes.filter((_, at) => at !== i))}
              >
                Drop
              </Button>
            </li>
          ))}
        </ul>
      ) : sent ? (
        <p role="status">Sent. thopus checks it and makes it; what came of it shows here.</p>
      ) : (
        <p className="muted">
          None yet. Pick something and propose a change: you see here what it does before you send it.
        </p>
      )}
      {plan?.broken?.length ? (
        <div className="exp-broken" role="alert">
          <h3>This can’t be made</h3>
          <ul>
            {plan.broken.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
        </div>
      ) : (
        <>
          {effects('Has to be looked at again', plan?.reaches)}
          {effects('Would then be missing', plan?.opens)}
          {effects('No longer missing', plan?.closes)}
        </>
      )}
      {plan ? (
        acts === 'act' && read ? (
          <Button loading={sending} disabled={Boolean(plan.broken?.length)} onClick={() => void send()}>
            Send {changes.length === 1 ? 'it' : `these ${changes.length}`}
          </Button>
        ) : (
          <p className="muted small">
            {!read
              ? 'You can try changes here, but not send them yet: thopus hasn’t said which version it read.'
              : acts === 'sign-in' && session?.login
                ? 'Sign in to send it.'
                : 'You can try changes here, but not send them: this page only reads.'}{' '}
            {read && acts === 'sign-in' ? <SignInLink /> : null}
          </p>
        )
      ) : null}
      {error ? <FormError error={error} /> : null}
      {waiting.length || done.length ? (
        <>
          <h3>Sent before</h3>
          <ul className="exp-sent">
            {waiting.map((c) => (
              <li key={c.id}>
                <Badge tone="waiting">waiting</Badge> <pre>{c.text.trim()}</pre>
              </li>
            ))}
            {done.map((c) => (
              <li key={c.id}>
                <Badge tone={c.state === 'Applied' ? 'ok' : 'error'}>{STATE[c.state]}</Badge>{' '}
                <span>{c.message ?? ''}</span>
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </>
  )
}
