import { describe, expect, it } from 'vitest'
import type { Problem, Condition, Unit, Crew, Task } from '../k8s/types'
import {
  unitNextStep,
  describeStandardAdoption,
  describeStandardUpdate,
  crewNextStep,
  failedCondition,
  hasPage,
  hasPhases,
  lifecycleOf,
  rerunReleaseCommand,
  resumeCrewCommand,
  retryCommand,
  standardWaits,
  taskNextStep,
  type LifecycleKind,
  problemNextStep,
} from './lifecycle'

/** The states of the path's steps, then of the side exits, as phase:state. */
function states(kind: LifecycleKind, phase: string | undefined) {
  const v = lifecycleOf(kind, phase)
  return {
    path: v.path.map((s) => `${s.phase}:${s.state}${s.side ? `+${s.side.phase}` : ''}`).join(' '),
    exits: v.exits.map((s) => `${s.phase}:${s.state}`).join(' '),
    current: v.current?.phase,
  }
}

describe('lifecycleOf', () => {
  it.each([
    [
      'Problem',
      undefined,
      'Pending:next Planning:next Applying:next Planned:next',
      'Failed:off HandWritten:off',
      undefined,
    ],
    [
      'Problem',
      'Pending',
      'Pending:current Planning:next Applying:next Planned:next',
      'Failed:off HandWritten:off',
      'Pending',
    ],
    [
      'Problem',
      'Planning',
      'Pending:done Planning:current Applying:next Planned:next',
      'Failed:off HandWritten:off',
      'Planning',
    ],
    [
      'Problem',
      'Applying',
      'Pending:done Planning:done Applying:current Planned:next',
      'Failed:off HandWritten:off',
      'Applying',
    ],
    [
      'Problem',
      'Planned',
      'Pending:done Planning:done Applying:done Planned:current',
      'Failed:off HandWritten:off',
      'Planned',
    ],
    [
      'Problem',
      'NeedsInput',
      // R-024 (#496): it waits on Planning, a badge on that step, not a step of its own.
      'Pending:done Planning:current+NeedsInput Applying:next Planned:next',
      'Failed:off HandWritten:off',
      'NeedsInput',
    ],
    [
      'Problem',
      'Failed',
      'Pending:off Planning:off Applying:off Planned:off',
      'Failed:current HandWritten:off',
      'Failed',
    ],
    [
      'Problem',
      'HandWritten',
      'Pending:off Planning:off Applying:off Planned:off',
      'Failed:off HandWritten:current',
      'HandWritten',
    ],
    ['Unit', undefined, 'Pending:next Scaffolding:next Ready:next', 'Failed:off', undefined],
    ['Unit', 'Pending', 'Pending:current Scaffolding:next Ready:next', 'Failed:off', 'Pending'],
    ['Unit', 'Scaffolding', 'Pending:done Scaffolding:current Ready:next', 'Failed:off', 'Scaffolding'],
    ['Unit', 'Ready', 'Pending:done Scaffolding:done Ready:current', 'Failed:off', 'Ready'],
    ['Unit', 'Failed', 'Pending:off Scaffolding:off Ready:off', 'Failed:current', 'Failed'],
  ] as const)('%s in %s', (kind, phase, path, exits, current) => {
    expect(states(kind, phase)).toEqual({ path, exits, current })
  })

  it.each([
    ['Problem', undefined, /has not reported on this Problem/],
    ['Problem', 'Pending', /first round starts by itself/],
    ['Problem', 'Planning', /wait for the round/],
    ['Problem', 'Applying', /wait for the round/],
    ['Problem', 'Planned', /Add a prompt to steer the next round/],
    ['Problem', 'NeedsInput', /Answer the planner's question in a prompt/],
    ['Problem', 'Failed', /Read why the round failed/],
    ['Unit', undefined, /has not reported on this Unit/],
    ['Unit', 'Pending', /names something missing/],
    ['Unit', 'Scaffolding', /creating the repository/],
    ['Unit', 'Ready', /Standard update pull request/],
    ['Unit', 'Failed', /retry the scaffold/],
  ] as const)('says what a person does for a %s in %s', (kind, phase, person) => {
    expect(lifecycleOf(kind, phase).person).toMatch(person)
  })

  it('labels each step as the badges do', () => {
    const v = lifecycleOf('Problem', 'NeedsInput')
    expect(v.current).toMatchObject({ label: 'Needs your input', tone: 'waiting' })
    expect(lifecycleOf('Unit', 'Failed').current).toMatchObject({ label: 'Failed', tone: 'error' })
  })

  it('asks nobody to answer a setup fault in a prompt (#919)', () => {
    const v = lifecycleOf('Problem', 'NeedsInput', [
      { type: 'NeedsInput', status: 'True', reason: 'NotFound', message: 'Agent planner is missing' },
    ])
    expect(v.current).toMatchObject({ label: 'Needs a setup fix', tone: 'waiting' })
    expect(v.path.find((s) => s.side)?.side?.label).toBe('Needs a setup fix')
    expect(v.person).toMatch(/Whoever runs thopus/)
    expect(v.person).not.toMatch(/question|prompt/)
  })

  it('asks nobody for anything while a wait ends by itself (#922)', () => {
    const v = lifecycleOf('Problem', 'Planning', [
      { type: 'NeedsInput', status: 'False', reason: 'WaitsForRemoval', message: 'Task shop-plan-1 is being removed' },
    ])
    expect(v.current).toMatchObject({ label: 'Planning', tone: 'progress' })
    expect(v.person).toBe('Nothing: it waits for something to be removed, and goes on by itself.')
  })

  it('treats a phase it does not know as no phase', () => {
    expect(states('Unit', 'Exploded')).toEqual(states('Unit', undefined))
  })
})

function unit(status: Unit['status'], namespace = 'shop'): Unit {
  return {
    metadata: { name: 'api', namespace },
    spec: {
      problemRef: { name: 'core' },
      type: 'service',
      gitProviderRef: { name: 'gitea' },
      frameworkRef: { name: 'go-chi' },
    },
    status,
  }
}

const cond = (type: string, status: Condition['status'], reason?: string, message?: string): Condition => ({
  type,
  status,
  reason,
  message,
})

describe('failedCondition', () => {
  it('is the first scaffold condition that is False', () => {
    const c = unit({
      phase: 'Failed',
      conditions: [
        cond('ReferencesResolved', 'True', 'Resolved'),
        cond('ChoicesValid', 'True', 'Valid'),
        cond('RepositoryCreated', 'True', 'Created'),
        cond('Scaffolded', 'False', 'ForeignCommits', 'the repository has 3 commits'),
      ],
    })
    expect(failedCondition(c)).toMatchObject({ type: 'Scaffolded', reason: 'ForeignCommits' })
  })

  it('is nothing while the Unit has not failed', () => {
    expect(failedCondition(unit({ phase: 'Pending', conditions: [cond('Scaffolded', 'False', 'x')] }))).toBe(undefined)
  })
})

describe('retryCommand', () => {
  it('annotates the Unit in its namespace, overwriting an earlier value', () => {
    expect(retryCommand(unit({ phase: 'Failed' }))).toBe(
      'kubectl -n shop annotate units.factory.thopus.io api factory.thopus.io/retry=$(date +%s) --overwrite',
    )
  })
})

describe('unitNextStep', () => {
  it.each([
    ['ForeignCommits', 'Scaffolded', /Empty it, then retry/],
    ['LayerConflict', 'Scaffolded', /Two templates write the same file/],
    ['NothingToAdopt', 'Scaffolded', /Push its history first, then retry/],
    ['IdentityMismatch', 'Scaffolded', /name this project and unit, then retry/],
    ['UnpinnedRef', 'Scaffolded', /Pin the template’s ref/],
    ['GuidesNotAccepted', 'Scaffolded', /Read it and accept it as the guide says, then retry/], // #816
    ['TemplatePathNotFound', 'Scaffolded', /a directory its repository has at the pinned ref/], // #35
    ['UnsupportedCI', 'Scaffolded', /Pick a template that supports it, or one without CI files, then retry/],
    ['UnsupportedType', 'ChoicesValid', /support this Unit’s type/],
    ['UnsupportedFramework', 'ChoicesValid', /support this Unit’s type/],
    ['NotWired', 'ChoicesValid', /wired only by the Frameworks the condition names\. Pick one of them/],
    ['DeploysItself', 'ChoicesValid', /remove the Compute, and any Deployment but gitea-release/],
    ['GitError', 'RepositoryCreated', /Fix what the failed condition names/],
  ])('on Failed with %s, says what to fix and gives the retry line', (reason, type, text) => {
    const c = unit({
      phase: 'Failed',
      repositoryURL: 'https://git.example/shop/api',
      conditions: [cond(type, 'False', reason)],
    })
    const step = unitNextStep(c)!
    expect(step.text).toMatch(text)
    expect(step.action).toBe('retry')
    expect(step.commands).toEqual([retryCommand(c)])
  })

  it('links the repository to empty on ForeignCommits', () => {
    const c = unit({
      phase: 'Failed',
      repositoryURL: 'https://git.example/shop/api',
      conditions: [cond('Scaffolded', 'False', 'ForeignCommits')],
    })
    expect(unitNextStep(c)?.link).toEqual({ href: 'https://git.example/shop/api', label: 'Open the repository' })
  })

  it('links the repository its condition names while the Unit has none', () => {
    const at = { ...cond('RepositoryCreated', 'True', 'Created'), message: 'Repository https://git.example/shop/api' }
    const c = unit({ phase: 'Failed', conditions: [at, cond('Scaffolded', 'False', 'NothingToAdopt')] })
    expect(unitNextStep(c)?.link).toEqual({ href: 'https://git.example/shop/api', label: 'Open the repository' })
    const bare = unit({ phase: 'Failed', conditions: [cond('Scaffolded', 'False', 'NothingToAdopt')] })
    expect(unitNextStep(bare)?.link).toBeUndefined()
  })

  const update = {
    ref: 'v1.3.0',
    pullRequest: 7,
    pullRequestURL: 'https://git.example/shop/api/pulls/7',
  }

  it('points at the update pull request when its checks failed', () => {
    const c = unit({
      phase: 'Ready',
      standard: { name: 'go-standard', ref: 'v1.2.0', update },
      conditions: [cond('StandardUpdated', 'False', 'ChecksFailed')],
    })
    expect(unitNextStep(c)).toEqual({
      text: expect.stringMatching(/update to v1\.3\.0 waits: its checks failed/),
      link: { href: update.pullRequestURL, label: 'Open pull request #7' },
    })
  })

  it('points at the update pull request when the factory refused it', () => {
    const c = unit({
      phase: 'Ready',
      standard: { name: 'go-standard', ref: 'v1.2.0', update: { ...update, stopped: 'UpdateRefused' } },
      conditions: [cond('StandardUpdated', 'False', 'UpdateRefused')],
    })
    expect(unitNextStep(c)?.text).toMatch(/stopped the Standard update to v1\.3\.0/)
  })

  it('reads a take whose checks failed, or that the factory stopped, as a take', () => {
    const take = { ...update, ref: 'v1.2.0', take: true, paths: ['Makefile'] }
    const failed = unit({
      phase: 'Ready',
      standard: { name: 'go-standard', ref: 'v1.2.0', update: take },
      conditions: [cond('StandardUpdated', 'False', 'ChecksFailed')],
    })
    expect(unitNextStep(failed)).toEqual({
      text: expect.stringMatching(
        /^Taking go-standard v1\.2\.0’s version waits: its checks failed\..*leave the files behind/,
      ),
      link: { href: update.pullRequestURL, label: 'Open pull request #7' },
    })
    const stopped = unit({
      phase: 'Ready',
      standard: { name: 'go-standard', ref: 'v1.2.0', update: { ...take, stopped: 'UpdateRefused' } },
      conditions: [cond('StandardUpdated', 'False', 'UpdateRefused')],
    })
    expect(unitNextStep(stopped)?.text).toMatch(/stopped taking go-standard v1\.2\.0’s version/)
  })

  it('names the files the updates left out, and the two answers', () => {
    const c = unit({
      phase: 'Ready',
      repositoryURL: 'https://git.example/shop/api',
      standard: {
        name: 'go-standard',
        ref: 'v1.3.0',
        leftOut: ['Makefile', '.golangci.yml'],
        behind: [
          { path: 'Makefile', ref: 'v1.1.0', pullRequestURL: 'https://git.example/shop/api/pulls/4' },
          { path: '.golangci.yml', ref: 'v1.2.0', pullRequestURL: 'https://git.example/shop/api/pulls/6' },
        ],
      },
      conditions: [cond('StandardUpdated', 'False', 'FilesBehind')],
    })
    const next = unitNextStep(c)
    expect(next?.text).toMatch(/left 2 files out .*: Makefile \(at v1\.1\.0\), \.golangci\.yml \(at v1\.2\.0\)\./)
    expect(next?.text).toMatch(/Take go-standard v1\.3\.0’s version, or keep the repository’s\.$/)
    expect(next?.action).toBe('leftOut')
    expect(next?.text).not.toMatch(/by hand/)
    expect(next?.commands).toEqual([
      'kubectl -n shop annotate unit api factory.thopus.io/standard-take=v1.3.0',
      'kubectl -n shop annotate unit api factory.thopus.io/standard-keep=v1.3.0',
    ])
    expect(next?.link).toEqual({ href: 'https://git.example/shop/api/pulls/6', label: 'Open the update pull request' })
  })

  it('is nothing while an update runs, or none is in flight', () => {
    expect(
      unitNextStep(
        unit({
          phase: 'Ready',
          standard: { name: 'go-standard', ref: 'v1.2.0', update },
          conditions: [cond('StandardUpdated', 'False', 'Updating')],
        }),
      ),
    ).toBe(undefined)
    expect(unitNextStep(unit({ phase: 'Ready' }))).toBe(undefined)
    expect(unitNextStep(unit({ phase: 'Scaffolding' }))).toBe(undefined)
  })
})

// #172: the Standard of an adopted repository arrives as a pull request a
// person merges or closes (#97), on a Unit that stays Ready.
describe('a Standard that waits to come into an adopted repository (#172)', () => {
  const repositoryURL = 'https://git.example/shop/api'
  const open = {
    name: 'go-standard',
    ref: 'v1.2.0',
    branch: 'standard-adopt/go-standard-v1.2.0',
    pullRequest: 12,
    pullRequestURL: 'https://git.example/shop/api/pulls/12',
    paths: ['AGENTS.md', 'Makefile'],
  }
  /** A Ready Unit that adopted its repository and names go-standard, which status doesn't record. */
  const adopting = (
    reason: string,
    standardAdoption?: NonNullable<Unit['status']>['standardAdoption'],
    message?: string,
  ): Unit => ({
    ...unit({
      phase: 'Ready',
      repositoryURL,
      standardAdoption,
      conditions: [cond('StandardUpdated', 'False', reason, message)],
    }),
    spec: { ...unit(undefined).spec, adopt: true, standardRef: { name: 'go-standard' } },
  })

  it('is the rule the page, the next step and Needs you read, for each of the four reasons', () => {
    expect(standardWaits(adopting('PullRequestOpen', open))).toMatchObject({
      standard: 'go-standard',
      reason: 'PullRequestOpen',
      condition: { type: 'StandardUpdated', reason: 'PullRequestOpen' },
      pullRequest: { href: open.pullRequestURL, number: 12 },
    })
    // Once it stopped there is no pull request to open any more.
    for (const stopped of ['StandardFilesDiffer', 'UpdateClosed']) {
      const waits = standardWaits(adopting(stopped, { ...open, stopped }))
      expect(waits?.reason).toBe(stopped)
      expect(waits?.pullRequest).toBe(undefined)
    }
    // No pull request opens while the Standard doesn't fit; one already open stays as it is.
    expect(standardWaits(adopting('UnsupportedFramework'))).toMatchObject({ reason: 'UnsupportedFramework' })
    expect(standardWaits(adopting('UnsupportedFramework'))?.pullRequest).toBe(undefined)
    expect(standardWaits(adopting('UnsupportedFramework', open))?.pullRequest?.number).toBe(12)
  })

  it('is not a Unit that didn’t adopt, names no Standard, isn’t Ready, has its Standard, or waits on nobody', () => {
    const c = adopting('PullRequestOpen', open)
    expect(standardWaits({ ...c, spec: { ...c.spec, adopt: false } })).toBe(undefined)
    expect(standardWaits({ ...c, spec: { ...c.spec, standardRef: undefined } })).toBe(undefined)
    expect(standardWaits({ ...c, status: { ...c.status, phase: 'Failed' } })).toBe(undefined)
    expect(standardWaits({ ...c, status: { ...c.status, standard: { name: 'go-standard', ref: 'v1.2.0' } } })).toBe(
      undefined,
    )
    expect(standardWaits(adopting('GitError', open))).toBe(undefined)
    expect(
      standardWaits({ ...c, status: { ...c.status, conditions: [cond('StandardUpdated', 'True', 'UpToDate')] } }),
    ).toBe(undefined)
    // One of the four reasons on a condition that isn't False waits on nobody either.
    expect(
      standardWaits({
        ...c,
        status: { ...c.status, conditions: [cond('StandardUpdated', 'True', 'PullRequestOpen')] },
      }),
    ).toBe(undefined)
  })

  it('reads a bundled Unit’s Standard from what its Bundle expanded to', () => {
    const c = adopting('PullRequestOpen', open)
    const bundled: Unit = {
      ...c,
      spec: { ...c.spec, frameworkRef: undefined, standardRef: undefined, bundleRef: { name: 'go-service' } },
      status: { ...c.status, bundle: { name: 'go-service', framework: 'go-chi', standard: 'go-standard' } },
    }
    expect(standardWaits(bundled)?.standard).toBe('go-standard')
  })

  it('on PullRequestOpen, says to read and merge or close the pull request, and links it', () => {
    const step = unitNextStep(adopting('PullRequestOpen', open))
    expect(step).toEqual({
      text: expect.stringMatching(
        /go-standard arrives as a pull request\. Read it like any change.*merge it, or close it to stay without the Standard’s files\. The factory never merges it, and no agent works on the repository until it is merged\./,
      ),
      link: { href: open.pullRequestURL, label: 'Open pull request #12' },
    })
  })

  it('on StandardFilesDiffer, says to bring the files the condition names to what the Standard renders', () => {
    const step = unitNextStep(adopting('StandardFilesDiffer', { ...open, stopped: 'StandardFilesDiffer' }))
    expect(step).toEqual({
      text: expect.stringMatching(
        /merged, but main holds files the Standard protects with other content\. Bring the files the condition names to what the Standard renders; the factory finds them when main moves/,
      ),
      link: { href: repositoryURL, label: 'Open the repository' },
    })
  })

  it('on UpdateClosed, says no agent works there, and the two ways out', () => {
    const step = unitNextStep(adopting('UpdateClosed', { ...open, stopped: 'UpdateClosed' }))
    expect(step).toEqual({
      text: expect.stringMatching(
        /closed without go-standard’s files, so no agent works on the repository\. Bring the files the condition names to main, or name no Standard\. A new pull request comes when the Standard’s ref or the Unit’s checks change\./,
      ),
      link: { href: repositoryURL, label: 'Open the repository' },
    })
  })

  it('on UnsupportedFramework, says to name a Framework the Standard lists, or another Standard', () => {
    const step = unitNextStep(adopting('UnsupportedFramework'))
    expect(step).toEqual({
      text: expect.stringMatching(
        /fits only the Frameworks it lists\. Name one of them as the Unit’s frameworkRef \(nothing is scaffolded from it\), or name another Standard/,
      ),
      page: { kind: 'Standard', name: 'go-standard', label: 'Open Standard go-standard' },
    })
  })

  it('on UnsupportedFramework under a Bundle, says the Standard’s supportedFrameworks is where it is fixed', () => {
    // The API refuses a frameworkRef or a standardRef beside a bundleRef, and bundleRef can't change.
    const c = adopting('UnsupportedFramework')
    const bundled: Unit = {
      ...c,
      spec: { ...c.spec, frameworkRef: undefined, standardRef: undefined, bundleRef: { name: 'go-service' } },
      status: { ...c.status, bundle: { name: 'go-service', framework: 'go-chi', standard: 'go-standard' } },
    }
    const step = unitNextStep(bundled)
    expect(step).toEqual({
      text: expect.stringMatching(
        /go-standard no longer lists the Framework this Unit’s Bundle named.*Fix it in the Standard’s supportedFrameworks\. No pull request opens/,
      ),
      page: { kind: 'Standard', name: 'go-standard', label: 'Open Standard go-standard' },
    })
    expect(step?.text).not.toMatch(/frameworkRef|another Standard/)
  })

  it.each(['PullRequestOpen', 'StandardFilesDiffer', 'UpdateClosed', 'UnsupportedFramework'])(
    'on %s, gives no retry line: the operator reads main again when it moves',
    (reason) => {
      const step = unitNextStep(adopting(reason, open))!
      expect(step.commands).toBe(undefined)
      expect(step.text).not.toMatch(/retry/)
    },
  )

  // #183: four more reasons wait on a person, who fixes the Standard.
  describe('a Standard a person fixes (#183)', () => {
    const fixes: [string, RegExp, boolean][] = [
      ['NotFound', /Standard go-standard, which does not exist\. Create it, or name another Standard/, false],
      [
        'UnpinnedRef',
        /ref is a branch, or a tag or commit its repository does not have\. Pin its ref to a tag or commit the repository has, on the Standard/,
        true,
      ],
      ['GuidesNotAccepted', /Read it and accept it as the guide says/, true], // #816
      ['TemplatePathNotFound', /template path is not a directory its repository has at the pinned ref/, true],
      ['Failed', /files could not be rendered: the condition says why\. Fix its templates/, true],
    ]

    it.each(fixes)('on %s, says what is wrong, where it is fixed, and gives no retry line', (reason, text, page) => {
      const c = adopting(reason, undefined, 'the operator’s words')
      expect(standardWaits(c)).toMatchObject({ standard: 'go-standard', reason, condition: { reason } })
      const step = unitNextStep(c)!
      expect(step.text).toMatch(text)
      expect(step.text).toMatch(/no agent works on the repository until then/)
      expect(step.text).not.toMatch(/retry/)
      expect(step.commands).toBe(undefined)
      expect(step.page).toEqual(
        page ? { kind: 'Standard', name: 'go-standard', label: 'Open Standard go-standard' } : undefined,
      )
    })

    it('on NotFound under a Bundle, says only creating the Standard fixes it (#183)', () => {
      const c = adopting('NotFound', undefined, 'the operator’s words')
      const bundled: Unit = {
        ...c,
        spec: { ...c.spec, frameworkRef: undefined, standardRef: undefined, bundleRef: { name: 'go-service' } },
        status: { ...c.status, bundle: { name: 'go-service', framework: 'go-chi', standard: 'go-standard' } },
      }
      const step = unitNextStep(bundled)!
      expect(step.text).toMatch(/Standard go-standard, which this Unit’s Bundle names, does not exist.*Create it\./)
      expect(step.text).not.toMatch(/name another Standard\./)
      expect(step.page).toBe(undefined)
      expect(step.commands).toBe(undefined)
    })

    it.each(fixes)(
      'on %s, is no next step on a Unit whose Standard is recorded: an update’s rules answer',
      (reason) => {
        const c = adopting(reason, undefined, 'the operator’s words')
        const recorded: Unit = { ...c, status: { ...c.status, standard: { name: 'go-standard', ref: 'v1.2.0' } } }
        expect(standardWaits(recorded)).toBe(undefined)
        expect(unitNextStep(recorded)).toBe(undefined)
      },
    )
  })

  it('leaves an ordinary update’s UpdateClosed as it reads: no next step, and the update’s own words', () => {
    const c = unit({
      phase: 'Ready',
      repositoryURL,
      standard: {
        name: 'go-standard',
        ref: 'v1.2.0',
        update: {
          ref: 'v1.3.0',
          pullRequest: 7,
          pullRequestURL: 'https://git.example/shop/api/pulls/7',
          stopped: 'UpdateClosed',
        },
      },
      conditions: [cond('StandardUpdated', 'False', 'UpdateClosed')],
    })
    const adopted: Unit = { ...c, spec: { ...c.spec, adopt: true, standardRef: { name: 'go-standard' } } }
    for (const ordinary of [c, adopted]) {
      expect(standardWaits(ordinary)).toBe(undefined)
      expect(unitNextStep(ordinary)).toBe(undefined)
      expect(describeStandardUpdate(ordinary)?.text).toBe(
        'Stopped (UpdateClosed); it waits until the Standard’s ref changes again.',
      )
      expect(describeStandardAdoption(ordinary)).toBe(undefined)
    }
  })

  it('describes the pull request, open or stopped, by the Standard it is for', () => {
    expect(describeStandardAdoption(adopting('PullRequestOpen', open))).toEqual({
      title: 'Bringing in go-standard at v1.2.0',
      text: expect.stringMatching(/A person merges it, or closes it.*the factory never merges it/),
    })
    expect(describeStandardAdoption(adopting('UpdateClosed', { ...open, stopped: 'UpdateClosed' }))?.text).toMatch(
      /^Its pull request was closed without merging, so no agent works on the repository\./,
    )
    expect(
      describeStandardAdoption(adopting('StandardFilesDiffer', { ...open, stopped: 'StandardFilesDiffer' }))?.text,
    ).toMatch(/^Its pull request merged, but main holds a file the Standard protects with other content/)
    // A status kept before the name was: the Standard the Unit names.
    expect(describeStandardAdoption(adopting('PullRequestOpen', { ...open, name: undefined }))?.title).toBe(
      'Bringing in go-standard at v1.2.0',
    )
    // The Unit names another Standard since, which doesn't fit yet: the pull request is still the first one's.
    const renamed = adopting('UnsupportedFramework', { ...open, name: 'python-standard' })
    expect(describeStandardAdoption(renamed)?.title).toBe('Bringing in python-standard at v1.2.0')
    expect(describeStandardAdoption(adopting('UnsupportedFramework'))).toBe(undefined)
  })
})

describe('the Crew and Task lifecycles', () => {
  it.each([
    ['Crew', undefined, 'Waiting:next Idle:next Working:next', 'Paused:off', undefined],
    ['Crew', 'Waiting', 'Waiting:current Idle:next Working:next', 'Paused:off', 'Waiting'],
    ['Crew', 'Idle', 'Waiting:done Idle:current Working:next', 'Paused:off', 'Idle'],
    ['Crew', 'Working', 'Waiting:done Idle:done Working:current', 'Paused:off', 'Working'],
    ['Crew', 'Paused', 'Waiting:off Idle:off Working:off', 'Paused:current', 'Paused'],
    [
      'Task',
      undefined,
      'Pending:next Implementing:next Checking:next Reviewing:next Verifying:next Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      undefined,
    ],
    [
      'Task',
      'Pending',
      'Pending:current Implementing:next Checking:next Reviewing:next Verifying:next Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Pending',
    ],
    [
      'Task',
      'Implementing',
      'Pending:done Implementing:current Checking:next Reviewing:next Verifying:next Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Implementing',
    ],
    [
      'Task',
      'Checking',
      'Pending:done Implementing:done Checking:current Reviewing:next Verifying:next Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Checking',
    ],
    [
      'Task',
      'Reviewing',
      'Pending:done Implementing:done Checking:done Reviewing:current Verifying:next Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Reviewing',
    ],
    [
      'Task',
      'Verifying',
      'Pending:done Implementing:done Checking:done Reviewing:done Verifying:current Merged:next',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Verifying',
    ],
    [
      'Task',
      'AwaitingApproval',
      'Pending:off Implementing:off Checking:off Reviewing:off Verifying:off Merged:off',
      'AwaitingApproval:current Blocked:off Failed:off Approved:off',
      'AwaitingApproval',
    ],
    [
      'Task',
      'Merged',
      'Pending:done Implementing:done Checking:done Reviewing:done Verifying:done Merged:current',
      'AwaitingApproval:off Blocked:off Failed:off Approved:off',
      'Merged',
    ],
    [
      'Task',
      'Blocked',
      'Pending:off Implementing:off Checking:off Reviewing:off Verifying:off Merged:off',
      'AwaitingApproval:off Blocked:current Failed:off Approved:off',
      'Blocked',
    ],
    [
      'Task',
      'Failed',
      'Pending:off Implementing:off Checking:off Reviewing:off Verifying:off Merged:off',
      'AwaitingApproval:off Blocked:off Failed:current Approved:off',
      'Failed',
    ],
    // A Benchmark's run ends Approved instead of merging (measure-and-improve, step 6).
    [
      'Task',
      'Approved',
      'Pending:off Implementing:off Checking:off Reviewing:off Verifying:off Merged:off',
      'AwaitingApproval:off Blocked:off Failed:off Approved:current',
      'Approved',
    ],
  ] as const)('%s in %s', (kind, phase, path, exits, current) => {
    expect(states(kind, phase)).toEqual({ path, exits, current })
  })

  it.each([
    ['Crew', undefined, /has not reported on this Crew/],
    ['Crew', 'Waiting', /Ready condition names/],
    ['Crew', 'Idle', /status\/ready/],
    ['Crew', 'Working', /its Tasks run/],
    ['Crew', 'Paused', /Resume it/],
    ['Task', undefined, /has not reported on this Task/],
    ['Task', 'Pending', /free agent slot/],
    ['Task', 'Implementing', /writes the change/],
    ['Task', 'Checking', /CI runs/],
    ['Task', 'Reviewing', /reviews the pull request/],
    ['Task', 'Merged', /follow-up issues/],
    ['Task', 'Blocked', /merge the Standard change/],
    ['Task', 'Failed', /Read why it failed/],
  ] as const)('says what a person does for a %s in %s', (kind, phase, person) => {
    expect(lifecycleOf(kind, phase).person).toMatch(person)
  })

  it('labels each step as the badges do', () => {
    expect(lifecycleOf('Crew', 'Paused').current).toMatchObject({ label: 'Paused', tone: 'waiting' })
    expect(lifecycleOf('Task', 'Pending').current).toMatchObject({ label: 'Queued', tone: 'waiting' })
    expect(lifecycleOf('Task', 'Failed').current).toMatchObject({ label: 'Failed', tone: 'error' })
  })
})

function crew(status: Crew['status'], spec: Partial<Crew['spec']> = {}): Crew {
  return {
    metadata: { name: 'api', namespace: 'shop' },
    spec: { unitRef: { name: 'api' }, implementer: { name: 'dev' }, reviewer: { name: 'rev' }, ...spec },
    status,
  }
}

function problem(name: string, paused: boolean, created: { kind: string; name: string }[]): Problem {
  return { metadata: { name, namespace: 'shop' }, spec: { idea: 'a shop', paused }, status: { created } } as Problem
}

const release = (over: Partial<NonNullable<NonNullable<Crew['status']>['lastRelease']>>) => ({
  tag: 'v1.2.0',
  commit: 'abc1234',
  time: '2026-06-01T10:00:00Z',
  ...over,
})

describe('crewNextStep', () => {
  it('re-runs a failed release run, with the annotation and a link to the run', () => {
    const c = crew({ phase: 'Idle', lastRelease: release({ run: 'Failed', runURL: 'http://gitea/runs/7' }) })
    expect(crewNextStep(c, [])).toEqual({
      text: expect.stringMatching(/^Release v1\.2\.0’s CI runs failed/),
      action: 'rerun',
      commands: [
        'kubectl -n shop annotate crews.factory.thopus.io api factory.thopus.io/rerun-release=$(date +%s) --overwrite',
      ],
      link: { href: 'http://gitea/runs/7', label: 'Open the failed run' },
    })
    expect(rerunReleaseCommand(c)).toBe(crewNextStep(c, [])?.commands?.[0])
  })

  it('says why publishing failed and which Secret holds the token', () => {
    const c = crew(
      { phase: 'Idle', lastRelease: release({ run: 'Succeeded', publish: { state: 'Failed', message: 'bad token' } }) },
      { publishReleases: { github: { repository: 'acme/api', tokenSecretRef: { name: 'gh' } } } },
    )
    expect(crewNextStep(c, [])?.text).toMatch(/^Publishing v1\.2\.0 to acme\/api failed: bad token\. .*Secret gh/)
  })

  it('says a Crew changed under its Problem publishes nothing until the two agree', () => {
    const problem = { github: { repository: 'acme/api', tokenSecretRef: { name: 'gh' } } }
    const c = crew(
      {
        phase: 'Idle',
        conditions: [{ type: 'ReleaseTarget', status: 'False', reason: 'DiffersFromProblem', message: '' }],
      },
      { publishReleases: { github: { repository: 'acme/api-v2', tokenSecretRef: { name: 'gh' } } } },
    )
    c.metadata.labels = { 'factory.thopus.io/problem': 'shop' }
    c.metadata.annotations = { 'factory.thopus.io/problem-publish-releases': JSON.stringify(problem) }
    expect(crewNextStep(c, [])).toEqual({
      text: expect.stringMatching(
        /differs from Problem shop’s: the Crew says acme\/api-v2, the Problem acme\/api\. Nothing is published/,
      ),
      page: { kind: 'Problem', name: 'shop', label: 'Open Problem shop' },
    })
    c.status!.conditions = [{ type: 'ReleaseTarget', status: 'True', reason: 'SetByProblem', message: '' }]
    expect(crewNextStep(c, [])).toBeUndefined()
  })

  it('says when Go can’t take the module', () => {
    const c = crew({
      phase: 'Idle',
      lastRelease: release({ run: 'Succeeded', goModule: { state: 'Invalid', message: 'lacks /v2' } }),
    })
    expect(crewNextStep(c, [])?.text).toMatch(/Go can’t take the module at v1\.2\.0: lacks \/v2/)
  })

  it('says when Go can’t fetch the module, naming path and version', () => {
    const c = crew({
      phase: 'Idle',
      lastRelease: release({
        run: 'Succeeded',
        goModule: { state: 'NotFetchable', path: 'github.com/acme/lens', version: 'v1.2.0', message: 'not found' },
      }),
    })
    expect(crewNextStep(c, [])?.text).toMatch(/^Go can’t fetch github\.com\/acme\/lens@v1\.2\.0: not found\./)
  })

  it('resumes a Crew its paused Problem made through the Problem’s page', () => {
    const problems = [problem('other', true, []), problem('shop', true, [{ kind: 'Crew', name: 'api' }])]
    expect(crewNextStep(crew({ phase: 'Paused' }, { paused: true }), problems)).toEqual({
      text: expect.stringMatching(/^Its Problem shop is paused/),
      page: { kind: 'Problem', name: 'shop', label: 'Open Problem shop' },
    })
  })

  it('resumes a Crew paused by itself with a patch', () => {
    const c = crew({ phase: 'Paused' }, { paused: true })
    const problems = [problem('shop', false, [{ kind: 'Crew', name: 'api' }])]
    expect(crewNextStep(c, problems)).toEqual({
      text: 'Resume it when it should pick up issues again.',
      action: 'resume',
      commands: [`kubectl -n shop patch crews.factory.thopus.io api --type merge -p '{"spec":{"paused":false}}'`],
    })
    expect(resumeCrewCommand(c)).toBe(crewNextStep(c, problems)?.commands?.[0])
  })

  it('names what keeps it waiting, linking to a Unit that isn’t Ready', () => {
    const c = crew({
      phase: 'Waiting',
      conditions: [cond('Ready', 'False', 'UnitNotReady', 'Waiting for Unit api to be Ready')],
    })
    expect(crewNextStep(c, [])).toEqual({
      text: 'It can’t pick up issues: Waiting for Unit api to be Ready.',
      page: { kind: 'Unit', name: 'api', label: 'Open Unit api' },
    })
  })

  it('asks nothing while it works, idles or its release goes well', () => {
    expect(crewNextStep(crew({ phase: 'Working' }), [])).toBeUndefined()
    expect(crewNextStep(crew({ phase: 'Idle', lastRelease: release({ run: 'Running' }) }), [])).toBeUndefined()
    expect(crewNextStep(crew(undefined), [])).toBeUndefined()
  })
})

function task(status: Task['status'], spec: Partial<Task['spec']> = {}): Task {
  return { metadata: { name: 'api-7', namespace: 'shop' }, spec: { agentRef: { name: 'dev' }, ...spec }, status }
}

describe('taskNextStep', () => {
  it('points a Blocked Task at the Standard change it waits for', () => {
    const t = task({
      phase: 'Blocked',
      standardChange: {
        issue: 4,
        issueURL: 'http://gitea/std/issues/4',
        paths: ['Makefile', '.github/ci.yml'],
        count: 1,
      },
    })
    expect(taskNextStep(t)).toEqual({
      text: expect.stringMatching(/^It waits for the Standard change it filed, #4, for Makefile, \.github\/ci\.yml\./),
      link: { href: 'http://gitea/std/issues/4', label: 'Open the Standard change #4' },
    })
  })

  it('sends a person to the issue a Failed Task handed back', () => {
    const t = task({ phase: 'Failed', issueURL: 'http://gitea/api/issues/7' }, { issue: 7 })
    expect(taskNextStep(t)).toEqual({
      text: expect.stringMatching(/^Its issue #7 went back to you, labelled status\/needs-human/),
      link: { href: 'http://gitea/api/issues/7', label: 'Open issue #7' },
    })
  })

  // #985: the Crew stopped naming its outside agent.
  it('says what becomes of the work when the agent is out of the Crew, and never that the issue went back', () => {
    const labels = { 'factory.thopus.io/crew': 'api' }
    const condition = (message: string) => ({
      type: 'Progressing',
      status: 'False' as const,
      reason: 'AgentLeftCrew',
      message,
    })
    const waits = task(
      {
        phase: 'Implementing',
        issueURL: 'http://gitea/api/issues/7',
        conditions: [condition('Name it there again before 12:05 UTC and the work goes on')],
      },
      { issue: 7 },
    )
    waits.metadata.labels = labels
    expect(taskNextStep(waits)).toEqual({
      text: 'Name it there again before 12:05 UTC and the work goes on.',
      page: { kind: 'Crew', name: 'api', label: 'Open Crew api' },
    })
    const ended = task(
      {
        phase: 'Failed',
        issueURL: 'http://gitea/api/issues/7',
        conditions: [condition('The Crew starts it again with the agent it names now.')],
      },
      { issue: 7 },
    )
    ended.metadata.labels = labels
    expect(taskNextStep(ended)).toEqual({
      text: 'The Crew starts it again with the agent it names now.',
      link: { href: 'http://gitea/api/issues/7', label: 'Open issue #7' },
    })
  })

  it('asks a person to approve a spec waiting for approval', () => {
    const t = task(
      { phase: 'AwaitingApproval', pullRequest: 9, pullRequestURL: 'http://gitea/api/pulls/9' },
      { kind: 'Spec' },
    )
    expect(taskNextStep(t)).toEqual({
      text: expect.stringMatching(/^Its spec waits for you in pull request #9: read it and approve/),
      link: { href: 'http://gitea/api/pulls/9', label: 'Open the spec #9' },
      area: { area: 'decisions', tab: 'Task|shop|api-7|AwaitingApproval', label: 'See it under Decisions' },
    })
  })

  // #62: a change its Crew's approval rules hold for a person.
  it('asks a person to approve a change its Crew’s approval rules hold, with the rule', () => {
    const t = task({
      phase: 'AwaitingApproval',
      pullRequest: 12,
      pullRequestURL: 'http://gitea/api/pulls/12',
      approval: { require: 'Person', rule: 1, reason: 'approval rule 1 (paths migrations/) asks for a person' },
    })
    expect(taskNextStep(t)).toEqual({
      text: expect.stringMatching(
        /^Its change passed CI and the factory’s review and waits for you in pull request #12, as the Crew’s approval rules ask \(approval rule 1 \(paths migrations\/\) asks for a person\): approve the pull request/,
      ),
      link: { href: 'http://gitea/api/pulls/12', label: 'Open the pull request #12' },
      area: { area: 'decisions', tab: 'Task|shop|api-7|AwaitingApproval', label: 'See it under Decisions' },
    })
  })

  it('asks nothing inside the loop, or of a Failed Task with a goal and no issue', () => {
    for (const phase of ['Pending', 'Implementing', 'Checking', 'Reviewing', 'Verifying', 'Merged'] as const)
      expect(taskNextStep(task({ phase }))).toBeUndefined()
    expect(taskNextStep(task({ phase: 'Failed' }, { goal: 'Add a health endpoint' }))).toBeUndefined()
  })
})

describe('the read-only kinds', () => {
  it.each([
    ['Session', 'Active', 'Active:current', 'Stale:off'],
    ['Session', 'Stale', 'Active:off', 'Stale:current'],
    ['Session', undefined, 'Active:next', 'Stale:off'],
  ] as const)('%s at %s', (kind, phase, path, exits) => {
    const s = states(kind, phase)
    expect([s.path, s.exits]).toEqual([path, exits])
  })

  it.each(['Project', 'Standard', 'Compute', 'Deployment', 'Bundle', 'GitProvider'] as const)(
    '%s has no phases, and one thing a person does',
    (kind) => {
      expect(hasPhases(kind)).toBe(false)
      expect(hasPage(kind)).toBe(true)
      const v = lifecycleOf(kind, undefined)
      expect([v.path, v.exits, v.current]).toEqual([[], [], undefined])
      expect(v.person).not.toMatch(/has not reported/)
    },
  )
})

describe('describeStandardUpdate', () => {
  const at = (update: NonNullable<NonNullable<Unit['status']>['standard']>['update']) =>
    unit({ phase: 'Ready', standard: { name: 'go-standard', ref: 'v1.2.0', update } })

  it('reads an update as one from ref to ref', () => {
    expect(describeStandardUpdate(at({ ref: 'v1.3.0', pullRequestURL: 'https://git.example/pulls/7' }))).toEqual({
      title: 'Standard update to v1.3.0',
      text: 'The factory merges its pull request once its checks pass.',
    })
    expect(describeStandardUpdate(at({ ref: 'v1.3.0', stopped: 'UpdateClosed' }))?.text).toBe(
      'Stopped (UpdateClosed); it waits until the Standard’s ref changes again.',
    )
  })

  it('reads a take as a take of the Standard’s version of its paths', () => {
    const take = { ref: 'v1.2.0', take: true, paths: ['Makefile', '.golangci.yml'] }
    expect(describeStandardUpdate(at({ ...take, pullRequestURL: 'https://git.example/pulls/9' }))).toEqual({
      title: 'Taking go-standard v1.2.0’s version',
      text: 'Its pull request takes go-standard v1.2.0’s version of Makefile, .golangci.yml; the factory merges it once CI passes.',
    })
    expect(describeStandardUpdate(at(take))?.text).toMatch(/^The factory is preparing the pull request that takes/)
    expect(describeStandardUpdate(at({ ...take, stopped: 'UpdateRefused' }))?.text).toMatch(/files stay behind/)
  })

  it('is nothing without an update', () => {
    expect(describeStandardUpdate(unit({ phase: 'Ready' }))).toBe(undefined)
  })
})

describe('the next step of a hand-written Problem (#957)', () => {
  const stock: Problem = {
    metadata: { name: 'stock', namespace: 'shop' },
    spec: { layout: 'multirepo' },
    status: { phase: 'HandWritten' },
  } as Problem
  const part = (name: string, phase?: string, problem = 'stock') =>
    ({ metadata: { name, namespace: 'shop' }, spec: { problemRef: { name: problem } }, status: { phase } }) as Unit

  it('says to write its Units, with the guide, only while none names it', () => {
    const next = problemNextStep(stock, [part('api', 'Ready', 'other')])
    expect(next?.text).toBe('Write its Units by hand: it has no idea, so no planner runs.')
    expect(next?.link?.href).toContain('getting-started/first-app.md')
    expect(next?.rest).toBeUndefined()
  })

  it('says nothing waits once its Units are Ready, and where a change starts', () => {
    const one = problemNextStep(stock, [part('api', 'Ready')])
    expect(one?.text).toBe('Nothing waits on you here. To change it, start a Task on a Unit.')
    expect(one?.rest).toBe(true)
    expect(one?.page).toEqual({ kind: 'Unit', name: 'api', label: 'Open Unit api' })
    const two = problemNextStep(stock, [part('api', 'Ready'), part('web', 'Ready')])
    expect(two?.page).toEqual({ kind: 'Problem', name: 'stock', tab: 'units', label: 'Open its Units' })
  })

  it('waits while a Unit is being made', () => {
    const next = problemNextStep(stock, [part('api', 'Ready'), part('web')])
    expect(next?.text).toBe('Nothing: wait for its Units to be made.')
    expect(next?.rest).toBe(true)
  })

  it('leads to a Unit that failed, whatever the others do', () => {
    const next = problemNextStep(stock, [part('api'), part('web', 'Failed')])
    expect(next?.text).toBe('Its Unit web failed: its page says why, and what to do.')
    expect(next?.rest).toBeUndefined()
    expect(next?.page).toEqual({ kind: 'Unit', name: 'web', label: 'Open Unit web' })
  })

  it('leads to a Ready Unit that has a step of its own', () => {
    const behind = part('web', 'Ready')
    behind.status = {
      phase: 'Ready',
      standard: { name: 'go-standard', ref: 'v1.3.0', behind: [{ path: 'Makefile', ref: 'v1.1.0' }] },
      conditions: [cond('StandardUpdated', 'False', 'FilesBehind')],
    } as Unit['status']
    const next = problemNextStep(stock, [part('api', 'Ready'), behind])
    expect(next?.text).toBe('Its Unit web needs you: its page says what to do.')
    expect(next?.page?.name).toBe('web')
  })

  it('leaves a planned Problem to its phase', () => {
    expect(problemNextStep({ ...stock, spec: { ...stock.spec, idea: 'A shop' } }, [part('api', 'Failed')])).toBe(
      undefined,
    )
  })
})
