import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
// The CRD as `make manifests` wrote it.
import projectCRD from '../../../config/crd/bases/factory.thopus.io_projects.yaml?raw'
import type { HouseRules } from '../k8s/settings'
import type { License, Problem, Project } from '../k8s/types'
import {
  appsApart,
  formOf,
  houseRulesChange,
  houseRulesOf,
  LICENCES,
  licenceOptions,
  rulesInWords,
  SENTENCES,
  sentencesOf,
  withLines,
} from './houseRules'

const project = (spec: Project['spec']): Project => ({ metadata: { name: 'shop', namespace: 'shop' }, spec })
const none: HouseRules = { preferences: null, license: null, layout: null, templateDrafts: null }
const HAND = 'Written by hand,\nover two lines'

describe('the house rules of a project (#994)', () => {
  it('are those of the CRD', () => {
    const version = parse(projectCRD).spec.versions.find((v: { name: string }) => v.name === 'v1beta1')
    const spec = version.schema.openAPIV3Schema.properties.spec.properties
    expect(Object.keys(LICENCES).sort()).toEqual([...spec.license.enum].sort())
    expect(SENTENCES).toEqual({ most: spec.preferences.maxItems, long: spec.preferences.items.maxLength })
    expect(spec.layout.enum).toEqual(['monorepo', 'multirepo'])
    expect(spec.templateDrafts.enum).toEqual(['On', 'Off'])
  })

  it.each<[string, HouseRules, object, object | undefined]>([
    ['nothing', none, {}, undefined],
    // Unset is shown as what thopus does, and saving that says nothing new.
    ['a default left as it is', none, { layout: 'monorepo', templateDrafts: 'On' }, undefined],
    ['the licence', none, { license: 'MIT' }, { seen: { license: null }, next: { license: 'MIT' } }],
    [
      'the licence taken away',
      { ...none, license: 'MIT' },
      { license: '' },
      { seen: { license: 'MIT' }, next: { license: null } },
    ],
    ['the layout', none, { layout: 'multirepo' }, { seen: { layout: null }, next: { layout: 'multirepo' } }],
    [
      'the layout back',
      { ...none, layout: 'multirepo' },
      { layout: 'monorepo' },
      { seen: { layout: 'multirepo' }, next: { layout: 'monorepo' } },
    ],
    ['no drafts', none, { templateDrafts: '' }, { seen: { templateDrafts: null }, next: { templateDrafts: 'Off' } }],
    [
      'drafts again',
      { ...none, templateDrafts: 'Off' },
      { templateDrafts: 'On' },
      { seen: { templateDrafts: 'Off' }, next: { templateDrafts: 'On' } },
    ],
    [
      'the sentences',
      { ...none, preferences: ['One'] },
      { preferences: 'One\n\n  Two ' },
      { seen: { preferences: ['One'] }, next: { preferences: ['One', 'Two'] } },
    ],
    [
      'the last sentence taken away',
      { ...none, preferences: ['One'] },
      { preferences: '' },
      { seen: { preferences: ['One'] }, next: { preferences: null } },
    ],
  ])('sends only what changed: %s', (_, was, typed, change) => {
    expect(houseRulesChange(was, { ...formOf(was), ...typed })).toEqual(change)
  })

  it('leaves what the form can’t show, in its place', () => {
    const was = ['  One ', HAND, 'Two']
    expect(sentencesOf(was)).toEqual({ lines: ['  One ', 'Two'], byHand: [HAND] })
    // As a text field gives it back, the outer blanks trimmed.
    expect(
      houseRulesChange(
        { ...none, preferences: was },
        { ...formOf({ ...none, preferences: was }), preferences: 'One \nTwo' },
      ),
    ).toBeUndefined()
    expect(withLines(was, 'One\r\nTwo\r\nThree')).toEqual(['  One ', HAND, 'Two', 'Three'])
    expect(withLines(was, '')).toEqual([HAND])
    const unknown = { ...none, license: 'EUPL-1.2' as License }
    expect(licenceOptions(unknown.license).at(-1)).toEqual({ value: 'EUPL-1.2', label: 'EUPL-1.2' })
    expect(houseRulesChange(unknown, formOf(unknown))).toBeUndefined()
  })

  it('refuses a list that a project doesn’t take', () => {
    const typed = (preferences: string) => () => houseRulesChange(none, { ...formOf(none), preferences })
    expect(typed(Array(21).fill('x').join('\n'))).toThrow('At most 20 lines, and these are 21')
    expect(typed('x'.repeat(301))).toThrow('This one has 301')
    expect(typed('🌱'.repeat(300))).not.toThrow()
  })

  it('says them in words', () => {
    const said = (rules: Partial<HouseRules>) => rulesInWords({ ...none, ...rules }).map((r) => r.text)
    expect(said({})).toEqual([
      'None: new repositories have no licence',
      'New parts of an app share one',
      'thopus drafts one, and you say yes or no to it',
    ])
    expect(said({ license: 'Apache-2.0', layout: 'multirepo', templateDrafts: 'Off' })).toEqual([
      'Apache 2.0, for new repositories',
      'One for each new part',
      'thopus drafts none, and asks you what to do',
    ])
  })

  it('knows the apps that go their own way', () => {
    const app = (name: string, spec: Problem['spec'], namespace = 'shop'): Problem => ({
      metadata: { name, namespace },
      spec,
    })
    const own = app('own', { idea: 'x', preferences: ['Go'], layout: 'multirepo' })
    const apps = [
      own,
      app('plain', { idea: 'x', preferences: [] }),
      app('hand', { preferences: ['Go'] }),
      app('far', { idea: 'x', preferences: ['Go'] }, 'other'),
    ]
    expect(appsApart(project({}), apps)).toEqual({ list: [own], layout: [own] })
    expect(houseRulesOf(project({ preferences: [] }))).toEqual(none)
  })
})
