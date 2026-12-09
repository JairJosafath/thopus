// The Health home's charts (#492, after Figma's 08 Cluster and the UX review's
// R-041; folded under Health's stuck list since #571): the last hour as Metric
// cards (CPU, memory and the API server), each chart drawn from
// /factory/health's own series; with Advanced mode on, each node's usage and a
// card per part of the factory with its pods (D1). The agent slots are drawn
// once, by Health itself.

import type { ComponentHealth, FactoryHealth, FullestNode, HealthSample, NodeHealth, PodHealth } from '../../k8s/health'
import { plural } from '../../model/describe'
import { API_STALL_MS } from '../../model/attention'
import { formatBytes, formatCpu, formatDuration } from '../../model/format'
import {
  asPercent,
  conditionLabel,
  drawable,
  hourPath,
  HOUR_MS,
  nodesUsage,
  rangeText,
  shareOf,
  usageTone,
  WARN_SHARE,
} from '../../model/factoryHealth'
import type { Trouble } from '../../k8s/sources'
import { ReadTroubles } from '../Status'
import './health.css'
import { When } from '../bits'
import { Badge, MetricCard, type BadgeTone, type DeltaTone } from '../ui/kit'

const COMPONENT_BADGE: Record<ComponentHealth['state'], [string, BadgeTone]> = {
  ok: ['Ready', 'ok'],
  degraded: ['Degraded', 'waiting'],
  down: ['Down', 'error'],
  absent: ['Not installed', 'neutral'],
  unknown: ['Unknown', 'neutral'],
}

export function HealthDashboard({
  health,
  loaded,
  troubles = [],
  now,
  advanced = false,
}: {
  health?: FactoryHealth
  loaded: boolean
  /** The health check that failed; what it read before still shows. */
  troubles?: Trouble[]
  now: number
  /** Advanced mode: the nodes, and each part's pods (D1). */
  advanced?: boolean
}) {
  const reading = !loaded || !health
  return (
    <>
      <ReadTroubles troubles={troubles} />
      <div className="dash">
        <div className="dash-metrics" role="group" aria-label="The last hour">
          <UsageCard what="CPU" health={health} reading={reading} now={now} advanced={advanced} />
          <UsageCard what="Memory" health={health} reading={reading} now={now} advanced={advanced} />
          <ApiCard health={health} reading={reading} now={now} />
        </div>
        {health ? (
          <p className="dash-sub">
            Sampled every 15 s · checked <When at={health.generatedAt} />
            {advanced ? ` · ${plural(health.nodes.length, 'node')}` : ''}
          </p>
        ) : null}

        {advanced ? (
          <>
            <section className="panel dash-nodes" aria-labelledby="dash-nodes">
              <h3 className="dash-panel-title" id="dash-nodes">
                Nodes
              </h3>
              {reading ? (
                <p className="panel-note">{troubles.length ? 'Not read.' : 'Reading the nodes’ usage…'}</p>
              ) : (
                <NodesTable health={health} />
              )}
            </section>

            <section className="panel dash-parts" aria-labelledby="dash-parts">
              <h3 className="dash-panel-title" id="dash-parts">
                Components
              </h3>
              {troubles.length && !health ? null : reading ? (
                <p className="panel-note">Reading the factory’s health…</p>
              ) : (
                <ul className="components">
                  {health.components.map((c) => (
                    <ComponentCard key={c.key} component={c} />
                  ))}
                </ul>
              )}
            </section>
          </>
        ) : null}
      </div>
    </>
  )
}

/* The last hour as Metric cards. */

interface Series {
  label: string
  className: string
  values: { t: number; v: number | undefined }[]
}

const CHART_W = 300
const CHART_H = 44

/**
 * A chart of the last hour in a Metric card: the series from the health's own
 * samples, a dashed line at a threshold, marks such as the API's stalls, and
 * a legend when it draws more than one line. Without two points of the first
 * series it says so in words instead: a flat line would say what nobody
 * measured.
 */
