import { describe, expect, it } from 'vitest'
import type { Crew, Task } from '../k8s/types'
import { needLook, runningLine } from './needlook'

describe('needLook', () => {
  it.each([
    ['Task', 'failed', 'error', 'Failed', 'alert'],
    ['Unit', 'failed to scaffold', 'error', 'Failed', 'alert'],
    ['Unit', 'runs v1 degraded at prod', 'error', 'Degraded', 'alert'],
    ['Crew', 'has a Go module nobody can fetch', 'error', 'Failed', 'alert'],
    ['Unit', 'waits for your approval of v2 at prod', 'waiting', 'Approval', 'eye'],
    ['Task', 'waits for you to approve its spec', 'waiting', 'Approval', 'eye'],
    ['Task', 'is blocked', 'waiting', 'Blocked', 'pause'],
    ['Problem', 'needs your input', 'waiting', 'Question', 'message'],
    ['Crew', 'left a release to you', 'waiting', 'Waiting', 'clock'],
  ] as const)('%s that %s is %s, %s', (kind, title, tone, chip, glyph) => {
    expect(needLook({ kind, title })).toEqual({ tone, chip, glyph })
  })
})

describe('runningLine', () => {
  const task = (phase: string, sandbox?: string) => ({ status: { phase, sandbox } }) as unknown as Task
  const crew = (phase: string) => ({ status: { phase } }) as unknown as Crew
  it('says nothing runs with none', () => {
    expect(runningLine([task('Merged', 'x')], [crew('Idle')])).toBe('Nothing runs right now.')
  })
  it('counts the Tasks holding a slot and the Crews at work, one or many', () => {
    expect(runningLine([task('Implementing', 'a')], [crew('Working'), crew('Working')])).toBe(
      '1 Task is running and 2 Crews work on issues.',
    )
    expect(runningLine([task('Implementing', 'a'), task('Checking', 'b')], [crew('Working')])).toBe(
      '2 Tasks are running and 1 Crew works on issues.',
    )
  })
})
