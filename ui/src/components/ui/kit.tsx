// The design kit: the Figma file's Components page (2:4) as React parts.
// Every view builds its buttons, badges, tabs, keys, actor chips, metric cards
// and stage tiles from these, so a restyle happens here once. Their colours,
// spacing and radius are the tokens in theme.css; the classes are in kit.css.
// docs/plans/done/ui-overhaul.md lists them with their variants.

import type { AnchorHTMLAttributes, ButtonHTMLAttributes, ReactNode } from 'react'
import type { Tone } from '../../model/describe'
import {
  AgentIcon,
  AlertIcon,
  CheckIcon,
  ClockIcon,
  HumanIcon,
  LoaderIcon,
  PauseIcon,
  PlayIcon,
  type IconProps,
} from '../icons'
import { badgeTone, buttonClass, cx, sparklinePoints, type BadgeTone, type ButtonLook } from './kitClasses'
import './kit.css'

export type { BadgeTone, ButtonLook, ButtonSize, ButtonVariant } from './kitClasses'

/* Button */

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> &
  ButtonLook & {
    /** An icon before the label, such as <PlusIcon />. */
    icon?: ReactNode
    /** Working: a spinner in the icon's place, the button disabled and busy. */
    loading?: boolean
  }

export function Button({
  variant,
  size,
  className,
  icon,
  loading = false,
  disabled,
  type = 'button',
  children,
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      className={buttonClass({ variant, size, className })}
      aria-busy={loading || undefined}
      {...rest}
      disabled={disabled || loading}
    >
      {loading ? <LoaderIcon className="button-spinner" /> : icon}
      {children}
    </button>
  )
}

/** A link drawn as a button: the same look, an <a> underneath. */
export function ButtonLink({
  variant,
  size,
  className,
  icon,
  children,
  ...rest
}: AnchorHTMLAttributes<HTMLAnchorElement> & ButtonLook & { icon?: ReactNode }) {
  return (
    <a className={buttonClass({ variant, size, className })} {...rest}>
      {icon}
      {children}
    </a>
  )
}

/* Badge */

const BADGE_GLYPHS: Record<BadgeTone, (p: IconProps) => ReactNode> = {
  ok: CheckIcon,
  progress: PlayIcon,
  waiting: ClockIcon,
  error: AlertIcon,
  neutral: PauseIcon,
  agent: AgentIcon,
  human: HumanIcon,
}

export interface BadgeProps {
  tone: Tone | BadgeTone
  children: ReactNode
  title?: string
  className?: string
  /** Draw the tone's glyph before the label (default); off where the label stands alone, such as a count. */
  glyph?: boolean
  /** A badge that links somewhere. */
  href?: string
  role?: string
}

export function Badge({ tone, children, title, className, glyph = true, href, role }: BadgeProps) {
  const t = badgeTone(tone)
  const Glyph = BADGE_GLYPHS[t]
  const classes = cx('badge', `badge-${t}`, href && 'badge-link', className)
  const body = (
    <>
      {glyph ? <Glyph className="badge-glyph" size={10} /> : null}
      {children}
    </>
  )
  return href ? (
    <a className={classes} title={title} href={href} role={role}>
      {body}
    </a>
  ) : (
    <span className={classes} title={title} role={role}>
      {body}
    </span>
  )
}

/* Tab with a count, and Kbd */

/** How many a tab, a nav item or a heading holds, after its label. Nothing for none. */
export function Count({ n, className, label }: { n: number | undefined; className?: string; label?: string }) {
  if (!n) return null
  return (
    <span className={cx('count', className)} aria-label={label}>
      {n}
    </span>
  )
}

/** A tab's label with how many it holds, for <Tabs> and the area tabs. */
export function TabLabel({ label, count }: { label: ReactNode; count?: number }) {
  return (
    <>
      {label}
      <Count n={count} className="tab-count" />
    </>
  )
}

/** A key or a chord on the keyboard, such as ⌘K or Esc. */
export function Kbd({ children, className, hidden }: { children: ReactNode; className?: string; hidden?: boolean }) {
  return (
    <kbd className={cx('kbd', className)} aria-hidden={hidden || undefined}>
      {children}
    </kbd>
  )
}

/* Actor chip */

export type Actor = 'agent' | 'human'

