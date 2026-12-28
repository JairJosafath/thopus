// The explorer's drawing (#818) as one sees it: the scene in three.js
// (explorerScene.ts) and over it the names, which are buttons, so a finger, the
// keyboard and a screen reader have them as anywhere on the page. A name of a
// layer opens that plate from above. Without WebGL ExplorerStage.tsx draws.

import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import {
  boxTitle,
  failsAtRest,
  markOf,
  stepsOf,
  wordOn,
  type ExplorerAnswer,
  type Lit,
  type Trace,
} from '../../model/explorer'
import { nextInSpace, spaceOf, type Space } from '../../model/explorerSpace'
import { compareText } from '../../model/order'
import { cx } from '../ui/kitClasses'
import { createScene, type ExplorerScene } from './explorerScene'

/** Under this width it is laid out for a phone. */
const NARROW = 620

/** The last layout: an answer to another pick has the same boxes, which keep their places. */
let last: { key: string; space: Space } | undefined
function spaceFor({ layers, boxes, links }: ExplorerAnswer, narrow: boolean): Space {
  const key = JSON.stringify([
    narrow,
    layers.map((l) => l.id),
    boxes.map((b) => [b.id, b.layer, b.scope]),
    links.map((l) => [l.id, l.how === 'added']),
  ])
  if (last?.key !== key) last = { key, space: spaceOf(layers, boxes, links, narrow) }
  return last.space
}

