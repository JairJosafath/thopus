// The Work area's demo: the webshop's Tasks in every stage, one that ran
// before timelines, a component that just restarted, and both agent slots in
// use, by a Task here and one of the story's, with another of the story's
// waiting for one; the story adds the Crews and their issue Tasks. Times are
// relative to `now`.

import type { FactoryHealth, PodHealth } from '../k8s/health'
import type { FactoryData } from '../k8s/sources'
import type { AlertSource, Chat, Condition, Task, TaskPhase, TaskTransition } from '../k8s/types'
import { demoStory } from './fixture'

const MIN = 60_000

export function demoFactory(now: number): FactoryData {
  const at = (minutesAgo: number) => new Date(now - minutesAgo * MIN).toISOString()
  const step = (minutesAgo: number, phase: TaskPhase, round: number, reason: string, message = ''): TaskTransition => ({
    at: at(minutesAgo),
    phase,
    round,
    reason,
    message,
  })
  const progressing = (reason: string, message: string) => ({
    type: 'Progressing',
    status: 'True' as const,
    reason,
    message,
    lastTransitionTime: at(1),
  })
  const task = (
    namespace: string,
    name: string,
    unit: string,
    agent: string,
    goal: string,
    createdMinutesAgo: number,
    status: Task['status'],
  ): Task => ({
    metadata: { name, namespace, uid: `demo-${name}`, creationTimestamp: at(createdMinutesAgo) },
    spec: { unitRef: { name: unit }, agentRef: { name: agent }, goal },
    status: { branch: `task/${name}`, ...status },
  })
  const pr = (namespace: string, unit: string, n: number) => ({
    pullRequest: n,
    pullRequestURL: `http://localhost:3000/${namespace}/${unit}/pulls/${n}`,
  })

  const story = demoStory(now)

  // Tasks people started by hand, next to the orders-api Crew's issue Tasks. Two of them are of Units
  // with no Crew at work: on orders-api they would wait for its other Tasks, as one Task works on a Unit at a time.
  const tasks: Task[] = [
    task('webshop', 'orders-api-health', 'orders-api', 'claude', 'Add a health endpoint', 170, {
      phase: 'Merged',
      round: 1,
      completedAt: at(166),
      review: { verdict: 'approve', summary: 'Looks fine.' },
      ...pr('webshop', 'orders-api', 1),
    }),
    task('webshop', 'orders-validation', 'orders-api', 'claude', 'Validate orders before saving them', 160, {
      phase: 'Merged',
      round: 1,
      completedAt: at(122),
      checks: { state: 'success' },
      review: { verdict: 'approve', summary: 'Validation and tests are complete.' },
      ...pr('webshop', 'orders-api', 2),
      history: [
        step(160, 'Implementing', 1, 'Running', 'Starting round 1 in sandbox orders-validation-r1-implement'),
        step(139, 'Checking', 1, 'Checking', 'The agent pushed 1f6e3b8; waiting for checks'),
        step(
          130,
          'Reviewing',
          1,
          'Running',
          'Checks passed; starting the review in sandbox orders-validation-r1-review-a1',
        ),
        step(122, 'Merged', 1, 'Merged', 'Approved; merging'),
      ],
    }),
    task('webshop', 'api-reference', 'inventory-api', 'claude', 'Write the API reference', 75, {
      phase: 'Reviewing',
      round: 2,
      sandbox: 'api-reference-r2-review-a1',
      checks: { state: 'success' },
      review: { verdict: 'changes', summary: 'The reservation endpoint is missing.' },
      summary: 'Added the reservation endpoint and an example for every error.',
      ...pr('webshop', 'inventory-api', 2),
      conditions: [progressing('Waiting', 'The reviewer is reviewing')],
      history: [
        step(75, 'Pending', 0, 'WaitingForSlot', 'Waiting for a free agent slot'),
        step(70, 'Implementing', 1, 'Running', 'Starting round 1 in sandbox api-reference-r1-implement'),
        step(56, 'Checking', 1, 'Checking', 'The agent pushed 4b7d1e9; waiting for checks'),
        step(53, 'Reviewing', 1, 'Running', 'Checks passed; starting the review in sandbox api-reference-r1-review-a1'),
        step(
          49,
          'Implementing',
          2,
          'NextRound',
          'Round 1 was not accepted (The reviewer asked for changes: The reservation endpoint is missing.); starting round 2',
        ),
        step(13, 'Checking', 2, 'Checking', 'The agent pushed 8c05f2a; waiting for checks'),
        step(8, 'Reviewing', 2, 'Running', 'Checks passed; starting the review in sandbox api-reference-r2-review-a1'),
        step(8, 'Reviewing', 2, 'Waiting', 'The reviewer is reviewing'),
      ],
    }),
    task('webshop', 'catalog-seed', 'catalog-api', 'claude', 'Seed the catalog with sample products', 8, {
      phase: 'Pending',
      conditions: [progressing('Waiting', 'Waiting for Unit catalog-api to be Ready')],
      history: [step(8, 'Pending', 0, 'Waiting', 'Waiting for Unit catalog-api to be Ready')],
    }),
  ]

  return {
    projects: [story.project!],
    tasks: [...tasks, ...story.tasks],
    agents: story.agents,
    units: story.units,
    sessions: story.sessions,
    crews: story.crews,
    problems: story.problems,
    chats: [demoChat(at(240)), demoSlackChat(at(180))],
    deployTargets: story.deployTargets,
    gitProviders: story.gitProviders,
    alertSources: demoAlerts(at),
    // config/samples/webshop/scorer.yaml, whose Scores the story has.
    scorers: [
      {
        metadata: {
          name: 'tests-and-why',
          namespace: 'webshop',
          uid: 'demo-tests-and-why',
          creationTimestamp: at(9000),
        },
        spec: { criteria: ['The change has a test that fails without it.'], judgeRef: { name: 'reviewer' } },
      },
    ],
  }
}

