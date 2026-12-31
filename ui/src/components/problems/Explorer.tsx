// The explorer (#818): what thopus knows about an app as a stack of plates, from
// why it is made to what is built, with everything on them and every link
// between them. Picking a box or a line says what it means, what breaks when it
// changes and what it rests on; a change is tried here and sent as a proposal,
// which the operator makes. All that is said comes from the ontology engine
// (model/explorer.ts). The drawing is a scene in space (ExplorerSpace.tsx), as
// large as the window lets it be; a browser without WebGL gets the plainer one of
// ExplorerStage.tsx.
//
// At rest it has a search box and three buttons. More comes with a pick, in the
// panel: over the drawing's right side where there is room, over its foot on a
// phone, and the camera keeps what is picked clear of it.

import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { Problem, Unit } from '../../k8s/types'
import {
  askExplorer,
  explorerRequest,
  lit,
  nodeOf,
  openGaps,
  pickOf,
  PROOF_MARK,
  PROOF_MEANS,
  type ExplorerAnswer,
  type ExplorerChange,
  type Trace,
} from '../../model/explorer'
import { MEANS, meaningOf } from '../../model/explorerSpace'
import { SearchIcon } from '../icons'
import { Button } from '../ui/kit'
import { cx } from '../ui/kitClasses'
import { ExplorerPanel, type PanelView } from './ExplorerPanel'
import { ExplorerSpace } from './ExplorerSpace'
import { ExplorerStage } from './ExplorerStage'
import { Glyph } from './ExplorerGlyph'
import './explorer.css'

export interface ExplorerProps {
  problem: Problem
  units: Unit[]
  /** Unset where nothing can be changed. */
  writer?: ProblemWriter
  selected?: string
  onSelect: (id: string | undefined) => void
  unitHref: (name: string) => string | undefined
  loading: ReactNode
  /** The plain graph, for when the engine has no answer. */
  plain: ReactNode
}

/** From this width the panel stands beside the drawing. */
const WIDE = 900
/** What the panel takes of the drawing's right side there, its margins included. */
const SIDE = 316
/** The most names a search lists; typing more narrows it. */
const FOUND = 8

/** The engine's answer to the question, and the one before it until it comes. */
function useAnswer(problem: Problem, units: Unit[], pick: string | undefined, changes: ExplorerChange[]) {
  const [state, setState] = useState<{ answer?: ExplorerAnswer; error?: string }>({})
  // As text: a poll that brings the same context asks nothing new.
  const question = useMemo(
    () => JSON.stringify({ ...explorerRequest(problem, units), pick, changes }),
    [problem, units, pick, changes],
  )
  useEffect(() => {
    const stop = new AbortController()
    askExplorer(JSON.parse(question), stop.signal).then(
      (answer) => setState({ answer }),
      (err: unknown) => {
        if (stop.signal.aborted) return
        setState((s) => ({ ...s, error: err instanceof Error ? err.message : String(err) }))
      },
    )
    return () => stop.abort()
  }, [question])
  return state
}

/** An element's width and height, 0 before they are known and when it isn't there. */
function useSize<T extends HTMLElement>(there = true) {
  const ref = useRef<T>(null)
  const [size, setSize] = useState({ width: 0, height: 0 })
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const watch = new ResizeObserver(
      () => el.offsetWidth && setSize({ width: el.offsetWidth, height: el.offsetHeight }),
    )
    watch.observe(el)
    return () => watch.disconnect()
  }, [there])
  return [ref, size] as const
}