export function ExplorerSpace({
  answer,
  pick,
  light,
  trace,
  flat,
  pad,
  onPick,
  onFail,
}: {
  answer: ExplorerAnswer
  pick?: string
  light?: Lit
  trace: Trace
  flat: boolean
  /** How much of its right side and its foot the panel lies over. */
  pad: { right: number; bottom: number }
  onPick: (id: string | undefined) => void
  /** There is no WebGL here. */
  onFail: () => void
}) {
  const host = useRef<HTMLDivElement>(null)
  const scene = useRef<ExplorerScene>(undefined)
  const [narrow, setNarrow] = useState<boolean>()
  const [only, setOnly] = useState<number>()
  const [moved, setMoved] = useState(false)
  // The box Tab comes to; the arrow keys move it.
  const [stop, setStop] = useState<string>()

  // What the scene calls is always the latest.
  const acts = useRef({ onPick, onFail })
  useEffect(() => {
    acts.current = {
      onPick: (id) => {
        // What it is linked to stands on the other plates.
        setOnly(undefined)
        onPick(id)
      },
      onFail,
    }
  })
  useEffect(() => {
    const el = host.current!
    const made = createScene(el, { onPick: (id) => acts.current.onPick(id), onMoved: setMoved })
    if (!made) {
      acts.current.onFail()
      return
    }
    scene.current = made
    // For the browser tests, which can't see where a solid or a cable is.
    Object.assign(el, { cables: made.cables, solids: made.solids })
    const watch = new ResizeObserver(() => el.clientWidth && setNarrow(el.clientWidth < NARROW))
    watch.observe(el)
    return () => {
      watch.disconnect()
      made.dispose()
      scene.current = undefined
    }
  }, [])

  const { layers, boxes, links, pins } = answer
  const space = useMemo(() => (narrow === undefined ? undefined : spaceFor(answer, narrow)), [answer, narrow])
  const marks = useMemo(() => new Map(boxes.map((b) => [b.id, markOf(b, pins)])), [boxes, pins])
  const fails = useMemo(() => failsAtRest(links), [links])
  const steps = useMemo(() => stepsOf(answer, pick, trace), [answer, pick, trace])
  const { right, bottom } = pad
  useEffect(() => {
    if (!space) return
    scene.current?.draw({
      space,
      boxes: boxes.map((b) => ({
        id: b.id,
        layer: b.layer,
        assumed: b.standing === 'assumed',
        mark: marks.get(b.id),
        how: b.how,
      })),
      links: links.map((l) => ({
        ...l,
        word: wordOn(l),
        fails: fails.has(l.id),
        assumed: l.standing === 'assumed',
        when: Boolean(l.when),
      })),
      pick,
      light,
      steps,
      only,
      flat,
      pad: { right, bottom },
    })
  }, [space, boxes, links, fails, marks, pick, light, steps, only, flat, right, bottom])

  // In the order one reads them: plate by plate, row by row.
  const read = useMemo(() => {
    if (!space) return []
    const at = (id: string) => space.boxes.get(id)!
    return boxes
      .filter((b) => space.boxes.has(b.id))
      .sort((a, b) => {
        const [p, q] = [at(a.id), at(b.id)]
        return p.plate - q.plate || p.row - q.row || p.x - q.x || compareText(a.id, b.id)
      })
  }, [space, boxes])
  const here = only === undefined ? read : read.filter((b) => space?.boxes.get(b.id)?.plate === only)
  const tabTo = [stop, pick].find((id) => here.some((b) => b.id === id)) ?? here[0]?.id
  const layerNames = new Map(layers.map((l) => [l.id, l.name]))

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return
    if (e.key === 'Escape' && only !== undefined && !pick) {
      e.stopPropagation()
      setOnly(undefined)
      return
    }
    if (e.key === '+' || e.key === '=') return scene.current?.zoom(0.8)
    if (e.key === '-') return scene.current?.zoom(1.25)
    if (e.key === '0') return scene.current?.home()
    const from = (e.target as Element).closest('[data-box]')?.getAttribute('data-box')
    if (!from || !space || !e.key.startsWith('Arrow')) return
    e.preventDefault()
    if (e.shiftKey) {
      if (e.key === 'ArrowLeft') scene.current?.turn(-0.15)
      if (e.key === 'ArrowRight') scene.current?.turn(0.15)
      return
    }
    const next = nextInSpace(space, from, e.key, only)
    if (next) goTo(next)
  }
  // Its name may have had no room: it has to show before it can have the focus.
  const goTo = (id: string) => {
    scene.current?.point(id)
    setStop(id)
    host.current?.querySelector<HTMLElement>(`[data-box="${CSS.escape(id)}"]`)?.focus({ preventScroll: true })
  }

  return (
    <div className="exp-space" onKeyDown={onKeyDown}>
      <div
        ref={host}
        className="exp-scene"
        role="group"
        aria-label="What thopus knows, drawn. The arrow keys go from one thing to the next."
      >
        {(space?.scopes ?? []).map((s, i) =>
          s.name ? (
            <span key={s.name} data-scope={i} className="exp-tag exp-scope-name" aria-hidden="true">
              {s.name.replaceAll('-', ' ')}
            </span>
          ) : null,
        )}
        {space
          ? layers.map((l, i) => (
              <button
                key={l.id}
                type="button"
                data-plate={i}
                className="exp-tag exp-layer"
                aria-pressed={only === i}
                title={only === i ? 'Back to all layers' : 'Open this layer from above'}
                onClick={() => setOnly(only === i ? undefined : i)}
              >
                {l.name}
              </button>
            ))
          : null}
        {read.map((b) => {
          const mark = marks.get(b.id)
          const label = boxTitle(b, layerNames.get(b.layer) ?? '', mark === 'gap' && !b.gaps?.length)
          return (
            <button
              key={b.id}
              type="button"
              data-box={b.id}
              className={cx(
                'exp-tag exp-name',
                `exp-name-${b.layer}`,
                b.standing === 'assumed' && 'exp-name-assumed',
                b.how && `exp-name-${b.how}`,
                b.id === pick && 'exp-name-picked',
              )}
              title={label}
              aria-label={label}
              aria-pressed={b.id === pick}
              tabIndex={b.id === tabTo ? 0 : -1}
              onFocus={(e) => {
                setStop(b.id)
                // A press gives the focus too, and lighting moves the names: this one has to stay under the finger.
                if (e.currentTarget.matches(':focus-visible')) scene.current?.point(b.id)
              }}
              onBlur={() => scene.current?.point(undefined)}
              onClick={() => acts.current.onPick(b.id === pick ? undefined : b.id)}
            >
              {b.name}
              {mark === 'wrong' ? (
                <span className="exp-mark exp-mark-wrong">!</span>
              ) : mark ? (
                <span className="exp-mark exp-mark-gap">?</span>
              ) : b.standing === 'checked' ? (
                <span className="exp-mark exp-mark-checked">✓</span>
              ) : null}
            </button>
          )
        })}
      </div>
      <div className="exp-lens" style={{ bottom: bottom + 10 }}>
        <button type="button" aria-label="Nearer" title="Nearer" onClick={() => scene.current?.zoom(0.75)}>
          +
        </button>
        <button type="button" aria-label="Further away" title="Further away" onClick={() => scene.current?.zoom(1.33)}>
          −
        </button>
        {moved || only !== undefined ? (
          <button
            type="button"
            className="exp-lens-all"
            onClick={() => (only === undefined ? scene.current?.home() : setOnly(undefined))}
          >
            {only === undefined ? 'Fit' : 'All layers'}
          </button>
        ) : null}
      </div>
    </div>
  )
}
