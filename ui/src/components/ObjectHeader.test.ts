import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { afterAll, describe, expect, it } from 'vitest'
import type { Unit } from '../k8s/types'
import { unitNextStep } from '../model/lifecycle'
import { UrlContext } from '../lib/hooks'
import { ObjectHeader, type ObjectHeaderProps } from './ObjectHeader'
import { resetPrefsForTest, setPrefsForTest } from '../lib/prefs'

// These specs read the pages as Advanced mode shows them: kinds, conditions and kubectl
// lines (#572, D1). test/words.e2e.mjs walks every page with it off.
// Set before the describes below render, as some do while they are collected.
setPrefsForTest({ advanced: 'on' })
afterAll(() => resetPrefsForTest())

const failed: Unit = {
  metadata: { name: 'catalog-api', namespace: 'webshop' },
  spec: {
    problemRef: { name: 'webshop-core' },
    type: 'service',
    gitProviderRef: { name: 'gitea' },
    frameworkRef: { name: 'python-fastapi' },
  },
  status: {
    phase: 'Failed',
    repositoryURL: 'https://gitea.example/webshop/catalog-api',
    conditions: [
      { type: 'ReferencesResolved', status: 'True', reason: 'Resolved' },
      { type: 'ChoicesValid', status: 'True', reason: 'Valid' },
      { type: 'RepositoryCreated', status: 'True', reason: 'Created' },
      {
        type: 'Scaffolded',
        status: 'False',
        reason: 'ForeignCommits',
        message: 'the repository has commits the factory did not make',
      },
    ],
  },
}

function render(c: Unit, extra: Partial<ObjectHeaderProps> = {}) {
  return renderToStaticMarkup(
    createElement(ObjectHeader, {
      kind: 'Unit',
      name: c.metadata.name,
      namespace: c.metadata.namespace!,
      breadcrumb: [{ label: 'Project webshop', href: '?area=story' }],
      phase: c.status?.phase,
      conditions: c.status?.conditions ?? [],
      childrenTitle: 'What it uses',
      children: [],
      links: [],
      next: unitNextStep(c),
      ...extra,
    }),
  )
}

/** The text of the page, as a reader sees it: tags dropped, entities decoded. */
function text(html: string) {
  return html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&#x27;|&#39;/g, "'")
    .replace(/&quot;/g, '"')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ')
}

