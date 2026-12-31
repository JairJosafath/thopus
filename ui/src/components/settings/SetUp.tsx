// Set up: what is missing before a first real app, and what can wait
// (model/setup.ts works it out). SetupLine says the same on each home.

import { hrefFor } from '../../lib/hooks'
import { setupTitle, type SetupGo, type SetupReport } from '../../model/setup'
import { SignInButton } from '../Account'
import { CheckIcon } from '../icons'
import { Badge, Button, ButtonLink } from '../ui/kit'
import { SettingsCard } from './layout'

export function SetUp({
  report,
  trouble,
  onNewIdea,
  onNoLimit,
}: {
  /** Unset while what it is worked out from is still read. */
  report?: SetupReport
  /** What it is worked out from could not be read. */
  trouble?: boolean
  onNewIdea: () => void
  /** The person wants no daily budget for this project. */
  onNoLimit: (project: string) => void
}) {
  if (!report)
    return (
      <SettingsCard title="Set up">
        <p className="panel-text" role="status">
          {trouble
            ? 'thopus could not read everything it needs to say what is missing. It tries again by itself.'
            : 'Looking at what is there…'}
        </p>
      </SettingsCard>
    )
  return (
    <>
      <SettingsCard
        title={setupTitle(report.left)}
        about={
          report.left
            ? 'thopus is running. Until these are done, it can only show you the demo with scripted agents.'
            : 'Everything a first app needs is there.'
        }
      >
        <ol className="setup-steps">
          {report.steps.map((s) => (
            <Step key={s.key} title={s.title} detail={s.detail} done={s.state === 'done'}>
              {s.state === 'done' ? (
                <Badge tone="ok">Done</Badge>
              ) : s.go ? (
                <span className="setup-step-actions">
                  <Go go={s.go} primary={s === report.next} what={s.title} onNewIdea={onNewIdea} />
                  {s.or ? <Go go={s.or} what={s.title} onNewIdea={onNewIdea} /> : null}
                  {s.noLimit ? (
                    <Button variant="ghost" size="s" onClick={() => onNoLimit(s.noLimit!)}>
                      No limit
                    </Button>
                  ) : null}
                </span>
              ) : null}
            </Step>
          ))}
        </ol>
      </SettingsCard>
      <SettingsCard small title="When you need it">
        <ul className="setup-steps">
          {report.extras.map((e) => (
            <Step key={e.key} title={e.title} detail={e.detail} done={e.done}>
              {e.done ? (
                <Badge tone="ok">Done</Badge>
              ) : (
                <Go
                  go={{ to: 'section', section: e.section, label: e.label ?? 'What it takes' }}
                  what={e.title}
                  onNewIdea={onNewIdea}
                />
              )}
            </Step>
          ))}
        </ul>
      </SettingsCard>
    </>
  )
}

function Step({
  title,
  detail,
  done,
  children,
}: {
  title: string
  detail: string
  done: boolean
  children: React.ReactNode
}) {
  return (
    <li className="setup-step">
      <span className={`setup-mark${done ? ' setup-mark-done' : ''}`} aria-hidden="true">
        {done ? <CheckIcon size={12} /> : null}
      </span>
      <div>
        <h3 className="setup-step-title">{title}</h3>
        <p className="setup-step-detail">{detail}</p>
      </div>
      <div>{children}</div>
    </li>
  )
}

function Go({
  go,
  primary,
  what,
  onNewIdea,
}: {
  go: SetupGo
  primary?: boolean
  /** The step, so two buttons with the same words have names of their own. */
  what: string
  onNewIdea: () => void
}) {
  const look = { variant: primary ? 'primary' : 'secondary', size: 's' } as const
  if (go.to === 'signIn') return <SignInButton {...look} />
  if (go.to === 'idea')
    return (
      <Button {...look} onClick={onNewIdea}>
        {go.label}
      </Button>
    )
  const href =
    go.to === 'connect'
      ? hrefFor({ area: 'account', tab: 'agents', make: true })
      : hrefFor({ area: 'settings', tab: go.section, make: go.make })
  return (
    <ButtonLink {...look} href={href}>
      {go.label}
      <span className="visually-hidden">: {what}</span>
    </ButtonLink>
  )
}

/** Says on a project's own pages that it is on its way out (#994), and where it says how far. */
export function RemovingLine({ title }: { title: string }) {
  return (
    <section className="setup-line" aria-label={`${title} is being removed`}>
      <span>
        <strong>{title} is being removed.</strong> No new app can start here.
      </span>
      <ButtonLink variant="secondary" size="s" href={hrefFor({ area: 'settings', tab: 'projects' })}>
        See what is left
      </ButtonLink>
    </section>
  )
}

/** On each home while steps are left: how many, which one is next, and the way there. */
export function SetupLine({ report }: { report?: SetupReport }) {
  if (!report?.left) return null
  return (
    <section className="setup-line" aria-label="Set up">
      <span>
        <strong>{setupTitle(report.left)}.</strong>
        {report.next ? ` Next: ${report.next.title}.` : ''}
      </span>
      <ButtonLink variant="secondary" size="s" href={hrefFor({ area: 'settings', tab: 'setup' })}>
        See what is missing
      </ButtonLink>
    </section>
  )
}
