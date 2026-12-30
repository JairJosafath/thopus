// A person's word on a Task that waits for them, from the Decisions pane with
// OIDC (design.md, Spec and UI actions; #574): approve the spec or the held
// change at the commit it waits at, or ask for changes to it. It is the same
// annotation chat writes; server.mjs takes it only from a person signed in,
// adds its -by naming them, and writes it as them, so the admission policy
// and the operator count it as theirs. Nothing here copies those rules: a
// refused write shows the server's message.

import { signedFetch } from './account'
import { resourcePath, RESOURCES } from './types'
import { errorFromResponse } from './watch'

/** The annotation that approves a spec or a held change at its value's commit. */
export const APPROVE_SPEC_ANNOTATION = 'factory.thopus.io/approve-spec'

/** The annotation that asks for changes: the commit, a space and the changes. */
export const SPEC_CHANGES_ANNOTATION = 'factory.thopus.io/spec-changes'

/** What a person says: approve, or the changes they ask for. */
export type TaskWord = { approve: true } | { changes: string }

/** The merge patch of a word about `commit`; the server names who says it. */
export function taskWordPatch(commit: string, word: TaskWord): { metadata: { annotations: Record<string, string> } } {
  const annotations: Record<string, string> =
    'approve' in word
      ? { [APPROVE_SPEC_ANNOTATION]: commit }
      : { [SPEC_CHANGES_ANNOTATION]: `${commit} ${word.changes.trim()}` }
  return { metadata: { annotations } }
}

/** Says a person's word on a Task; rejects with the server's or the API's message when it refuses. */
export interface TaskWriter {
  say(namespace: string, name: string, commit: string, word: TaskWord): Promise<void>
}

/** Writes through the /k8s proxy, relative to the page like the watches. */
export class LiveTaskWriter implements TaskWriter {
  private readonly baseUrl: string
  private readonly fetchImpl: typeof fetch

  constructor(baseUrl: string, fetchImpl: typeof fetch = signedFetch) {
    this.baseUrl = baseUrl
    this.fetchImpl = fetchImpl
  }

  async say(namespace: string, name: string, commit: string, word: TaskWord): Promise<void> {
    const path = `${resourcePath(RESOURCES.tasks, namespace)}/${encodeURIComponent(name)}`
    const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/merge-patch+json', Accept: 'application/json' },
      body: JSON.stringify(taskWordPatch(commit, word)),
    })
    if (!res.ok) throw await errorFromResponse(res)
  }
}
