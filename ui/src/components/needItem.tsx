// How an item of Needs you is drawn and where it goes, shared by Needs you's
// queue and pane and a project's Overview strip (#495).

import type { ReactNode } from 'react'
import type { UrlState } from '../lib/hooks'
import { needLook, type NeedGlyph, type NeedTone } from '../model/needlook'
import type { Need, Place } from '../model/needs'
import { AlertIcon, ClockIcon, EyeIcon, MessageIcon, PauseIcon } from './icons'

const GLYPHS: Record<NeedGlyph, (p: { size?: number }) => ReactNode> = {
  alert: AlertIcon,
  eye: EyeIcon,
  pause: PauseIcon,
  message: MessageIcon,
  clock: ClockIcon,
}

/** The look of an item with its glyph drawn; a project's Overview draws its strip with it too. */
export function lookOf(item: Need): { tone: NeedTone; chip: string; icon: ReactNode } {
  const { tone, chip, glyph } = needLook(item)
  const Glyph = GLYPHS[glyph]
  return { tone, chip, icon: <Glyph size={16} /> }
}

/** The place as URL state; a place that names no project keeps the one in view. */
export function placeUrl(p: Place): Partial<UrlState> {
  if ('page' in p) return { ...p.page }
  return {
    area: p.area,
    ...(p.project ? { project: p.project } : {}),
  }
}
