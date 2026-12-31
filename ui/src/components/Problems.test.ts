import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { DEMO_NAMESPACE, demoStory } from '../demo/fixture'
import { SETUP_FAULTS, setupFault } from '../demo/setupFault'
import type { ProblemWriter } from '../k8s/problems'
import type { Problem } from '../k8s/types'
import { FixedNow } from '../lib/hooks'
import { Problems } from './Problems'
import { NewProblem } from './problems/NewProblem'
import { ProblemPage } from './objects/ProblemPage'

const writer: ProblemWriter = {
  create: async () => {},
  adopt: async () => undefined,
  addPrompt: async () => {},
  setPaused: async () => {},
  setPauseRuns: async () => {},
  setSettings: async () => {},
  answerSourceRequest: async () => {},
  answerTemplate: async () => undefined,
  setApproval: async () => undefined,
  setPlanner: async () => undefined,
  setTaskBudget: async () => undefined,
  setCadence: async () => undefined,
  addContextChange: async () => {},
}

const pageHref = (name: string) => `?kind=Problem&name=${name}`

/**
 * The pages of `problems` as HTML, with the clock stopped at `now`: what each
 * Problem's card showed in full, before the card became a few lines that open
 * the page in the drawer (docs/plans/done/ui-shell.md, step 2).
 */
function render(problems: Problem[], now: number): string {
  // A page's links read the URL it is on.
  vi.stubGlobal('window', { location: { pathname: '/', search: '', hash: '' } })
  try {
    return renderToStaticMarkup(
      createElement(
        FixedNow.Provider,
        { value: now },
        problems.map((problem) =>
          createElement(ProblemPage, { key: problem.metadata.name, problem, agents: [], writer }),
        ),
      ),
    )
  } finally {
    vi.unstubAllGlobals()
  }
}

describe('the Problem card', () => {
  const now = Date.parse('2026-10-07T12:00:00Z')
  const problems = demoStory(now).problems.filter((b) => b.metadata.name === 'webshop')
  const html = render(problems, now)

  it('lists each app of the demo Problem under Releases', () => {
    expect(html).toContain('Releases <span class="section-hint">3</span>')
  })

  it('links a released app to its Gitea release, and says where it failed to publish', () => {
    expect(html).toContain('href="http://localhost:3000/webshop/orders-api/releases/tag/v0.2.0"')
    // GitHub refused the token, so there is no published release to link.
    expect(html).not.toContain('href="https://github.com/webshop-co/orders-api/releases/tag/v0.2.0"')
    expect(html).toContain('to webshop-co/orders-api')
    expect(html).toContain('Releases on')
    expect(html).toContain(
      // The operator's message, in words outside Advanced mode (#572).
      'Release v0.2.0 could not be published to webshop-co/orders-api; the crew says why and tries again.',
    )
    expect(html).toContain('3 h ago')
  })

  it('shows the Go module nobody can fetch yet, with the Crew’s message (#1001)', () => {
    expect(html).toContain('class="problem-app-module"')
    expect(html).toContain('Waiting')
    expect(html).toContain('github.com/webshop-co/orders-api')
    expect(html).toContain('has no tag v0.2.0 yet: Published is Unauthorized')
  })

  it('shows the release an app waits to cut, when, and how much it holds (release cadence, C12)', () => {
    expect(html).toContain(
      '<span class="problem-app-next" title="What the next cut of the app&#x27;s release cadence ships, and when">' +
        'next release v0.3.0 at 18:00 UTC, 4 merged</span>',
    )
    expect(html.match(/problem-app-next/g)).toHaveLength(1)
  })

  it("shows how many issues each app's crew works on at once", () => {
    expect(html).toContain(
      '<span class="problem-app-parallel" title="How many issues its crew works on at once">5 at a time</span>',
    )
    expect(html).toContain('>1 at a time</span>')
    // catalog-api has no crew yet, so no parallel.
    expect(html.match(/problem-app-parallel/g)).toHaveLength(2)
  })

  it('shows an app with releases off with its message', () => {
    expect(html).toContain('Releases off')
    expect(html).toContain('Releases are off: ask for them in a prompt, or name this app in its releases.')
  })
})

