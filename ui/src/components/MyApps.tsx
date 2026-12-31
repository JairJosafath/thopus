// The idea owner's home, My apps (docs/plans/done/ui-v2-roles.md, step 4, #570;
// Figma page "UX v2 · Intent first", section 07, frame My apps): a card per
// app with its status sentence (what it does now, what that means and what
// comes next, from model/story.ts), the decision that waits on its owner first
// (model/decisions.ts) and one cost line. One primary action: New idea, which
// opens the Describe an app form. Every card opens the app's page.

import { useMemo } from 'react'
import type { Trouble } from '../k8s/sources'
import type { Problem, Task, Unit } from '../k8s/types'
import type { Decision } from '../model/decisions'
import { sortProblems } from '../model/problem'
import { appStory, type AppStory } from '../model/story'
import { capitalized, KIND_WORDS, WORDS } from '../model/words'
import { PlusIcon } from './icons'
import { PanelState } from './PanelState'
import { Badge, Button } from './ui/kit'
import './apps.css'

const APP = KIND_WORDS.Problem

/** The words My apps uses. */
const MY_APPS = {
  newIdea: 'New idea',
  caption: 'Each of your ideas as an app: what it does now, what that means, and what comes next.',
}

export function MyApps({
  problems,
  decisions,
  units,
  tasks,
  canCreate,
  onNewIdea,
  pageHref,
  loaded = true,
  troubles,
}: {
  problems: Problem[]
  /** Every decision of the project (decisions.ts): each card names its app's first. */
  decisions: Decision[]
  units: Unit[]
  tasks: Task[]
  /** False when the project can't take a new app yet. */
  canCreate: boolean
  /** Opens the Describe an app form. */
  onNewIdea?: () => void
  /** Each app's page. */
  pageHref: (name: string) => string
  loaded?: boolean
  troubles?: Trouble[]
}) {
  const stories = useMemo(() => {
    const all = sortProblems(problems).map((p) => ({ problem: p, story: appStory(p, { decisions, units, tasks }) }))
    // What waits on the owner first; otherwise as the apps sort everywhere else.
    return [...all.filter((a) => a.story.yours), ...all.filter((a) => !a.story.yours)]
  }, [problems, decisions, units, tasks])
  const waiting = stories.filter((s) => s.story.yours).length
  return (
    <section className="shell-page my-apps" aria-labelledby="my-apps-title">
      <header className="area-head">
        <div>
          <h1 className="area-title" id="my-apps-title">
            {WORDS.myApps}
          </h1>
          <p className="area-caption">
            {MY_APPS.caption}
            {waiting ? ` ${waiting} ${waiting === 1 ? 'waits' : 'wait'} on you.` : ''}
          </p>
        </div>
        {canCreate ? (
          <Button variant="primary" icon={<PlusIcon size={16} />} onClick={onNewIdea} disabled={!onNewIdea}>
            {MY_APPS.newIdea}
          </Button>
        ) : null}
      </header>
      <PanelState loaded={loaded} troubles={troubles} loading={`Loading your ${APP.many}…`}>
        {stories.length ? (
          <ul className="apps-grid">
            {stories.map(({ problem, story }) => (
              <AppCard
                key={problem.metadata.uid ?? problem.metadata.name}
                story={story}
                href={pageHref(problem.metadata.name)}
              />
            ))}
          </ul>
        ) : (
          <div className="panel apps-empty">
            <h2 className="panel-title small-title">No {APP.many} yet</h2>
            <p className="panel-text">
              Describe an idea in plain words: what it is for, and who uses it. A planner agent turns it into an{' '}
              {APP.one}, part by part, and tells you here what it does and what it needs from you.
            </p>
          </div>
        )}
      </PanelState>
    </section>
  )
}

/** The word a card's badge says: whose turn it is. */
function badgeOf(story: AppStory): { tone: AppStory['tone']; label: string } {
  if (story.removing) return { tone: 'progress', label: 'Being removed' }
  if (story.paused) return { tone: 'waiting', label: 'Paused' }
  if (story.setupFault) return { tone: 'waiting', label: 'Needs a setup fix' }
  if (story.yours) return { tone: story.tone === 'error' ? 'error' : 'waiting', label: 'Waits on you' }
  if (story.tone === 'progress') return { tone: 'progress', label: 'Working' }
  if (story.tone === 'unknown') return { tone: 'unknown', label: 'Not reported yet' }
  return { tone: 'ok', label: story.steerable ? 'On its way' : 'Hand-written' }
}

/**
 * An app in a few lines: its name and whose turn it is, what it does now and
 * what that means, what comes next, and what it cost so far. The whole card
 * is a link to its page.
 */
function AppCard({ story, href }: { story: AppStory; href: string }) {
  const badge = badgeOf(story)
  return (
    <li className={`app-card tone-${story.tone}`}>
      {/* The card's text names the link (WCAG 2.5.3): it starts "App <name>". */}
      <a className="panel app-card-link" href={href}>
        <span className="app-card-head">
          <span className="visually-hidden">{capitalized(APP.one)} </span>
          <span className="app-card-name">{story.title}</span>
          <Badge tone={badge.tone}>{badge.label}</Badge>
        </span>
        <span className="app-card-now">
          <strong>{story.now}</strong> {story.means}
        </span>
        <span className={story.yours ? 'app-card-next app-card-next-yours' : 'app-card-next'}>
          <span className="app-card-label">Next</span> {story.next}
        </span>
        <span className="app-card-cost">{story.cost}</span>
      </a>
    </li>
  )
}