function HourChart({
  label,
  series,
  max,
  now,
  threshold,
  marks = [],
  empty,
}: {
  label: string
  series: Series[]
  max: number
  now: number
  threshold?: number
  marks?: number[]
  /** What the empty state says. */
  empty: string
}) {
  if (!series.length || !drawable(series[0].values)) {
    return <p className="hour-chart-empty">{empty}</p>
  }
  const x = (t: number) => ((t - (now - HOUR_MS)) / HOUR_MS) * CHART_W
  const ty = threshold === undefined ? undefined : CHART_H - 2 - (Math.min(threshold, max) / max) * (CHART_H - 4)
  const drawn = series.filter((s) => drawable(s.values))
  return (
    <div className="hour-chart">
      <svg viewBox={`0 0 ${CHART_W} ${CHART_H}`} preserveAspectRatio="none" role="img" aria-label={label}>
        <line className="hour-chart-base" x1="0" x2={CHART_W} y1={CHART_H - 0.5} y2={CHART_H - 0.5} />
        {ty !== undefined ? <line className="hour-chart-threshold" x1="0" x2={CHART_W} y1={ty} y2={ty} /> : null}
        {marks.map((t, i) => (
          <line key={i} className="hour-chart-mark" x1={x(t)} x2={x(t)} y1="0" y2={CHART_H} />
        ))}
        {drawn.map((s) => (
          <path
            key={s.label}
            className={`hour-chart-line ${s.className}`}
            d={hourPath(s.values, now, CHART_W, CHART_H, max)}
          />
        ))}
      </svg>
      {drawn.length > 1 ? (
        <div className="hour-chart-legend">
          {drawn.map((s) => (
            <span key={s.label} className={s.className}>
              <span className="hour-chart-key" aria-hidden="true" />
              {s.label}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  )
}

/**
 * The fullest node's line of one chart, and its highest point of the hour
 * (#141): one full node among idle ones is a small part of the nodes' sum.
 * Nothing when the line would lie on the nodes' own at every point, as it
 * does on one node: the chart then draws one line. The two lie on each other
 * within half a percent, less than a pixel of the chart and more than the
 * rounding of the share the server sends. Of equal peaks the hour's is the
 * first by name, whenever each was reached: the rule of a tie within one
 * sample (health.mjs).
 */
function fullestOf(
  points: { t: number; share: number | undefined; fullest: FullestNode | undefined }[],
): { series: Series; peak: FullestNode } | undefined {
  let peak: FullestNode | undefined
  let apart = false
  for (const { share, fullest } of points) {
    if (!fullest) continue
    if (!peak || fullest.share > peak.share || (fullest.share === peak.share && fullest.node < peak.node)) {
      peak = fullest
    }
    if (share === undefined || Math.abs(fullest.share - share) >= 0.005) apart = true
  }
  if (!peak || !apart) return undefined
  return {
    peak,
    series: {
      label: 'fullest node',
      className: 'spark-fullest',
      values: points.map((p) => ({ t: p.t, v: p.fullest?.share })),
    },
  }
}

const EMPTY_HISTORY = 'No samples yet: the last hour fills in as the UI samples the factory every 15 seconds.'

function points(health: FactoryHealth) {
  return (health.history ?? []).map((s: HealthSample) => ({
    ...s,
    t: Date.parse(s.at),
    cpuShare: shareOf(s.cpuMilli, s.cpuAllocatableMilli),
    memoryShare: shareOf(s.memoryBytes, s.memoryAllocatableBytes),
  }))
}

/** The delta's words for a share: a triangle when it passes the warning, so the tone is not all that says it. */
function shareDelta(share: number, node?: string): { text: string; tone: DeltaTone } {
  const tone = usageTone(share)
  const warn = tone === 'waiting' || tone === 'error'
  return {
    text: `${warn ? '▲ ' : ''}${node ? `fullest ${asPercent(share)} · ${node}` : `${asPercent(share)} used`}`,
    tone: tone === 'error' ? 'error' : tone === 'waiting' ? 'waiting' : 'neutral',
  }
}

/**
 * CPU or memory: the nodes' usage now, over what they allocate together; the
 * last hour of it, each point against the sample's own allocatable (#141), so
 * a node that joined or left since moves no earlier point, and a sample
 * without figures breaks the line. A second line is the fullest node's share
 * of itself, where it differs; CPU also draws CI's and the agents'.
 */
function UsageCard({
  what,
  health,
  reading,
  now,
  advanced,
}: {
  what: 'CPU' | 'Memory'
  health?: FactoryHealth
  reading: boolean
  now: number
  /** Names the fullest node; without Advanced mode it is the fullest machine. */
  advanced: boolean
}) {
  if (reading || !health) {
    return <MetricCard label={what} value="–" detail="Reading the machines’ usage…" />
  }
  const cpu = what === 'CPU'
  const format = cpu ? formatCpu : formatBytes
  if (!health.metrics) {
    return (
      <MetricCard
        label={what}
        value="–"
        chart={
          <p className="hour-chart-empty">
            No {cpu ? 'CPU' : 'memory'} figures: metrics-server is not installed (
            <span className="mono">make metrics-server</span>).
          </p>
        }
      />
    )
  }
  const pts = points(health)
  const shares = pts.map((p) => ({ t: p.t, v: cpu ? p.cpuShare : p.memoryShare }))
  const fullest = fullestOf(
    pts.map((p) => ({
      t: p.t,
      share: cpu ? p.cpuShare : p.memoryShare,
      fullest: cpu ? p.cpuFullest : p.memoryFullest,
    })),
  )
  // Now is the latest sample with figures, the chart's last point; before the
  // first, the nodes as they are.
  const latest = pts.at(-1)
  const sampled =
    latest && (cpu ? latest.cpuShare : latest.memoryShare) !== undefined
      ? {
          used: cpu ? latest.cpuMilli : latest.memoryBytes,
          allocatable: cpu ? latest.cpuAllocatableMilli : latest.memoryAllocatableBytes,
          fullest: fullest ? (cpu ? latest.cpuFullest : latest.memoryFullest) : undefined,
        }
      : undefined
  const usage = nodesUsage(health.nodes)
  const {
    used,
    allocatable,
    fullest: fullestNow,
  } = sampled ?? {
    used: cpu ? usage.cpuMilli : usage.memoryBytes,
    allocatable: cpu ? usage.cpuAllocatableMilli : usage.memoryAllocatableBytes,
    fullest: cpu ? usage.cpuFullest : usage.memoryFullest,
  }
  const share = shareOf(used, allocatable)
  const series: Series[] = [
    { label: advanced ? 'nodes' : 'all machines', className: 'spark-node', values: shares },
    ...(fullest ? [{ ...fullest.series, label: advanced ? 'fullest node' : 'fullest machine' }] : []),
    ...(cpu
      ? [
          {
            label: 'CI',
            className: 'spark-ci',
            values: pts.map((p) => ({ t: p.t, v: shareOf(p.ciCpuMilli, p.cpuAllocatableMilli) })),
          },
          {
            label: 'agents',
            className: 'spark-agents',
            values: pts.map((p) => ({ t: p.t, v: shareOf(p.agentCpuMilli ?? 0, p.cpuAllocatableMilli) })),
          },
        ]
      : []),
  ]
  const delta = fullestNow
    ? shareDelta(fullestNow.share, advanced ? fullestNow.node : 'a machine')
    : share !== undefined && usageTone(share) !== 'progress'
      ? shareDelta(share)
      : undefined
  return (
    <MetricCard
      label={what}
      value={share === undefined ? '–' : asPercent(share)}
      delta={delta}
      chart={
        <HourChart
          label={`${what} over the last hour, as a share of what the machines can give`}
          series={series}
          max={1}
          now={now}
          threshold={WARN_SHARE}
          empty={
            pts.length < 2 ? EMPTY_HISTORY : 'No figures in the last hour: no sample said what the nodes can allocate.'
          }
        />
      }
      range={rangeText(
        shares.map((s) => s.v),
        asPercent,
      )}
      compare={`warn at ${asPercent(WARN_SHARE)}`}
      detail={
        share === undefined
          ? 'of what the machines can give'
          : `now ${format(used)}` +
            (allocatable ? ` of ${format(allocatable)}` : '') +
            (fullest ? ` · peak ${advanced ? `${fullest.peak.node} ` : ''}${asPercent(fullest.peak.share)}` : '')
      }
    />
  )
}

/** The API server's response time over the last hour, its stalls marked. */
function ApiCard({ health, reading, now }: { health?: FactoryHealth; reading: boolean; now: number }) {
  if (reading || !health) return <MetricCard label="API server" value="–" detail="Reading the last hour…" />
  const pts = points(health)
  const latest = pts.at(-1)
  const fine = (ms: number) => formatDuration(ms, { fine: true })
  if (!latest) {
    return (
      <MetricCard
        label="API server"
        value="–"
        chart={<p className="hour-chart-empty">{EMPTY_HISTORY}</p>}
        detail="how long it takes to answer a read of the machines"
      />
    )
  }
  const worst = Math.max(...pts.map((p) => p.apiMs))
  const stalls = pts.filter((p) => p.apiFailed || p.apiMs >= API_STALL_MS)
  return (
    <MetricCard
      label="API server"
      value={latest.apiFailed ? 'No answer' : fine(latest.apiMs)}
      delta={
        stalls.length
          ? { text: `▲ ${plural(stalls.length, 'stall')} · worst ${fine(worst)}`, tone: 'error' }
          : { text: `worst ${fine(worst)}`, tone: 'neutral' }
      }
      chart={
        <HourChart
          label="The API server's response time over the last hour; stalls marked"
          series={[{ label: 'API', className: 'spark-api', values: pts.map((p) => ({ t: p.t, v: p.apiMs })) }]}
          max={Math.max(1000, worst)}
          now={now}
          threshold={worst >= API_STALL_MS ? API_STALL_MS : undefined}
          marks={stalls.map((p) => p.t)}
          empty={EMPTY_HISTORY}
        />
      }
      range={rangeText(
        pts.map((p) => p.apiMs),
        fine,
      )}
      compare={`stall at ${fine(API_STALL_MS)}`}
      detail="how long it takes to answer a read of the machines"
    />
  )
}

/* Each node's usage. */

function NodesTable({ health }: { health: FactoryHealth }) {
  return (
    <>
      <table className="nodes-table">
        <thead>
          <tr>
            <th scope="col">Node</th>
            <th scope="col">Status</th>
            <th scope="col">CPU</th>
            <th scope="col">Memory</th>
          </tr>
        </thead>
        <tbody>
          {health.nodes.map((node) => (
            <NodeRow key={node.name} node={node} metrics={health.metrics} />
          ))}
        </tbody>
      </table>
      {!health.metrics ? (
        <p className="panel-note">
          No CPU or memory figures: metrics-server is not installed (<span className="mono">make metrics-server</span>
          ).
        </p>
      ) : null}
    </>
  )
}

function NodeRow({ node, metrics }: { node: NodeHealth; metrics: boolean }) {
  return (
    <tr>
      <th scope="row" className="node-cell">
        <span className="node-name">{node.name}</span>
        <span className="node-size">
          {formatCpu(node.cpuAllocatableMilli)} · {formatBytes(node.memoryAllocatableBytes)}
        </span>
      </th>
      <td data-label="Status">
        <span className="node-status">
          {!node.ready ? <Badge tone="error">Not ready</Badge> : null}
          {node.pressure.map((p) => (
            <Badge tone="waiting" key={p}>
              {conditionLabel(p)}
            </Badge>
          ))}
          {node.ready && !node.pressure.length ? <Badge tone="ok">Ready</Badge> : null}
        </span>
      </td>
      <td data-label="CPU">
        {metrics ? (
          <Meter
            label={`CPU of ${node.name}`}
            used={node.cpuMilli}
            total={node.cpuAllocatableMilli}
            format={formatCpu}
          />
        ) : (
          <span className="muted">–</span>
        )}
      </td>
      <td data-label="Memory">
        {metrics ? (
          <Meter
            label={`Memory of ${node.name}`}
            used={node.memoryBytes}
            total={node.memoryAllocatableBytes}
            format={formatBytes}
          />
        ) : (
          <span className="muted">–</span>
        )}
      </td>
    </tr>
  )
}

/** A bar of used over allocatable, a tick at the warning (R-041), and the share. */
function Meter({
  label,
  used,
  total,
  format,
}: {
  label: string
  used?: number
  total: number
  format: (n: number | undefined) => string
}) {
  const share = shareOf(used, total)
  const tone = usageTone(share)
  const pct = share === undefined ? 0 : Math.round(Math.min(share, 1) * 100)
  return (
    <span className={`meter tone-${tone}`} title={`${format(used)} of ${format(total)}`}>
      <span
        className="meter-track"
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct}
        aria-valuetext={share === undefined ? 'no figure' : `${asPercent(share)}, ${format(used)} of ${format(total)}`}
      >
        <span className="meter-fill" style={{ width: `${pct}%` }} />
        <span className="meter-tick" style={{ left: `${WARN_SHARE * 100}%` }} aria-hidden="true" />
      </span>
      <span className="meter-value">{share === undefined ? '–' : asPercent(share)}</span>
    </span>
  )
}

/* A card per part of the factory. */

function ComponentCard({ component }: { component: ComponentHealth }) {
  const cpu = sumOf(component.pods, 'cpuMilli')
  const memory = sumOf(component.pods, 'memoryBytes')
  const restarts = component.pods.reduce((n, p) => n + p.restarts, 0)
  const recent = component.pods.find((p) => p.restartedRecently)?.lastRestart
  const waiting = component.pods.find((p) => p.waiting)?.waiting
  const [label, tone] = COMPONENT_BADGE[component.state]
  return (
    <li className={`component component-${tone}`}>
      <div className="component-head">
        <span className="component-name">{component.name}</span>
        <Badge tone={tone}>{label}</Badge>
        {waiting ? <Badge tone="error">{waiting}</Badge> : null}
      </div>
      <div className="component-role">{component.role}</div>
      {component.pods.length ? (
        <div className="component-sub">
          <span>
            {component.pods.filter((p) => p.ready).length}/{component.pods.length} ready
            {restarts ? ` · ${plural(restarts, 'restart')}` : ''}
            {recent ? (
              <>
                {' '}
                · last <When at={recent.at} />
              </>
            ) : null}
          </span>
          {cpu !== undefined || memory !== undefined ? (
            <span className="component-usage">
              {formatCpu(cpu)} · {formatBytes(memory)}
            </span>
          ) : null}
        </div>
      ) : null}
    </li>
  )
}

function sumOf(pods: PodHealth[], field: 'cpuMilli' | 'memoryBytes'): number | undefined {
  const values = pods.map((p) => p[field]).filter((v): v is number => v !== undefined)
  return values.length ? values.reduce((a, b) => a + b, 0) : undefined
}
