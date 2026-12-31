// A round planned by a person's own AI, on its app's page (docs/plans/done/plan-with-your-own-ai.md, #962): how far the
// offer is and how to start that AI, and the plan that waits, all of what it would do, with Approve plan and Ask for
// changes. Nothing has judged the plan but thopus's rules, so a person approves exactly what stands here: a plan that
// changed while it was read is shown anew, and takes another look before it can be approved.
//
// The words of a proposal are a stranger's. They are drawn as text, never as markup, and the one link goes to the
// plan's text on the Git host, by an address that the operator made.

import { useContext, useId, useState, type ReactNode } from 'react'
import type { ProblemWriter } from '../../k8s/problems'
import type { SettingsWriter } from '../../k8s/settings'
import { shortName, signInState } from '../../k8s/session'
import type { TaskWord, TaskWriter } from '../../k8s/tasks'
import type { Agent, Problem, ProblemProposal, Project, Unit } from '../../k8s/types'
import { ApiError } from '../../k8s/watch'
import { SessionContext } from '../../lib/hooks'
import { describeUnitType, plural, type PhaseInfo } from '../../model/describe'
import { START_WORDS } from '../../model/connect'
import { buildingWaits, proposalSize, proposedApp, shownProposal, type OutsidePlan } from '../../model/planOutside'
import { whoseAI } from '../../model/planners'
import { httpUrl } from '../../model/requests'
import { When } from '../bits'
import { CheckIcon, ExternalLinkIcon, MessageIcon } from '../icons'
import { accountHref, settingsHref } from '../objects/links'
import { Button } from '../ui/kit'
import { CantAct, WhoMay } from '../WhoActs'
import { ChangePlanner } from './ChangePlanner'
import { ContextTab } from './ContextTab'
import { writeError, type WriteError } from './errors'
import { Clipped } from './ProblemDetails'
import { FormError } from './PromptForm'
import '../decisions.css'
import './planOutside.css'

/** What a person says to their AI, which its connection knows. */

/** Why an account gets no access (outside_run.go), and what to do about it. */
const REFUSALS: Record<string, string> = {
  AccountIsOperators: 'thopus itself uses its account on the Git host: give it one of its own.',
  AccountInUse: 'Another agent uses its account on the Git host: give it one of its own.',
  AccountAlreadyWrites:
    'Its account can already change this app’s repository, and thopus didn’t let it: take that access away on the Git host.',
  AccountAdministers: 'Its account is an administrator on the Git host: give it one that isn’t.',
  AccountNotFound: 'The Git host has no account of that name.',
  CINotOff:
    'The Git host didn’t turn workflows (CI) off in this app’s planning repository, which needs none: turn them off there, or let thopus administer it.',
}

export interface PlanOutsideProps {
  problem: Problem
  plan: OutsidePlan
  /** The project's agents. */
  agents: Agent[]
  /** The app's own parts. */
  units: Unit[]
  project: Project | undefined
  writer: ProblemWriter
  taskWriter: TaskWriter
  settings: SettingsWriter
}

const lower = (s: string) => s.replace(/^(Your|An) /, (w) => w.toLowerCase())

function useWhose(agents: Agent[], plan: OutsidePlan): { who: string; mine: boolean; agent?: Agent } {
  const me = useContext(SessionContext)?.user?.name
  const agent = agents.find((a) => a.metadata.name === plan.agent)
  return { who: whoseAI(agent, me), mine: Boolean(me) && agent?.spec.external?.delegateOf === me, agent }
}

