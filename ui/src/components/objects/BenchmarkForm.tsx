// The Unit page's "Start a Benchmark" form, with UI actions on
// (docs/plans/done/harness-choice.md, step 11, decision 10): two to four variants,
// each picked from the namespace's Agents (an implementer, an optional
// reviewer and verifier), the goals in plain words or as issue numbers,
// repetitions, parallel and a budget, from main's head as this page read it.
// It creates one Benchmark and links to it. It makes and changes no Agent: a
// variant to compare is an Agent someone applied. It judges no value: the
// Benchmark's CRD and the server refuse a bad one, and their message shows.

import { useId, useState, type FormEvent } from 'react'
import type { UnitWriter } from '../../k8s/units'
import type { Agent, Unit } from '../../k8s/types'
import {
  benchmarkBase,
  benchmarkManifest,
  emptyBenchmarkForm,
  MAX_GOALS,
  MAX_VARIANTS,
  MIN_VARIANTS,
  variantNames,
  type BenchmarkFormInput,
  type VariantPick,
} from '../../model/benchmarkForm'
import { compareText } from '../../model/order'
import { writeError, type WriteError } from '../problems/errors'
import { FormError } from '../problems/PromptForm'
import { usePlain } from '../../lib/prefs'
import { pageHref, settingsHref } from './links'
import { Button } from '../ui/kit'

/** An Agent as an option: its name, with its harness and model where set. */
function agentLabel(a: Agent): string {
  const how = [a.spec.harness, a.spec.model].filter(Boolean).join(', ')
  return how ? `${a.metadata.name} (${how})` : a.metadata.name
}

/** To the project's agents, and how to add or change one (#935). */
function AgentsLink() {
  return (
    <p className="panel-text">
      <a href={settingsHref('agents')}>See the agents, change one or add one</a>
    </p>
  )
}

