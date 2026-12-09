// Advanced ▸ Kubernetes (docs/plans/done/ui-v2-roles.md, decision 7; #567): a
// project's custom resources by kind, each with its phase and where it opens.
// Only Advanced mode shows it (D1); it lists what the project's story already
// watches, so it reads nothing more.

import type { StoryData } from '../k8s/sources'
import type { UrlState } from '../lib/hooks'
import { titleOf } from './describe'
import { compareText } from './order'
import { objectTarget, STORY_LISTS, statusOf, type PaletteItem } from './search'

export interface KindObject {
  name: string
  /** Its display name, when it has one other than its name. */
  title?: string
  status?: PaletteItem['status']
  target: Partial<UrlState>
}

export interface KindList {
  kind: string
  objects: KindObject[]
}

/** The kinds that have objects in the project, in the order the story lists them, each sorted by name. */
export function kindLists(story: StoryData): KindList[] {
  return STORY_LISTS.map(([kind, list]) => ({
    kind,
    objects: list(story)
      .filter((o) => o.metadata.name)
      .map((o) => {
        const name = o.metadata.name
        const title = titleOf(o)
        return {
          name,
          title: title !== name ? title : undefined,
          status: statusOf(kind, o),
          target: objectTarget(kind, name, o.metadata.namespace ?? story.namespace),
        }
      })
      .sort((a, b) => compareText(a.name, b.name)),
  })).filter((k) => k.objects.length > 0)
}