/** The badge beside the app's name while its round is planned outside; undefined where its phase says it. */
export function usePlanPhase(plan: OutsidePlan | undefined, agents: Agent[]): PhaseInfo | undefined {
  const me = useContext(SessionContext)?.user?.name
  if (!plan) return undefined
  const who = lower(
    whoseAI(
      agents.find((a) => a.metadata.name === plan.agent),
      me,
    ),
  )
  const waiting = (label: string): PhaseInfo => ({ label, tone: 'waiting', explanation: '' })
  const works = (label: string): PhaseInfo => ({ label, tone: 'progress', explanation: '' })
  switch (plan.stage) {
    case 'review':
    case 'moved':
      return waiting('Plan waits for you')
    case 'offered':
    case 'silent':
    case 'invited':
      return waiting(`Waiting for ${who}`)
    case 'refused':
    case 'nobody':
      return waiting('Nobody can plan it')
    case 'claimed':
      return works(`Taken by ${who}`)
    case 'checking':
      return works('Checking the plan')
    default:
      return undefined
  }
}

export function PlanOutside(props: PlanOutsideProps) {
  // Another round is another plan, which nobody has read here.
  return <Planned key={props.plan.task?.metadata.name ?? ''} {...props} />
}

/**
 * Remembers what was read for as long as the page is open: thopus says that a new plan came before it says what is in
 * it, so between two plans there is none to show.
 */
function Planned(props: PlanOutsideProps) {
  const { plan } = props
  const content = plan.proposal && contentOf(plan.proposal)
  const [seen, setSeen] = useState(content)
  if (seen === undefined && content !== undefined) setSeen(content)
  if (!plan.proposal || content === undefined) return <Offered {...props} />
  return (
    <Proposed
      {...props}
      proposal={plan.proposal}
      content={content}
      anew={seen !== undefined && seen !== content && plan.stage !== 'approved'}
      onRead={() => setSeen(content)}
    />
  )
}

/** Before a plan is there: what thopus saw last, and what a person can do. */
function Offered({ problem, plan, agents, project, writer, settings }: PlanOutsideProps) {
  const { who, mine, agent } = useWhose(agents, plan)
  const by = agent?.spec.external?.delegateOf
  const id = useId()
  const [how, setHow] = useState(false)
  const it = lower(who)
  const start = mine ? 'Start it where you connected it' : 'Only who connected it can start it'
  const said: Record<string, { lead: ReactNode; more: ReactNode; stuck?: boolean }> = {
    preparing: {
      lead: `thopus gets this round ready for ${it}.`,
      more: 'It writes down what is asked, and gives the AI access to it.',
    },
    invited: {
      lead: `${who} can’t see this plan yet.`,
      more: 'Its account was invited on the Git host, and hasn’t accepted. Sign in there as that account and accept.',
      stuck: true,
    },
    refused: {
      lead: `${who} can’t have this plan.`,
      more: `${REFUSALS[plan.refused ?? ''] ?? 'thopus refuses its account on the Git host.'} thopus looks again by itself.`,
      stuck: true,
    },
    nobody: {
      lead: plan.stopped ? `${who} was stopped, so nobody plans this.` : `${who} can’t plan this, as it is set up now.`,
      more: 'Nothing is lost.',
      stuck: true,
    },
    offered: {
      lead: `${who} hasn’t taken this plan yet.`,
      more: (
        <>
          Offered <When at={plan.since} />. thopus can’t start it. {start}
          {mine ? <>, such as Claude Code on your machine, and say “{START_WORDS}”</> : null}. Nothing is lost while it
          waits.
        </>
      ),
      stuck: true,
    },
    silent: {
      lead: (
        <>
          No sign of {it} since <When at={plan.lastSign} />. The plan is offered again.
        </>
      ),
      more: `${start}. You can also let another agent plan.`,
      stuck: true,
    },
    claimed: {
      lead: (
        <>
          {who} took it <When at={plan.since} />; last sign <When at={plan.lastSign} />.
        </>
      ),
      more: 'It plans outside thopus, so this page can’t show it at work. Its plan comes here, and nothing is made until you approve it.',
    },
    checking: {
      lead: `${who} handed in its plan.`,
      more: 'thopus checks it against its rules. Then it stands here for you to approve.',
    },
  }
  const { lead, more, stuck } = said[plan.stage] ?? said.preparing
  const startable = plan.stage === 'offered' || plan.stage === 'silent'
  return (
    <section
      className={stuck ? 'problem-callout plan-callout' : 'panel problem-card-panel plan-callout'}
      aria-label="The plan"
    >
      <p className="problem-callout-question">{lead}</p>
      {plan.asked && startable ? (
        <p className="plan-text">It plans again with the changes that were asked for.</p>
      ) : null}
      <p className="plan-text">{more}</p>
      {startable ? (
        <>
          <div className="decisions-actions">
            <Button size="s" aria-expanded={how} aria-controls={`${id}-how`} onClick={() => setHow(!how)}>
              How to start it
            </Button>
          </div>
          <div id={`${id}-how`} hidden={!how}>
            <ol className="plan-steps">
              <li>
                {mine
                  ? 'Open your AI where you connected it to thopus, such as Claude Code on your machine.'
                  : `${by ? `Ask ${shortName(by)} to open it` : 'Open it'} where it was connected to thopus.`}
              </li>
              <li>Say “{START_WORDS}”. It asks thopus for the plan and takes it.</li>
              <li>This page then says that it took it. The plan comes here when it is done.</li>
            </ol>
            {mine ? (
              <p className="field-hint">
                Not connected any more? <a href={accountHref('agents')}>See the AIs that act for you</a>
              </p>
            ) : null}
          </div>
        </>
      ) : null}
      <ChangePlanner {...{ problem, agents, project, writer, settings }} to="let another agent plan" under>
        Let another agent plan
      </ChangePlanner>
    </section>
  )
}

