// Who takes which label (#994): the issues with a label go to other agents, the rest to the crew's own. For one
// crew on its page, or one table for all of an app's (AppCrews.tsx).

import { useId, useRef, useState, type FormEvent } from 'react'
import type { CrewWriter } from '../../k8s/crews'
import type { Agent, Crew, CrewRoute } from '../../k8s/types'
import {
  common,
  EMPTY_ROW,
  MAX_LABELS,
  otherTables,
  rowFault,
  rowsOf,
  routesOf,
  type LabelRow,
} from '../../model/crewHelpers'
import { titleOf } from '../../model/describe'
import { agentRole } from '../../model/factory'
import { listed } from '../../model/whereItGoes'
import { AgentName } from '../bits'
import { pageHref } from '../objects/links'
import { Button } from '../ui/kit'
import { AgentSelect } from './AgentSelect'
import { FormEnd } from './FormEnd'
import { useCrewForm } from './useCrewForm'
import '../problems/whereItGoes.css'
import './crews.css'

const DOES = {
  implementer: { title: 'Builds it', word: 'builds', none: 'The one that always does' },
  reviewer: { title: 'Reviews it', word: 'reviews', none: 'The one that always does' },
  verifier: { title: 'Tries the result', word: 'tries the result', none: 'As for any other issue' },
} as const
const JOBS = ['implementer', 'reviewer', 'verifier'] as const

/** The table in words, in its order. */
export function LabelsInWords({ routes, agents, ns }: { routes: CrewRoute[]; agents: Agent[]; ns: string }) {
  if (!routes.length)
    return (
      <p className="panel-text">
        <strong>No label makes a difference.</strong> The same agents take every issue.
      </p>
    )
  return (
    <>
      <ul className="crew-labels">
        {routes.map((route) => (
          <li key={route.label}>
            <span className="mono">{route.label}</span>
            {JOBS.filter((job) => route[job]).map((job) => {
              const { name } = route[job]!
              return (
                <span key={job} className="crew-label-agent">
                  <AgentName role={agentRole(agents, ns, name)} href={pageHref(ns, 'Agent', name)} /> {DOES[job].word}
                </span>
              )
            })}
          </li>
        ))}
      </ul>
      <p className="field-hint">What isn’t said here is done by the agent that always does it.</p>
    </>
  )
}

