// The kit's class names and pure helpers (kit.tsx draws with them), apart
// from its components so either can be imported alone.

import type { Tone } from '../../model/describe'

export function cx(...names: (string | false | null | undefined)[]) {
  return names.filter(Boolean).join(' ')
}

/** Primary is the area's main action (one per view); Secondary for everything else; Ghost in toolbars and rows; Danger only to stop or reject. */
export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger'
/** M is the default; S sits in rows, cards and tight toolbars. */
export type ButtonSize = 'm' | 's'

export interface ButtonLook {
  variant?: ButtonVariant
  size?: ButtonSize
  className?: string
}

/** The classes of a button, for an element that looks like one but is not a <button>, such as a link. */
export function buttonClass({ variant = 'primary', size = 'm', className }: ButtonLook = {}) {
  return cx('button', `button-${variant}`, size === 's' && 'button-small', className)
}

/** One status vocabulary everywhere, plus who acts: an Agent or a person. */
export type BadgeTone = 'ok' | 'progress' | 'waiting' | 'error' | 'neutral' | 'agent' | 'human'

/** The model's tones in the badge's words: unknown is Neutral. */
export function badgeTone(tone: Tone | BadgeTone): BadgeTone {
  return tone === 'unknown' ? 'neutral' : tone
}

/**
 * The points of a sparkline on a width × height box, oldest first, the
 * lowest value at the bottom. A flat series sits on the middle line.
 */
export function sparklinePoints(values: number[], width: number, height: number, pad = 2): string {
  if (!values.length) return ''
  const min = Math.min(...values)
  const max = Math.max(...values)
  const span = max - min
  const step = values.length > 1 ? width / (values.length - 1) : 0
  return values
    .map((v, i) => {
      const x = values.length > 1 ? i * step : width / 2
      const y = span ? pad + (1 - (v - min) / span) * (height - 2 * pad) : height / 2
      return `${round(x)},${round(y)}`
    })
    .join(' ')
}

function round(n: number) {
  return Math.round(n * 100) / 100
}
