// The explorer's drawing (#818): plates and lines in SVG, painted from the
// bottom plate up, and the boxes as buttons over them. A line that goes through
// a plate is faint where the plate is over it. A drag to the side turns the
// stack, and up and down scrolls the page, as anywhere; Shift with an arrow key
// turns it too, and the flat view shows the same without any of it.

import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import type { ExplorerAnswer, ExplorerBox, Lit, Trace } from '../../model/explorer'
import {
  arrowOf,
  between,
  layoutOf,
  linesAt,
  linesOf,
  nextBox,
  orderBoxes,
  wordsOn,
  type Layout,
  type Line,
} from '../../model/explorerLayout'
import { cx } from '../ui/kitClasses'
import { Glyph } from './ExplorerGlyph'

const REST_TURN = 0.6
const MOVE_MS = 380
/** Past this many boxes a change of view is at once: moving them all stutters on a phone. */
const MOST_MOVING = 120
/** From this many links on, those at rest are fainter. */
const MANY = 80
/** How near a line a finger, and a mouse, has to be. */
const REACH = { touch: 24, mouse: 10 }

const still = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

/** The layout on its way to the wanted one. */
function useMoving(want: Layout, atOnce: boolean): Layout {
  const [shown, setShown] = useState(want)
  const now = useRef(want)
  useEffect(() => {
    if (atOnce || still()) {
      now.current = want
      return
    }
    const from = now.current
    let start: number | undefined
    let frame = requestAnimationFrame(function step(time) {
      start ??= time
      const t = Math.min(1, (time - start) / MOVE_MS)
      now.current = between(from, want, 1 - (1 - t) ** 3)
      setShown(now.current)
      if (t < 1) frame = requestAnimationFrame(step)
    })
    return () => cancelAnimationFrame(frame)
  }, [want, atOnce])
  return atOnce || shown.width !== want.width || shown.boxes.size !== want.boxes.size || still() ? want : shown
}

/** What a box's looks say, in words. */
function boxTitle(b: ExplorerBox, layer: string): string {
  return [
    b.name,
    layer,
    b.standing === 'assumed' ? 'assumed' : b.standing === 'checked' ? 'checked' : '',
    b.gaps?.length ? `${b.gaps.length} not said yet` : '',
    b.wrong ? 'has a mistake' : '',
    b.how ? `${b.how} by your changes` : '',
  ]
    .filter(Boolean)
    .join(', ')
}

