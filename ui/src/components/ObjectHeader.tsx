// The header every object page opens with (docs/plans/done/ui-lifecycle.md,
// decisions 3 and 4): what it is and what it belongs to, where it is on its
// lifecycle, what a person does now (an action the UI takes, or the exact next
// step: a link or a kubectl line to copy), then its conditions, its timeline,
// its children and its links out. Everything comes from the object's status
// and the kind's table in model/lifecycle.ts.
//
// Below the header the page's sections are tabs (docs/plans/done/ui-shell.md, step
// 2), kept in the address as otab=: Overview (the kind's own sections),
// Status (its conditions), Activity (its timeline, rounds and runs) and
// Related (its children and links out), each only when the kind has it. Every
// tab's panel stays on the page, hidden when not selected, so a draft typed in
// one survives a switch.

import { useState, type ReactNode } from 'react'
import type { Condition } from '../k8s/types'
import type { PhaseInfo } from '../model/describe'
import { hasPhases, lifecycleOf, type LifecycleKind, type NextStep, type StepView } from '../model/lifecycle'
import { ConditionList, When } from './bits'
import { CheckIcon, ExternalLinkIcon } from './icons'
import { pageHref } from './objects/links'
import { Tabs, type TabItem } from './ui/Tabs'
import './objects.css'
import { Badge, Button } from './ui/kit'
import { useAdvanced } from '../lib/prefs'
import { hrefFor } from '../lib/hooks'
import { OwnRisk } from './WhoActs'
import { capitalized, hasPage, plain, plainKind } from '../model/words'

/** Leaves the object's page for an area. */
const OFF_THE_PAGE = { ns: undefined, kind: undefined, name: undefined, full: undefined, otab: undefined }

/** An object page's tabs, in their order. */
export type ObjectTab = 'overview' | 'units' | 'context' | 'status' | 'activity' | 'related'

const OBJECT_TABS: Record<ObjectTab, string> = {
  overview: 'Overview',
  // A Problem's own (docs/plans/done/ontology.md, "The UI"): its Units by repository, and its open context.
  units: 'Units',
  context: 'Context',
  status: 'Status',
  activity: 'Activity',
  related: 'Related',
}

export interface Crumb {
  label: string
  href?: string
}

export interface TimelineEntry {
  key: string
  /** What happened, in a few words. */
  title: string
  detail?: string
  at?: string
  tone?: 'ok' | 'waiting' | 'error'
}

export interface ChildRef {
  kind: string
  name: string
  /** Its object page, for kinds that have one. */
  href?: string
  note?: ReactNode
}

export interface OutLink {
  href: string
  label: string
}

export interface ObjectHeaderProps {
  kind: LifecycleKind
  name: string
  namespace: string
  /** The parents, outermost first; the object itself comes last by itself. */
  breadcrumb: Crumb[]
  /** displayName, when it differs from the name. */
  title?: string
  phase?: string
  /** Undefined for a kind whose status has no conditions. */
  conditions?: Condition[]
  /** The kind's history, oldest first; undefined for a kind without one. */
  timeline?: TimelineEntry[]
  children: ChildRef[]
  /** The children's heading, such as "What it made". */
  childrenTitle: string
  links: OutLink[]
  /** What the UI itself can do at this step: one of its three writes. */
  actions?: ReactNode
  /** The step the UI can't take, said exactly. */
  next?: NextStep
  /** The kind's own sections, by the tab they belong in; each after what the header puts there. */
  sections?: Partial<Record<ObjectTab, ReactNode>>
  /**
   * The tab the children go in: Related by default; null when the page draws
   * them itself, as a Task's Activity draws its agent runs in its timeline.
   */
  childrenTab?: ObjectTab | null
  /** A tab's count, for a page that draws that tab's items itself. */
  tabCounts?: Partial<Record<ObjectTab, number>>
  /** A line of facts under the name, such as a Problem's round, cost and autopilot (Mono/S). */
  meta?: ReactNode
  /** Controls at the head's right, beside the name, such as a Problem's Pause menu. */
  headActions?: ReactNode
  /** A banner under the head, such as a paused Problem's, with its Resume. */
  banner?: ReactNode
  /** A kind's own name for a tab, such as a Problem's Rounds for Activity; otab= keeps the id. */
  tabLabels?: Partial<Record<ObjectTab, string>>
  /** What it is doing, where the page knows more than its phase says (#962). */
  now?: PhaseInfo
}

/**
 * A tab's name. A Status tab that holds only the conditions says Resources
 * (the UX review's R-027: a tab's name predicts what it holds; #572: the
 * resource as Kubernetes reports it, shown only in Advanced); one with the
 * kind's own status sections too, such as a Unit's checks, stays Status. Its
 * otab= is status either way.
 */
