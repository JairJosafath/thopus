// The house rules of a project (#994; docs/plans/done/everyday-settings-in-the-ui.md, The project's house rules): how its
// apps are built. What they are now, in words, and what a form changed: only the rules a person touched are sent,
// each with what the page showed, so that nobody undoes what somebody else set meanwhile.

import { SettingsError, type HouseRules, type HouseRulesChange } from '../k8s/settings'
import type { License, Problem, Project } from '../k8s/types'

/** The licences thopus has the text of, by the names people know. houseRules.test.ts holds them to the CRD. */
export const LICENCES: Record<License, string> = {
  MIT: 'MIT',
  'Apache-2.0': 'Apache 2.0',
  'BSD-2-Clause': 'BSD, 2 clauses',
  'BSD-3-Clause': 'BSD, 3 clauses',
  ISC: 'ISC',
  '0BSD': 'BSD, no conditions (0BSD)',
  'MPL-2.0': 'Mozilla 2.0 (MPL)',
  'GPL-2.0-only': 'GPL 2',
  'GPL-3.0-only': 'GPL 3',
  'LGPL-3.0-only': 'LGPL 3',
  'AGPL-3.0-only': 'AGPL 3',
  Unlicense: 'Public domain (Unlicense)',
}

/** What a project takes: how many sentences, and how long one is. */
export const SENTENCES = { most: 20, long: 300 }

/** A licence's name; one this page doesn't know is said as it is written. */
const licenceName = (license: string): string =>
  Object.hasOwn(LICENCES, license) ? LICENCES[license as License] : license

export function houseRulesOf(project: Project): HouseRules {
  const { preferences, license, layout, templateDrafts } = project.spec ?? {}
  return {
    preferences: preferences?.length ? preferences : null,
    license: license ?? null,
    layout: layout ?? null,
    templateDrafts: templateDrafts ?? null,
  }
}

/** A sentence that a form with a line for each can't show: somebody wrote it by hand, and it stays as it is. */
const byHand = (sentence: string) => /[\r\n]/.test(sentence) || !sentence.trim()

/** Those of `preferences` the form shows as lines, and those it only names. */
export function sentencesOf(preferences: string[] | null): { lines: string[]; byHand: string[] } {
  const all = preferences ?? []
  return { lines: all.filter((s) => !byHand(s)), byHand: all.filter(byHand) }
}

/**
 * The list that `text`, a sentence a line, makes of the one that `was`: a line that didn't change is the sentence as
 * it was written, and what the form can't show keeps its place.
 */
export function withLines(was: string[] | null, text: string): string[] | null {
  const before = was ?? []
  const next = text
    .split(/\r\n|\r|\n/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => before.find((s) => !byHand(s) && s.trim() === line) ?? line)
  before.forEach((sentence, at) => {
    if (byHand(sentence)) next.splice(at, 0, sentence)
  })
  return next.length ? next : null
}

/** What the form holds: the lines, the licence or '' for none, the layout, and On or ''. */
export interface HouseRulesForm {
  preferences?: string
  license?: string
  layout?: string
  templateDrafts?: string
}

export function formOf(rules: HouseRules): Required<HouseRulesForm> {
  return {
    preferences: sentencesOf(rules.preferences).lines.join('\n'),
    license: rules.license ?? '',
    // Unset is what thopus does by itself.
    layout: rules.layout ?? 'monorepo',
    templateDrafts: rules.templateDrafts === 'Off' ? '' : 'On',
  }
}

/** Only what the form changed, or undefined for nothing. A list that a project doesn't take is refused in words. */
export function houseRulesChange(was: HouseRules, form: HouseRulesForm): HouseRulesChange | undefined {
  const shown = formOf(was)
  const next: Partial<HouseRules> = {}
  if ((form.preferences ?? '').trim() !== shown.preferences.trim())
    next.preferences = checked(withLines(was.preferences, form.preferences ?? ''))
  if ((form.license ?? '') !== shown.license) next.license = (form.license || null) as License | null
  if (form.layout && form.layout !== shown.layout) next.layout = form.layout as HouseRules['layout']
  if ((form.templateDrafts ?? '') !== shown.templateDrafts) next.templateDrafts = form.templateDrafts ? 'On' : 'Off'
  const keys = Object.keys(next) as (keyof HouseRules)[]
  if (!keys.length) return undefined
  return { seen: Object.fromEntries(keys.map((key) => [key, was[key]])), next }
}

function checked(list: string[] | null): string[] | null {
  const all = list ?? []
  if (all.length > SENTENCES.most)
    throw new SettingsError(422, `At most ${SENTENCES.most} lines, and these are ${all.length}`, 'form')
  // As the cluster counts them.
  const long = all.find((s) => [...s].length > SENTENCES.long)
  if (long)
    throw new SettingsError(
      422,
      `A line has at most ${SENTENCES.long} characters. This one has ${[...long].length}: “${[...long].slice(0, 40).join('')}…”`,
      'form',
    )
  return list
}

/** The rules in words, for the list; how code is written is a list of its own. */
export function rulesInWords(rules: HouseRules): { label: string; text: string }[] {
  return [
    {
      label: 'Licence',
      text: rules.license
        ? `${licenceName(rules.license)}, for new repositories`
        : 'None: new repositories have no licence',
    },
    {
      label: 'Repositories',
      text: rules.layout === 'multirepo' ? 'One for each new part' : 'New parts of an app share one',
    },
    {
      label: 'A missing template',
      text:
        rules.templateDrafts === 'Off'
          ? 'thopus drafts none, and asks you what to do'
          : 'thopus drafts one, and you say yes or no to it',
    },
  ]
}

/** The licences to choose from: none, those thopus has, and the one it is now where this page doesn't know it. */
export function licenceOptions(now: string | null): { value: string; label: string }[] {
  const known = Object.entries(LICENCES).map(([value, label]) => ({ value, label }))
  return [
    { value: '', label: 'No licence' },
    ...known,
    ...(now && !Object.hasOwn(LICENCES, now) ? [{ value: now, label: now }] : []),
  ]
}

/** The project's apps that go their own way: with a list of their own, or repositories of their own choice. */
export function appsApart(project: Project, problems: Problem[]): { list: Problem[]; layout: Problem[] } {
  // One written by hand has no planner, which alone reads these.
  const its = problems.filter((app) => app.metadata.namespace === project.metadata.namespace && app.spec.idea)
  return {
    list: its.filter((app) => app.spec.preferences?.length),
    layout: its.filter((app) => app.spec.layout),
  }
}
