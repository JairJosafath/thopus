// The way from "what is called risky" to somebody who calls it that (#994): one agent that sorts new issues, for
// each crew here that has none.

import { useId, useState } from 'react'
import { setChoicesOfAll, type CrewWriter } from '../../k8s/crews'
import type { Agent, Crew } from '../../k8s/types'
import { agentsFor, agentText } from '../../model/crewHelpers'
import { Button } from '../ui/kit'
import { writeError, type WriteError } from './errors'
import { FormError } from './PromptForm'
import '../crews/crews.css'

export function GiveTriager({ crews, agents, writer }: { crews: Crew[]; agents: Agent[]; writer: CrewWriter }) {
  const id = useId()
  const without = crews.filter((c) => !c.spec.triager)
  const ns = crews[0]?.metadata.namespace ?? ''
  const list = agentsFor(agents, ns, 'triager')
  // Whoever reviews here already judges changes, and so is the first thought.
  const reviewer = without[0]?.spec.reviewer.name
  const first = list.find((a) => a.metadata.name === reviewer) ?? list[0]
  const [picked, setPicked] = useState<string>()
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<WriteError>()
  const [done, setDone] = useState(false)
  if (done)
    return (
      <p className="form-done rules-under" role="status">
        Saved. That agent sorts new issues from now on.
      </p>
    )
  if (!without.length || !first) return null
  async function give() {
    setSending(true)
    setError(undefined)
    const { failed } = await setChoicesOfAll(writer, without, { triager: { name: picked ?? first.metadata.name } })
    setSending(false)
    if (failed.length) setError(writeError(failed[0].error))
    else setDone(true)
  }
  return (
    <div className="rules-under give-triager">
      <label className="field-hint" htmlFor={id}>
        An agent that sorts new issues can put it on. That is one more paid run for each issue you propose.
      </label>
      <div className="form-row where-buttons">
        <select
          id={id}
          className="input"
          value={picked ?? first.metadata.name}
          disabled={sending}
          onChange={(e) => setPicked(e.target.value)}
        >
          {list.map((a) => (
            <option key={a.metadata.name} value={a.metadata.name}>
              {agentText(a)}
            </option>
          ))}
        </select>
        <Button variant="secondary" size="s" disabled={sending} onClick={() => void give()}>
          {sending ? 'Saving…' : 'Let it sort new issues'}
        </Button>
      </div>
      {error ? <FormError error={error} /> : null}
    </div>
  )
}
