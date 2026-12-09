// A person's word on a Task from the Decisions pane (#574): the merge patch
// names the commit and the word, never who says it (the server adds that),
// and a refusal comes back with its message.

import { describe, expect, it, vi } from 'vitest'
import { LiveTaskWriter, taskWordPatch } from './tasks'

const AT = '9c1f0d7e4b2a5c8d3e6f1a0b7c4d2e9f8a5b3c1d'

describe('taskWordPatch', () => {
  it('approves the commit, and names nobody', () => {
    expect(taskWordPatch(AT, { approve: true })).toEqual({
      metadata: { annotations: { 'factory.thopus.io/approve-spec': AT } },
    })
  })

  it('asks for changes to the commit, the words trimmed', () => {
    expect(taskWordPatch(AT, { changes: '  Name the tokens.\n' })).toEqual({
      metadata: { annotations: { 'factory.thopus.io/spec-changes': `${AT} Name the tokens.` } },
    })
  })
})

describe('LiveTaskWriter', () => {
  it('sends a merge patch of the Task through the proxy', async () => {
    const fetchImpl = vi.fn(async () => new Response('{}', { status: 200 }))
    await new LiveTaskWriter('k8s', fetchImpl).say('webshop', 'orders-api-21', AT, { approve: true })
    expect(fetchImpl).toHaveBeenCalledWith(
      'k8s/apis/factory.thopus.io/v1beta1/namespaces/webshop/tasks/orders-api-21',
      {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
        body: JSON.stringify({ metadata: { annotations: { 'factory.thopus.io/approve-spec': AT } } }),
      },
    )
  })

  it('rejects with the refusal’s message', async () => {
    const message = 'Task webshop/orders-api-21 no longer waits for a person at commit 9c1f0d7, so nothing was saved'
    const fetchImpl = vi.fn(
      async () =>
        new Response(JSON.stringify({ kind: 'Status', code: 409, reason: 'Conflict', message }), {
          status: 409,
          headers: { 'content-type': 'application/json' },
        }),
    )
    await expect(
      new LiveTaskWriter('k8s', fetchImpl).say('webshop', 'orders-api-21', AT, { changes: 'x' }),
    ).rejects.toThrow(message)
  })
})
