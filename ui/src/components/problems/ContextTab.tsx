// What thopus knows about an app, on its Context tab: the explorer (#818) when
// the planner's files say what they are, else the plain graph of free notes
// (ContextGraph.tsx). The explorer is a chunk of its own, loaded the first time
// the tab is on the screen.

import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { Problem, Unit } from '../../k8s/types'
import { hasTyped } from '../../model/explorer'
import { ContextGraph } from './ContextGraph'
import type { ExplorerProps } from './Explorer'

const Explorer = lazy(() =>
  // A page left open over an upgrade asks for a chunk that is gone: the plain graph does.
  import('./Explorer').catch(() => ({ default: ({ plain }: ExplorerProps) => <>{plain}</> })),
)

export function ContextTab({
  problem,
  units,
  writer,
  selected,
  onSelect,
  unitHref,
}: {
  problem: Problem
  /** The Problem's own Units. */
  units: Unit[]
  /** Unset where nothing of it can be changed: a plan that waits for a person (#962). */
  writer?: ProblemWriter
  /** The picked node, kept in the address by the page: unit:<name>, file:<name> or link:<id>. */
  selected?: string
  onSelect: (id: string | undefined) => void
  unitHref: (name: string) => string | undefined
}) {
  const names = useMemo(() => units.map((u) => u.metadata.name), [units])
  const typed = hasTyped(problem)
  const root = useRef<HTMLDivElement>(null)
  // The page's tabs keep their panels mounted: one that isn't shown has no width.
  const [seen, setSeen] = useState(false)
  useEffect(() => {
    const el = root.current
    if (!el || seen) return
    const watch = new ResizeObserver(() => {
      if (el.offsetWidth) setSeen(true)
    })
    watch.observe(el)
    return () => watch.disconnect()
  }, [seen, typed])

  const plain = (
    <ContextGraph problem={problem} units={names} selected={selected} onSelect={onSelect} unitHref={unitHref} />
  )
  if (!typed) return plain
  const loading = (
    <p className="muted" role="status">
      Drawing what thopus knows…
    </p>
  )
  return (
    <div ref={root}>
      {seen ? (
        <Suspense fallback={loading}>
          <Explorer
            problem={problem}
            units={units}
            writer={writer}
            selected={selected}
            onSelect={onSelect}
            unitHref={unitHref}
            loading={loading}
            plain={plain}
          />
        </Suspense>
      ) : (
        loading
      )}
    </div>
  )
}