function Search({ answer, onPick }: { answer: ExplorerAnswer; onPick: (id: string) => void }) {
  const [text, setText] = useState('')
  const want = text.trim().toLowerCase()
  const layers = new Map(answer.layers.map((l) => [l.id, l.name]))
  const found = want
    ? [
        ...answer.boxes.map((b) => ({ id: b.id, name: b.name, where: layers.get(b.layer) })),
        ...answer.pins.map((p) => ({ id: p.id, name: p.name, where: p.kind })),
      ].filter((f) => f.name.toLowerCase().includes(want) || f.id.includes(want))
    : []
  return (
    <div className="exp-search">
      <label className="exp-search-box">
        <SearchIcon size={14} />
        <span className="visually-hidden">Find something by name</span>
        <input
          type="search"
          value={text}
          placeholder="Find…"
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape' && text) {
              e.stopPropagation()
              setText('')
            }
            if (e.key === 'Enter' && found[0]) {
              onPick(found[0].id)
              setText('')
            }
          }}
        />
      </label>
      {want ? (
        <div className="exp-found">
          <p className="visually-hidden" role="status">
            {found.length} found
          </p>
          {found.length ? (
            <ul>
              {found.slice(0, FOUND).map((f) => (
                <li key={f.id}>
                  <button
                    type="button"
                    onClick={() => {
                      onPick(f.id)
                      setText('')
                    }}
                  >
                    {f.name} <span className="muted small">{f.where}</span>
                  </button>
                </li>
              ))}
            </ul>
          ) : (
            <p className="muted small">Nothing has that in its name.</p>
          )}
          {found.length > FOUND ? <p className="muted small">And {found.length - FOUND} more.</p> : null}
        </div>
      ) : null}
    </div>
  )
}