/** What of a proposal a person judges: all that would have to be looked at again when it differs. */
function contentOf(p: ProblemProposal): string {
  const { commit, summary, removes, parts, issues, effects, choices, questions, context, leftOut } = p
  return JSON.stringify([commit, summary, removes, parts, issues, effects, choices, questions, context, leftOut])
}

/** The plan that waits, or that is being made. */
function Proposed(
  props: PlanOutsideProps & {
    proposal: ProblemProposal
    /** What of it a person judges. */
    content: string
    /** It is another plan than the one that was read here. */
    anew: boolean
    onRead: () => void
  },
) {
  const { content, anew, onRead } = props
  const { problem, plan, proposal, agents, units, project, writer, settings, taskWriter } = props
  const { who } = useWhose(agents, plan)
  const p = shownProposal(proposal)
  const text = httpUrl(proposal.url)
  const approved = plan.stage === 'approved'
  return (
    <>
      <section
        className={approved ? 'panel problem-card-panel plan-callout' : 'problem-callout plan-callout'}
        aria-label="The plan"
      >
        {approved ? null : <span className="problem-callout-over">Needs you</span>}
        <p className="problem-callout-question">
          {approved
            ? `${plan.approvedBy ? `${shortName(plan.approvedBy)} approved this plan.` : 'This plan is approved.'} thopus makes it now.`
            : plan.stage === 'moved'
              ? 'This plan can’t be made any more.'
              : `${who} made a plan. Nothing is made until you approve it.`}
        </p>
        <p className="plan-text">
          {approved
            ? 'Below stands what it makes.'
            : plan.stage === 'moved'
              ? `${who} changed it after thopus had checked it. Ask for changes, and say what you want: the next plan is checked and shown here.`
              : 'It keeps every rule of thopus. No other agent has judged whether it is a good plan: that is up to you.'}
        </p>
        {approved ? null : anew ? (
          <div className="plan-anew" role="status">
            <p>
              <strong>The plan changed while this page was open.</strong> Below stands the new one. Read it before you
              approve it.
            </p>
            <Button size="s" variant="secondary" onClick={onRead}>
              I read the new plan
            </Button>
          </div>
        ) : (
          <Decide key={content} problem={problem} plan={plan} commit={proposal.commit} writer={taskWriter} />
        )}
        {text ? (
          <p>
            <a href={text} target="_blank" rel="noreferrer">
              All of its text, on the Git host <ExternalLinkIcon size={12} />
            </a>
          </p>
        ) : null}
        {approved ? null : (
          <ChangePlanner {...{ problem, agents, project, writer, settings }} to="let another agent plan" under>
            Let another agent plan
          </ChangePlanner>
        )}
      </section>
      <Contents {...{ p, problem, units, approved }} />
      <AfterIt {...{ problem, proposal, agents, approved }} moved={plan.stage === 'moved'} />
    </>
  )
}

