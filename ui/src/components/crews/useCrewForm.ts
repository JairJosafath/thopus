// What the forms of who helps and of who takes which label share (#994): the crews as they were when the form
// opened, one write for each, and what some of them answered.

import { useState } from 'react'
import { choicesPatch, setChoicesOfAll, type CrewChange, type CrewFailure, type CrewWriter } from '../../k8s/crews'
import type { Crew } from '../../k8s/types'

export interface CrewForm {
  /** The crews as they were when the form opened. */
  was: Crew[]
  /** Those `change` makes any difference to and that aren't saved yet. */
  changed: (change: CrewChange) => Crew[]
  /** Somebody changed one of them since: only a fresh look goes on from here. */
  moved: boolean
  sending: boolean
  failed: CrewFailure[]
  /** Nothing was saved: a try of each came first. */
  tried: boolean
  /** Resolves true once every crew has the change. */
  save: (change: CrewChange) => Promise<boolean>
}

export function useCrewForm(crews: Crew[], writer: CrewWriter, keys: (keyof CrewChange)[]): CrewForm {
  const [was] = useState(crews)
  const [left, setLeft] = useState(crews)
  const [sending, setSending] = useState(false)
  const [answer, setAnswer] = useState<{ failed: CrewFailure[]; tried: boolean }>({ failed: [], tried: false })
  const text = (crew: Crew | undefined) => JSON.stringify(keys.map((k) => crew?.spec[k] ?? null))
  const now = (crew: Crew) => crews.find((c) => c.metadata.name === crew.metadata.name)
  const moved = !sending && (answer.failed.some((f) => f.stale) || left.some((c) => text(c) !== text(now(c))))
  const changed = (change: CrewChange) => left.filter((c) => choicesPatch(c.spec, change).length)
  return {
    was,
    changed,
    moved,
    sending,
    ...answer,
    save: async (change) => {
      setSending(true)
      const got = await setChoicesOfAll(writer, changed(change), change)
      if (!got.tried) setLeft(left.filter((c) => got.failed.some((f) => f.name === c.metadata.name)))
      setAnswer(got)
      setSending(false)
      return !got.failed.length
    },
  }
}