describe('the Problem card with failed issues', () => {
  const now = Date.parse('2026-10-07T12:00:00Z')
  const failedProblem: Problem = {
    metadata: { name: 'lens', creationTimestamp: '2026-10-07T10:00:00Z' },
    spec: { idea: 'A CEL lens', autopilot: 'Off' },
    status: {
      phase: 'Planned',
      issues: [{ repository: 'lens/cel-lens-cli', number: 1, url: 'http://g/cli/1', title: 'CLI' }],
      failed: [
        {
          unit: 'cel-lens-cli',
          number: 1,
          url: 'http://g/cli/1',
          kind: 'exhausted',
          reason: 'Tasks cel-lens-cli-1, -2 and -3 failed.',
          tries: 3,
        },
      ],
      failedWaiting: 1,
    },
  }
  const html = render([failedProblem], now)

  it('lists each failed issue with its link and reason, and says to answer in a prompt', () => {
    expect(html).toContain('Failed issues (1)')
    expect(html).toContain('Tasks cel-lens-cli-1, -2 and -3 failed.')
    expect(html).toContain('it will be filed again')
    expect(html).toContain('Say in a prompt whether to try again')
  })

  it('marks the failed issue in the issue list', () => {
    expect(html).toContain('problem-issue-failed')
  })
})

// #630: the why of a Needs you item is shown whole, however long, and wraps.
describe('the Problem card with an item that needs you', () => {
  const now = Date.parse('2026-10-08T17:00:00Z')
  const why =
    'Its only change, #136, already shipped in v0.2.0, and the v0.3.0 milestone held nothing else when the ' +
    'last try stopped; closing it keeps the release history in order until new work merges into the milestone.'
  const problem: Problem = {
    metadata: { name: 'cel-lens', creationTimestamp: '2026-10-08T10:00:00Z' },
    spec: { idea: 'A CEL lens', autopilot: 'Ask' },
    status: {
      phase: 'Planned',
      needsYou: [
        {
          kind: 'Issue',
          name: 'cel-lens-engine#158',
          question: 'Issue cel-lens-engine#158 "Prepare v0.3.0": It needs you.',
          recommend: 'Close it.',
          why,
          since: '2026-10-08T16:47:00Z',
        },
      ],
      needsYouWaiting: 1,
    },
  }
  const html = render([problem], now)

  it('shows the whole why after what it would do', () => {
    expect(html).toContain(`It would: Close it. — ${why}`)
  })

  it('neither clamps nor keeps the item on one line', () => {
    const item = html.slice(html.indexOf('problem-needs-you'), html.indexOf(why))
    expect(item).not.toMatch(/clamp|nowrap|ellipsis/)
  })
})

// #163: the open link of a request in Needs you goes to an http or https address only, however React treats the rest.
describe('the Problem card with a request from a source that needs you', () => {
  const now = Date.parse('2026-11-12T17:00:00Z')
  const problem = (url: string): Problem => ({
    metadata: { name: 'product-feedback', namespace: DEMO_NAMESPACE, creationTimestamp: '2026-11-12T10:00:00Z' },
    spec: {
      idea: 'A feedback tool',
      requestSources: [
        {
          name: 'product',
          linear: { team: 'ENG', label: 'factory' },
          credentialsSecretRef: { name: 'product-linear' },
        },
      ],
    },
    status: {
      phase: 'Planned',
      needsYou: [{ kind: 'Request', name: 'product:ENG-412', question: 'Request product:ENG-412 waits for you.' }],
      needsYouWaiting: 1,
      requests: [{ source: 'product', key: 'ENG-412', number: 412, title: 'Dark mode', stage: 'Waiting', url }],
    },
  })
  const needsYou = (url: string) => {
    const html = render([problem(url)], now)
    return html.slice(html.indexOf('problem-needs-you'), html.indexOf('</ul>', html.indexOf('problem-needs-you')))
  }

  it('links a good https address', () => {
    expect(needsYou('https://linear.example/acme/issue/ENG-412')).toContain(
      'href="https://linear.example/acme/issue/ENG-412"',
    )
  })

  it('links nothing else, a script address in any case included', () => {
    for (const url of [
      'javascript:alert(1)',
      'JaVaScRiPt:alert(1)',
      'data:text/html,x',
      'vbscript:x',
      '//evil.example',
      ' https://x.example',
    ]) {
      const box = needsYou(url)
      expect(box, url).toContain('Request product:ENG-412 waits for you.')
      // Only the link to who may answer, which is the UI's own (#935).
      expect(box.match(/<a [^>]*>/g), url).toEqual([expect.stringContaining('area=settings&amp;tab=access')])
      expect(box, url).not.toMatch(/javascript|vbscript|data:|evil/i)
    }
  })
})