describe('ObjectHeader for a Failed Unit', () => {
  const html = render(failed)

  it('marks Failed as the current step, off the path', () => {
    expect(html).toMatch(
      /<ol class="stepper-exits"[^>]*><li class="step step-current step-tone-error"[^>]*aria-current="step"/,
    )
    const path = /<ol class="stepper-path"[^]*?<\/ol>/.exec(html)![0]
    expect(path).not.toContain('step-current')
    expect(path.match(/step-off/g)).toHaveLength(3)
  })

  it('shows the failed condition with its reason and message', () => {
    const t = text(html)
    expect(t).toContain('Scaffolded: no · ForeignCommits')
    expect(t).toContain('the repository has commits the factory did not make')
  })

  it('says to empty the repository, links it, and gives a kubectl retry line that works as printed', () => {
    const t = text(html)
    expect(t).toContain('Empty it, then retry the scaffold.')
    expect(html).toContain('href="https://gitea.example/webshop/catalog-api"')
    const command = /<code[^>]*>([^<]*)<\/code>/.exec(html)![1].replace(/&#x27;/g, "'")
    expect(command).toBe(
      'kubectl -n webshop annotate units.factory.thopus.io catalog-api factory.thopus.io/retry=$(date +%s) --overwrite',
    )
    // It names this Unit, in its namespace, and the annotation the operator watches.
    const args = command.split(' ')
    expect(args.slice(0, 5)).toEqual(['kubectl', '-n', 'webshop', 'annotate', 'units.factory.thopus.io'])
    expect(args[5]).toBe(failed.metadata.name)
    expect(args[6]).toMatch(/^factory\.thopus\.io\/retry=/)
    expect(html).toContain('aria-label="Copy the command"')
  })

  it('names the kind and the breadcrumb back to its parent', () => {
    expect(html).toContain('<a href="?area=story">Project webshop</a>')
    expect(html).toContain('<li aria-current="page">Unit catalog-api</li>')
  })
})

describe('ObjectHeader for a Ready Unit', () => {
  it('says what a person does from the lifecycle table, and gives no command', () => {
    const ready: Unit = {
      ...failed,
      status: { phase: 'Ready', conditions: [{ type: 'Scaffolded', status: 'True', reason: 'Scaffolded' }] },
    }
    const html = render(ready)
    expect(text(html)).toContain('Work in its repository.')
    expect(html).not.toContain('<code>')
    expect(html).toMatch(/step step-done[^>]*>.*Pending/)
  })
})

// The page's sections as tabs under its header (docs/plans/done/ui-shell.md, step 2).
describe("an object page's tabs", () => {
  /** The tabs' names with their counts, the selected one in brackets. */
  function tabs(html: string) {
    const tab =
      /<button[^>]*role="tab"[^>]*aria-selected="(true|false)"[^>]*>([^<]*)(?:<span class="count tab-count"[^>]*>(\d+)<\/span>)?<\/button>/g
    return [...html.matchAll(tab)].map((m) => {
      const label = m[3] ? `${m[2]} (${m[3]})` : m[2]
      return m[1] === 'true' ? `[${label}]` : label
    })
  }
  /** Each tab panel's text, and whether it is hidden. */
  function panels(html: string) {
    return [...html.matchAll(/<div([^>]*role="tabpanel"[^>]*)>([^]*?)(?=<div[^>]*role="tabpanel"|$)/g)].map((m) => ({
      hidden: m[1].includes('hidden'),
      text: text(m[2]),
    }))
  }

  it('keeps the header and What you do now above the tabs, and opens on the first', () => {
    const html = render(failed, { sections: { overview: 'What it is made from' } })
    expect(tabs(html)).toEqual(['[Overview]', 'Resources', 'Related'])
    expect(html.indexOf('What you do now')).toBeLessThan(html.indexOf('role="tablist"'))
    expect(panels(html)[0]).toEqual({ hidden: false, text: ' What it is made from ' })
  })

  it('puts the conditions under Resources (R-027, #572), the timeline under Activity and the children and links under Related', () => {
    const html = render(failed, {
      timeline: [{ key: 'a', title: 'Scaffold failed' }],
      children: [{ kind: 'Connector', name: 'postgres' }],
      links: [{ href: 'https://gitea.example/webshop/catalog-api', label: 'Its repository' }],
    })
    // Without the kind's own sections there is no Overview: Status comes first.
    expect(tabs(html)).toEqual(['[Resources]', 'Activity', 'Related (1)'])
    const [status, activity, related] = panels(html)
    expect(status.text).toContain('Scaffolded: no · ForeignCommits')
    expect(activity.text).toContain('Scaffold failed')
    expect(related.text).toContain('Connector postgres')
    expect(related.text).toContain('Its repository')
  })

  it('names the Status tab Resources when it holds only them, and Status with the kind’s own (R-027, #572)', () => {
    const own = render(failed, { sections: { status: 'Its checks' } })
    expect(tabs(own)).toEqual(['[Status]', 'Related'])
  })

  it('opens the tab the address names as otab=, every panel staying on the page', () => {
    const url = { demo: false, otab: 'related' }
    const html = renderToStaticMarkup(
      createElement(
        UrlContext.Provider,
        { value: [url, () => undefined] },
        createElement(ObjectHeader, {
          kind: 'Task',
          name: 'orders-api-21',
          namespace: 'webshop',
          breadcrumb: [],
          conditions: [],
          timeline: [],
          childrenTitle: 'Agent runs',
          childrenTab: 'activity',
          children: [{ kind: 'Agent run', name: 'run 1' }],
          links: [{ href: 'https://gitea.example/webshop/orders-api/issues/21', label: 'Issue #21' }],
          sections: { overview: 'Rounds and agent runs' },
        }),
      ),
    )
    // A Task's agent runs are its activity.
    expect(tabs(html)).toEqual(['Overview', 'Resources', 'Activity (1)', '[Related]'])
    expect(panels(html).map((p) => p.hidden)).toEqual([true, true, true, false])
    expect(panels(html)[3].text).toContain('Issue #21')
  })
})

describe('ObjectHeader for a Problem that needs your input (#496, R-024)', () => {
  const html = render(failed, { kind: 'Problem', name: 'loyalty-points', phase: 'NeedsInput', conditions: [] })

  it('marks Planning current, with Needs your input as a badge on it, not as a step of its own', () => {
    const path = /<ol class="stepper-path"[^]*?<\/ol>/.exec(html)![0]
    expect(path).toMatch(
      /<li class="step step-current step-tone-waiting"[^>]*aria-current="step"[^]*?Planning[^]*?badge-waiting[^]*?Needs your input/,
    )
    const exits = /<ol class="stepper-exits"[^]*?<\/ol>/.exec(html)![0]
    expect(exits).not.toContain('Needs your input')
  })
})

describe('ObjectHeader with Advanced mode off (#572, D1)', () => {
  // A name, a status sentence and what to do, in words: no kind name, namespace, stepper, condition or command.
  function off(c: Unit, extra: Partial<ObjectHeaderProps> = {}) {
    setPrefsForTest({ advanced: 'off' })
    try {
      return render(c, extra)
    } finally {
      setPrefsForTest({ advanced: 'on' })
    }
  }

  it('names a Unit a part, with no namespace, stepper or Resources tab', () => {
    const html = off(failed, { breadcrumb: [{ label: 'Problem webshop-core', href: '?kind=Problem' }] })
    expect(html).toContain('<li aria-current="page">Part catalog-api</li>')
    expect(html).toContain('<li><a href="?kind=Problem">App webshop-core</a></li>')
    expect(html).toContain('<div class="eyebrow object-kind">Part</div>')
    expect(html).not.toContain('stepper')
    expect(html).toContain('>Related<')
    expect(html).not.toMatch(/>Resources<|>Status</)
    expect(text(html)).toContain('The factory stopped.')
  })

  it('says what to do without the kubectl line, the condition or its reason', () => {
    const t = text(off(failed))
    expect(t).toContain('Empty it, then retry the scaffold.')
    expect(t).not.toMatch(/kubectl|ForeignCommits|Scaffolded: no|webshop ·/)
  })

  it('names a child of a kind only Advanced shows in words, unlinked', () => {
    const html = off(failed, { children: [{ kind: 'Connector', name: 'postgres', href: '?kind=Connector' }] })
    expect(text(html)).toContain('Service it connects to postgres')
    expect(html).not.toContain('?kind=Connector')
  })
})