/** Approve plan and Ask for changes, about the commit that the page shows, for a person signed in. */
function Decide({
  problem,
  plan,
  commit,
  writer,
}: {
  problem: Problem
  plan: OutsidePlan
  commit: string
  writer: TaskWriter
}) {
  const id = useId()
  const session = useContext(SessionContext)
  const state = signInState(session)
  const [asking, setAsking] = useState(plan.stage === 'moved')
  const [changes, setChanges] = useState('')
  const [sending, setSending] = useState<'approve' | 'changes'>()
  const [said, setSaid] = useState<'approve' | 'changes'>()
  const [error, setError] = useState<WriteError>()
  const moved = plan.stage === 'moved'

  async function say(word: TaskWord) {
    const what = 'approve' in word ? 'approve' : 'changes'
    setSending(what)
    setError(undefined)
    try {
      await writer.say(problem.metadata.namespace ?? '', plan.task?.metadata.name ?? '', commit, word)
      setSaid(what)
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === 409
          ? {
              message: 'The plan changed since this page showed it, so nothing was saved. Read it again.',
              signIn: false,
            }
          : writeError(err),
      )
    } finally {
      setSending(undefined)
    }
  }

  if (state === 'out') return <CantAct can="signIn" what="approve this plan or ask for changes" />
  if (state !== 'in' || !session?.actions)
    return (
      <p className="field-hint">
        Only a person signed in approves a plan or asks for changes. <WhoMay />
      </p>
    )
  if (said)
    return (
      <p className="form-done" role="status">
        {said === 'approve'
          ? 'You approved this plan. thopus makes it in a moment.'
          : 'You asked for changes. The AI gets your words with the next offer.'}
      </p>
    )
  return (
    <>
      {asking ? (
        <form
          className="decisions-changes"
          aria-label="Ask for changes to this plan"
          onSubmit={(e) => {
            e.preventDefault()
            if (changes.trim()) void say({ changes })
          }}
        >
          <label className="decisions-changes-label" htmlFor={`${id}-changes`}>
            What should change?
          </label>
          <textarea
            id={`${id}-changes`}
            className="input"
            value={changes}
            maxLength={4000}
            placeholder="The changes, in plain words…"
            onChange={(e) => setChanges(e.target.value)}
            disabled={!!sending}
          />
          <div className="decisions-actions">
            <Button type="submit" size="s" loading={sending === 'changes'} disabled={!changes.trim()}>
              Send the changes
            </Button>
            {moved ? null : (
              <Button variant="secondary" size="s" onClick={() => setAsking(false)} disabled={!!sending}>
                Cancel
              </Button>
            )}
          </div>
        </form>
      ) : (
        <div className="decisions-actions">
          <Button
            size="s"
            icon={<CheckIcon size={14} />}
            loading={sending === 'approve'}
            onClick={() => void say({ approve: true })}
          >
            Approve plan
          </Button>
          <Button
            size="s"
            variant="secondary"
            icon={<MessageIcon size={14} />}
            onClick={() => setAsking(true)}
            disabled={!!sending}
          >
            Ask for changes
          </Button>
        </div>
      )}
      <p className="field-hint">Decide this yourself: an AI that uses your browser counts as you.</p>
      {error ? <FormError error={error} /> : null}
    </>
  )
}