// #892: a Unit whose Standard files an update left out links to the
// Unit's page, where it is settled, not to a prompt.
describe('the Problem card with a Unit whose Standard files are behind', () => {
  const now = Date.parse('2026-10-12T17:00:00Z')
  const question =
    'Unit `cel-lens-core` is at go-standard v1.2.0, but its updates left out .gitea/workflows/check.yaml ' +
    '(at v1.1.6): the repository changed them in lines the Standard changed too.'
  const problem: Problem = {
    metadata: { name: 'cel-lens', namespace: DEMO_NAMESPACE, creationTimestamp: '2026-10-12T10:00:00Z' },
    spec: { idea: 'A CEL lens', autopilot: 'Off' },
    status: {
      phase: 'Planned',
      needsYou: [
        {
          kind: 'Unit',
          name: 'cel-lens-core',
          question,
          recommend: "Take the Standard's version: annotate the Unit `factory.thopus.io/standard-take=v1.2.0`.",
          why: "The Standard's fix (go-standard v1.2.0) reaches the app.",
          since: '2026-10-12T16:00:00Z',
        },
      ],
      needsYouWaiting: 1,
    },
  }
  const html = render([problem], now)

  it('shows the question and what the Problem would do', () => {
    expect(html).toContain(question)
    expect(html).toContain('It would: Take the Standard&#x27;s version')
  })

  it("links the item to the Unit's page", () => {
    expect(html).toMatch(new RegExp(`href="[^"]*kind=Unit&amp;name=cel-lens-core"[^>]*>open the Unit</a>`))
  })

  it('says a Unit is settled on its page, not in a prompt', () => {
    expect(html).toContain('A Unit is settled on its page, which says what to do.')
    expect(html).not.toContain('Answer in a prompt')
  })
})

// #755: a spent daily budget is raised on the Problem, which no prompt does.
describe('the Problem card with a spent daily budget', () => {
  it('says where it is raised, not to answer in a prompt', () => {
    const question = "The app's agent runs cost $3.21 today, at its daily budget of $3.00; 1 Task waits."
    const html = render(
      [
        {
          metadata: { name: 'webshop', namespace: DEMO_NAMESPACE, creationTimestamp: '2026-10-12T10:00:00Z' },
          spec: { idea: 'A shop', autopilot: 'Off', dailyBudgetUSD: 3 },
          status: {
            phase: 'Planned',
            needsYou: [{ kind: 'Problem', name: 'webshop', question, since: '2026-10-12T16:00:00Z' }],
            needsYouWaiting: 1,
          },
        },
      ],
      Date.parse('2026-10-12T17:00:00Z'),
    )
    expect(html).toContain('A spent budget is raised in the app’s settings, not by a prompt.')
    expect(html).not.toContain('Answer in a prompt')
  })
})

describe('the Problem card paused or not', () => {
  const now = Date.parse('2026-10-07T12:00:00Z')
  const story = demoStory(now).problems
  const paused = render(
    story.filter((b) => b.metadata.name === 'gift-cards'),
    now,
  )
  const running = render(
    story.filter((b) => b.metadata.name === 'returns'),
    now,
  )

  it("offers Resume on the demo's paused Problem and shows what still runs", () => {
    expect(paused).toContain('aria-label="Resume problem gift-cards"')
    expect(paused).toContain('Paused; 1 Task still running: gift-cards-api-3')
    expect(paused).toContain('role="status"')
  })

  it('offers Pause on a Problem that is not paused, with no paused note', () => {
    expect(running).toContain('aria-label="Pause problem returns"')
    expect(running).not.toContain('problem-paused')
  })
})

