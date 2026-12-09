// A Benchmark's page (docs/plans/done/measure-and-improve.md, step 7): what it
// compares and from where, each variant's approval rate, rounds, time, cost
// and tokens, its Scorers' criteria by variant, every rate and median with its
// 95% interval, a table per role of each variant's first turn, overhead and
// tokens (docs/plans/done/harness-choice.md, step 10), and the comparison in a
// sentence; its runs link to their Tasks.

import type { Benchmark, Task } from '../../k8s/types'
import {
  benchmarkRoleTables,
  benchmarkRuns,
  describeBenchmarkRate,
  describeMedian,
  variantCost,
  variantMinutes,
} from '../../model/benchmark'
import { formatCost, formatTokens } from '../../model/problem'
import { describeTaskPhase, plural } from '../../model/describe'
import { ObjectHeader } from '../ObjectHeader'
import { pageHref, projectCrumb } from './links'
import '../factory/tokens.css'

export function BenchmarkPage({ bench, tasks }: { bench: Benchmark; tasks: Task[] }) {
  const ns = bench.metadata.namespace ?? ''
  const name = bench.metadata.name
  const spec = bench.spec
  const status = bench.status
  const runs = benchmarkRuns(bench, tasks)
  const variants = status?.variants ?? []
  const criteria = [
    ...new Map(
      variants.flatMap((v) => v.criteria ?? []).map((c) => [`${c.scorer}\u0000${c.criterion}`, c] as const),
    ).values(),
  ]
  const roleTables = benchmarkRoleTables(variants)
  const goals = status?.goals?.length ? status.goals : spec.goals.map((g) => g.goal ?? `Issue #${g.issue}`)
  return (
    <div className="shell-page object-page">
      <ObjectHeader
        kind="Benchmark"
        name={name}
        namespace={ns}
        breadcrumb={[
          projectCrumb(ns),
          { label: `Unit ${spec.unitRef.name}`, href: pageHref(ns, 'Unit', spec.unitRef.name) },
        ]}
        conditions={status?.conditions ?? []}
        childrenTitle="Its runs"
        children={runs.map((t) => ({
          kind: 'Task',
          name: t.metadata.name,
          href: pageHref(ns, 'Task', t.metadata.name),
          note: `${t.spec.benchmark?.variant}, goal ${(t.spec.benchmark?.goal ?? 0) + 1}, run ${t.spec.benchmark?.repetition}: ${describeTaskPhase(t.status?.phase).label}`,
        }))}
        links={[]}
        sections={{
          overview: (
            <>
              <section className="panel" aria-labelledby="benchmark-found">
                <h2 className="panel-title small-title" id="benchmark-found">
                  What it found
                </h2>
                <p className="panel-text">{status?.comparison || 'No run has finished yet.'}</p>
                <div className="tokens-table-wrap">
                  <table className="tokens-table">
                    <caption className="visually-hidden">Each variant’s runs, with 95% intervals</caption>
                    <thead>
                      <tr>
                        <th scope="col">Variant</th>
                        <th scope="col">Finished</th>
                        <th scope="col">Approved</th>
                        <th scope="col">Rounds</th>
                        <th scope="col">Time</th>
                        <th scope="col">Cost</th>
                        <th scope="col">Tokens</th>
                      </tr>
                    </thead>
                    <tbody>
                      {variants.map((v) => (
                        <tr key={v.name}>
                          <th scope="row">{v.name}</th>
                          <td>
                            {v.finished ?? 0} of {v.tasks ?? 0}
                          </td>
                          <td>{describeBenchmarkRate(v.approval)}</td>
                          <td title="On average">{v.meanRounds ?? '–'}</td>
                          <td title="The median a Task, from creation to end, with its 95% interval">
                            {variantMinutes(v)}
                          </td>
                          <td title="The median a Task, over those with a cost, with its 95% interval">
                            {variantCost(v)}
                          </td>
                          <td title="The median a Task, over those whose every run reported its tokens, with its 95% interval">
                            {describeMedian(v.tokens, formatTokens)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {criteria.length ? (
                  <div className="tokens-table-wrap">
                    <table className="tokens-table">
                      <caption>What its Scorers found, by variant</caption>
                      <thead>
                        <tr>
                          <th scope="col">Criterion</th>
                          {variants.map((v) => (
                            <th scope="col" key={v.name}>
                              {v.name}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {criteria.map((c) => (
                          <tr key={`${c.scorer}/${c.criterion}`}>
                            <th scope="row" className="score-criterion">
                              {c.criterion} <span className="muted">({c.scorer})</span>
                            </th>
                            {variants.map((v) => {
                              const r = v.criteria?.find((x) => x.scorer === c.scorer && x.criterion === c.criterion)
                              return (
                                <td key={v.name}>
                                  {describeBenchmarkRate(r?.rate)}
                                  {r?.unclear ? `, ${r.unclear} unclear` : ''}
                                </td>
                              )
                            })}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : null}
                <p className="panel-note">
                  A variant is ahead only when its 95% interval is wholly above another’s, and faster, cheaper or leaner
                  only when its median’s is wholly below, from six finished runs each; below six an interval is the
                  whole range. Its runs never merge: an approved one ends Approved.
                </p>
              </section>
              {roleTables.length ? (
                <section className="panel" aria-labelledby="benchmark-roles">
                  <h2 className="panel-title small-title" id="benchmark-roles">
                    Each role’s context
                  </h2>
                  {roleTables.map((t) => (
                    <div className="tokens-table-wrap" key={t.role}>
                      <table className="tokens-table">
                        <caption>{t.label}</caption>
                        <thead>
                          <tr>
                            <th scope="col">Variant</th>
                            <th scope="col">Ran on</th>
                            <th scope="col">Runs</th>
                            <th scope="col">First turn</th>
                            <th scope="col">Overhead</th>
                            <th scope="col">Tokens a run</th>
                          </tr>
                        </thead>
                        <tbody>
                          {t.rows.map((r) => (
                            <tr key={r.variant}>
                              <th scope="row">{r.variant}</th>
                              <td>{r.ranOn}</td>
                              <td>{r.runs}</td>
                              <td title="The median first turn, with its 95% interval">{r.firstTurn}</td>
                              <td title="The median first turn less the prompt at four bytes a token: an estimate">
                                {r.overhead}
                              </td>
                              <td title="The median, with its 95% interval">{r.tokens}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  ))}
                  <p className="panel-note">
                    The first turn is what a run’s first session held before its agent did anything: measured, from the
                    harness’s own report. The overhead is about how much of it was the harness’s own (its system prompt
                    and tools): the first turn less the prompt, at four bytes a token, so an estimate. On the same goal
                    the prompt is the same, so a difference of first turns between variants is exact.
                  </p>
                </section>
              ) : null}
              <section className="panel" aria-labelledby="benchmark-what">
                <h2 className="panel-title small-title" id="benchmark-what">
                  What it compares
                </h2>
                <dl className="facts">
                  <dt>From</dt>
                  <dd className="mono">{spec.base}</dd>
                  <dt>Variants</dt>
                  <dd>
                    {spec.variants
                      .map(
                        (v) =>
                          `${v.name}: ${v.implementerRef.name} implements, ${(v.reviewerRef ?? v.implementerRef).name} reviews${v.verifierRef ? `, ${v.verifierRef.name} verifies` : ''}`,
                      )
                      .join('; ')}
                  </dd>
                  <dt>Runs</dt>
                  <dd>
                    {plural(goals.length, 'goal')} × {plural(spec.variants.length, 'variant')} ×{' '}
                    {plural(spec.repetitions ?? 3, 'repetition')}, {spec.parallel ?? 1} at a time
                  </dd>
                  <dt>Spent</dt>
                  <dd>
                    {formatCost(status?.costMilliUSD ?? 0)} of {formatCost(spec.budgetUSD * 1000)}
                  </dd>
                  <dt>Judged by</dt>
                  <dd>{spec.scorerRefs?.length ? spec.scorerRefs.map((s) => s.name).join(', ') : 'no Scorer'}</dd>
                </dl>
                <ol className="panel-text small">
                  {goals.map((g, i) => (
                    <li key={i}>{g.split('\n')[0]}</li>
                  ))}
                </ol>
              </section>
            </>
          ),
        }}
      />
    </div>
  )
}