function Section({ title, note, children }: { title: string; note?: ReactNode; children: ReactNode }) {
  const id = useId()
  return (
    <section className="plan-section" aria-labelledby={id}>
      <h3 id={id} className="plan-section-title">
        {title}
      </h3>
      {children}
      {note}
    </section>
  )
}

/** What a proposal had no room for, so that nobody approves it without knowing. */
function LeftOut({ n, one, many }: { n?: number; one: string; many?: string }) {
  if (!n) return null
  return (
    <p className="plan-left-out">
      And {plural(n, one, many)} more that this page has no room for. All of the plan’s text has{' '}
      {n === 1 ? 'it' : 'them'}.
    </p>
  )
}

/** All that the plan would do, in the order in which it matters. */
function Contents({
  p,
  problem,
  units,
  approved,
}: {
  p: ProblemProposal
  problem: Problem
  units: Unit[]
  approved: boolean
}) {
  const context = p.context ?? []
  return (
    <section className="panel problem-card-panel plan-contents" aria-label="What it would make">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">{approved ? 'What it makes' : 'What it would make'}</h2>
        <span className="problem-panel-hint">{proposalSize(p)}</span>
      </header>
      {p.summary ? <p className="plan-words">{p.summary}</p> : null}
      {p.removes?.length ? (
        <Section title="It takes away">
          <ul className="plan-list plan-removes">
            {p.removes.map((r) => (
              <li key={r.unit}>
                <strong className="mono">{r.unit}</strong> goes into <strong className="mono">{r.into}</strong>, and is
                deleted.
                {r.why ? <p className="plan-words">{r.why}</p> : null}
              </li>
            ))}
          </ul>
        </Section>
      ) : null}
      {p.parts?.length || p.leftOut?.parts ? (
        <Section title="Parts" note={<LeftOut n={p.leftOut?.parts} one="part" />}>
          <Clipped
            shown={8}
            className="plan-list plan-parts"
            items={(p.parts ?? []).map((part) => (
              <li key={part.name}>
                <span className="mono plan-part-name">{part.name}</span>
                <span className="plan-part-kind">
                  {part.change === 'Changed' ? 'Changed · ' : ''}
                  {describeUnitType(part.type)}
                  {part.builtOn ? `, ${part.builtOn}` : ''}
                </span>
                {part.description ? <p className="plan-words">{part.description}</p> : null}
                {part.differs?.length ? (
                  <ul className="plan-differs">
                    {part.differs.map((d, i) => (
                      <li key={i}>{d}</li>
                    ))}
                  </ul>
                ) : null}
              </li>
            ))}
          />
        </Section>
      ) : null}
      {p.issues?.length || p.leftOut?.issues ? (
        <Section title="First issues" note={<LeftOut n={p.leftOut?.issues} one="issue" />}>
          <Clipped
            shown={8}
            className="plan-list plan-issues"
            items={(p.issues ?? []).map((issue) => (
              <li key={issue.n}>
                <span className="mono plan-part-name">{issue.unit}</span>
                <span className="plan-issue-title">{issue.title}</span>
                {issue.criteria?.length ? (
                  <details className="plan-criteria">
                    <summary>
                      {plural(issue.criteria.length, 'criterion', 'criteria')}
                      <span className="visually-hidden"> of {issue.title}</span>
                    </summary>
                    <ul>
                      {issue.criteria.map((c, i) => (
                        <li key={i}>{c}</li>
                      ))}
                    </ul>
                  </details>
                ) : (
                  <span className="plan-criteria muted">no criteria</span>
                )}
              </li>
            ))}
          />
        </Section>
      ) : null}
      {p.effects?.length ? (
        <Section title="It also does">
          <ul className="plan-list plan-plain">
            {p.effects.map((e, i) => (
              <li key={i} className="plan-words">
                {e}
              </li>
            ))}
          </ul>
        </Section>
      ) : null}
      {p.choices?.length || p.leftOut?.choices ? (
        <Section title="It chose, and nobody checked" note={<LeftOut n={p.leftOut?.choices} one="choice" />}>
          <ul className="plan-list plan-plain">
            {(p.choices ?? []).map((c, i) => (
              <li key={i} className="plan-words">
                {c}
              </li>
            ))}
          </ul>
        </Section>
      ) : null}
      {p.questions?.length || p.leftOut?.questions ? (
        <Section title="It asks" note={<LeftOut n={p.leftOut?.questions} one="question" />}>
          <ul className="plan-list plan-plain">
            {(p.questions ?? []).map((q) => (
              <li key={`${q.kind}|${q.name}`} className="plan-words">
                {q.question}
                {q.recommend || q.why ? (
                  <span className="plan-aside"> {[q.recommend, q.why].filter(Boolean).join(' ')}</span>
                ) : null}
              </li>
            ))}
          </ul>
        </Section>
      ) : null}
      {context.length || p.leftOut?.context ? (
        <Section title="What it would know" note={<LeftOut n={p.leftOut?.context} one="thing" />}>
          <Knows {...{ p, problem, units }} />
        </Section>
      ) : null}
    </section>
  )
}

