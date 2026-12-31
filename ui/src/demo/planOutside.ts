// An app whose rounds a person's own AI plans (docs/plans/done/plan-with-your-own-ai.md, #962), at each stage its page
// tells: nobody took the offer, the AI took it, it went silent, its plan waits, and the plan is being made. The demo
// shows the plan that waits; the tests ask for the others.

import type { Agent, Condition, Problem, ProblemProposal, Task, TaskTransition } from '../k8s/types'

const API_VERSION = 'factory.thopus.io/v1beta1'
export const WISH_LISTS = 'wish-lists'
export const MY_AI = 'my-ai'
const TASK = 'wish-lists-plan-1'
/** Where its one-time code was: thopus deleted that long ago. */
const CODE_SECRET = 'ui-demo0my0ai'
/** Who connected it: the demo's person. */
const ADA = 'ada@example.com'

export type DemoPlanStage = 'offered' | 'late' | 'claimed' | 'silent' | 'review' | 'approved'

export interface DemoPlan {
  agent: Agent
  problem: Problem
  task: Task
}

/** What the plan would do: a part and an issue more than a list shows at once would hide nothing a person needs. */
export function wishListsProposal(commit: string, since: string, url: string): ProblemProposal {
  return {
    round: 1,
    task: TASK,
    commit,
    url,
    agent: MY_AI,
    account: 'webshop-my-ai',
    since,
    summary: 'Customers keep wish lists and share them by a link. Friends mark what they give, unseen by the owner.',
    parts: [
      {
        name: 'wish-lists-web',
        change: 'New',
        type: 'static-site',
        builtOn: 'react-vite',
        description: 'The pages where a customer makes a list, shares it, and where a friend marks a gift.',
      },
      {
        name: 'wish-lists-api',
        change: 'New',
        type: 'service',
        builtOn: 'python-fastapi',
        description: 'Keeps the lists and who gives what.',
      },
      {
        name: 'wish-lists-mail',
        change: 'New',
        type: 'worker',
        builtOn: 'python-worker',
        description: 'Tells a customer when something on their list is back in stock.',
      },
    ],
    issues: [
      {
        n: 1,
        unit: 'wish-lists-api',
        title: 'Keep a wish list with its products',
        criteria: [
          'A signed-in customer makes a list with a name and adds a product to it.',
          'A product that is on the list already is not added twice.',
          'A customer sees only their own lists.',
        ],
      },
      {
        n: 2,
        unit: 'wish-lists-api',
        title: 'Share a list by a link',
        criteria: ['The link opens the list without signing in.', 'A new link makes the old one stop working.'],
      },
      {
        n: 3,
        unit: 'wish-lists-web',
        title: 'Show a list and add to it',
        criteria: ['The page shows each product with its price and whether it is in stock.'],
      },
      {
        n: 4,
        unit: 'wish-lists-web',
        title: 'Let a friend mark a gift',
        criteria: [
          'A friend marks a product as theirs to give.',
          'The owner of the list doesn’t see that it is marked.',
        ],
      },
      {
        n: 5,
        unit: 'wish-lists-mail',
        title: 'Mail a customer when a product is back in stock',
        criteria: ['One mail for each product, at most once a day.'],
      },
    ],
    effects: ['Uses the shop’s product catalog, and changes nothing in it.'],
    choices: [
      'A list is shared by a link that nobody can guess, not by inviting people.',
      'Lists are kept for as long as the customer has an account.',
    ],
    questions: [
      {
        kind: 'Question',
        name: 'may-a-friend-stay-unnamed',
        question: 'May a friend mark a gift without saying who they are?',
        recommend: 'We go on with: yes.',
      },
    ],
    context: [
      {
        kind: 'Goal',
        name: 'get-what-you-wish-for',
        core: 'goal',
        standing: 'stated',
        gaps: [{ key: 'measure', text: 'No way to tell when this goal is reached' }],
      },
      {
        kind: 'Customer',
        name: 'customer',
        core: 'actor',
        standing: 'stated',
        links: [
          { to: 'get-what-you-wish-for', as: 'wants' },
          { to: 'share-a-list', as: 'does' },
        ],
      },
      {
        kind: 'Customer',
        name: 'friend',
        core: 'actor',
        standing: 'stated',
        links: [{ to: 'mark-a-gift', as: 'does' }],
      },
      {
        kind: 'Step',
        name: 'share-a-list',
        core: 'action',
        standing: 'stated',
        links: [
          { to: 'wish-list', as: 'changes', effect: 'opens it to who has the link' },
          { to: 'get-what-you-wish-for', as: 'serves' },
          { to: 'wish-lists-api', as: 'performed by' },
          { to: 'mark-a-gift', as: 'leads to' },
        ],
      },
      {
        kind: 'Step',
        name: 'mark-a-gift',
        core: 'action',
        standing: 'assumed',
        links: [
          { to: 'wish-list', as: 'changes', effect: 'marks a product as taken' },
          { to: 'wish-lists-api', as: 'performed by' },
        ],
      },
      {
        kind: 'Record',
        name: 'wish-list',
        core: 'thing',
        standing: 'stated',
        links: [{ to: 'wish-lists-api', as: 'kept by' }],
      },
    ],
  }
}

