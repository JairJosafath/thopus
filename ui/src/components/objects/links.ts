// Links between the pages: an object's page, and the areas a
// breadcrumb leads back to.

import { hrefFor } from '../../lib/hooks'
import { hasPage } from '../../model/lifecycle'

const NO_OBJECT = { ns: undefined, kind: undefined, name: undefined }

/** The object's page, when its kind has one. */
export function pageHref(ns: string, kind: string, name: string): string | undefined {
  return hasPage(kind) ? hrefFor({ ns, kind, name }) : undefined
}

/** The project's story: its Problems and their Units. */
export function storyHref(project: string): string {
  return hrefFor({ ...NO_OBJECT, area: 'story', project })
}

/** The project's Problems. */
export function problemsHref(project: string): string {
  return hrefFor({ ...NO_OBJECT, area: 'problems', project })
}

/** The breadcrumb's first step: the namespace's Project page. */
export function projectCrumb(ns: string): { label: string; href?: string } {
  return { label: `Project ${ns}`, href: pageHref(ns, 'Project', ns) }
}