/** The plan's context, drawn as the app's own is: nothing of it can be changed here. */
function Knows({ p, problem, units }: { p: ProblemProposal; problem: Problem; units: Unit[] }) {
  const id = useId()
  const [open, setOpen] = useState(false)
  const [node, setNode] = useState<string>()
  const after = proposedApp(problem, units, p)
  const count = p.context?.length ?? 0
  return (
    <>
      <p className="plan-knows">
        {plural(count, 'thing')} about your idea, and how {count === 1 ? 'it hangs' : 'they hang'} together.{' '}
        <Button size="s" variant="secondary" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
          {open ? 'Close the explorer' : 'See them in the explorer'}
        </Button>
      </p>
      <div id={id} hidden={!open} className="plan-explorer">
        {open ? (
          <ContextTab
            problem={after.problem}
            units={after.units}
            selected={node}
            onSelect={setNode}
            unitHref={() => undefined}
          />
        ) : null}
      </div>
    </>
  )
}

function AfterIt({
  problem,
  proposal,
  agents,
  approved,
  moved,
}: {
  problem: Problem
  proposal: ProblemProposal
  agents: Agent[]
  approved: boolean
  moved: boolean
}) {
  const waits = buildingWaits(problem, proposal, agents)
  if (moved) return null
  const where = { keys: 'Model keys', agents: 'Agents', setup: 'Set up' } as const
  return (
    <section className="panel problem-card-panel" aria-label="After you approve">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">{approved ? 'What comes next' : 'After you approve'}</h2>
      </header>
      <p className="plan-text">
        The parts, their repositories and the first issues appear.{' '}
        {waits ? (
          <>
            <strong>Building waits:</strong> {waits.text} <a href={settingsHref(waits.tab)}>Open {where[waits.tab]}</a>
          </>
        ) : (
          'Then its crews start to build.'
        )}
      </p>
    </section>
  )
}

/** Who plans the app, when that is an AI outside: whose it is, and what thopus can't know of it. */
export function PlannedBy({ agent }: { agent: Agent }) {
  const me = useContext(SessionContext)?.user?.name
  const { account, delegateOf } = agent.spec.external ?? {}
  return (
    <section className="panel problem-card-panel" aria-label="Planned by">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">Planned by</h2>
      </header>
      <p className="plan-text">
        <strong>{whoseAI(agent, me)}</strong>, <span className="mono">{account ?? agent.metadata.name}</span>
      </p>
      <p className="plan-aside">
        Runs outside thopus{delegateOf ? `, for ${shortName(delegateOf)}` : ''}. Cost and tokens are not reported, and a
        daily budget doesn’t hold it.
      </p>
    </section>
  )
}