// The Problems area is a grid of compact cards, each a link to its Problem's page in the drawer (docs/plans/done/ui-shell.md, step 2).
describe('the Problems area', () => {
  const now = Date.parse('2026-10-07T12:00:00Z')
  const problems = demoStory(now).problems
  const html = renderToStaticMarkup(
    createElement(
      FixedNow.Provider,
      { value: now },
      createElement(Problems, { problems, canCreate: true, pageHref, onNewProblem: () => {} }),
    ),
  )
  /** The card of the Problem `name`. */
  const card = (name: string) => {
    const from = html.indexOf(`class="problem-card-name mono">${name}</span>`)
    return html.slice(html.lastIndexOf('<li', from), html.indexOf('</li>', from))
  }

  it('shows a card per Problem after the Describe an app card, in a list', () => {
    expect(html).toMatch(/<ul class="problems-grid"><li class="panel problem-new">/)
    expect(html.match(/class="problem-card /g)).toHaveLength(problems.length)
  })

  it('makes each card a link to the Problem’s page, with its name and phase', () => {
    const c = card('webshop')
    expect(c).toContain(`href="${pageHref('webshop').replaceAll('&', '&amp;')}"`)
    // #109: the card's own text names the link, with "Problem" said before it for a screen reader.
    expect(c).not.toContain('aria-label="Problem')
    expect(c).toContain('<span class="visually-hidden">App </span><span class="problem-card-name mono">webshop</span>')
    expect(c).toMatch(/<span class="badge badge-ok"[^>]*><svg[^>]*class="badge-glyph">.*?<\/svg>Planned<\/span>/)
  })

  it('says what a Problem waits for, its round and cost, and its latest round cut short', () => {
    const c = card('webshop')
    // Its suggestions and its failed issue, as Needs you lists them (#568): not the 1 of status.needsYouWaiting.
    expect(c).toContain('3 waiting for you')
    expect(c).toMatch(/Round 3<span class="sep">·<\/span><span title="What planning cost over all rounds">\$0\.50/)
    expect(c).toMatch(/class="problem-card-round" title="[^"]+"><strong>Round 3 · Tended:<\/strong>/)
    expect(card('loyalty-points')).toContain('Waits for your answer: ')
    expect(card('gift-cards')).toContain('Paused; 1 Task still running: gift-cards-api-3')
  })

  it('says a setup fault on its card, not that it waits for an answer (#919)', () => {
    const data = demoStory(now)
    setupFault(data, 'loyalty-points', SETUP_FAULTS[0])
    const one = renderToStaticMarkup(
      createElement(
        FixedNow.Provider,
        { value: now },
        createElement(Problems, {
          problems: data.problems.filter((p) => p.metadata.name === 'loyalty-points'),
          canCreate: true,
          pageHref,
          onNewProblem: () => {},
        }),
      ),
    )
    expect(one).toContain(`Its setup needs a fix: ${SETUP_FAULTS[0]}`)
    expect(one).toContain('Needs a setup fix')
    expect(one).not.toMatch(/your answer|your input/)
  })

  it('leaves the prompt box, the pause buttons and the details to the Problem’s page', () => {
    expect(html).not.toContain('<form')
    expect(html).not.toContain('Pause runs')
    expect(html).not.toContain('Releases <span class="section-hint">')
  })
})

describe('the Describe an app form', () => {
  // The form is in the New problem modal (docs/plans/done/ui-shell.md); the Problems area opens it.
  const html = renderToStaticMarkup(
    createElement(NewProblem, { namespace: DEMO_NAMESPACE, taken: [], writer, bare: true }),
  )

  it('opens from a New app button in the Apps area, where a Problem can be made (#572)', () => {
    const area = renderToStaticMarkup(
      createElement(Problems, {
        problems: [],
        canCreate: true,
        pageHref,
        onNewProblem: () => {},
      }),
    )
    expect(area).toContain('Describe an app')
    expect(area).toMatch(/<button type="button" class="button button-primary problem-new-open">.*New app<\/button>/)
    expect(area).not.toContain('<form')
  })

  it('has its fields, with the idea taking the focus in the modal', () => {
    expect(html).toContain('What is it for, and who uses it?')
    expect(html).toMatch(/<textarea id="[^"]*-idea" class="composer-input" rows="4"[^>]*data-autofocus="true"/)
    expect(html).toContain('Create app')
    // The modal has the title and the panel.
    expect(html).not.toContain('<h3 class="panel-title')
    expect(html).toContain('class="problem-new problem-new-bare"')
  })

  // #489: Figma's frame 05, the new-problem form. The autopilot is a selector with its chevron and a visible
  // label (R-032), the name says it is suggested from the idea, and How it will run says
  // which stages are the person's.
  it('draws the composer, the suggested name and How it will run', () => {
    expect(html).toMatch(/<label class="composer-label" for="[^"]*-autopilot">Autopilot<\/label>/)
    expect(html).toContain('select-chevron')
    expect(html).toContain('Suggested from the idea')
    expect(html).toContain('aria-label="How it will run"')
    expect(html.match(/class="run-step run-step-person"/g)).toHaveLength(2)
    // Create app is off until there is an idea.
    expect(html).toMatch(/<button type="submit" class="button button-primary button-small"[^>]*disabled=""/)
  })

  it('offers the layouts, the project’s first', () => {
    expect(html).toMatch(/<label class="field" for="[^"]*-layout"><span class="field-label">Repositories<\/span>/)
    expect(html).toContain('<option value="" selected="">The project’s layout</option>')
    expect(html).toContain('<option value="monorepo">')
    expect(html).toContain('<option value="multirepo">')
  })

  it('copies none of the CRD’s limits or defaults', () => {
    expect(html).toContain('Parallel')
    expect(html).toMatch(
      /<input id="[^"]*-parallel" class="input" inputMode="numeric" [^>]*placeholder="the factory’s default"/,
    )
    expect(html).toContain('<option value="" selected="">The factory’s default</option>')
    expect(html).not.toMatch(/maxLength|maxlength|min=|max=|pattern=/)
  })
})
