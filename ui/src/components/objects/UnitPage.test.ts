import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import type { ProblemWriter } from '../../k8s/problems'
import type { UnitWriter } from '../../k8s/units'
import type { CrewWriter } from '../../k8s/crews'
import type { Connection, StoryData } from '../../k8s/sources'
import type { TaskWriter } from '../../k8s/tasks'
import type { StandardWriter } from '../../k8s/standards'
import { LIVE_SETTINGS } from '../../k8s/settings'
import { demoStory } from '../../demo/fixture'
import { absoluteTime } from '../../model/format'
import { ObjectPage } from './ObjectPage'
import { resetPrefsForTest, setPrefsForTest } from '../../lib/prefs'

// These specs read the pages as Advanced mode shows them: kinds, conditions and kubectl
// lines (#572, D1). test/words.e2e.mjs walks every page with it off.
beforeAll(() => setPrefsForTest({ advanced: 'on' }))
afterAll(() => resetPrefsForTest())

const NOW = Date.parse('2026-06-01T12:00:00Z')
const LIVE: Connection = { phase: 'live', loaded: true, troubles: [] }

beforeAll(() => {
  vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } })
  absoluteTime(NOW)
})
afterAll(() => {
  vi.unstubAllGlobals()
})

/** The Unit's page as markup. */
function unitMarkup(name: string, data: StoryData) {
  return renderToStaticMarkup(
    createElement(ObjectPage, {
      kind: 'Unit',
      name,
      data,
      connection: LIVE,
      writer: {} as ProblemWriter,
      unitWriter: {} as UnitWriter,
      crewWriter: {} as CrewWriter,
      standardWriter: {} as StandardWriter,
      taskWriter: {} as TaskWriter,
      settingsWriter: LIVE_SETTINGS,
    }),
  )
}

/** The Unit's page text, without its markup. */
function unitPage(name: string, data: StoryData) {
  return unitMarkup(name, data)
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
}

/** The addresses the page links to. */
function hrefs(markup: string) {
  return [...markup.matchAll(/href="([^"]*)"/g)].map((m) => m[1])
}

describe('a Unit’s Domain versions', () => {
  it('reads a Domain’s ref from the last scaffoldedFrom entry of its name, not a Connector’s before it (#1933)', () => {
    const data = demoStory(NOW)
    const unit = data.units.find((c) => c.metadata.name === 'orders-api')!
    // A Connector named like the Domain, at another ref, scaffolded before it.
    unit.status!.scaffoldedFrom = ['python-fastapi@v1.3.0', 'webshop@v0.3.0', 'webshop@v1.0.0']
    unit.status!.scaffoldedDomains = ['webshop']
    const t = unitPage('orders-api', data)
    expect(t).toMatch(/Domains webshop @ v1\.0\.0 Scaffolded from/)
    expect(t).not.toMatch(/Domains webshop @ v0\.3\.0/)
  })
})

