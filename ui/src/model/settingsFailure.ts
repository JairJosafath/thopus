// What a refused or cut short write of Settings left behind, and what a second try does (#940).

import { ApiError } from '../k8s/watch'
import { SettingsError } from '../k8s/settings'

export interface Failure {
  message: string
  /** The cluster's own words, for Advanced. */
  detail?: string
  signIn: boolean
}

const again = (called: string) => `To try again, type the ${called} once more: this page has forgotten it.`

/**
 * The refusal in words. `token` says whether one was sent, which the form has forgotten by now; `begun`, whether
 * it is a removal under way, some of which may be gone; `called` is what the form calls its secret.
 */
export function failureOf(err: unknown, token: boolean, begun = false, called = 'token'): Failure {
  const own = err instanceof Error ? err.message : String(err)
  const code = err instanceof ApiError ? err.code : undefined
  const step = err instanceof SettingsError ? err.step : undefined
  const say = (message: string, detail?: string): Failure => ({
    message: token && code !== 401 ? `${message} ${again(called)}` : message,
    detail,
    signIn: code === 401,
  })
  const ended = (text: string) => (/[.!?]$/.test(text) ? text : `${text}.`)
  if (code === 401) return say('You are not signed in any more, so nothing was changed.')
  if (step === 'form') return say(ended(own))
  if (step === 'read' && begun) return say('thopus could not read what is left, so it removed nothing more.', own)
  if (step === 'read') return say('thopus could not read what is there now, so nothing was changed.', own)
  if (step === 'check') {
    if (code === 409) return say('There is one with that name already. Choose another name.', own)
    if (code === 403) return say('You may not change this here, so nothing was stored.', own)
    if (code === 422 || code === 400) return say('The cluster doesn’t take these values, so nothing was stored.', own)
    return say('The cluster didn’t answer, so nothing was stored.', own)
  }
  if (step === 'crew') {
    // Crews are written one by one: a second try does the ones that are left.
    const done = err instanceof SettingsError ? err.done : []
    const so = done.length
      ? `It is off ${done.join(' and ')} already, and the rest is as it was.`
      : 'Nothing was changed.'
    if (code === 409) return say(`A crew changed at the same time. ${so} Try again.`, own)
    if (code === 403) return say(`You may not change that crew. ${so} Settings, Access says who may.`, own)
    return say(`The cluster didn’t take the change. ${so} Try again.`, own)
  }
  if (step === 'remove') {
    if (code === 404) return say('It is gone already.', own)
    // A removal in steps is cut short, and what went before stays gone.
    const stop = (why: string) =>
      begun ? `${why}. What is gone stays gone, and the rest is as it was.` : `${why}, so nothing was removed.`
    if (code === 409) return say(`${stop('It changed at the same time')} Try again.`, own)
    if (code === 403) return say(stop('You may not remove this here'), own)
    return say(stop('The cluster didn’t take this'), own)
  }
  if (step === 'note') return say('It stopped before the token was stored. Nothing works differently now.', own)
  if (step === 'token')
    return say('It stopped while the token was being stored. Nothing uses it, and nothing else changed.', own)
  // A new project is made in steps, and the same name goes on from where it stopped (settings-projects.mjs).
  if (step === 'place') {
    if (code === 403) return say('You may not make a project with this name here, so nothing was made.', own)
    if (code === 502)
      return say('The cluster didn’t answer. Try again with the same name: it goes on from what is there.', own)
    return say('The cluster didn’t take the project, so nothing was made.', own)
  }
  if (step === 'opened')
    return say(
      'The place for the project is there, still empty, and thopus has not opened it for you yet. Try again in a minute with the same name: it goes on from there.',
      own,
    )
  if (step === 'project')
    return say(
      code === 502
        ? 'The place for the project is there, and the last step had no answer, so the project may be there too. Look at the list first. If it isn’t, try again with the same name.'
        : 'The place for the project is there, still empty: the cluster didn’t take the project itself. Try again with the same name: it goes on from there.',
      own,
    )
  if (step === 'entry' && token) {
    if (code === 502)
      return say(
        'The token is stored, and the last step had no answer, so it may have been made. Look at the list first. A token that nothing uses is removed after a day.',
        own,
      )
    return say(
      'It stopped after the token was stored and before anything used it. All is as it was, and thopus removes the unused token after a day.',
      own,
    )
  }
  if (step === 'entry') {
    if (code === 409) return say('Someone else changed it at the same time, so nothing was saved. Try again.', own)
    if (code === 403) return say('You may not change this here, so nothing was saved.', own)
    return say('The cluster didn’t take the change, so nothing was saved.', own)
  }
  return say('thopus didn’t answer, so this may or may not have been made. Look at the list first.', own)
}