/** Two tools whose alerts the webshop takes: one that sends some, and one that has sent nothing yet. */
function demoAlerts(at: (minutesAgo: number) => string): AlertSource[] {
  const ready = (since: string): Condition => ({
    type: 'Ready',
    status: 'True',
    reason: 'Receiving',
    message: 'Takes deliveries',
    lastTransitionTime: since,
  })
  return [
    {
      metadata: {
        name: 'webshop-alerts',
        namespace: 'webshop',
        uid: 'demo-webshop-alerts',
        creationTimestamp: at(9000),
      },
      spec: { type: 'alertmanager', secretRef: { name: 'alertmanager-webhook' }, dailyLimit: 3 },
      status: {
        conditions: [ready(at(9000))],
        deliveries: 14,
        lastDeliveryTime: at(95),
        unmatched: { count: 2, lastTime: at(2900), message: 'NodeDiskFull names no Unit' },
      },
    },
    {
      metadata: { name: 'probe', namespace: 'webshop', uid: 'demo-probe', creationTimestamp: at(60) },
      spec: { type: 'generic', secretRef: { name: 'probe-webhook' } },
      status: { conditions: [ready(at(60))] },
    },
  ]
}

/** The webshop's Chat on the in-cluster homeserver, its six rooms made. */
function demoChat(created: string): Chat {
  const server = 'thopus.internal'
  const purposes = ['updates', 'general', 'triage', 'specs', 'reviews', 'alerts'] as const
  return {
    metadata: { name: 'webshop', namespace: 'webshop', uid: 'demo-chat-webshop', creationTimestamp: created },
    spec: {
      credentialsSecretRef: { name: 'matrix-bot' },
      rooms: { general: 'lobby' },
      people: [
        { matrixID: `@ada:${server}`, user: 'ada@example.com' },
        { matrixID: `@ghost:${server}`, user: 'ghost@example.com' },
      ],
    },
    status: {
      homeserver: 'http://thopus-matrix.thopus-system.svc:8008',
      bot: `@thopus:${server}`,
      space: { id: `!webshop-space:${server}`, alias: `#thopus-webshop:${server}` },
      rooms: purposes.map((purpose) => ({
        purpose,
        id: `!webshop-${purpose}:${server}`,
        alias: `#thopus-webshop-${purpose}:${server}`,
      })),
      invited: [`@ada:${server}`],
      refused: [{ id: `@ghost:${server}`, code: 'M_NOT_FOUND', rooms: [`!webshop-general:${server}`] }],
      conditions: [
        {
          type: 'Ready',
          status: 'True',
          reason: 'Ready',
          message: 'The Space and its 6 rooms are there, 1 person invited',
          lastTransitionTime: created,
        },
        {
          type: 'Invited',
          status: 'False',
          reason: 'InviteRefused',
          message: `@ghost:${server}: M_NOT_FOUND`,
          lastTransitionTime: created,
        },
      ],
    },
  }
}