export function LabelsForm({
  crews,
  agents,
  writer,
  onDone,
  onCancel,
  onAgain,
}: {
  crews: Crew[]
  agents: Agent[]
  writer: CrewWriter
  onDone: (said: string) => void
  onCancel: () => void
  onAgain: () => void
}) {
  const id = useId()
  const form = useCrewForm(crews, writer, ['routes'])
  // Where the crews differ, the lines that all of them have.
  const [was] = useState<LabelRow[]>(() => {
    const tables = form.was.map((c) => rowsOf(c.spec.routes))
    const same = common(form.was, (c) => rowsOf(c.spec.routes))
    if (same) return same.value
    const inAll = (row: LabelRow) => tables.every((t) => t.some((r) => JSON.stringify(r) === JSON.stringify(row)))
    return (tables[0] ?? []).filter(inAll)
  })
  const [rows, setRows] = useState(was)
  // A line's faults show once it was tried to save.
  const [asked, setAsked] = useState(false)
  const heading = useRef<HTMLParagraphElement>(null)
  const namespace = crews[0]?.metadata.namespace ?? ''
  const many = form.was.length > 1
  const change = { routes: routesOf(rows) }
  const changed = form.changed(change)
  const faults = rows.map((_, i) => rowFault(rows, i))
  const lost = many ? otherTables(changed, rows).filter((c) => rowsOf(c.spec.routes).some((r) => !has(rows, r))) : []
  const put = (at: number, row: Partial<LabelRow>) => setRows(rows.map((r, i) => (i === at ? { ...r, ...row } : r)))

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (form.sending || form.moved || !changed.length) return
    setAsked(true)
    if (faults.some(Boolean)) return
    if (await form.save(change))
      onDone(
        rows.length
          ? 'Saved. It counts for each issue that starts from now on.'
          : 'Saved. The same agents take every issue.',
      )
  }

  return (
    <form className="where-form" onSubmit={(e) => void submit(e)} aria-label="Who takes which label">
      <p className="field-hint" ref={heading} tabIndex={-1}>
        Make the label on the Git host first, and put it on an issue before you say it is ready: it counts when the work
        starts. A dearer agent for the hard issues costs more only for those.
      </p>
      <fieldset disabled={form.sending} className="crew-fields">
        {rows.map((row, at) => {
          const fault = asked ? faults[at] : undefined
          const name = row.label.trim() || `line ${at + 1}`
          return (
            <div key={at} className="crew-row" role="group" aria-label={`The label ${name}`}>
              <div className="rules-field">
                <label className="field-label" htmlFor={`${id}-${at}-label`}>
                  Label
                </label>
                <input
                  id={`${id}-${at}-label`}
                  className="input"
                  value={row.label}
                  spellCheck={false}
                  autoComplete="off"
                  aria-invalid={fault ? true : undefined}
                  aria-describedby={fault ? `${id}-${at}-fault` : undefined}
                  onChange={(e) => put(at, { label: e.target.value })}
                />
              </div>
              {JOBS.map((job) => (
                <div className="rules-field" key={job}>
                  <label className="field-label" htmlFor={`${id}-${at}-${job}`}>
                    {DOES[job].title}
                  </label>
                  <AgentSelect
                    id={`${id}-${at}-${job}`}
                    job={job}
                    agents={agents}
                    namespace={namespace}
                    value={row[job]}
                    now={row[job]}
                    none={{ value: '', words: DOES[job].none }}
                    onChange={(value) => put(at, { [job]: value })}
                  />
                </div>
              ))}
              <div className="crew-row-buttons">
                {at ? (
                  <Button
                    variant="ghost"
                    size="s"
                    aria-label={`Move up: ${name}`}
                    onClick={() => setRows(rows.toSpliced(at, 1).toSpliced(at - 1, 0, row))}
                  >
                    Move up
                  </Button>
                ) : null}
                <Button
                  variant="ghost"
                  size="s"
                  aria-label={`Take out: ${name}`}
                  onClick={() => {
                    setRows(rows.toSpliced(at, 1))
                    heading.current?.focus()
                  }}
                >
                  Take out
                </Button>
              </div>
              {fault ? (
                <p className="where-fault crew-row-fault" id={`${id}-${at}-fault`}>
                  {fault}
                </p>
              ) : null}
            </div>
          )
        })}
        {rows.length ? null : <p className="field-hint">None: the same agents take every issue.</p>}
        {rows.length > 1 ? (
          <p className="field-hint">For an issue with two of these labels, the one higher up counts.</p>
        ) : null}
        <div className="form-row">
          <Button
            variant="secondary"
            size="s"
            disabled={rows.length >= MAX_LABELS}
            onClick={() => setRows([...rows, EMPTY_ROW])}
          >
            Add a label
          </Button>
          {rows.length >= MAX_LABELS ? <span className="field-hint">That is the most: {MAX_LABELS}.</span> : null}
        </div>
      </fieldset>
      {lost.length ? (
        <p className="where-fault">
          {listed(lost.map(titleOf))} {lost.length > 1 ? 'have' : 'has'} lines that aren’t here. This table takes their
          place.
        </p>
      ) : null}
      <FormEnd
        form={form}
        crews={form.was}
        same={!changed.length}
        label={
          many && changed.length ? `Save for ${changed.length} ${changed.length === 1 ? 'crew' : 'crews'}` : 'Save'
        }
        onAgain={onAgain}
        onCancel={onCancel}
      />
    </form>
  )
}

const has = (rows: LabelRow[], row: LabelRow) => rows.some((r) => JSON.stringify(r) === JSON.stringify(row))
