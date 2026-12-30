import { afterEach, describe, expect, it, vi } from 'vitest'
import { hrefFor, inPageLink, mergeUrl, parseUrl, type UrlState } from './hooks'

const base: UrlState = { demo: false }

describe('parseUrl', () => {
  it.each<[string, string, UrlState]>([
    ['nothing: the shell picks the area', '', base],
    ['an area', '?area=health', { ...base, area: 'health' }],
    // The Factory and Work areas' addresses open the operator's homes that replaced them (#571).
    ['the Factory area (#571)', '?area=factory', { ...base, area: 'health' }],
    ['Work’s Time & tokens (#571)', '?area=work&tab=time', { ...base, area: 'cost' }],
    ['an unknown area', '?area=nowhere', base],
    // #576: Overview's address opens the role's home (no area, so the shell picks it); Loop's the apps.
    ['the Overview (#576)', '?area=overview&project=shop', { ...base, project: 'shop' }],
    ['a Loop stage (#576)', '?area=loop&tab=implement', { ...base, area: 'problems' }],
    ['an object page', '?ns=shop&kind=Task&name=api-7', { ...base, ns: 'shop', kind: 'Task', name: 'api-7' }],
    ['demo mode', '?demo=1', { ...base, demo: true }],
    // Links from before the areas, from before the Story listed Problems and their Units (#499),
    // and to the Story, which the Problem page replaced (#505): each opens Problems.
    ['the system context', '?view=context', { ...base, area: 'problems' }],
    ['the containers', '?view=containers', { ...base, area: 'problems' }],
    ["a system's containers", '?view=containers&system=core', { ...base, area: 'problems' }],
    ['a system alone', '?system=core', { ...base, area: 'problems' }],
    ['a project', '?project=shop', { ...base, area: 'problems', project: 'shop' }],
    ['the Story area (#505)', '?area=story&project=shop', { ...base, area: 'problems', project: 'shop' }],
    [
      "a node of a Problem's context graph (#505)",
      '?ns=shop&kind=Problem&name=webshop&otab=context&node=unit:orders-api',
      { ...base, ns: 'shop', kind: 'Problem', name: 'webshop', otab: 'context', node: 'unit:orders-api' },
    ],
    ['the factory view', '?view=factory', { ...base, area: 'agents', tab: 'work' }],
    [
      'a Task in the factory view',
      '?view=factory&task=shop/api-7',
      { ...base, area: 'agents', tab: 'work', ns: 'shop', kind: 'Task', name: 'api-7' },
    ],
    ['a Task that names no namespace', '?view=factory&task=api-7', { ...base, area: 'agents', tab: 'work' }],
    [
      'a Task beside an object',
      '?view=factory&task=shop/api-7&kind=Crew&name=api',
      { ...base, area: 'agents', tab: 'work', kind: 'Crew', name: 'api' },
    ],
    ['the shell switch, gone', '?shell=next', base],
    ['the shell switch with an area', '?shell=next&area=work', { ...base, area: 'agents', tab: 'work' }],
    ['an area beside an old view', '?area=problems&view=factory', { ...base, area: 'problems' }],
    ['an area beside the containers', '?area=work&view=containers', { ...base, area: 'agents', tab: 'work' }],
    // The shell's drawer and tabs (docs/plans/done/ui-shell.md).
    [
      "an object's full page",
      '?area=work&ns=shop&kind=Task&name=api-7&full=1',
      { ...base, area: 'agents', tab: 'work', ns: 'shop', kind: 'Task', name: 'api-7', full: true },
    ],
    ["an area's tab", '?area=agents&tab=crews', { ...base, area: 'agents', tab: 'crews' }],
    ["an old area's tab (#571)", '?area=work&tab=crews', { ...base, area: 'agents', tab: 'crews' }],
  ])('reads %s', (_, search, want) => {
    expect(parseUrl(search)).toEqual(want)
  })
})