// #172: the Standard of an adopted repository arrives as a pull request a
// person merges or closes (#97); status.standardAdoption is where it is.
describe('a Unit whose Standard waits to come into the repository it adopted (#172)', () => {
  const PR = 'https://git.example/webshop/orders-api/pulls/12'
  const open = {
    name: 'python-standard',
    ref: 'v1.2.0',
    branch: 'standard-adopt/python-standard-v1.2.0',
    pullRequest: 12,
    pullRequestURL: PR,
    paths: ['AGENTS.md', '.gitea/workflows/check.yaml'],
  }
  /** orders-api as a Ready Unit that adopted its repository, whose Standard status doesn't record. */
  function adopting(reason: string, message: string, stopped?: string) {
    const data = demoStory(NOW)
    const unit = data.units.find((c) => c.metadata.name === 'orders-api')!
    unit.spec.adopt = true
    unit.status = {
      phase: 'Ready',
      repositoryURL: unit.status!.repositoryURL,
      standardAdoption: { ...open, stopped },
      conditions: [{ type: 'StandardUpdated', status: 'False', reason, message }],
    }
    return data
  }

  it('links the pull request and lists the files it writes while it is open', () => {
    const data = adopting('PullRequestOpen', `Pull request ${PR} brings the files of python-standard at v1.2.0`)
    const markup = unitMarkup('orders-api', data)
    // The next step, the page's links and the Status tab's section each link it.
    expect(hrefs(markup).filter((h) => h === PR)).toHaveLength(3)
    const t = unitPage('orders-api', data)
    expect(t).toMatch(/What you do now Its Standard python-standard arrives as a pull request\./)
    expect(t).toMatch(/Open pull request #12/)
    expect(t).toMatch(/Standard pull request #12/)
    expect(t).toMatch(/Bringing in python-standard at v1\.2\.0 Its pull request writes the Standard’s files/)
    expect(t).toMatch(/The files it writes: AGENTS\.md, \.gitea\/workflows\/check\.yaml/)
    // The condition reads as a pull request that waits, not as a failure.
    expect(t).toMatch(/A pull request brings its Standard’s files into the adopted repository/)
    expect(t).not.toMatch(/then retry/)
  })

  it('names a pull request whose number status doesn’t hold without a bare “#”', () => {
    const data = adopting('PullRequestOpen', `Pull request ${PR} brings the files of python-standard at v1.2.0`)
    data.units.find((c) => c.metadata.name === 'orders-api')!.status!.standardAdoption!.pullRequest = undefined
    expect(hrefs(unitMarkup('orders-api', data)).filter((h) => h === PR)).toHaveLength(3)
    const t = unitPage('orders-api', data)
    // The next step, the page's links and the Status tab's section.
    expect(t).toMatch(/Open pull request(?! #)/)
    expect(t).toMatch(/Standard pull request(?! #)/)
    expect(t).toMatch(/v1\.2\.0 Its pull request writes the Standard’s files.* Pull request(?! #)/)
    expect(t).not.toMatch(/pull request #/i)
  })

  it('links no open pull request while the Standard doesn’t fit: merging it unblocks nothing (#183)', () => {
    const data = adopting('UnsupportedFramework', 'python-standard fits only the Frameworks it lists')
    const markup = unitMarkup('orders-api', data)
    expect(hrefs(markup)).not.toContain(PR)
    const t = unitPage('orders-api', data)
    expect(t).toMatch(/fits only the Frameworks it lists/)
    expect(t).not.toMatch(/Standard pull request #12|Open pull request #12|Pull request #12|The files it writes/)
  })

  it('still links an open pull request under a transient GitError (#183)', () => {
    const data = adopting('GitError', 'could not read the pull request; retrying')
    const markup = unitMarkup('orders-api', data)
    expect(hrefs(markup).filter((h) => h === PR)).toHaveLength(2)
    const t = unitPage('orders-api', data)
    expect(t).toMatch(/Standard pull request #12/)
    expect(t).toMatch(/The files it writes: AGENTS\.md, \.gitea\/workflows\/check\.yaml/)
  })

  it.each([
    ['UpdateClosed', /Its pull request was closed without merging, so no agent works on the repository/],
    ['StandardFilesDiffer', /Its pull request merged, but main holds a file the Standard protects/],
  ])('links no pull request once it stopped with %s', (stopped, sentence) => {
    const data = adopting(stopped, `Pull request ${PR} stopped`, stopped)
    const markup = unitMarkup('orders-api', data)
    expect(hrefs(markup)).not.toContain(PR)
    const t = unitPage('orders-api', data)
    expect(t).toMatch(/Bringing in python-standard at v1\.2\.0/)
    expect(t).toMatch(sentence)
    expect(t).not.toMatch(/Standard pull request #12|Open pull request #12|The files it writes/)
    expect(t).not.toMatch(/then retry/)
  })
})

// A Unit's page links to the context that names it (docs/plans/done/ontology.md, "The UI"; #505).
describe('a Unit’s context (#505)', () => {
  it('lists the files of its Problem’s context that name it, each opening its node in the graph', () => {
    const data = demoStory(NOW)
    data.units.find((u) => u.metadata.name === 'storefront')!.status!.context = {
      repository: 'problem-webshop',
      path: 'slices/storefront.md',
    }
    const markup = unitMarkup('storefront', data)
    const t = unitPage('storefront', data)
    expect(t).toMatch(/The context that names it Concept cart Decision todays-prices Lesson cart-api-first/)
    expect(t).toContain('its agents read slices/storefront.md in problem-webshop')
    expect(hrefs(markup)).toEqual(
      expect.arrayContaining([
        '/?ns=webshop&amp;kind=Problem&amp;name=webshop&amp;otab=context&amp;node=file%3Acart',
        '/?ns=webshop&amp;kind=Problem&amp;name=webshop&amp;otab=context&amp;node=unit%3Astorefront',
      ]),
    )
  })

  it('says when nothing names it', () => {
    const data = demoStory(NOW)
    expect(unitPage('inventory-api', data)).toMatch(/No file of Problem stock’s context names it|can’t be read/)
  })
})