/** Everything drawn, as a list: for a reader who doesn't see the drawing, or would rather read. */
function List({ answer, onPick }: { answer: ExplorerAnswer; onPick: (id: string) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <details className="exp-list" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>The same as a list</summary>
      {open ? (
        <>
          {answer.layers.map((layer) => {
            const boxes = answer.boxes.filter((b) => b.layer === layer.id)
            if (!boxes.length) return null
            return (
              <section key={layer.id}>
                <h3>{layer.name}</h3>
                <ul>
                  {boxes.map((b) => {
                    const out = answer.links.filter((l) => l.from === b.id)
                    return (
                      <li key={b.id}>
                        <button type="button" className="link-button" onClick={() => onPick(b.id)}>
                          {b.name}
                        </button>
                        <span className="muted small">
                          {b.standing === 'assumed' ? ' · assumed' : b.standing === 'checked' ? ' · checked' : ''}
                          {b.gaps?.length ? ` · ${b.gaps.length} not said yet` : ''}
                          {b.wrong ? ' · has a mistake' : ''}
                        </span>
                        {out.length ? (
                          <ul>
                            {out.map((l) => (
                              <li key={l.id}>
                                <button type="button" className="link-button" onClick={() => onPick(l.id)}>
                                  {l.say}
                                </button>
                                {l.proof ? <span className="muted small"> · {PROOF_MEANS[l.proof.is]}</span> : null}
                              </li>
                            ))}
                          </ul>
                        ) : null}
                      </li>
                    )
                  })}
                </ul>
              </section>
            )
          })}
          {answer.unplanned?.length ? (
            <section>
              <h3>Seen, and in no plan</h3>
              <ul>
                {answer.unplanned.map((s) => (
                  <li key={s.id}>{s.say}</li>
                ))}
              </ul>
            </section>
          ) : null}
          {answer.pins.length ? (
            <section>
              <h3>Rules, facts and questions</h3>
              <ul>
                {answer.pins.map((p) => (
                  <li key={p.id}>
                    <button type="button" className="link-button" onClick={() => onPick(p.id)}>
                      {p.name}
                    </button>
                    <span className="muted small"> · {p.kind}</span>
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
        </>
      ) : null}
    </details>
  )
}

/** What the looks mean; nothing to press. */
function Legend({ answer, lines }: { answer: ExplorerAnswer; lines: boolean }) {
  return (
    <ul className="exp-legend" aria-label="What the looks mean">
      <li>
        <span className="exp-key" /> someone said it
      </li>
      <li>
        <span className="exp-key exp-key-assumed" /> assumed
      </li>
      <li>
        <span className="exp-mark exp-mark-checked" aria-hidden="true">
          ✓
        </span>{' '}
        checked
      </li>
      <li>
        <span className="exp-mark exp-mark-gap" aria-hidden="true">
          ?
        </span>{' '}
        something is missing
      </li>
      {answer.boxes.some((b) => b.wrong) ? (
        <li>
          <span className="exp-mark exp-mark-wrong" aria-hidden="true">
            !
          </span>{' '}
          has a mistake
        </li>
      ) : null}
      {(['seen', 'never seen', 'fails now'] as const)
        .filter((is) => answer.links.some((l) => l.proof?.is === is))
        .map((is) => (
          <li key={is}>
            <span className="exp-proof" aria-hidden="true">
              {PROOF_MARK[is]}
            </span>{' '}
            {PROOF_MEANS[is]}
          </li>
        ))}
      {answer.layers.map((l) => (
        <li key={l.id}>
          <Glyph layer={l.id} /> {l.name.toLowerCase()}
        </li>
      ))}
      {lines
        ? [...new Set(answer.links.map((l) => meaningOf(l.as)))].map((m) => (
            <li key={m}>
              <span className={`exp-key-line exp-key-line-${m}`} /> {MEANS[m]}
            </li>
          ))
        : null}
    </ul>
  )
}

export default function Explorer({
  problem,
  units,
  writer,
  selected,
  onSelect,
  unitHref,
  loading,
  plain,
}: ExplorerProps) {
  const [root, { width }] = useSize<HTMLDivElement>()
  const pick = pickOf(selected)
  const [changes, setChanges] = useState<ExplorerChange[]>([])
  const { answer, error } = useAnswer(problem, units, pick, changes)
  const [flat, setFlat] = useState(false)
  const [scope, setScope] = useState('')
  const [trace, setTrace] = useState<Trace>('links')
  const [side, setSide] = useState<'gaps' | 'changes'>()
  // Where the focus goes after a pick: a box keeps it, the panel takes it from a list.
  const [toPanel, setToPanel] = useState(0)
  // Three.js needs WebGL; a browser without it has the drawing in SVG.
  const [plainly, setPlainly] = useState(false)
  const [more, setMore] = useState<string>()

  const scopes = useMemo(() => [...new Set((answer?.boxes ?? []).flatMap((b) => b.scope ?? []))], [answer])
  const drawn = useMemo(() => {
    if (!answer || !scope) return answer
    // A part and a note have no scope of their own: they stay when something of the scope links to them.
    const own = new Set(answer.boxes.filter((b) => b.scope === scope).map((b) => b.id))
    const near = new Set(answer.links.flatMap((l) => (own.has(l.from) || own.has(l.to) ? [l.from, l.to] : [])))
    const boxes = answer.boxes.filter((b) => own.has(b.id) || near.has(b.id) || b.id === pick)
    const ids = new Set(boxes.map((b) => b.id))
    return { ...answer, boxes, links: answer.links.filter((l) => ids.has(l.from) && ids.has(l.to)) }
  }, [answer, scope, pick])
  const light = useMemo(() => drawn && lit(drawn, pick, trace), [drawn, pick, trace])
  const gaps = useMemo(() => (answer ? openGaps(answer) : []), [answer])
  const view: PanelView | undefined = side ?? (light ? 'pick' : undefined)
  const [panel, panelSize] = useSize<HTMLElement>(Boolean(view))
  useEffect(() => {
    if (toPanel) panel.current?.querySelector('h2')?.focus({ preventScroll: true })
  }, [toPanel, panel])

  // The page's head is taller than a phone: the drawing one asked for comes up
  // under the tabs once, and again when something is picked from below it.
  const frame = useRef<HTMLDivElement>(null)
  const drawnOnce = useRef(false)
  const there = Boolean(answer)
  useEffect(() => {
    if (!there || !root.current) return
    if (!drawnOnce.current) root.current.scrollIntoView({ block: 'start' })
    else if (view) frame.current?.scrollIntoView({ block: 'nearest' })
    drawnOnce.current = true
  }, [there, root, view, pick])

  if (!answer) {
    return (
      <div ref={root}>
        {error ? (
          <>
            <p className="muted small" role="status">
              The explorer isn’t there ({error}), so this is the plain graph.
            </p>
            {plain}
          </>
        ) : (
          loading
        )}
      </div>
    )
  }

  const choose = (id: string | undefined, fromList = false) => {
    setSide(undefined)
    if (id !== pick) setTrace('links')
    onSelect(nodeOf(answer, id))
    if (fromList && id !== undefined) setToPanel((n) => n + 1)
  }
  const fromList = (id: string) => choose(id, true)
  const close = () => {
    setSide(undefined)
    if (!side) choose(undefined)
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Escape' || !view) return
    e.stopPropagation()
    close()
  }
  const toggle = (what: 'gaps' | 'changes') => {
    setSide(side === what ? undefined : what)
    if (side !== what) setToPanel((n) => n + 1)
  }
  const wide = width >= WIDE
  const legend = <Legend answer={answer} lines={!plainly} />
  const hint = `${answer.boxes.length} things and ${answer.links.length} links. Pick one to see what it means and what changes with it.`
  const scopeChoice =
    scopes.length > 1 ? (
      <label className="exp-scope">
        <span className="visually-hidden">Show</span>
        <select className="input" value={scope} onChange={(e) => setScope(e.target.value)}>
          <option value="">Everything</option>
          {scopes.map((s) => (
            <option key={s} value={s}>
              {s.replaceAll('-', ' ')}
            </option>
          ))}
        </select>
      </label>
    ) : null
  const about = (
    <ExplorerPanel
      key={view === 'pick' ? pick : view}
      view={view ?? 'pick'}
      problem={problem}
      writer={writer}
      answer={answer}
      pick={pick}
      trace={trace}
      onTrace={setTrace}
      gaps={gaps}
      changes={changes}
      onChanges={setChanges}
      onShowChanges={() => setSide('changes')}
      onPick={fromList}
      onClose={close}
      unitHref={unitHref}
      // On a phone the drawing keeps its room until one asks for more.
      brief={!wide && !plainly && more !== pick}
      onMore={() => setMore(pick)}
    />
  )
  return (
    // The keys work wherever the focus is in it; what has the focus are its buttons.
    <div
      ref={root}
      className={cx('exp', wide && 'exp-wide', plainly && 'exp-plainly', !width || wide ? '' : 'exp-tight')}
      onKeyDown={onKeyDown}
    >
      <div className="exp-bar">
        <Search answer={answer} onPick={fromList} />
        {wide || plainly ? scopeChoice : null}
        <Button variant="secondary" size="s" aria-pressed={side === 'gaps'} onClick={() => toggle('gaps')}>
          Missing {gaps.length}
        </Button>
        {writer ? (
          <Button variant="secondary" size="s" aria-pressed={side === 'changes'} onClick={() => toggle('changes')}>
            Changes{changes.length ? ` ${changes.length}` : ''}
          </Button>
        ) : null}
        <Button variant="secondary" size="s" onClick={() => setFlat(!flat)}>
          {flat ? 'Stack' : 'Flat'}
        </Button>
      </div>
      {error ? (
        <p className="form-error" role="alert">
          The last question has no answer: {error}
        </p>
      ) : null}
      {plainly ? (
        <div className="exp-body">
          {drawn && width ? (
            <ExplorerStage answer={drawn} pick={pick} light={light} trace={trace} flat={flat} onPick={choose} />
          ) : null}
          <aside ref={panel} className={view ? 'exp-side exp-side-open' : 'exp-side'} aria-label="What is picked">
            {view ? (
              about
            ) : (
              <>
                <p className="exp-hint">{hint}</p>
                {legend}
              </>
            )}
          </aside>
        </div>
      ) : (
        <>
          <div ref={frame} className="exp-frame">
            <ExplorerSpace
              answer={drawn ?? answer}
              pick={pick}
              light={light}
              trace={trace}
              flat={flat}
              pad={{ right: view && wide ? SIDE : 0, bottom: view && !wide ? panelSize.height : 0 }}
              onPick={choose}
              onFail={() => setPlainly(true)}
            />
            {view ? (
              <aside ref={panel} className="exp-side exp-side-open" aria-label="What is picked">
                {about}
              </aside>
            ) : null}
          </div>
          {wide ? null : scopeChoice}
          <p className="exp-hint small">{hint}</p>
          {legend}
        </>
      )}
      <List answer={drawn ?? answer} onPick={fromList} />
    </div>
  )
}