describe('hrefFor', () => {
  afterEach(() => vi.unstubAllGlobals())
  const at = (search: string) => vi.stubGlobal('window', { location: { pathname: '/', search, hash: '' } })

  it.each([
    ['', '/'],
    ['?shell=next', '/'],
    ['?view=context', '/?area=problems'],
    ['?view=containers&system=core', '/?area=problems'],
    ['?area=story', '/?area=problems'],
    ['?view=factory', '/?area=agents&tab=work'],
    ['?view=factory&task=shop/api-7', '/?area=agents&tab=work&ns=shop&kind=Task&name=api-7'],
    // #571: the old Factory and Work addresses are rewritten to the homes that replaced them.
    ['?area=factory', '/?area=health'],
    ['?area=work', '/?area=agents&tab=work'],
    ['?area=work&tab=time', '/?area=cost'],
    ['?demo=1&project=shop', '/?demo=1&area=problems&project=shop'],
  ])('writes %s as %s', (search, want) => {
    at(search)
    expect(hrefFor({})).toBe(want)
  })

  it('never writes the shell switch or a selected Task', () => {
    at('?shell=next&area=work&task=shop/api-7')
    expect(hrefFor({ area: 'factory' })).toBe('/?area=health')
  })

  it("writes an object's full page and an area's tab, and full only beside an object", () => {
    at('?area=agents&tab=crews')
    expect(hrefFor({ ns: 'shop', kind: 'Task', name: 'api-7' })).toBe(
      '/?area=agents&tab=crews&ns=shop&kind=Task&name=api-7',
    )
    expect(hrefFor({ ns: 'shop', kind: 'Task', name: 'api-7', full: true })).toBe(
      '/?area=agents&tab=crews&ns=shop&kind=Task&name=api-7&full=1',
    )
    expect(hrefFor({ full: true })).toBe('/?area=agents&tab=crews')
  })

  // The object page's tabs (docs/plans/done/ui-shell.md, step 2) have their own parameter beside the area's tab=.
  it("keeps the object page's tab as otab=, only beside its object", () => {
    at('?area=agents&tab=crews&ns=shop&kind=Task&name=api-7')
    expect(hrefFor({ otab: 'activity' })).toBe('/?area=agents&tab=crews&ns=shop&kind=Task&name=api-7&otab=activity')
    at('?area=agents&tab=crews&ns=shop&kind=Task&name=api-7&otab=activity')
    expect(hrefFor({ full: true })).toBe('/?area=agents&tab=crews&ns=shop&kind=Task&name=api-7&full=1&otab=activity')
    // Closing the object drops its tab; another object opens on its first.
    expect(hrefFor({ ns: undefined, kind: undefined, name: undefined })).toBe('/?area=agents&tab=crews')
    expect(hrefFor({ ns: 'shop', kind: 'Crew', name: 'api' })).toBe(
      '/?area=agents&tab=crews&ns=shop&kind=Crew&name=api',
    )
    expect(hrefFor({ ns: 'shop', kind: 'Crew', name: 'api', otab: 'related' })).toBe(
      '/?area=agents&tab=crews&ns=shop&kind=Crew&name=api&otab=related',
    )
  })

  it('keeps the form for a new project to its section (#945)', () => {
    const now = parseUrl('?area=settings&tab=projects&new=1&project=webshop')
    expect(now.make).toBe(true)
    expect(mergeUrl(now, { project: 'shop' }).make).toBe(true)
    expect(mergeUrl(now, { tab: 'git' }).make).toBeUndefined()
    expect(mergeUrl(now, { area: 'problems' }).make).toBeUndefined()
  })

  it('reads otab=, and mergeUrl drops it with its object', () => {
    expect(parseUrl('?ns=shop&kind=Task&name=api-7&otab=status')).toEqual({
      ...base,
      ns: 'shop',
      kind: 'Task',
      name: 'api-7',
      otab: 'status',
    })
    const now = parseUrl('?area=work&ns=shop&kind=Task&name=api-7&otab=status')
    expect(mergeUrl(now, { area: 'problems' }).otab).toBe('status')
    // #576: a link to the Overview drops the area, so the shell lands on the role's home.
    expect(mergeUrl(now, { area: 'overview', tab: 'x' })).toMatchObject({ area: undefined, tab: undefined })
    expect(mergeUrl(now, { kind: undefined, name: undefined }).otab).toBeUndefined()
    expect(mergeUrl(now, { name: 'api-8' }).otab).toBeUndefined()
  })

  it("keeps a context graph's node=, only beside its Problem (#505)", () => {
    at('?area=problems&ns=shop&kind=Problem&name=webshop&otab=context')
    expect(hrefFor({ node: 'file:cart' })).toBe(
      '/?area=problems&ns=shop&kind=Problem&name=webshop&otab=context&node=file%3Acart',
    )
    const now = parseUrl('?ns=shop&kind=Problem&name=webshop&otab=context&node=file:cart')
    expect(mergeUrl(now, { otab: 'units' }).node).toBe('file:cart')
    expect(mergeUrl(now, { name: 'returns' }).node).toBeUndefined()
    expect(mergeUrl(now, { kind: undefined, name: undefined }).node).toBeUndefined()
  })
})

describe('inPageLink', () => {
  const here = {
    href: 'http://ui.local/?area=work',
    origin: 'http://ui.local',
    pathname: '/',
    search: '?area=work',
  } as Location
  /** A click on a link to `href`, with `init` for its modifiers and the link's own attributes. */
  function click(href: string, init: Partial<MouseEvent> = {}, attrs: Record<string, string> = {}) {
    const a = {
      target: attrs.target ?? '',
      getAttribute: (n: string) => (n === 'href' ? href : (attrs[n] ?? null)),
      hasAttribute: (n: string) => n in attrs,
    }
    const target = { closest: () => a }
    return {
      defaultPrevented: false,
      button: 0,
      metaKey: false,
      ctrlKey: false,
      shiftKey: false,
      altKey: false,
      target,
      ...init,
    } as unknown as MouseEvent
  }

  it("follows a link to another address of the page in place, such as an object's page", () => {
    expect(inPageLink(click('?area=work&ns=shop&kind=Task&name=api-7'), here)?.search).toBe(
      '?area=work&ns=shop&kind=Task&name=api-7',
    )
  })

  it('leaves the browser a click with a modifier or another button, or one handled already', () => {
    const link = '?area=loop'
    expect(inPageLink(click(link, { metaKey: true }), here)).toBeUndefined()
    expect(inPageLink(click(link, { ctrlKey: true }), here)).toBeUndefined()
    expect(inPageLink(click(link, { button: 1 }), here)).toBeUndefined()
    expect(inPageLink(click(link, { defaultPrevented: true }), here)).toBeUndefined()
  })

  it('leaves the browser a link to another site, a new tab, a download or a jump within the page', () => {
    expect(inPageLink(click('https://gitea.local/webshop/orders-api'), here)).toBeUndefined()
    expect(inPageLink(click('?area=loop', {}, { target: '_blank' }), here)).toBeUndefined()
    expect(inPageLink(click('?area=loop', {}, { download: '' }), here)).toBeUndefined()
    expect(inPageLink(click('#content'), here)).toBeUndefined()
  })

  it('loads the page again into or out of demo mode', () => {
    expect(inPageLink(click('?demo=1&area=work'), here)).toBeUndefined()
    expect(inPageLink(click('?'), { ...here, search: '?demo=1', href: 'http://ui.local/?demo=1' })).toBeUndefined()
  })
})