export function demoPlan(now: number, namespace: string, gitWeb: string, stage: DemoPlanStage = 'review'): DemoPlan {
  const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString()
  const meta = (name: string, at: string) => ({
    name,
    namespace,
    uid: `demo-${name}`,
    resourceVersion: '1',
    creationTimestamp: at,
  })
  const cond = (type: string, status: Condition['status'], reason: string, message: string, at: string): Condition => ({
    type,
    status,
    reason,
    message,
    lastTransitionTime: at,
  })
  const step = (minutes: number, phase: TaskTransition['phase'], reason: string, message: string): TaskTransition => ({
    at: ago(minutes),
    phase,
    round: 1,
    reason,
    message,
  })
  const commit = '4be19f27a05d3c8e6b1f0a9d2c7e4b5a8f3d6c10'
  const account = 'webshop-my-ai'
  const repository = `${gitWeb}/webshop/problem-${WISH_LISTS}`

  const offered = `Offered to Agent ${MY_AI} (account ${account}) on issue #1; waiting for its claim`
  const claimed = `Agent ${MY_AI} (account ${account}) runs round 1 outside the cluster, claimed on issue #1`
  const waits =
    `The plan of round 1 of Problem ${WISH_LISTS} waits for a person, as an agent outside the cluster wrote it: read what ` +
    `it would do in the Problem's status.proposal, then approve commit ${commit.slice(0, 7)}, or ask for changes for ` +
    'another try; nothing is made before'
  const offer = (minutes: number) => step(minutes, 'Implementing', 'WaitingForAgent', offered)
  const claim = (minutes: number) => step(minutes, 'Implementing', 'RunningOutside', claimed)
  const history: Record<DemoPlanStage, TaskTransition[]> = {
    offered: [offer(20)],
    late: [offer(75)],
    claimed: [offer(75), claim(10)],
    silent: [offer(200), claim(180), offer(15)],
    review: [offer(120), claim(100), step(12, 'AwaitingApproval', 'WaitingForApproval', waits)],
    approved: [offer(120), claim(100), step(12, 'AwaitingApproval', 'WaitingForApproval', waits)],
  }
  const last = history[stage].at(-1)!
  const planned = stage === 'review' || stage === 'approved'
  const late = stage === 'late'
  const task: Task = {
    apiVersion: API_VERSION,
    kind: 'Task',
    metadata: {
      ...meta(TASK, ago(200)),
      labels: { 'factory.thopus.io/problem': WISH_LISTS, 'factory.thopus.io/problem-round': '1' },
    },
    spec: { kind: 'Plan', problemRef: { name: WISH_LISTS }, agentRef: { name: MY_AI }, issue: 1 },
    status: {
      phase: stage === 'approved' ? 'Merged' : planned ? 'AwaitingApproval' : 'Implementing',
      round: 1,
      phaseChangedAt: last.at,
      issueTitle: 'Plan round 1',
      issueURL: `${repository}/issues/1`,
      ...(planned
        ? {
            commit,
            runs: [{ round: 1, role: 'plan', agent: MY_AI, harness: 'external', endedAt: ago(12) }],
            approval: {
              require: 'Person',
              commit,
              reason: 'an agent outside the cluster wrote the plan',
              ...(stage === 'approved' ? { approvedBy: ADA } : {}),
            },
          }
        : {}),
      conditions: [
        ...(stage === 'approved'
          ? [cond('Progressing', 'False', 'Merged', 'The plan is accepted', ago(1))]
          : [cond('Progressing', 'True', last.reason!, last.message!, last.at)]),
        ...(late
          ? [
              cond(
                'NeedsYou',
                'True',
                'WaitingForAgent',
                `Nobody has claimed the offer to Agent ${MY_AI} (account ${account}) on issue #1 for 1h0m0s: start the agent with thopus, or let another agent plan`,
                ago(15),
              ),
            ]
          : []),
        ...(stage === 'review' ? [cond('NeedsYou', 'True', 'WaitingForApproval', waits, last.at)] : []),
      ],
      history: history[stage],
    },
  }
  const proposal = wishListsProposal(commit, ago(12), `${repository}/src/commit/${commit}/plan`)
  const problem: Problem = {
    apiVersion: API_VERSION,
    kind: 'Problem',
    metadata: meta(WISH_LISTS, ago(205)),
    spec: {
      idea: 'Customers keep a wish list, and share it with friends who want to give them something.',
      agents: {
        planner: { name: MY_AI },
        implementer: { name: 'claude-implementer' },
        reviewer: { name: 'claude-reviewer' },
      },
    },
    status: {
      phase: stage === 'approved' ? 'Applying' : 'Planning',
      round: 1,
      repositoryURL: repository,
      ...(planned ? { runsWithoutCost: 1 } : {}),
      ...(planned
        ? { proposal: { ...proposal, ...(stage === 'approved' ? { mergedAs: 'b0a1'.repeat(10) } : {}) } }
        : {}),
      conditions: [cond('NeedsInput', 'False', 'Resolved', 'The Problem has what it needs', ago(204))],
    },
  }
  const agent: Agent = {
    apiVersion: API_VERSION,
    kind: 'Agent',
    metadata: meta(MY_AI, ago(3 * 1440)),
    spec: {
      harness: 'external',
      external: {
        account,
        delegateOf: ADA,
        roles: ['planner'],
        leaseMinutes: 60,
        graceMinutes: 5,
        codeSecretRef: { name: CODE_SECRET },
      },
    },
    status: {
      external: {
        account,
        accountMade: true,
        codeSecret: CODE_SECRET,
        connectedAt: ago(3 * 1440 - 10),
        lastSignAt: stage === 'claimed' ? ago(3) : stage === 'silent' ? ago(85) : ago(planned ? 12 : 1440),
      },
      conditions: [cond('Connected', 'True', 'Connected', 'The account signed in', ago(3 * 1440 - 10))],
    },
  }
  return { agent, problem, task }
}
