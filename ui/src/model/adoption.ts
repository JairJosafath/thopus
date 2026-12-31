// An app made from a repository that was there (#994, docs/design.md, "Adopting from the Problem"): how far it is, and
// what a person does next, in plain words. Its page, its card, Decisions and Advanced all say it from here.
//
// The operator says the same of a repository that is missing, empty or another project's, so that an app is no way to
// find out which private repositories an owner has. These words don't claim to know which it is either.

import { findCondition, type Problem, type Unit } from '../k8s/types'
import { YES_FILE } from './appHost'
import type { Tone } from './describe'

export type AdoptionStage =
  /** thopus has not looked yet. */
  | 'starting'
  /** The repository's own yes isn't seen: a person commits the file. */
  | 'file'
  /** Another part of the project has the name. */
  | 'taken'
  /** Somebody removed its part, which is made once. */
  | 'removed'
  /** Something else stops it: the Git host, or the project's setup. */
  | 'stuck'
  /** It may work there, and thopus reads which checks there are. */
  | 'looking'
  /** Checks are proposed: a person takes them. */
  | 'choose'
  /** Somebody took them, and thopus has not guarded main yet. */
  | 'saving'
  /** There is no check to propose. */
  | 'noChecks'
  /** Its main is guarded, and its crew works. */
  | 'works'

/** The repository's name where the app was made from one, else undefined. */
export const repositoryOf = (problem: Problem): string | undefined => problem.spec.adopt?.repository

/** The checks that thopus proposes for its main now. */
export const proposedChecks = (problem: Problem): string[] => problem.status?.adoption?.checkContexts ?? []

/** The part that was made for the repository, of all the project's. */
export const adoptedPart = (problem: Problem, units: Unit[]): Unit | undefined =>
  units.find(
    (u) =>
      u.metadata.name === repositoryOf(problem) &&
      u.metadata.namespace === problem.metadata.namespace &&
      u.spec.problemRef.name === problem.metadata.name,
  )

/** How far it is; undefined for an app of another kind. Without its part, a choice made just now isn't seen yet. */
export function adoptionStage(problem: Problem, part?: Unit): AdoptionStage | undefined {
  if (!repositoryOf(problem)) return undefined
  const conditions = problem.status?.conditions
  const adopted = findCondition(conditions, 'Adopted')
  if (adopted?.status !== 'True') {
    switch (adopted?.reason) {
      case undefined:
      case 'Adopting':
        return 'starting'
      case 'WaitingForFile':
        return 'file'
      case 'NameTaken':
        return 'taken'
      case 'UnitDeleted':
        return 'removed'
      default:
        return 'stuck'
    }
  }
  const checks = findCondition(conditions, 'ChecksProposed')
  const proposed = proposedChecks(problem)
  if (checks?.status === 'True' && proposed.length) {
    const chosen = part?.spec.checkContexts ?? []
    return chosen.length && chosen.every((c) => proposed.includes(c)) ? 'saving' : 'choose'
  }
  if (checks?.reason === 'NoChecksToPropose') return 'noChecks'
  return checks?.reason === 'ChecksFound' ? 'works' : 'looking'
}

/** Whether it goes on only once a person did something. */
export const awaitsPerson = (stage: AdoptionStage): boolean =>
  ['file', 'taken', 'removed', 'stuck', 'choose', 'noChecks'].includes(stage)

export interface AdoptionWords {
  /** On its card. */
  label: string
  tone: Tone
  /** What it does now, what that means and what comes next: a sentence or two each. */
  now: string
  means: string
  next: string
  /** What a person decides: as a heading, after the app's name, and as a verb. Only where it awaits one. */
  decide?: { title: string; phrase: string; verb: string }
}

export function adoptionWords(problem: Problem, stage: AdoptionStage): AdoptionWords {
  const name = repositoryOf(problem) ?? ''
  const nothing = 'Nothing to do now: this page says when it needs you.'
  switch (stage) {
    case 'starting':
      return {
        label: 'Getting ready',
        tone: 'progress',
        now: `thopus gets ready to work in ${name}.`,
        means: 'It writes nothing there before the repository says yes.',
        next: 'Nothing to do yet: the file to add shows here in a moment.',
      }
    case 'file':
      return {
        label: 'Waits for a file',
        tone: 'waiting',
        now: `thopus doesn’t see its file on the main branch of ${name}.`,
        means: 'Until it does, it writes nothing there.',
        next: `Add ${YES_FILE} to main. thopus looks again each minute.`,
        decide: {
          title: `Let thopus work in ${name}`,
          phrase: 'waits for a file in its repository',
          verb: 'See the file',
        },
      }
    case 'taken':
      return {
        label: 'Name is taken',
        tone: 'waiting',
        now: `This project has a part named ${name} already.`,
        means: 'A repository belongs to one app, so this one made nothing.',
        next: 'Use the app that has it, and remove this one.',
        decide: {
          title: `Another app has ${name}`,
          phrase: 'names a repository of another app',
          verb: 'See what to do',
        },
      }
    case 'removed':
      return {
        label: 'Part was removed',
        tone: 'waiting',
        now: `The part for ${name} was removed.`,
        means: 'thopus makes it once, so no agent works there any more. The repository stays as it is.',
        next: 'Remove this app. To start again, add the repository anew.',
        decide: { title: `The part for ${name} was removed`, phrase: 'lost its part', verb: 'See what to do' },
      }
    case 'stuck':
      return {
        label: 'Can’t go on',
        tone: 'waiting',
        now: `Something keeps thopus from ${name}.`,
        means: 'It is the Git host or this project’s settings, and thopus tries again by itself.',
        next: 'Look at the Git host in Settings, and at the part’s own page.',
        decide: {
          title: `Find out what keeps thopus from ${name}`,
          phrase: 'can’t get to its repository',
          verb: 'See what to do',
        },
      }
    case 'looking':
      return {
        label: 'Looks for checks',
        tone: 'progress',
        now: `thopus may work in ${name}, and looks for its checks.`,
        means: 'No agent starts before main is guarded by a check.',
        next: nothing,
      }
    case 'choose':
      return {
        label: 'Choose its checks',
        tone: 'waiting',
        now: `thopus found checks in ${name}.`,
        means: 'No agent starts before you choose which of them guard main.',
        next: 'Choose the checks that a change must pass.',
        decide: { title: `Choose the checks that guard ${name}`, phrase: 'waits for its checks', verb: 'Choose' },
      }
    case 'saving':
      return {
        label: 'Guarding main',
        tone: 'progress',
        now: `The checks of ${name} are chosen.`,
        means: 'thopus sets the rule on main now. Then its crew starts.',
        next: nothing,
      }
    case 'noChecks':
      return {
        label: 'Needs a check',
        tone: 'waiting',
        now: `thopus found no check in ${name} that it can propose.`,
        means: 'No agent starts before a check guards main.',
        next: 'Let a check run on each pull request and on main.',
        decide: { title: `Give ${name} a check`, phrase: 'has no check to guard it', verb: 'See what to do' },
      }
    case 'works':
      return {
        label: 'At work',
        tone: 'ok',
        now: `thopus works in ${name}.`,
        means: 'Its checks guard main, and its crew takes the issues that are ready.',
        next: 'Nothing waits on you here. Write an issue any time.',
      }
  }
}