/**
 * A Chat on Slack (#162), in a namespace of its own: a namespace has one Chat, so it cannot sit in webshop beside the
 * Matrix one. Six private channels, all made (the operator never reports Ready with one missing), no Space, its people by Slack member ID (one refused); open it with ?project=webshop-slack.
 */
function demoSlackChat(created: string): Chat {
  const purposes = ['updates', 'general', 'triage', 'specs', 'reviews', 'alerts'] as const
  return {
    metadata: {
      name: 'webshop-slack',
      namespace: 'webshop-slack',
      uid: 'demo-chat-webshop-slack',
      creationTimestamp: created,
    },
    spec: {
      host: 'slack',
      credentialsSecretRef: { name: 'slack-bot' },
      slack: {
        people: [
          { slackID: 'U0DEMOADA01', user: 'ada@example.com', groups: ['developers'] },
          { slackID: 'U0DEMOBOB02', user: 'bob@example.com' },
          { slackID: 'U0DEMOGHO03', user: 'gus@example.com' },
        ],
      },
    },
    status: {
      homeserver: 'https://slack.com/api',
      bot: 'U0DEMOBOT00',
      rooms: purposes.map((purpose) => ({
        purpose,
        id: `C0DEMO${purpose.toUpperCase().slice(0, 4)}`,
        alias: `#thopus-webshop-slack-${purpose}`,
      })),
      invited: ['U0DEMOADA01', 'U0DEMOBOB02'],
      refused: [{ id: 'U0DEMOGHO03', code: 'user_not_found', rooms: ['C0DEMOSPEC'] }],
      conditions: [
        {
          type: 'Ready',
          status: 'True',
          reason: 'Ready',
          message: 'The 6 rooms are ready on https://slack.com/api, with no Space; 2 people invited',
          lastTransitionTime: created,
        },
        {
          type: 'Invited',
          status: 'False',
          reason: 'InviteRefused',
          message: 'The host refused the invite for U0DEMOGHO03',
          lastTransitionTime: created,
        },
      ],
    },
  }
}

export function demoHealth(now: number): FactoryHealth {
  const at = (minutesAgo: number) => new Date(now - minutesAgo * MIN).toISOString()
  const pod = (
    namespace: string,
    name: string,
    cpuMilli: number,
    memoryMiB: number,
    extra: Partial<PodHealth> = {},
  ) => ({
    name,
    namespace,
    phase: 'Running',
    ready: true,
    restarts: 0,
    restartedRecently: false,
    startedAt: at(600),
    cpuMilli,
    memoryBytes: memoryMiB * 2 ** 20,
    ...extra,
  })
  return {
    generatedAt: at(0.1),
    state: 'degraded',
    metrics: true,
    nodes: [
      {
        name: DEMO_NODE,
        ready: true,
        pressure: [],
        cpuAllocatableMilli: DEMO_CPU_MILLI,
        memoryAllocatableBytes: DEMO_MEMORY_BYTES,
        cpuMilli: 3200,
        memoryBytes: 7.4 * 2 ** 30,
      },
    ],
    components: [
      {
        key: 'operator',
        name: 'Operator',
        role: 'Scaffolds Units and runs Tasks',
        namespace: 'thopus-system',
        optional: false,
        state: 'ok',
        pods: [
          pod('thopus-system', 'thopus-controller-manager-7d9c', 6, 41, {
            restarts: 2,
            lastRestart: { at: at(190), reason: 'Error', exitCode: 1 },
          }),
        ],
      },
      {
        key: 'gitea',
        name: 'Gitea',
        role: 'Git host: templates and Unit repositories',
        namespace: 'gitea',
        optional: false,
        state: 'ok',
        pods: [pod('gitea', 'gitea-7d49bb798b-6zzz2', 14, 128)],
      },
      {
        key: 'runner',
        name: 'CI runner',
        role: 'Runs make check on pull requests',
        namespace: 'gitea',
        optional: false,
        state: 'degraded',
        pods: [
          pod('gitea', 'gitea-runner-df6cb6cc-lswhf', 1810, 3900, {
            restarts: 1,
            restartedRecently: true,
            lastRestart: { at: at(4), reason: 'OOMKilled', exitCode: 137 },
          }),
        ],
      },
      {
        key: 'runner-android',
        name: 'Release runner',
        role: 'Builds signed APKs',
        namespace: 'gitea',
        optional: true,
        state: 'absent',
        pods: [],
      },
      {
        key: 'agent-sandbox',
        name: 'Agent Sandbox',
        role: 'Runs the agents’ sandboxes',
        namespace: 'agent-sandbox-system',
        optional: false,
        state: 'ok',
        pods: [pod('agent-sandbox-system', 'agent-sandbox-controller-5d58', 2, 14)],
      },
      {
        key: 'ui',
        name: 'UI',
        role: 'This page',
        namespace: 'thopus-ui',
        optional: true,
        state: 'ok',
        pods: [pod('thopus-ui', 'thopus-ui-6c9f', 3, 46)],
      },
      {
        key: 'dns',
        name: 'Cluster DNS',
        role: 'Name lookups inside the cluster',
        namespace: 'kube-system',
        optional: false,
        state: 'ok',
        pods: [pod('kube-system', 'coredns-559f-fjgvf', 2, 15), pod('kube-system', 'coredns-559f-smhhj', 2, 14)],
      },
      {
        key: 'metrics-server',
        name: 'metrics-server',
        role: 'CPU and memory figures',
        namespace: 'kube-system',
        optional: true,
        state: 'ok',
        pods: [pod('kube-system', 'metrics-server-64b5', 4, 19)],
      },
    ],
    agents: {
      maxSandboxes: 2,
      sandboxes: [
        { ...pod('webshop', 'api-reference-r2-review-a1', 1200, 2150), task: 'api-reference' },
        { ...pod('webshop', 'orders-api-24-r1-implement', 90, 860), task: 'orders-api-24' },
      ],
    },
    errors: [],
    history: demoHistory(now),
  }
}

