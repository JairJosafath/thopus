// Advanced ▸ Kubernetes (#567): a project's objects by kind.

import { describe, expect, it } from 'vitest'
import { emptyStory } from '../k8s/sources'
import { kindLists } from './kubernetes'

describe('the Kubernetes objects (#567)', () => {
  it('lists the kinds that have objects, each sorted by name and opening its page', () => {
    const story = {
      ...emptyStory('webshop'),
      problems: [{ metadata: { name: 'shop', namespace: 'webshop' }, spec: { displayName: 'The shop' } }],
      units: [{ metadata: { name: 'web', namespace: 'webshop' } }, { metadata: { name: 'api', namespace: 'webshop' } }],
    } as never
    const lists = kindLists(story)
    expect(lists.map((k) => [k.kind, k.objects.map((o) => o.name)])).toEqual([
      ['Problem', ['shop']],
      ['Unit', ['api', 'web']],
    ])
    expect(lists[0].objects[0].title).toBe('The shop')
    expect(lists[1].objects[0].target).toMatchObject({ ns: 'webshop', kind: 'Unit', name: 'api' })
  })
})
