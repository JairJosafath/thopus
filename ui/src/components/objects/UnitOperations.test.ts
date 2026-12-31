// @vitest-environment happy-dom

// Backups and recovery (#994): who sees the form, what it says, what one save sends, and a save that came too late.

import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { UiSession } from '../../k8s/session'
import type { CatalogEntry, Operations, Unit } from '../../k8s/types'
import type { UnitWriter } from '../../k8s/units'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import { UnitOperations } from './UnitOperations'

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean
}
globalThis.IS_REACT_ACT_ENVIRONMENT = true

const ACTING: UiSession = { actions: true, mode: 'service-account', user: null }
const OFF: UiSession = { actions: false, mode: 'off', user: null }
const FULL: Operations = {
  backups: { retentionDays: 35, copyToRegion: '' },
  recovery: { rpo: '1h', rto: '4h' },
  alerts: { email: '' },
}
const frameworks = [{ metadata: { name: 'aws' }, spec: { readsOperations: true } }] as unknown as CatalogEntry[]

let root: Root | undefined
let host: HTMLElement
afterEach(async () => {
  await act(async () => root?.unmount())
  host?.remove()
})

async function show(operations?: Operations, { spec = {}, status = {}, session = ACTING, going = false } = {}) {
  const sent: unknown[][] = []
  const answers: { error?: Error } = {}
  const writer = {
    setPromises: async (...args: unknown[]) => {
      if (answers.error) throw answers.error
      sent.push(args)
    },
  } as unknown as UnitWriter
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  const draw = (block?: Operations) => {
    const unit = {
      metadata: { name: 'api', namespace: 'web' },
      spec: { type: 'service', frameworkRef: { name: 'aws' }, operations: block, ...spec },
      status: { phase: 'Ready', operations: FULL, ...status },
    } as unknown as Unit
    const panel = createElement(UnitOperations, { unit, frameworks, targets: [], going, writer })
    return act(async () => root!.render(createElement(SessionContext.Provider, { value: session }, panel)))
  }
  await draw(operations)
  return { sent, answers, draw }
}
const said = () => host.textContent ?? ''
const find = (label: string) => [...host.querySelectorAll('button')].find((b) => b.textContent?.startsWith(label))
const press = (label: string) => act(async () => find(label)!.click())
const field = (label: string) => {
  const at = [...host.querySelectorAll('label')].find((l) => l.textContent?.startsWith(label))
  return at && (document.getElementById(at.htmlFor) as HTMLInputElement | HTMLSelectElement)
}
const fill = (label: string, value: string) =>
  act(async () => {
    const control = field(label)!
    const select = control instanceof HTMLSelectElement
    const proto = select ? HTMLSelectElement.prototype : HTMLInputElement.prototype
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(control, value)
    control.dispatchEvent(new Event(select ? 'change' : 'input', { bubbles: true }))
  })
const OPEN = 'Change what it promises'

describe('backups and recovery (#994)', () => {
  it('isn’t there for a stack that doesn’t read it, and has no form for a block somebody wrote', async () => {
    const other = { spec: { frameworkRef: { name: 'plain' } }, status: { operations: undefined } }
    await show(undefined, other)
    expect(said()).toBe('')
    await act(async () => root!.unmount())
    await show({ recovery: { rpo: '15m' } }, other)
    expect(said()).toContain('none of it counts')
    expect(said()).toContain('At most 15 minutes')
    expect(said()).not.toContain('Back within')
    expect(find(OPEN)).toBeUndefined()
  })

  it('says when it counts, then sends only what changed', async () => {
    const { sent } = await show({ recovery: { rpo: '90m' } })
    await press(OPEN)
    expect(said()).toContain('It doesn’t count at once.')
    expect(field('How much data')!.value).toBe('90m')
    expect((find('Save') as HTMLButtonElement).disabled).toBe(true)
    await fill('Who is told', ' ops@example.com ')
    await fill('How long daily', '90')
    await press('Save')
    expect(sent).toEqual([
      [
        'web',
        'api',
        [
          { op: 'test', path: '/spec/operations/alerts/email', value: null },
          { op: 'test', path: '/spec/operations/backups/retentionDays', value: null },
          { op: 'add', path: '/spec/operations/alerts/email', value: 'ops@example.com' },
          { op: 'add', path: '/spec/operations/backups/retentionDays', value: 90 },
        ],
      ],
    ])
    expect(document.activeElement).toBe(host.querySelector('[role=status]'))
    expect(host.querySelector('[role=status]')!.textContent).toContain('Saved.')
  })

  it('says what is wrong with what is typed, and saves nothing', async () => {
    await show()
    await press(OPEN)
    await fill('Who is told', 'ops')
    expect(said()).toContain('Write one email address')
    expect(field('Who is told')!.getAttribute('aria-invalid')).toBe('true')
    expect((find('Save') as HTMLButtonElement).disabled).toBe(true)
  })

  it('says that copies stay, and that there is nothing to copy', async () => {
    await show({ backups: { copyToRegion: 'eu-west-1' } })
    await press(OPEN)
    await fill('How long daily', '0')
    expect(said()).toContain('there is nothing to copy')
    await fill('Copy them', '')
    expect(said()).toContain('The copies in eu-west-1 stay, and cost money')
  })

  it('keeps what was read when somebody changes it meanwhile, and looks again after a refusal', async () => {
    const { answers, draw } = await show({ recovery: { rpo: '1h' } })
    await press(OPEN)
    await draw({ recovery: { rpo: '5m' } })
    await fill('How much data', '15m')
    answers.error = new ApiError(409, 'What api promises changed since this page showed it, so nothing was saved')
    await press('Save')
    expect(said()).toContain('nothing was saved')
    await press('Look again')
    expect(field('How much data')!.value).toBe('5m')
  })

  it('speaks of files for a website, and offers no copy it wouldn’t make', async () => {
    await show(undefined, { spec: { type: 'static-site' } })
    await press(OPEN)
    expect(field('How long earlier versions')).toBeTruthy()
    expect(field('Copy them')).toBeUndefined()
  })

  it('takes no change of a part being removed, of code thopus didn’t make, or without the right', async () => {
    await show(undefined, { going: true })
    expect(said()).toContain('This part is being removed')
    expect(find(OPEN)).toBeUndefined()
    await act(async () => root!.unmount())
    await show(undefined, { spec: { adopt: { repository: 'a/b' } } })
    expect(said()).toContain('thopus didn’t make this part’s code')
    expect(find(OPEN)).toBeUndefined()
    await act(async () => root!.unmount())
    await show(undefined, { session: OFF })
    expect(find(OPEN)).toBeUndefined()
  })
})
