// The Work area's "Context per role" (docs/plans/done/harness-choice.md, step 10):
// the median first turn of each role, harness and approach over the factory's
// real runs, and about how much of it was the harness's own. A table, so a
// screen reader reads what a sighted reader sees.

import { useMemo } from 'react'
import type { Trouble } from '../../k8s/sources'
import type { Task } from '../../k8s/types'
import { contextByRole } from '../../model/contextRoles'
import { PanelState } from '../PanelState'
import './tokens.css'

const n = (v: number) => v.toLocaleString('en-US')

export function ContextPanel({ tasks, loaded, troubles }: { tasks: Task[]; loaded: boolean; troubles: Trouble[] }) {
  const rows = useMemo(() => contextByRole(tasks), [tasks])
  return (
    <div className="panel metrics-panel">
      <h2 className="panel-title">Context per role</h2>
      <p className="panel-caption">
        What each role’s first session held before its agent did anything, by harness and approach: the median first
        turn, measured, and about how much of it was the harness’s own, its system prompt and tools.
      </p>
      <PanelState
        loaded={loaded}
        troubles={troubles}
        empty={!rows.length}
        loading="Loading the Tasks…"
        emptyText="No agent run has reported its first turn yet. Claude Code’s runs do; a run outside the cluster or of Codex doesn’t."
        small
      >
        <div className="tokens-table-wrap">
          <table className="tokens-table">
            <caption className="visually-hidden">The median first turn per role, harness and approach</caption>
            <thead>
              <tr>
                <th scope="col">Role</th>
                <th scope="col">Harness</th>
                <th scope="col">Approach</th>
                <th scope="col">Runs</th>
                <th scope="col">First turn</th>
                <th scope="col">Overhead</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.key}>
                  <th scope="row">{r.role}</th>
                  <td>
                    {r.harness}
                    {r.harnessVersion ? <span className="muted"> {r.harnessVersion}</span> : null}
                  </td>
                  <td>{r.approach}</td>
                  <td>{r.runs}</td>
                  <td title="The median, in tokens">{n(r.firstTurn)}</td>
                  <td title="The median first turn less the prompt at four bytes a token: an estimate">
                    about {n(r.overhead)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="panel-note">
          Over the runs that reported a first turn, an agent comparison’s are left out: its page compares its own. The
          first turn is measured; the harness’s share is the first turn less the prompt at four bytes a token, so an
          estimate. Lean carries the role’s part of AGENTS.md in its prompt, so its first turn holds more of the prompt
          and less of the harness.
        </p>
      </PanelState>
    </div>
  )
}
