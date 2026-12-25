// A Problem's open context as a graph (docs/plans/done/ontology.md, "The UI"): a
// node per context file, coloured by its kind (any word the planner wrote),
// and a node per Unit the files name or link to; a solid edge per link, and a
// dashed one per Unit a file names. A node is a button: selecting one lights
// its edges with their words and lists its links beside the graph, and a
// Unit's links to its page. Below the graph, the same as a list, for a reader
// who doesn't see it.

import { useMemo, type KeyboardEvent } from 'react'
import type { Problem } from '../../k8s/types'
import {
  contextGraph,
  edgePath,
  nodeLinks,
  NODE_H,
  NODE_W,
  type ContextGraph as Graph,
  type GraphNode,
} from '../../model/contextGraph'
import { ExternalLinkIcon } from '../icons'
import { Badge } from '../ui/kit'
import './graph.css'
import { spaced } from '../../model/words'

function toneClass(n: { unit: boolean; tone?: number }) {
  return n.unit ? 'ctx-unit' : `ctx-tone-${n.tone}`
}

/** A name cut to fit a node. */
function fit(name: string, room: number) {
  return name.length > room ? `${name.slice(0, room - 1)}…` : name
}

function Legend({ graph }: { graph: Graph }) {
  const kinds = graph.columns.filter((c) => c.count)
  return (
    <ul className="ctx-legend" aria-label="Kinds">
      {kinds.map((c) => {
        const tone = c.unit ? undefined : graph.nodes.find((n) => n.kind === c.kind)?.tone
        return (
          <li key={c.kind} className={`ctx-legend-item ${toneClass({ unit: c.unit, tone })}`}>
            <span className="ctx-swatch" aria-hidden="true" />
            {c.unit ? 'Parts' : spaced(c.kind)} <span className="ctx-legend-count">{c.count}</span>
          </li>
        )
      })}
      <li className="ctx-legend-item ctx-legend-edge">
        <svg width="28" height="8" aria-hidden="true">
          <line x1="0" y1="4" x2="28" y2="4" className="ctx-edge" />
        </svg>
        links to
      </li>
      <li className="ctx-legend-item ctx-legend-edge">
        <svg width="28" height="8" aria-hidden="true">
          <line x1="0" y1="4" x2="28" y2="4" className="ctx-edge ctx-edge-names" />
        </svg>
        names the part
      </li>
    </ul>
  )
}

function Details({
  graph,
  node,
  unitHref,
  onSelect,
}: {
  graph: Graph
  node: GraphNode
  unitHref: (name: string) => string | undefined
  onSelect: (id: string | undefined) => void
}) {
  const { out, in: into } = nodeLinks(graph, node.id)
  const href = node.unit ? unitHref(node.name) : undefined
  const item = node.item
  const row = (other: GraphNode, word: string, key: string, note?: string) => (
    <li key={key}>
      {word ? <span className="ctx-detail-word">{word}</span> : null}
      <button type="button" className="link-button mono" onClick={() => onSelect(other.id)}>
        {other.name}
      </button>
      <span className="muted small">
        {' '}
        · {other.unit ? 'Part' : spaced(other.kind)}
        {note ? ` · ${note}` : ''}
      </span>
    </li>
  )
  return (
    <aside className="panel ctx-details" aria-label={`${node.unit ? 'Part' : spaced(node.kind)} ${node.name}`}>
      <div className="ctx-details-head">
        <span className={`ctx-kind-chip ${toneClass(node)}`}>{node.unit ? 'Part' : spaced(node.kind)}</span>
        <h3 className="ctx-details-name mono">{node.name}</h3>
      </div>
      <p className="muted small">
        {node.unit
          ? 'A part of this app: its agents get the context files that name it, and what those link to.'
          : `context/${node.name}.md, in the app’s repository.`}
      </p>
      {item?.core ? (
        <p className="small">
          Typed: {[item.core, item.standing, item.scope && `in ${item.scope}`].filter(Boolean).join(', ')}.
        </p>
      ) : null}
      {item?.wrong ? (
        <>
          <h4 className="ctx-details-section">What is wrong</h4>
          <p className="small">{item.wrong}</p>
        </>
      ) : null}
      {item?.gaps?.length ? (
        <>
          <h4 className="ctx-details-section">Not said yet</h4>
          <ul className="ctx-detail-list">
            {item.gaps.map((g) => (
              <li key={g.key}>{g.text}</li>
            ))}
          </ul>
        </>
      ) : null}
      {href ? (
        <p>
          <a href={href}>Open its page</a>
        </p>
      ) : null}
      <h4 className="ctx-details-section">{node.unit ? 'Named by' : 'Links to'}</h4>
      {(node.unit ? into : out).length ? (
        <ul className="ctx-detail-list">
          {(node.unit ? into : out).map(({ node: other, edge }) =>
            row(other, edge.type === 'names' ? 'names it' : edge.label, edge.id, edge.note),
          )}
        </ul>
      ) : (
        <p className="muted small">Nothing.</p>
      )}
      {node.unit ? null : (
        <>
          <h4 className="ctx-details-section">Linked from</h4>
          {into.length ? (
            <ul className="ctx-detail-list">
              {into.map(({ node: other, edge }) => row(other, edge.label, edge.id, edge.note))}
            </ul>
          ) : (
            <p className="muted small">Nothing.</p>
          )}
        </>
      )}
      <button type="button" className="link-button small" onClick={() => onSelect(undefined)}>
        Clear the selection
      </button>
    </aside>
  )
}

