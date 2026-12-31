// A project on its way out (#994): the order it goes in, what is left and why that takes time. The server keeps
// nothing of a removal but that it began (ui/settings-remove-project.mjs), so this card asks for the next step as
// long as it is on screen, and opened again it goes on where it was. Who may not remove it sees how far it is.

import { useEffect, useRef, useState } from 'react'
import type { Removing } from '../../k8s/settings'
import type { Problem, Project, Unit } from '../../k8s/types'
import { useAdvanced } from '../../lib/prefs'
import { titleOf } from '../../model/describe'
import { appLeft, leftLines, removalSteps, removingSince } from '../../model/removing'
import { failureOf, type Failure } from '../../model/settingsFailure'
import { FormError } from '../problems/PromptForm'
import { Badge, Button } from '../ui/kit'
import { SettingsCard } from './layout'
import type { SettingsAccess } from './useSettings'

/** How long until the next step: while things go, once the project itself goes, and after a refusal. */
const EVERY = { waiting: 4_000, closing: 15_000, failed: 30_000 }

const STATES = {
  done: { tone: 'ok', label: 'Done' },
  now: { tone: 'progress', label: 'Under way' },
  next: { tone: 'unknown', label: 'After that' },
} as const

export function ProjectRemoval({
  project,
  apps,
  units,
  access,
  onAgain,
  onKept,
}: {
  project: Project
  /** Those the page knows, for who may not ask the server. */
  apps: Problem[]
  units: Unit[]
  access: SettingsAccess
  /** Opens the form once more, for what was made meanwhile. */
  onAgain: () => void
  onKept: (said: string) => void
}) {
  const [advanced] = useAdvanced()
  const title = titleOf(project)
  const { writer } = access
  const { namespace, uid } = project.metadata
  const mine = access.may(namespace) === 'act'
  const [step, setStep] = useState<Removing>()
  const [failure, setFailure] = useState<Failure>()
  const [keeping, setKeeping] = useState(false)
  // Read by the loop: each event of the watch is a new object of the same project.
  const latest = useRef(project)
  useEffect(() => {
    latest.current = project
  })
  // Begun again, it goes on at once.
  const since = removingSince(project)
  useEffect(() => {
    if (!mine) return
    let timer: ReturnType<typeof setTimeout> | undefined
    let live = true
    let closing = false
    const next = async () => {
      let wait = EVERY.waiting
      try {
        const now = await writer.goOnRemoving(latest.current)
        if (!live) return
        closing = now.state !== 'waiting'
        if (closing) wait = EVERY.closing
        setStep(now)
        setFailure(undefined)
      } catch (err) {
        if (!live) return
        wait = EVERY.failed
        // The person's rights in the project go with it, so what is refused then is no fault.
        if (!closing) setFailure(failureOf(err, false, true))
      }
      timer = setTimeout(() => void next(), wait)
    }
    void next()
    return () => {
      live = false
      clearTimeout(timer)
    }
  }, [writer, mine, uid, since])

  const keep = async () => {
    setKeeping(true)
    try {
      await writer.keepProject(project)
      onKept(`${title} stays. What was removed so far is gone.`)
    } catch (err) {
      setFailure(failureOf(err, false, true))
      setKeeping(false)
    }
  }

  const closing = step !== undefined && step.state !== 'waiting'
  const left = step?.left ?? (mine ? undefined : apps.flatMap((app) => appLeft(app, units)))
  const fresh = left?.some((l) => l.fresh)
  return (
    <SettingsCard
      small
      title={`${title} is being removed`}
      about={
        mine
          ? 'This goes on while the page is open. You can leave it: opened again, it goes on where it was. The repositories stay.'
          : 'It goes on while somebody who may remove it has this page open. The repositories stay.'
      }
    >
      <ol className="settings-steps">
        {removalSteps(left, closing).map((s) => (
          <li key={s.text}>
            <Badge tone={STATES[s.state].tone}>{STATES[s.state].label}</Badge>
            <span>{s.text}</span>
          </li>
        ))}
      </ol>
      <div role="status">
        {left?.length ? (
          <ul className="settings-uses">
            {leftLines(left).map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        ) : closing ? (
          <p className="panel-text">Only the project itself is left. That takes a minute or two.</p>
        ) : null}
        {fresh ? (
          <p className="panel-text">
            So the project stays too, until you decide: remove it once more with all that is in it now, or keep it.
          </p>
        ) : null}
      </div>
      {failure ? (
        <>
          <FormError error={failure} />
          <p className="field-hint">This page tries again every half a minute.</p>
          {advanced && failure.detail ? <p className="field-hint mono settings-detail">{failure.detail}</p> : null}
        </>
      ) : null}
      {mine && !closing ? (
        <div className="settings-form-actions">
          {fresh ? (
            <Button variant="danger" size="s" onClick={onAgain}>
              Remove these too
            </Button>
          ) : null}
          <Button variant="secondary" size="s" disabled={keeping} onClick={() => void keep()}>
            {keeping ? 'Stopping…' : 'Stop and keep the project'}
          </Button>
          <span className="field-hint">What is gone stays gone.</span>
        </div>
      ) : null}
    </SettingsCard>
  )
}