export function BenchmarkForm({ unit, agents, writer }: { unit: Unit; agents: Agent[]; writer: UnitWriter }) {
  const id = useId()
  const say = usePlain()
  const [input, setInput] = useState<BenchmarkFormInput>(emptyBenchmarkForm)
  const [sending, setSending] = useState(false)
  const [started, setStarted] = useState<string>()
  const [error, setError] = useState<WriteError>()
  const ns = unit.metadata.namespace ?? ''
  const name = unit.metadata.name
  const base = benchmarkBase(unit)
  const own = agents
    .filter((a) => (a.metadata.namespace ?? ns) === ns)
    .sort((a, b) => compareText(a.metadata.name, b.metadata.name))

  if (!base || own.length === 0) {
    return (
      <div className="unit-action">
        <h3 className="object-section">{say('Start a Benchmark')}</h3>
        <p className="panel-text">
          {say(
            !base
              ? `A Benchmark starts from main’s head, and this page has read no commit for ${name}’s main: its checks report one once its Standard’s CI runs.`
              : 'A Benchmark compares Agents of this project, and this page sees none.',
          )}
        </p>
        {base ? <AgentsLink /> : null}
      </div>
    )
  }

  const names = variantNames(input.variants)
  const setVariant = (i: number, pick: Partial<VariantPick>) =>
    setInput((f) => ({ ...f, variants: f.variants.map((v, j) => (j === i ? { ...v, ...pick } : v)) }))
  const setGoal = (i: number, text: string) =>
    setInput((f) => ({ ...f, goals: f.goals.map((g, j) => (j === i ? text : g)) }))

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSending(true)
    setError(undefined)
    setStarted(undefined)
    try {
      setStarted(await writer.startBenchmark(benchmarkManifest(ns, name, base!, input)))
      setInput(emptyBenchmarkForm())
    } catch (err) {
      setError(writeError(err))
    } finally {
      setSending(false)
    }
  }

  const select = (i: number, role: keyof VariantPick, none: string | undefined, label: string) => (
    <label className="field" htmlFor={`${id}-${role}-${i}`}>
      <span className="field-label">{label}</span>
      <select
        id={`${id}-${role}-${i}`}
        className="input"
        value={input.variants[i][role]}
        onChange={(e) => setVariant(i, { [role]: e.target.value })}
        disabled={sending}
      >
        <option value="">{none ?? say('Pick an Agent…')}</option>
        {own.map((a) => (
          <option key={a.metadata.name} value={a.metadata.name}>
            {agentLabel(a)}
          </option>
        ))}
      </select>
    </label>
  )

  const number = (field: 'repetitions' | 'parallel' | 'budgetUSD', label: string, hint: string) => (
    <label className="field" htmlFor={`${id}-${field}`}>
      <span className="field-label">{label}</span>
      <span className="field-hint">{hint}</span>
      <input
        id={`${id}-${field}`}
        className="input crew-parallel"
        type="number"
        step={1}
        inputMode="numeric"
        value={input[field]}
        onChange={(e) => setInput((f) => ({ ...f, [field]: e.target.value }))}
        disabled={sending}
      />
    </label>
  )

  return (
    <form className="unit-action benchmark-form" onSubmit={submit}>
      <h3 className="object-section">{say('Start a Benchmark')}</h3>
      <p className="panel-text">
        Runs the same goals under each variant from main at <span className="mono">{base.slice(0, 12)}</span>, and
        compares what came out. {say('Its Tasks never merge. Each variant is Agents of this project.')}
      </p>
      <AgentsLink />
      {input.variants.map((_, i) => (
        <fieldset key={i} className="benchmark-variant">
          <legend>
            Variant <span className="mono">{names[i]}</span>
          </legend>
          {select(i, 'implementer', undefined, 'Implements')}
          {select(i, 'reviewer', 'The implementer', 'Reviews')}
          {select(i, 'verifier', 'Nobody', 'Verifies')}
          {input.variants.length > MIN_VARIANTS ? (
            <Button
              variant="secondary"
              onClick={() => setInput((f) => ({ ...f, variants: f.variants.filter((__, j) => j !== i) }))}
              disabled={sending}
            >
              Remove this variant
            </Button>
          ) : null}
        </fieldset>
      ))}
      {input.variants.length < MAX_VARIANTS ? (
        <Button
          variant="secondary"
          onClick={() =>
            setInput((f) => ({ ...f, variants: [...f.variants, { implementer: '', reviewer: '', verifier: '' }] }))
          }
          disabled={sending}
        >
          Add a variant
        </Button>
      ) : null}
      {input.goals.map((goal, i) => (
        <label key={i} className="field" htmlFor={`${id}-goal-${i}`}>
          <span className="field-label">Goal {i + 1}</span>
          {i === 0 ? <span className="field-hint">In plain words, or an issue’s number such as #12.</span> : null}
          <textarea
            id={`${id}-goal-${i}`}
            className="input"
            value={goal}
            placeholder="What the change must achieve, or #12…"
            onChange={(e) => setGoal(i, e.target.value)}
            disabled={sending}
          />
        </label>
      ))}
      {input.goals.length < MAX_GOALS ? (
        <Button
          variant="secondary"
          onClick={() => setInput((f) => ({ ...f, goals: [...f.goals, ''] }))}
          disabled={sending}
        >
          Add a goal
        </Button>
      ) : null}
      <div className="form-row">
        {number('repetitions', 'Repetitions', 'Each variant does each goal this often.')}
        {number('parallel', 'At once', say('Its Tasks running together.'))}
        {number('budgetUSD', 'Budget, US dollars', say('Required: no Task starts past it.'))}
      </div>
      <Button type="submit" disabled={sending}>
        {sending ? 'Starting…' : say('Start the Benchmark')}
      </Button>
      {started ? (
        <p className="form-done" role="status">
          {say('Started Benchmark')} <a href={pageHref(ns, 'Benchmark', started)}>{started}</a>.
        </p>
      ) : null}
      {error ? <FormError error={error} /> : null}
    </form>
  )
}