/** The demo's one node, and what it can allocate: the scale every sample of its hour carries. */
const DEMO_NODE = 'thopus-control-plane'
const DEMO_CPU_MILLI = 12000
const DEMO_MEMORY_BYTES = 14.7 * 2 ** 30

/**
 * An hour sampled every 15 s: quiet, then CI and an agent sandbox running at
 * once 40 to 30 minutes ago, when the API server stalled, then a CI job beside
 * the two agents at work now, each since its Task says.
 */
function demoHistory(now: number) {
  const samples = []
  for (let i = 240; i >= 0; i--) {
    const minutesAgo = i / 4
    const busy = minutesAgo <= 40 && minutesAgo >= 30
    const [writing, reviewing] = [10, 8].map((since) => minutesAgo <= since)
    const wave = Math.sin(i / 3) * 0.5 + 0.5
    const ci = busy ? 4200 + wave * 2500 : minutesAgo < 9 ? 1810 : 5
    const agent = busy ? 3600 + wave * 1800 : (writing ? 90 : 0) + (reviewing ? 1200 : 0)
    const stall = busy && minutesAgo > 33 && minutesAgo < 35
    const cpuMilli = Math.round(160 + ci + agent)
    const memoryBytes = Math.round(
      (1.9 + (busy ? 6.5 : 0) + (minutesAgo < 9 ? 2.6 : 0) + (writing ? 0.9 : 0) + (reviewing ? 2.1 : 0) + wave * 0.2) *
        2 ** 30,
    )
    samples.push({
      at: new Date(now - minutesAgo * MIN).toISOString(),
      apiMs: stall ? 10_000 : busy ? 300 + Math.round(wave * 2600) : 9 + Math.round(wave * 12),
      ...(stall && i % 2 ? { apiFailed: true } : {}),
      cpuMilli,
      cpuAllocatableMilli: DEMO_CPU_MILLI,
      cpuFullest: { node: DEMO_NODE, share: cpuMilli / DEMO_CPU_MILLI },
      memoryBytes,
      memoryAllocatableBytes: DEMO_MEMORY_BYTES,
      memoryFullest: { node: DEMO_NODE, share: memoryBytes / DEMO_MEMORY_BYTES },
      ciCpuMilli: Math.round(ci),
      agentCpuMilli: Math.round(agent),
    })
  }
  return samples
}
