// Which projects' settings the person may change, asked once for the
// sections that have forms (#940).

import { useContext, useEffect, useMemo, useState } from 'react'
import { signInState } from '../../k8s/session'
import type { SettingsRights, SettingsWriter } from '../../k8s/settings'
import { findCondition, type Project } from '../../k8s/types'
import { SessionContext } from '../../lib/hooks'

/**
 * What the page may do in a project: `act`; `signIn` where people sign in and nobody is; `refused` for
 * a person without the right; `asking` until the server answers; `off` where nobody signs in here.
 */
export type MayChange = 'act' | 'signIn' | 'refused' | 'asking' | 'off'

export interface SettingsAccess {
  writer: SettingsWriter
  may: (project: string | undefined) => MayChange
  /** Whether they may act on the project's apps, once the server answered. */
  acts: (project: string | undefined) => boolean
  /** Whether they may make a project. */
  mayMake: MayChange
}

/** `projects` are those the page lists: another one is a reason to ask again. */
export function useSettingsAccess(writer: SettingsWriter, projects: Project[]): SettingsAccess {
  const session = useContext(SessionContext)
  const state = session?.settings ? signInState(session) : 'none'
  const user = session?.user?.name
  // The operator gives the right in a project a moment after the project is made.
  const asked = projects
    .map((p) => `${p.metadata.namespace} ${findCondition(p.status?.conditions, 'SettingsGranted')?.status}`)
    .sort()
    .join()
  const [granted, setGranted] = useState<SettingsRights & { user?: string }>()
  useEffect(() => {
    if (state !== 'in') return
    let live = true
    writer.rights().then(
      (rights) => live && setGranted({ user, ...rights }),
      // Unread is no right: the server decides either way.
      () => live && setGranted({ user, projects: [], acts: [], newProject: false }),
    )
    return () => {
      live = false
    }
  }, [writer, state, user, asked])
  return useMemo(() => {
    const ask = (allowed: (rights: SettingsRights) => boolean): MayChange => {
      if (state !== 'in') return state === 'out' ? 'signIn' : 'off'
      if (!granted || granted.user !== user) return 'asking'
      return allowed(granted) ? 'act' : 'refused'
    }
    return {
      writer,
      may: (project) => ask((rights) => Boolean(project) && rights.projects.includes(project!)),
      acts: (project) => ask((rights) => Boolean(project) && rights.acts.includes(project!)) === 'act',
      mayMake: ask((rights) => rights.newProject),
    }
  }, [writer, state, user, granted])
}

/** Who may change a project's settings, as its SettingsGranted condition says. */
export function whoMay(project: Project | undefined): string {
  const granted = findCondition(project?.status?.conditions, 'SettingsGranted')
  if (granted?.status === 'False')
    return 'Nobody may change these here yet: the cluster doesn’t enforce the rules that keep stored tokens safe. Whoever installed thopus can see why.'
  const names = granted?.message?.match(/^(.+) may change this project's settings$/)?.[1]
  if (!names) return 'You may look at these and not change them. Whoever installed thopus gives that right.'
  const list = names
    .split(', ')
    .map((n) => n.replace(/^Group /, 'the group ').replace(/^User /, ''))
    .join(' or ')
  return `You may look at these and not change them. Only ${list} may.`
}