export function ContextGraph({
  problem,
  units,
  selected,
  onSelect,
  unitHref,
}: {
  problem: Problem
  /** The Problem's Units, by name. */
  units: string[]
  /** The selected node's id, kept in the address by the page. */
  selected?: string
  onSelect: (id: string | undefined) => void
  unitHref: (name: string) => string | undefined
}) {
  const graph = useMemo(() => contextGraph(problem, units), [problem, units])
  const repo = problem.status?.repositoryURL
  if (!graph.nodes.length) {
    return (
      <section className="panel" aria-label="What thopus knows">
        <h2 className="object-section">What thopus knows</h2>
        <p className="muted">
          {problem.spec.idea
            ? 'Nothing yet: its planner writes it down, a file per thing it learns about the app, and agents get the files that name their part.'
            : 'A hand-written app has no planner, so thopus knows nothing of it.'}
        </p>
      </section>
    )
  }
  const node = graph.nodes.find((n) => n.id === selected)
  const lit = new Set<string>()
  if (node) {
    lit.add(node.id)
    for (const e of graph.edges) {
      if (e.from === node.id) lit.add(e.to)
      if (e.to === node.id) lit.add(e.from)
    }
  }
  const byId = new Map(graph.nodes.map((n) => [n.id, n]))
  const kinds = graph.columns.filter((c) => c.count && !c.unit).length
  // A node is a button: Enter and Space select it; Escape clears the selection.
  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape') onSelect(undefined)
  }
  return (
    <div className="ctx">
      <div className="ctx-head">
        <p className="view-caption">
          {graph.shown} context {graph.shown === 1 ? 'file' : 'files'} of {kinds} {kinds === 1 ? 'kind' : 'kinds'}
          {graph.total > graph.shown ? `, of ${graph.total} in all` : ''}. A kind is any word its planner writes; agents
          get the files that name their part and what those link to. Select one for its links.
        </p>
        {repo ? (
          <a className="repo-group-link" href={repo} target="_blank" rel="noreferrer">
            Its context/ in Git <ExternalLinkIcon size={12} />
          </a>
        ) : null}
      </div>
      {graph.total > graph.shown ? (
        <Badge tone="neutral">The status lists the first {graph.shown} files by name.</Badge>
      ) : null}
      {graph.wrong ? (
        <Badge tone="waiting">
          {graph.wrong} {graph.wrong === 1 ? 'file has' : 'files have'} a mistake, which stops nothing else.
        </Badge>
      ) : null}
      {graph.gaps ? (
        <p className="muted small">
          {graph.gaps} {graph.gaps === 1 ? 'thing isn’t' : 'things aren’t'} said yet. Nothing waits for{' '}
          {graph.gaps === 1 ? 'it' : 'them'}; gaps.md in the app’s repository lists{' '}
          {graph.gaps === 1 ? 'it' : 'them all'}.
        </p>
      ) : null}
      <Legend graph={graph} />
      <div className={node ? 'ctx-body ctx-body-selected' : 'ctx-body'}>
        <div className="ctx-canvas">
          <div
            className="ctx-plane"
            style={{ width: graph.width + 64, height: graph.height }}
            role="group"
            aria-label={`What thopus knows about ${problem.metadata.name}, as a graph`}
          >
            <svg className="ctx-svg" width={graph.width + 64} height={graph.height} aria-hidden="true">
              {graph.columns.map((c, i) =>
                c.count ? (
                  <text key={`head-${i}`} className="ctx-col-head" x={c.x} y={c.y + 14}>
                    {c.unit ? 'PARTS' : spaced(c.kind).toUpperCase()}
                  </text>
                ) : null,
              )}
              <g>
                {graph.edges.map((e) => {
                  const from = byId.get(e.from)!
                  const to = byId.get(e.to)!
                  const { d, mid } = edgePath(from, to)
                  const on = node && (e.from === node.id || e.to === node.id)
                  const cls = [
                    'ctx-edge',
                    e.type === 'names' && 'ctx-edge-names',
                    on && 'ctx-edge-on',
                    node && !on && 'ctx-dim',
                  ]
                    .filter(Boolean)
                    .join(' ')
                  return (
                    <g key={e.id}>
                      <path d={d} className={cls} markerEnd={on ? 'url(#ctx-arrow-on)' : 'url(#ctx-arrow)'} />
                      {e.label && on ? (
                        <text className="ctx-edge-label" x={mid.x} y={mid.y - 4} textAnchor="middle">
                          {fit(e.label, 18)}
                        </text>
                      ) : null}
                    </g>
                  )
                })}
              </g>
              <defs>
                <marker
                  id="ctx-arrow"
                  viewBox="0 0 8 8"
                  refX="7"
                  refY="4"
                  markerWidth="7"
                  markerHeight="7"
                  orient="auto"
                >
                  <path d="M0,0 L8,4 L0,8 z" className="ctx-arrow" />
                </marker>
                <marker
                  id="ctx-arrow-on"
                  viewBox="0 0 8 8"
                  refX="7"
                  refY="4"
                  markerWidth="7"
                  markerHeight="7"
                  orient="auto"
                >
                  <path d="M0,0 L8,4 L0,8 z" className="ctx-arrow ctx-arrow-on" />
                </marker>
              </defs>
            </svg>
            {graph.nodes.map((n) => {
              const cls = [
                'ctx-node',
                toneClass(n),
                n.id === selected && 'ctx-node-selected',
                node && !lit.has(n.id) && 'ctx-dim',
              ]
                .filter(Boolean)
                .join(' ')
              return (
                <button
                  key={n.id}
                  type="button"
                  className={cls}
                  style={{ left: n.x, top: n.y, width: NODE_W, height: NODE_H }}
                  aria-pressed={n.id === selected}
                  title={`${n.unit ? 'Part' : spaced(n.kind)} ${n.name}`}
                  onClick={() => onSelect(selected === n.id ? undefined : n.id)}
                  onKeyDown={onKey}
                  data-node={n.id}
                >
                  <span className="ctx-node-kind">{n.unit ? 'Part' : spaced(n.kind)}</span>{' '}
                  <span className="ctx-node-name mono">{n.name}</span>
                </button>
              )
            })}
          </div>
        </div>
        {node ? <Details graph={graph} node={node} unitHref={unitHref} onSelect={onSelect} /> : null}
      </div>
      <details className="ctx-list">
        <summary>What thopus knows, as a list</summary>
        <ul>
          {graph.nodes
            .filter((n) => !n.unit)
            .map((n) => {
              const { out } = nodeLinks(graph, n.id)
              return (
                <li key={n.id}>
                  <span className="ctx-detail-word">{spaced(n.kind)}</span> <span className="mono">{n.name}</span>
                  {out.length ? (
                    <span className="muted small">
                      {' '}
                      ·{' '}
                      {out
                        .map(({ node: o, edge }) =>
                          edge.type === 'names' ? `names ${o.name}` : `${edge.label || 'links to'} ${o.name}`,
                        )
                        .join(', ')}
                    </span>
                  ) : null}
                </li>
              )
            })}
        </ul>
      </details>
    </div>
  )
}