/** Who acts, as a small square (an Agent) or a circle (a person) with its glyph. */
export function ActorAvatar({ actor, size = 20, className }: { actor: Actor; size?: number; className?: string }) {
  const Glyph = actor === 'agent' ? AgentIcon : HumanIcon
  return (
    <span
      className={cx('actor-avatar', `actor-avatar-${actor}`, className)}
      style={size === 20 ? undefined : { width: size, height: size }}
    >
      <Glyph size={Math.round(size * 0.6)} title={actor === 'agent' ? 'Agent' : 'Human'} />
    </span>
  )
}

/** The actor chip: the avatar and a name, such as an Agent's role or a person's login. */
export function ActorChip({ actor, name, className }: { actor: Actor; name: ReactNode; className?: string }) {
  return (
    <span className={cx('actor-chip', `actor-chip-${actor}`, className)}>
      <ActorAvatar actor={actor} />
      <span className="actor-chip-name">{name}</span>
    </span>
  )
}

/* Metric card and sparkline */

/** A series as a line over a baseline. Its label says what it shows to a screen reader. */
export function Sparkline({ values, label, className }: { values: number[]; label: string; className?: string }) {
  const w = 240
  const h = 32
  return (
    <svg
      className={cx('sparkline', className)}
      viewBox={`0 0 ${w} ${h}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
    >
      <line className="sparkline-base" x1="0" x2={w} y1={h - 0.5} y2={h - 0.5} vectorEffect="non-scaling-stroke" />
      {values.length ? (
        <polyline
          className="sparkline-series"
          points={sparklinePoints(values, w, h)}
          vectorEffect="non-scaling-stroke"
        />
      ) : null}
    </svg>
  )
}

export type DeltaTone = 'ok' | 'waiting' | 'error' | 'neutral'

export interface MetricCardProps {
  label: string
  value: ReactNode
  /** The change against the compared period, such as "▲ 6 pts better", in a tone. */
  delta?: { text: string; tone: DeltaTone }
  /** The series behind the sparkline, oldest first. */
  series?: number[]
  /** A chart drawn in the sparkline's place, such as one over time with its gaps and a threshold; wins over series. */
  chart?: ReactNode
  /** Said under the sparkline on the left, such as "min 79% · max 88%". */
  range?: string
  /** Said under the sparkline on the right, such as "vs prior 30 days". */
  compare?: string
  /** A sentence that says what the number means. */
  detail?: ReactNode
  className?: string
}

export function MetricCard({ label, value, delta, series, chart, range, compare, detail, className }: MetricCardProps) {
  return (
    <section className={cx('metric-card', className)} aria-label={label}>
      <div className="metric-card-top">
        <span className="metric-card-label">{label}</span>
        {delta ? <span className={`metric-card-delta metric-card-delta-${delta.tone}`}>{delta.text}</span> : null}
      </div>
      <div className="metric-card-value">{value}</div>
      {chart ?? (series && series.length > 1 ? <Sparkline values={series} label={`${label} over time`} /> : null)}
      {range || compare ? (
        <div className="metric-card-scale">
          <span>{range}</span>
          <span>{compare}</span>
        </div>
      ) : null}
      {detail ? <p className="metric-card-detail">{detail}</p> : null}
    </section>
  )
}

/* Stage tile */

/** Default: nobody waits on it. Person: it waits on a person. Alert: something in it failed. */
export type StageTone = 'default' | 'person' | 'alert'

export interface StageTileProps {
  /** Its number and name, such as "4 · Spec review". */
  step: string
  count: ReactNode
  detail?: ReactNode
  tone?: StageTone
  /** The tile whose stage the page shows. */
  selected?: boolean
  /** Choosing it; without, the tile is not interactive. */
  onSelect?: () => void
  /** A glyph before the step, such as a person's icon on a stage that waits on one. */
  icon?: ReactNode
  className?: string
}

export function StageTile({
  step,
  count,
  detail,
  tone = 'default',
  selected = false,
  onSelect,
  icon,
  className,
}: StageTileProps) {
  const classes = cx('stage-tile', `stage-tile-${tone}`, selected && 'stage-tile-selected', className)
  const body = (
    <>
      <span className="stage-tile-step">
        {icon}
        {step}
      </span>
      <span className="stage-tile-count">{count}</span>
      {detail ? <span className="stage-tile-detail">{detail}</span> : null}
    </>
  )
  return onSelect ? (
    <button type="button" className={classes} aria-pressed={selected} onClick={onSelect}>
      {body}
    </button>
  ) : (
    <div className={classes} aria-current={selected || undefined}>
      {body}
    </div>
  )
}
