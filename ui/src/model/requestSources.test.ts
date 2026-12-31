import { describe, expect, it } from 'vitest'
import { SettingsError, type SettingsStep } from '../k8s/settings'
import type { Condition, Problem, ProblemRequestSource } from '../k8s/types'
import { disconnectSource } from './removal'
import { cloudIDHelp, seenOf, SOURCE_MODES, sourceState, sourceTitle, trackerKey } from './requestSources'
import { failureOf } from './settingsFailure'

const linear: ProblemRequestSource = {
  name: 'linear-eng',
  linear: { team: 'ENG', label: 'factory' },
  credentialsSecretRef: { name: 'ui-0123456789abcdef0123.https.443.api.linear.app' },
  mode: 'Ask',
}
const jira: ProblemRequestSource = {
  name: 'support',
  jira: {
    site: 'https://acme.atlassian.net',
    cloudID: '0-0',
    project: 'SHOP',
    label: 'factory',
    close: { completed: { status: 'Resolved' } },
  },
  credentialsSecretRef: { name: 'acme-jira' },
}
const app = (condition?: Partial<Condition>): Problem => ({
  metadata: { name: 'shop', namespace: 'web', generation: 3 },
  spec: { idea: 'A shop', requestSources: [linear, jira] },
  status: {
    conditions: condition && [{ type: 'Requests', status: 'False', reason: 'x', observedGeneration: 3, ...condition }],
  } as Problem['status'],
})

/** Words of the cluster, and of the resource, that no page says. */
const CLUSTER =
  /secret|kubectl|namespace|condition|\bspec\b|credentialsSecretRef|requestSources|\bProblem\b|\boperator\b/i

describe('where an app’s requests come from (#994)', () => {
  it('names each by its tracker and place', () => {
    expect(sourceTitle(linear)).toBe('Linear, team ENG')
    expect(sourceTitle(jira)).toBe('Jira, project SHOP at acme.atlassian.net')
  })

  it('sends back where it reads, without what only a file sets', () => {
    expect(seenOf(linear)).toEqual({ linear: { team: 'ENG', label: 'factory' } })
    expect(seenOf(jira)).toEqual({
      jira: { site: 'https://acme.atlassian.net', cloudID: '0-0', project: 'SHOP', label: 'factory' },
    })
  })

  it.each([
    ['nothing said yet', undefined, 'Being checked', 'Being checked'],
    ['said of the app as it was', { status: 'True' as const, observedGeneration: 2 }, 'Being checked', 'Being checked'],
    ['all are read', { status: 'True' as const, reason: 'Reading' }, 'Working', 'Working'],
    [
      'one fails',
      { reason: 'Unauthorized', message: 'request source linear-eng: 401 of Linear' },
      'Not working',
      'Not known now',
    ],
    [
      'a repository on GitHub fails',
      { reason: 'Unauthorized', message: 'ada/shop: 401' },
      'Not known now',
      'Not known now',
    ],
  ])('says how each is when %s', (_, condition, first, second) => {
    expect([linear, jira].map((s) => sourceState(app(condition), s).label)).toEqual([first, second])
  })

  it('says Off of one that is off, whatever else fails', () => {
    expect(sourceState(app({ reason: 'Unauthorized' }), { ...linear, mode: 'Off' }).label).toBe('Off')
  })

  /** Every reason the operator gives (internal/ports/intake.go, internal/model/publish.go) has words. */
  it.each([
    ['SecretMissing', /Replace the key/],
    ['Unauthorized', /then replace the key/],
    ['TokenLacksIssues', /may not do enough/],
    ['TrackerNotFound', /finds no such/],
    ['CannotClose', /can’t close an item/],
    ['TrackerUnavailable', /tries again by itself/],
    ['TrackerError', /tries again by itself/],
    ['SecretUnreadable', /tries again by itself/],
  ])('says what to do for %s, in no words of the cluster', (reason, words) => {
    for (const source of [linear, jira]) {
      const { detail } = sourceState(app({ reason, message: `request source ${source.name}: Secret x` }), source)
      expect(detail).toMatch(words)
      expect(detail).not.toMatch(CLUSTER)
    }
  })

  it('says who gives work to the agents when nobody is asked', () => {
    expect(SOURCE_MODES.On.means).toMatch(/Whoever may put the label on an item then gives your agents work/)
  })

  it('links to the cloud ID of a site alone', () => {
    for (const site of ['https://acme.atlassian.net', 'acme.atlassian.net', ' https://acme.atlassian.net/jira/x '])
      expect(cloudIDHelp(site).links.map((l) => l.href)).toEqual(['https://acme.atlassian.net/_edge/tenant_info'])
    for (const site of [undefined, '', 'acme', 'javascript:alert(1)', 'http://acme.atlassian.net', 'https://a@b.net'])
      expect(cloudIDHelp(site).links).toEqual([])
  })

  it('says what docs/guides/requests.md says a key needs', () => {
    const [guide] = Object.values(
      import.meta.glob<string>('../../../docs/guides/requests.md', { query: '?raw', import: 'default', eager: true }),
    ).map((text) => text.replace(/\s+/g, ' '))
    const [linearNeeds] = trackerKey('linear').needs
    const [jiraNeeds] = trackerKey('jira').needs
    for (const [needs, right] of [
      [linearNeeds, 'read and write'],
      [jiraNeeds, 'read:jira-work'],
      [jiraNeeds, 'write:jira-work'],
      [jiraNeeds, 'read:jira-user'],
      [jiraNeeds, 'browse, comment and move'],
    ]) {
      expect(needs).toContain(right)
      expect(guide).toContain(right)
    }
  })

  it('says what goes, what stays and what becomes of the key when one is disconnected', () => {
    const said = (source: ProblemRequestSource) =>
      disconnectSource(source, sourceTitle(source))
        .facts.map((f) => `${f.label}: ${f.text}`)
        .join('\n')
    expect(said(linear)).toMatch(/Is lost: Which requests from there you accepted or declined\./)
    expect(said(linear)).toMatch(/deletes its copy about a day later.* until you end it in Linear/)
    expect(said(jira)).toMatch(/Whoever installed thopus stored it/)
    for (const source of [linear, jira]) expect(said(source)).not.toMatch(CLUSTER)
  })

  it.each<[SettingsStep, number]>([
    ['check', 422],
    ['check', 403],
    ['note', 403],
    ['token', 403],
    ['entry', 422],
    ['entry', 502],
  ])('says what is there after a stop at %s with %i', (step, code) => {
    const { message } = failureOf(new SettingsError(code, 'Secret x', step), true)
    expect(message).toMatch(/type the token once more/)
    expect(message).not.toMatch(CLUSTER)
  })
})
