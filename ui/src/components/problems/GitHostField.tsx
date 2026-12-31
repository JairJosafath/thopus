// Which Git host a new app's repositories go to (#982): a question only where the project has several, and a word
// about the host when it doesn't work, or when there is none.

import { useId, type ReactNode } from 'react'
import type { GitProvider } from '../../k8s/types'
import { firstHost, hostOption, hostTitle, USUAL_HOST } from '../../model/appHost'
import { gitHostState } from '../../model/settingsState'
import { ChevronDownIcon, WarningIcon } from '../icons'

export function GitHostField({
  hosts,
  host,
  onPick,
  disabled,
  hint,
}: {
  /** The project's; unset when they can't be read. */
  hosts?: GitProvider[]
  /** The one the app goes to now. */
  host?: GitProvider
  onPick: (name: string) => void
  disabled: boolean
  /** Said under the choice, instead of where a new app's repositories go. */
  hint?: string
}) {
  const id = useId()
  if (!hosts)
    return (
      <Note>
        This project’s Git hosts can’t be read now. The app goes to the one named{' '}
        <span className="mono">{USUAL_HOST}</span>.
      </Note>
    )
  if (!host)
    return (
      <Note>This project has no Git host yet, so the app waits for one. Connect it in Settings, under Git hosts.</Note>
    )
  const state = gitHostState(host)
  const fault = state.works ? null : (
    <Note status>
      {hostTitle(host)}: {state.label}. {state.detail} The app waits until this works; Settings has it under Git hosts.
    </Note>
  )
  if (hosts.length === 1) return fault
  const first = firstHost(hosts)!
  return (
    <>
      <label className="field" htmlFor={id}>
        <span className="field-label">Git host</span>
      </label>
      <span className="select-wrap">
        <select
          id={id}
          className="select-chip"
          value={host.metadata.name}
          aria-describedby={`${id}-hint`}
          onChange={(e) => onPick(e.target.value)}
          disabled={disabled}
        >
          {[first, ...hosts.filter((h) => h !== first)].map((h) => (
            <option key={h.metadata.name} value={h.metadata.name}>
              {hostOption(h)}
            </option>
          ))}
        </select>
        <ChevronDownIcon size={14} className="select-chevron" />
      </span>
      <p className="field-hint" id={`${id}-hint`}>
        {hint ?? (
          <>
            Where all the app’s repositories go, here in <span className="mono">{host.spec.owner}</span>.{' '}
            {hostTitle(first)} is chosen first.
          </>
        )}
      </p>
      {fault}
    </>
  )
}

/** Words without a link: following one would lose the idea that is being typed. `status` reads it out when it changes. */
export function Note({ children, status }: { children: ReactNode; status?: boolean }) {
  return (
    <p className="git-host-note" role={status ? 'status' : undefined}>
      <WarningIcon size={14} />
      <span>{children}</span>
    </p>
  )
}
