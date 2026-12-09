// The shell's Loop area (docs/plans/done/sdlc-loop.md, step 6): one project's
// software-development cycle in ten stages, each with its count and its items.
// It reads the resources and writes nothing; the two stages that wait on a
// person are drawn apart, with a person's icon and a dashed border.
//
// Built after Figma's 09 Loop (docs/plans/done/ui-overhaul.md, wave 3, #488): a
// rail of Stage tiles in three phases, Plan, Build and Ship, with the way back
// from Monitor to Idea as a caption under it, then the selected stage's card.
// A tile selects its stage, kept in the address as tab=; the Loop opens on the
// first review point with items. Where the rail does not fit it scrolls a phase
// at a time, a narrow one stacks the phases, and on a phone a chip row stands
// in for it.

import { useContext, useEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import type { Trouble } from '../k8s/sources'
import { hrefFor, UrlContext, type UrlState } from '../lib/hooks'
import { plural } from '../model/describe'
import { hasPage } from '../model/lifecycle'
import { loopStages, selectedStage, type LoopInput, type LoopItem, type LoopStage, type StageKey } from '../model/loop'
import { decisions, waitingLine } from '../model/decisions'
import { PHASES, stageDetail, stageTone, TASK_STAGES } from '../model/loopRail'
import {
  AgentIcon,
  ChevronRightIcon,
  ExternalLinkIcon,
  FileTextIcon,
  HumanIcon,
  LoopIcon,
  ProblemIcon,
  ServerIcon,
  WarningIcon,
} from './icons'
import { PanelState } from './PanelState'
import { Badge, ButtonLink, StageTile } from './ui/kit'
import './loop.css'
import { useAdvanced } from '../lib/prefs'
import { capitalized, plainKind, spaced } from '../model/words'

/** Leaves an object page. */
const PLACE_ONLY = { ns: undefined, kind: undefined, name: undefined }

export function LoopArea({
  data,
  title,
  loaded,
  troubles,
  setUrl,
}: {
  data: LoopInput
  /** The project's name. */
  title: string
  loaded: boolean
  /** The failed reads behind the stages: any of them may hide an item. */
  troubles: Trouble[]
  setUrl: (next: Partial<UrlState>) => void
}) {
  const stages = loopStages(data)
  const url = useContext(UrlContext)
  const [own, setOwn] = useState<string>()
  const selected = selectedStage(stages, url ? url[0].tab : own)
  const stage = stages.find((s) => s.key === selected)
  // Selecting a stage keeps it in the address without a history entry, as a tab does.
  const select = (key: StageKey) => (url ? url[1]({ tab: key }, true) : setOwn(key))
  const inFlight = stages.reduce((sum, s) => sum + s.count, 0)
  // What waits on a person in the project, as Needs you counts it (decisions.ts, #568), not only the two
  // review points the rail draws.
  const waiting = decisions(data).length
  // The selected stage's tile and chip in view, where the rail or the chips scroll.
  const area = useRef<HTMLDivElement>(null)
  useEffect(() => {
    for (const el of area.current?.querySelectorAll<HTMLElement>('[aria-pressed="true"]') ?? []) {
      if (el.offsetParent) el.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
    }
  }, [selected])
  return (
    <div className="shell-page loop" ref={area}>
      <header className="area-head">
        <div>
          <h1 className="area-title">Loop</h1>
          <p className="area-caption">
            {title}, from an idea or a bug to a monitored release, as the resources say it · {inFlight} in flight
            {waiting ? ` · ${waitingLine(waiting)}` : ''}
          </p>
        </div>
      </header>
      <PanelState loaded={loaded} troubles={troubles} loading="Loading the loop…">
        <section className="panel loop-rail" aria-label="The loop">
          <LoopRail stages={stages} selected={selected} onSelect={select} />
          <p className="loop-return">
            <LoopIcon size={14} />
            <span>
              A bug found at Monitor goes back in at Idea. Dashed stages wait on a person; red means something in the
              stage failed.
            </span>
          </p>
        </section>
        <div className="loop-chips chips" role="group" aria-label="Stages">
          {stages.map((s) => (
            <button
              key={s.key}
              type="button"
              className={`chip${s.person ? ' loop-chip-person' : ''}${stageTone(s) === 'alert' ? ' loop-chip-alert' : ''}`}
              aria-pressed={s.key === selected}
              onClick={() => select(s.key)}
            >
              {s.person ? <HumanIcon size={12} /> : null}
              {s.number}. {s.short}
              <span className="chip-count">{s.count}</span>
            </button>
          ))}
        </div>
        {stage ? <Stage stage={stage} setUrl={setUrl} /> : null}
      </PanelState>
    </div>
  )
}

/**
 * The ten stages as Stage tiles, in their phases, a chevron between two phases.
 * The Loop selects a stage with it; a project's Overview opens the Loop on one.
 */
export function LoopRail({
  stages,
  selected,
  onSelect,
}: {
  stages: LoopStage[]
  selected?: StageKey
  onSelect: (key: StageKey) => void
}) {
  const byKey = new Map(stages.map((s) => [s.key, s]))
  // The right edge fades while more of the rail is off to the right.
  const phases = useRef<HTMLDivElement>(null)
  const [more, setMore] = useState(false)
  useEffect(() => {
    const el = phases.current
    if (!el) return
    const measure = () => setMore(el.scrollLeft + el.clientWidth < el.scrollWidth - 1)
    measure()
    el.addEventListener('scroll', measure, { passive: true })
    window.addEventListener('resize', measure)
    return () => {
      el.removeEventListener('scroll', measure)
      window.removeEventListener('resize', measure)
    }
  }, [])
  return (
    <div className="loop-rail-scroll">
      <div className={`loop-phases${more ? ' loop-phases-more' : ''}`} ref={phases}>
        {PHASES.map((phase, i) => (
          <div key={phase.name} className="loop-phase-wrap">
            {i > 0 ? (
              <span className="loop-phase-arrow" aria-hidden="true">
                <ChevronRightIcon size={12} />
              </span>
            ) : null}
            <div className="loop-phase" role="group" aria-label={phase.name}>
              <h2 className="loop-phase-name type-overline">{phase.name}</h2>
              <div className="loop-tiles">
                {phase.stages.map((key) => {
                  const s = byKey.get(key)
                  if (!s) return null
                  return (
                    <StageTile
                      key={s.key}
                      className={`loop-tile${s.person ? ' loop-tile-person' : ''}`}
                      step={s.short}
                      count={s.count}
                      detail={stageDetail(s)}
                      tone={stageTone(s)}
                      icon={s.person ? <HumanIcon size={12} /> : undefined}
                      selected={s.key === selected}
                      onSelect={() => onSelect(s.key)}
                    />
                  )
                })}
              </div>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

function Stage({ stage, setUrl }: { stage: LoopStage; setUrl: (next: Partial<UrlState>) => void }) {
  const monitor = stage.key === 'monitor'
  const work = { ...PLACE_ONLY, area: 'agents' as const, tab: 'work' }
  return (
    <section
      id="loop-stage"
      className={`panel loop-stage${stage.person ? ' loop-stage-person' : ''}`}
      aria-label={`${stage.number}. ${stage.label}`}
      aria-live="polite"
    >
      <div className="loop-stage-head">
        <h2 className="loop-stage-name type-title-s">
          {stage.number} · {stage.label}
        </h2>
        {stage.person ? <Badge tone="human">waits on a person</Badge> : null}
        <span className="loop-stage-count type-caption">
          {monitor ? plural(stage.count, 'failing deploy') : plural(stage.count, 'item')}
          {monitor ? `, ${stage.healthy ?? 0} healthy` : ''}
        </span>
        {TASK_STAGES.includes(stage.key) ? (
          <ButtonLink
            variant="ghost"
            size="s"
            className="loop-stage-work"
            icon={<ChevronRightIcon size={14} />}
            href={hrefFor(work)}
            onClick={(e) => {
              if (!plainClick(e)) return
              e.preventDefault()
              setUrl(work)
            }}
          >
            Open the work in progress
          </ButtonLink>
        ) : null}
      </div>
      <p className="loop-stage-about">{stage.about}</p>
      {stage.items.length > 0 ? (
        <ul className="loop-items">
          {stage.items.map((item) => (
            <Item key={item.key} item={item} person={stage.person} badge={stage.short} setUrl={setUrl} />
          ))}
        </ul>
      ) : (
        <p className="loop-none">{monitor && stage.healthy ? 'Nothing failing.' : 'Nothing here.'}</p>
      )}
    </section>
  )
}

const KIND_ICONS: Record<LoopItem['kind'], (p: { size?: number }) => ReactNode> = {
  Problem: ProblemIcon,
  Task: FileTextIcon,
  Unit: ServerIcon,
  Crew: AgentIcon,
}

/**
 * One item of the stage, as an Inbox item: its kind's icon, its title linked to
 * its page, the kind, name and where it is. At a person's stage a badge says so,
 * and Review opens its page over Decisions, where what the person does next is.
 */
function Item({
  item,
  person,
  badge,
  setUrl,
}: {
  item: LoopItem
  /** The stage waits on a person. */
  person: boolean
  /** The stage's short name, for the badge. */
  badge: string
  setUrl: (next: Partial<UrlState>) => void
}) {
  const open = { ...PLACE_ONLY, ns: item.page.ns, kind: item.page.kind, name: item.page.name }
  const [advanced] = useAdvanced()
  const review = { ...open, area: 'decisions' as const, tab: undefined }
  const linked = hasPage(item.page.kind)
  const Icon = KIND_ICONS[item.kind]
  const go = (next: Partial<UrlState>) => (e: MouseEvent) => {
    if (!plainClick(e)) return
    e.preventDefault()
    setUrl(next)
  }
  return (
    <li className={`loop-item${item.trouble ? ' loop-item-trouble' : ''}${person ? ' loop-item-person' : ''}`}>
      <span className="loop-item-icon" aria-hidden="true">
        {item.trouble ? <WarningIcon size={16} /> : <Icon size={16} />}
      </span>
      <div className="loop-item-body">
        <p className="loop-item-title">
          {linked ? (
            <a href={hrefFor(open)} onClick={go(open)}>
              {item.title}
            </a>
          ) : (
            item.title
          )}
        </p>
        <p className="loop-item-meta">
          {advanced ? item.kind : capitalized(plainKind(item.kind))} <span className="loop-item-name">{item.name}</span>
          {/* A phase or a reason as status writes it is Advanced's; in words outside it (#572, D1). */}
          {item.detail ? ` · ${advanced ? item.detail : spaced(item.detail)}` : ''}
        </p>
        {item.links.length > 0 ? (
          <div className="loop-item-links">
            {item.links.map((l) => (
              <a key={l.url} href={l.url} target="_blank" rel="noreferrer">
                {l.label} <ExternalLinkIcon size={12} />
              </a>
            ))}
          </div>
        ) : null}
      </div>
      {person || item.trouble ? (
        <div className="loop-item-side">
          {item.trouble ? <Badge tone="error">Failing</Badge> : null}
          {person ? <Badge tone="waiting">{badge}</Badge> : null}
          {person && linked ? (
            <ButtonLink
              variant="secondary"
              size="s"
              href={hrefFor(review)}
              onClick={go(review)}
              aria-label={`Review ${item.kind} ${item.name}`}
            >
              Review
            </ButtonLink>
          ) : null}
        </div>
      ) : null}
    </li>
  )
}

function plainClick(e: MouseEvent) {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}
