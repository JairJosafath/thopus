// Where an item that waits on a person goes, shared by Decisions and an app's
// page (#495, #569).

import type { UrlState } from '../lib/hooks'
import type { Place } from '../model/needs'

/** The place as URL state; a place that names no project keeps the one in view. */
export function placeUrl(p: Place): Partial<UrlState> {
  if ('page' in p) return { ...p.page }
  return {
    area: p.area,
    ...(p.project ? { project: p.project } : {}),
    ...(p.tab ? { tab: p.tab } : {}),
  }
}
