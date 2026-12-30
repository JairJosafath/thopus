// Links between the pages: an object's page, and the areas a
// breadcrumb leads back to.

import { hrefFor } from '../../lib/hooks'
import { hasPage } from '../../model/lifecycle'

const NO_OBJECT = { ns: undefined, kind: undefined, name: undefined, node: undefined }

/** A Problem's page on its Context tab, with a node of its graph selected: unit:<name> or file:<name>. */
export function contextHref(ns: string, problem: string, node?: string): string {
  return hrefFor({ ns, kind: 'Problem', name: problem, otab: 'context', node })
}

/** The object's page, when its kind has one. */
export function pageHref(ns: string, kind: string, name: string, otab?: string): string | undefined {
  return hasPage(kind) ? hrefFor({ ns, kind, name, ...(otab ? { otab } : {}) }) : undefined
}

/** The project's Problems. */
export function problemsHref(project: string): string {
  return hrefFor({ ...NO_OBJECT, area: 'problems', project })
}

/** The breadcrumb's first step: the namespace's Project page. */
export function projectCrumb(ns: string): { label: string; href?: string } {
  return { label: `Project ${ns}`, href: pageHref(ns, 'Project', ns) }
}

/** Leaves an object's page for a section of Settings. */
export const settingsHref = (tab: string) =>
  hrefFor({ area: 'settings', tab, ns: undefined, kind: undefined, name: undefined, full: undefined, otab: undefined })

/** To a section of Account settings. */
export const accountHref = (tab: string) =>
  hrefFor({ area: 'account', tab, ns: undefined, kind: undefined, name: undefined, full: undefined, otab: undefined })
