import { describe, expect, it } from 'vitest'
import type { Left } from '../../settings-uses.mjs'
import { SettingsError } from '../k8s/settings'
import type { Problem, Unit } from '../k8s/types'
import { leftLines, removalSteps } from './removing'
import { failureOf } from './settingsFailure'
import { appStory } from './story'

const NOW = new Date(2026, 6, 1, 14, 0).getTime()
const later = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString()
const left = (more: Partial<Left> = {}): Left => ({ what: 'part', uid: 'a', title: 'API', ...more })
const going = (more: Partial<Left> = {}) => left({ since: later(-1), ...more })

describe('what is left of a removal (#994)', () => {
  it('says what each waits for, and until when', () => {
    for (const [one, words] of [
      [left(), /^The part API is still there\.$/],
      [going(), /^The part API is going\.$/],
      [going({ waits: 'git', until: later(9) }), /goes on without it at 14:09, and that access is yours/],
      [going({ waits: 'git', until: later(-1) }), /didn’t answer in time/],
      [going({ what: 'machines', title: 'macs', waits: 'machines', until: later(14) }), /macs are going.*by 14:14 at/],
      [going({ what: 'machines', waits: 'machines', until: later(24 * 60) }), /by 14:00 on 2 July at/],
      [going({ what: 'app', title: 'Shop' }), /^The app Shop goes once all parts are gone\.$/],
      [
        left({ what: 'app', title: 'Late', fresh: true }),
        /^The app Late was made after the removal began, so it stays/,
      ],
    ] as [Left, RegExp][])
      expect(leftLines([one], NOW)).toEqual([expect.stringMatching(words)])
  })

  it('says once what goes alike', () => {
    const git = { waits: 'git', until: later(9) } as const
    const lines = leftLines([going(git), going({ ...git, title: 'Site' }), going({ title: 'Docs' })], NOW)
    expect(lines).toEqual([
      expect.stringMatching(/^The parts API and Site are going: thopus ends/),
      'The part Docs is going.',
    ])
  })

  it('has the project itself last', () => {
    const states = (l: Left[] | undefined, closing = false) => removalSteps(l, closing).map((s) => s.state)
    expect(states(undefined)).toEqual(['next', 'next', 'next'])
    expect(states([left()])).toEqual(['now', 'done', 'next'])
    expect(states([left({ what: 'machines' })])).toEqual(['done', 'now', 'next'])
    expect(states([], true)).toEqual(['done', 'done', 'now'])
  })

  it('tells of an app that is going, whatever its phase, and asks nothing', () => {
    const problem = {
      metadata: { name: 'shop', namespace: 'w', uid: 'u', deletionTimestamp: later(-1) },
      spec: { idea: 'x', paused: true },
      status: { phase: 'NeedsInput' },
    } as unknown as Problem
    const unit = { metadata: { name: 'api', namespace: 'w' }, spec: { problemRef: { name: 'shop' } } } as Unit
    const story = appStory(problem, { decisions: [], units: [unit], tasks: [] })
    expect(story).toMatchObject({ removing: true, now: 'Being removed.', yours: false, waiting: 0, tone: 'progress' })
    expect(story.means).toMatch(/The part api/)
  })

  it('doesn’t say that nothing was removed once some of it is gone', () => {
    const refused = new SettingsError(403, 'no', 'remove')
    expect(failureOf(refused, false).message).toMatch(/nothing was removed/)
    expect(failureOf(refused, false, true).message).toMatch(/What is gone stays gone/)
    expect(failureOf(new SettingsError(500, 'no', 'read'), false, true).message).toMatch(/removed nothing more/)
  })
})
