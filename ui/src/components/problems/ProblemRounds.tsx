// A Problem's rounds as Figma's Timeline events (frame 10, the Problem page): newest
// first, each with a mark for how it ended, what it did, the planner's
// question when it asked one, and what its planner runs used. status.history
// has no time per round, so the events show none.

import type { ReactNode } from 'react'
import type { ProblemRoundView, ProblemView } from '../../model/problem'
import { plural } from '../../model/describe'
import { UsageLine } from '../bits'
import { AgentIcon, AlertIcon, MessageIcon, TerminalIcon } from '../icons'
import { Clipped } from './ProblemDetails'

/** How a round ended, as a mark and a tone: the planner asking is the person's turn. */
function mark(r: ProblemRoundView): { icon: ReactNode; tone: 'agent' | 'waiting' | 'error' | 'ok' } {
  switch (r.ending) {
    case 'PlannerNeedsInput':
      return { icon: <MessageIcon size={14} />, tone: 'waiting' }
    case 'RoundFailed':
      return { icon: <AlertIcon size={14} />, tone: 'error' }
    case 'Applied':
      return { icon: <TerminalIcon size={14} />, tone: 'ok' }
    default:
      return { icon: <AgentIcon size={14} />, tone: 'agent' }
  }
}

export function ProblemRounds({ view }: { view: ProblemView }) {
  if (view.handWritten && !view.rounds.length) return null
  return (
    <section className="panel problem-card-panel problem-rounds-panel" aria-label="Rounds">
      <header className="problem-panel-head">
        <h2 className="problem-panel-title">Rounds</h2>
        <span className="problem-panel-hint">
          {view.rounds.length ? plural(view.rounds.length, 'round') : 'none yet'}
          {view.usage?.cost ? ` · ${view.usage.cost}` : ''}
        </span>
      </header>
      {view.rounds.length ? (
        <Clipped
          className="events"
          items={view.rounds.map((r) => {
            const m = mark(r)
            return (
              <li key={r.round} className={`event event-${m.tone}`}>
                <span className="event-mark" aria-hidden="true">
                  {m.icon}
                </span>
                <div className="event-body">
                  <div className="event-head">
                    <span className="event-title">
                      Round {r.round}
                      {r.outcome ? ` · ${r.outcome}` : ''}
                    </span>
                  </div>
                  {r.summary ? <p className="event-text">{r.summary}</p> : null}
                  {r.question && r.question !== r.summary ? <p className="event-text">{r.question}</p> : null}
                  {r.unanswered?.map((line) => (
                    <p key={line} className="event-note">
                      {line}
                    </p>
                  ))}
                  {r.usage ? (
                    <p className="event-note">
                      <UsageLine usage={r.usage} />
                    </p>
                  ) : null}
                </div>
              </li>
            )
          })}
        />
      ) : (
        <p className="problem-panel-empty">
          {view.round
            ? 'Its status keeps no history of its rounds.'
            : 'No round yet: the first starts by itself, and its planner writes here what it did.'}
        </p>
      )}
    </section>
  )
}