export function tabLabel(tab: ObjectTab, ownStatus: boolean): string {
  return tab === 'status' && !ownStatus ? 'Resources' : OBJECT_TABS[tab]
}

export function ObjectHeader(props: ObjectHeaderProps) {
  const {
    kind,
    name,
    namespace,
    breadcrumb,
    title,
    phase,
    conditions,
    timeline,
    children,
    childrenTitle,
    links,
    actions,
    next,
    sections = {},
    childrenTab = 'related',
    tabCounts = {},
    meta,
    headActions,
    banner,
    tabLabels = {},
    now,
  } = props
  // Outside Advanced (#572, D1) the head is a name, a status sentence and what
  // to do, in words: no kind name, namespace, stepper, condition or command.
  const [advanced] = useAdvanced()
  const say = advanced ? (t: string) => t : plain
  const word = advanced ? kind : capitalized(plainKind(kind))
  const life = lifecycleOf(kind, phase, conditions)
  const state = now ?? life.current
  const stepper = hasPhases(kind)
  const childKind = (k: string) => (advanced ? k : capitalized(plainKind(k)))
  // A child of a kind only Advanced shows a page of is named, not linked.
  const childHref = (c: ChildRef) => (advanced || hasPage(c.kind) ? c.href : undefined)

  const childList = (
    <section key="children" className="panel" aria-label={say(childrenTitle)}>
      <h2 className="object-section">{say(childrenTitle)}</h2>
      {children.length ? (
        <ul className="object-children">
          {children.map((c) => (
            <li key={`${c.kind}|${c.name}`}>
              <span className="object-child-kind">{childKind(c.kind)}</span>{' '}
              {childHref(c) ? (
                <a className="mono" href={childHref(c)}>
                  {c.name}
                </a>
              ) : (
                <span className="mono">{c.name}</span>
              )}
              {c.note ? <span className="muted small"> · {c.note}</span> : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted small">Nothing yet.</p>
      )}
    </section>
  )
  const linkList = links.length ? (
    <section key="links" className="panel" aria-label="Links">
      <h2 className="object-section">Links</h2>
      <ul className="object-links">
        {links.map((l) => (
          <li key={l.href}>
            <a href={l.href} target="_blank" rel="noreferrer">
              {l.label} <ExternalLinkIcon size={12} />
            </a>
          </li>
        ))}
      </ul>
    </section>
  ) : null
  const own: Record<ObjectTab, ReactNode[]> = {
    overview: [],
    units: [],
    context: [],
    status:
      conditions && advanced
        ? [
            <section key="conditions" className="panel" aria-label="Conditions">
              <h2 className="object-section">Conditions</h2>
              <ConditionList
                conditions={conditions}
                empty={`The factory has not reported conditions on this ${kind} yet.`}
              />
            </section>,
          ]
        : [],
    activity: timeline
      ? [
          <section key="timeline" className="panel" aria-label="Timeline">
            <h2 className="object-section">Timeline</h2>
            {timeline.length ? (
              <ol className="timeline">
                {timeline.map((t) => (
                  <li key={t.key} className={`timeline-${t.tone ?? 'ok'}`}>
                    <span className="timeline-title">{say(t.title)}</span>
                    {t.at ? (
                      <span className="timeline-at">
                        <When at={t.at} full />
                      </span>
                    ) : null}
                    {t.detail ? <span className="timeline-detail">{say(t.detail)}</span> : null}
                  </li>
                ))}
              </ol>
            ) : (
              <p className="muted small">Nothing has happened yet.</p>
            )}
          </section>,
        ]
      : [],
    related: [],
  }
  if (childrenTab) own[childrenTab].push(childList)
  if (linkList) own.related.push(linkList)
  const tabs: TabItem[] = (Object.keys(OBJECT_TABS) as ObjectTab[])
    .filter((t) => own[t].length || sections[t])
    .map((t) => ({
      id: t,
      label: say(tabLabels[t] ?? tabLabel(t, Boolean(sections.status))),
      count: tabCounts[t] ?? (t === childrenTab ? children.length : undefined),
      panel: (
        <div className="object-tab">
          {own[t]}
          {sections[t]}
        </div>
      ),
    }))

  // One region for the object: its header, then its tabs. The header sits on
  // the page, as Figma's object pages draw it (03 Run detail, and 10, the Problem page):
  // the parents, the kind in an Overline, the name in Title/L with its phase,
  // the lifecycle as Steps, then what a person does now.
  return (
    <section className="object-main" aria-label={`${word} ${name}`}>
      <div className="object-header">
        <nav className="crumbs" aria-label="Breadcrumb">
          <ol>
            {breadcrumb.map((c) => (
              <li key={`${c.label}|${c.href ?? ''}`}>{c.href ? <a href={c.href}>{say(c.label)}</a> : say(c.label)}</li>
            ))}
            <li aria-current="page">
              {word} {name}
            </li>
          </ol>
        </nav>
        <div className={headActions ? 'object-head object-head-with-actions' : 'object-head'}>
          <div className="eyebrow object-kind">{advanced ? `${kind} · ${namespace}` : word}</div>
          <div className="object-name-row">
            <h1 className="object-heading">{name}</h1>
            {stepper && state ? (
              <Badge tone={state.tone} title={state.explanation || undefined}>
                {state.label}
              </Badge>
            ) : null}
          </div>
          {title && title !== name ? <p className="object-title">{title}</p> : null}
          {meta ? <p className="object-meta">{meta}</p> : null}
          {headActions ? <div className="object-head-actions">{headActions}</div> : null}
        </div>
        {banner}

        {advanced ? (
          <>
            {stepper ? <Stepper path={life.path} exits={life.exits} /> : null}
            <p className="object-moves">{life.moves}</p>
          </>
        ) : state?.explanation ? (
          <p className="object-moves">{plain(state.explanation)}</p>
        ) : null}

        <div className={`object-next object-next-${next && !next.rest ? 'person' : 'none'}`}>
          <h2 className="object-section">What you do now</h2>
          <p>{say(next?.text ?? life.person)}</p>
          {actions ? <div className="object-actions">{actions}</div> : null}
          {next?.link ? (
            <p>
              <a href={next.link.href} target="_blank" rel="noreferrer">
                {next.link.label} <ExternalLinkIcon size={12} />
              </a>
            </p>
          ) : null}
          {next?.page ? (
            <p>
              <a href={pageHref(namespace, next.page.kind, next.page.name, next.page.tab)}>{say(next.page.label)}</a>
            </p>
          ) : null}
          {next?.area ? (
            <p>
              <a href={hrefFor({ area: next.area.area, tab: next.area.tab, ...OFF_THE_PAGE })}>{next.area.label}</a>
            </p>
          ) : null}
          {advanced && next?.commands?.length ? (
            <OwnRisk>
              {next.commands.map((c) => (
                <CommandLine key={c} command={c} />
              ))}
            </OwnRisk>
          ) : null}
        </div>
      </div>
      <Tabs className="object-tabs" label={`${word} ${name}`} tabs={tabs} syncUrl urlKey="otab" keepMounted />
    </section>
  )
}

/** The kind's path with the current step marked, and its side exits off the path. */
function Stepper({ path, exits }: { path: StepView[]; exits: StepView[] }) {
  return (
    <div className="stepper">
      <ol className="stepper-path" aria-label="Lifecycle">
        {path.map((s) => (
          <Step key={s.phase} step={s} />
        ))}
      </ol>
      <ol className="stepper-exits" aria-label="Side exits">
        {exits.map((s) => (
          <Step key={s.phase} step={s} />
        ))}
      </ol>
    </div>
  )
}

/**
 * Figma's Step: done with a check, the current one with a dot in its tone, the
 * rest with a muted dot. A side state the object waits in on the step, such as
 * a Problem's Needs your input on Planning, is a badge on it (R-024).
 */
function Step({ step }: { step: StepView }) {
  const tone = step.side?.tone ?? step.tone
  return (
    <li
      className={`step step-${step.state} step-tone-${tone}`}
      title={step.side?.explanation ?? step.explanation}
      aria-current={step.state === 'current' ? 'step' : undefined}
    >
      <span className="step-mark" aria-hidden="true">
        {step.state === 'done' ? <CheckIcon size={12} /> : <span className="step-dot" />}
      </span>
      {step.label}
      {step.side ? (
        <Badge tone={step.side.tone} className="step-side">
          {step.side.label}
        </Badge>
      ) : null}
    </li>
  )
}

/** A command to run, with a button that copies it. */
export function CommandLine({ command }: { command: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="command-line">
      {/* Focusable, so a keyboard can scroll a line wider than the box. */}
      <code tabIndex={0}>{command}</code>
      <Button
        variant="secondary"
        size="s"
        aria-label="Copy the command"
        onClick={() => {
          void navigator.clipboard?.writeText(command).then(() => setCopied(true))
        }}
      >
        {copied ? 'Copied' : 'Copy'}
      </Button>
    </div>
  )
}