export function ExplorerStage({
  answer,
  pick,
  light,
  trace,
  flat,
  onPick,
}: {
  answer: ExplorerAnswer
  pick?: string
  light?: Lit
  trace: Trace
  flat: boolean
  onPick: (id: string | undefined) => void
}) {
  const stage = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  const [turn, setTurn] = useState(REST_TURN)
  const [turning, setTurning] = useState(false)
  const [over, setOver] = useState<string>()
  // The box Tab comes to; the arrow keys move it.
  const [stop, setStop] = useState<string>()
  /** Whether the browser gave the last tap to a box it was beside. */
  const moved = useRef(false)
  const drag = useRef<{ x: number; y: number; turn: number; moved: boolean }>(undefined)

  useEffect(() => {
    const el = stage.current
    if (!el) return
    const watch = new ResizeObserver(() => el.clientWidth && setWidth(el.clientWidth))
    watch.observe(el)
    return () => watch.disconnect()
  }, [])

  const { layers, boxes, links } = answer
  const order = useMemo(() => orderBoxes(layers, boxes, links), [layers, boxes, links])
  const want = useMemo(() => {
    const options = { layers, order, width: width || 1, tilt: flat ? 0 : 1, turn }
    const whole = layoutOf(options)
    // What fits on the screen stays as it is; more folds, so the picked and all that goes with it is near.
    return light && whole.height > window.innerHeight ? layoutOf({ ...options, named: light.boxes }) : whole
  }, [layers, order, width, flat, turn, light])
  const layout = useMoving(want, turning || boxes.length > MOST_MOVING || !width)

  const byId = useMemo(() => new Map(links.map((l) => [l.id, l])), [links])
  const lines = useMemo(() => linesOf(layout, links, !flat), [layout, links, flat])
  const lit = light ? lines.filter((l) => light.links.has(l.id)) : []
  const words = wordsOn(
    layout,
    (light ? lit : lines.filter((l) => l.id === over)).map((line) => ({ line, text: byId.get(line.id)!.word })),
  )

  // The picked box comes into view once the drawing has folded round it.
  const settled = layout === want
  const shownPick = useRef<string>(undefined)
  useEffect(() => {
    if (!settled || !width || shownPick.current === pick) return
    shownPick.current = pick
    if (!pick) return
    // Of a line both ends, and where they don't both fit, the one it starts at.
    const line = byId.get(pick)
    for (const id of line ? [line.to, line.from] : [pick]) {
      stage.current?.querySelector(`[data-box="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' })
    }
  }, [settled, width, pick, byId])

  const at = (e: PointerEvent) => {
    const r = stage.current!.getBoundingClientRect()
    return { x: e.clientX - r.left, y: e.clientY - r.top }
  }
  const under = (e: PointerEvent) =>
    linesAt(light && lit.length ? lit : lines, at(e), e.pointerType === 'mouse' ? REACH.mouse : REACH.touch)
  // Beside a box and yet given to it: a phone's browser moves a tap to the nearest
  // button, which would leave no line near a box to be picked.
  const beside = (e: PointerEvent) => {
    const r = (e.target as Element).closest('button')?.getBoundingClientRect()
    return Boolean(r && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom))
  }
  const onDown = (e: PointerEvent) => {
    moved.current = beside(e)
    if (e.button || ((e.target as Element).closest('button') && !moved.current)) return
    drag.current = { x: e.clientX, y: e.clientY, turn, moved: false }
    // So that a drag goes on outside of the drawing.
    stage.current?.setPointerCapture(e.pointerId)
  }
  const onMove = (e: PointerEvent) => {
    const d = drag.current
    if (!d) {
      if (e.pointerType === 'mouse' && !(e.target as Element).closest('button')) setOver(under(e)[0])
      return
    }
    const dx = e.clientX - d.x
    if (!d.moved && Math.hypot(dx, e.clientY - d.y) < 8) return
    if (!d.moved) {
      d.moved = true
      if (!flat) setTurning(true)
    }
    if (!flat) setTurn(Math.max(-1, Math.min(1, d.turn + dx / (width * 0.35))))
  }
  const onUp = (e: PointerEvent) => {
    const d = drag.current
    drag.current = undefined
    setTurning(false)
    if (!d || d.moved) return
    const p = at(e)
    const dot = [...layout.boxes].find(([, b]) => b.dot && Math.hypot(b.x - p.x, b.y - p.y) < 7)
    if (dot) return onPick(dot[0])
    // Lines that lie close: another tap there picks the next.
    const near = under(e)
    onPick(near.length ? near[(near.indexOf(pick ?? '') + 1) % near.length] : undefined)
  }
  const onCancel = () => {
    drag.current = undefined
    setTurning(false)
    setOver(undefined)
  }

  const onKeyDown = (e: KeyboardEvent) => {
    const from = (e.target as Element).closest('[data-box]')?.getAttribute('data-box')
    if (!from || !e.key.startsWith('Arrow') || e.altKey || e.ctrlKey || e.metaKey) return
    e.preventDefault()
    if (e.shiftKey) {
      const by = e.key === 'ArrowLeft' ? -0.2 : e.key === 'ArrowRight' ? 0.2 : 0
      if (!flat) setTurn(Math.max(-1, Math.min(1, turn + by)))
      return
    }
    const next = nextBox(layout, from, e.key)
    if (!next) return
    setStop(next)
    stage.current?.querySelector<HTMLElement>(`[data-box="${CSS.escape(next)}"]`)?.focus()
  }

  const named = boxes.filter((b) => layout.boxes.get(b.id) && !layout.boxes.get(b.id)!.dot)
  // In the order one reads them: plate by plate, row by row.
  named.sort((a, b) => {
    const [p, q] = [layout.boxes.get(a.id)!, layout.boxes.get(b.id)!]
    return p.plate - q.plate || p.row - q.row || p.col - q.col
  })
  const tabTo = [stop, pick].find((id) => named.some((b) => b.id === id)) ?? named[0]?.id
  const layerNames = new Map(layers.map((l) => [l.id, l.name]))
  const line = (l: Line, on: boolean) => {
    const link = byId.get(l.id)!
    return (
      <g
        key={l.id}
        data-link={l.id}
        className={cx(
          'exp-line',
          link.standing === 'assumed' && 'exp-line-assumed',
          link.how && `exp-line-${link.how}`,
          on && 'exp-line-on',
          on && trace === 'breaks' && 'exp-line-breaks',
          l.id === pick && 'exp-line-picked',
          l.id === over && 'exp-line-over',
          light && !on && 'exp-line-off',
        )}
      >
        {l.runs.map((r, i) => (
          <path key={i} d={r.d} className={r.behind ? 'exp-line-behind' : undefined} />
        ))}
        {on ? l.holes.map((h, i) => <ellipse key={i} cx={h.x} cy={h.y} rx="5" ry="2.5" />) : null}
        <path className="exp-arrow" d={arrowOf(l.points)} />
      </g>
    )
  }
  return (
    <div
      ref={stage}
      className={cx('exp-stage', flat && 'exp-stage-flat', over && 'exp-stage-over', turning && 'exp-stage-turning')}
      style={{ height: layout.height || 320 }}
      role="group"
      aria-label="What thopus knows, drawn. The arrow keys go from one thing to the next."
      onPointerDown={onDown}
      onPointerMove={onMove}
      onPointerUp={onUp}
      onPointerCancel={onCancel}
      onPointerLeave={() => setOver(undefined)}
      onKeyDown={onKeyDown}
    >
      {width ? (
        <>
          <svg width={layout.width} height={layout.height} aria-hidden="true">
            {[...layout.plates].reverse().map((p) => {
              const [a, b, c, d] = p.corners
              return (
                <g key={p.id}>
                  {flat ? null : (
                    <path
                      className="exp-plate-edge"
                      d={`M${d.x},${d.y} L${c.x},${c.y} L${b.x},${b.y} v4 L${c.x},${c.y + 5} L${d.x},${d.y + 5} z`}
                    />
                  )}
                  <polygon className="exp-plate" points={p.corners.map((q) => `${q.x},${q.y}`).join(' ')} />
                  {p.boxes ? null : (
                    <text className="exp-plate-none" x={(a.x + c.x) / 2} y={(a.y + c.y) / 2 + 4} textAnchor="middle">
                      nothing yet
                    </text>
                  )}
                </g>
              )
            })}
            <g className={links.length > MANY ? 'exp-lines exp-lines-many' : 'exp-lines'}>
              {/* Among many, the lines that have nothing to do with the pick are only in its way. */}
              {light && links.length > MANY
                ? null
                : lines.filter((l) => !light?.links.has(l.id)).map((l) => line(l, false))}
            </g>
            {[...layout.boxes].map(([id, b]) =>
              b.dot ? <circle key={id} className="exp-dot" cx={b.x} cy={b.y} r="2" /> : null,
            )}
            <g>{lit.map((l) => line(l, true))}</g>
            {layout.plates.map((p) => (
              <text key={p.id} className="exp-plate-name" x={p.corners[0].x} y={p.corners[0].y - 7}>
                {p.name}
              </text>
            ))}
          </svg>
          {named.map((b) => {
            const at = layout.boxes.get(b.id)!
            const label = boxTitle(b, layerNames.get(b.layer) ?? '')
            return (
              <button
                key={b.id}
                type="button"
                data-box={b.id}
                className={cx(
                  'exp-box',
                  b.standing === 'assumed' && 'exp-box-assumed',
                  b.how && `exp-box-${b.how}`,
                  b.id === pick && 'exp-box-picked',
                  light && !light.boxes.has(b.id) && 'exp-box-off',
                )}
                style={{ left: at.x - at.w / 2, top: at.y, width: at.w }}
                title={label}
                aria-label={label}
                aria-pressed={b.id === pick}
                tabIndex={b.id === tabTo ? 0 : -1}
                onFocus={() => setStop(b.id)}
                onClick={(e) => {
                  // A click without a pointer is a key's.
                  if (!e.detail || !moved.current) onPick(b.id === pick ? undefined : b.id)
                }}
              >
                <Glyph layer={b.layer} />
                <span className="exp-box-name">{b.name}</span>
                {b.wrong ? (
                  <span className="exp-mark exp-mark-wrong">!</span>
                ) : b.gaps?.length ? (
                  <span className="exp-mark exp-mark-gap">?</span>
                ) : b.standing === 'checked' ? (
                  <span className="exp-mark exp-mark-checked">✓</span>
                ) : null}
              </button>
            )
          })}
          {words.map((w) => (
            <span key={w.id} className="exp-word" style={{ left: w.x, top: w.y }} aria-hidden="true">
              {w.text}
            </span>
          ))}
        </>
      ) : null}
    </div>
  )
}
