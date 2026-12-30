// The person's own choices for this browser (docs/plans/done/ui-shell.md): the theme,
// the density, whether the sidebar opens expanded, the role (model/roles.ts)
// and Advanced mode (docs/plans/done/ui-v2-roles.md, decision 9; #567). They live in
// localStorage, every read and write wrapped so a browser that refuses storage
// (a private window, blocked site data) still gets the page and the choice for
// this visit. index.html applies the stored theme, density, role and Advanced
// mode before the first paint. None is enforced: anyone picks any role and
// turns Advanced on (D6).

import { useCallback, useState, useSyncExternalStore } from 'react'
import { ROLE_CHOICES, type RoleChoice } from '../model/roles'
import { plain } from '../model/words'

export type ThemeChoice = 'system' | 'light' | 'dark'
export type Density = 'comfortable' | 'compact'
export type SidebarState = 'expanded' | 'collapsed'
/** Advanced mode: Kubernetes in the UI (D1). */
export type AdvancedState = 'off' | 'on'

export interface Prefs {
  theme: ThemeChoice
  density: Density
  sidebar: SidebarState
  role: RoleChoice
  advanced: AdvancedState
}

/** The storage keys; index.html's inline script reads all but the sidebar's by the same names. */
export const PREF_KEYS: Record<keyof Prefs, string> = {
  theme: 'thopus.theme',
  density: 'thopus.density',
  sidebar: 'thopus.sidebar',
  role: 'thopus.role',
  advanced: 'thopus.advanced',
}

export const THEMES: ThemeChoice[] = ['system', 'light', 'dark']
const DENSITIES: Density[] = ['comfortable', 'compact']
const SIDEBARS: SidebarState[] = ['expanded', 'collapsed']
const ADVANCED: AdvancedState[] = ['off', 'on']

export const DEFAULT_PREFS: Prefs = {
  theme: 'system',
  density: 'comfortable',
  sidebar: 'expanded',
  role: 'unset',
  advanced: 'off',
}

/** A stored value, or null when there is none or storage refuses. */
export function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

/** Stores a value; false when storage refuses, and the page goes on without it. */
export function writeStored(key: string, value: string): boolean {
  try {
    window.localStorage.setItem(key, value)
    return true
  } catch {
    return false
  }
}

function oneOf<T extends string>(value: string | null, allowed: T[], fallback: T): T {
  return allowed.includes(value as T) ? (value as T) : fallback
}

/** The stored choices, each falling back to its default. */
export function readPrefs(): Prefs {
  return {
    theme: oneOf(readStored(PREF_KEYS.theme), THEMES, DEFAULT_PREFS.theme),
    density: oneOf(readStored(PREF_KEYS.density), DENSITIES, DEFAULT_PREFS.density),
    sidebar: oneOf(readStored(PREF_KEYS.sidebar), SIDEBARS, DEFAULT_PREFS.sidebar),
    role: oneOf(readStored(PREF_KEYS.role), ROLE_CHOICES, DEFAULT_PREFS.role),
    advanced: oneOf(readStored(PREF_KEYS.advanced), ADVANCED, DEFAULT_PREFS.advanced),
  }
}

/**
 * Puts the theme, density, role and Advanced mode on <html>, where theme.css
 * and the density rules read them, and later steps' styles may.
 */
export function applyPrefs(prefs: Prefs, root: HTMLElement = document.documentElement): void {
  root.setAttribute('data-theme', prefs.theme)
  root.setAttribute('data-density', prefs.density)
  root.setAttribute('data-role', prefs.role)
  root.setAttribute('data-advanced', prefs.advanced)
}

/** The theme the page shows: System follows the device's colour scheme. */
export function resolveTheme(choice: ThemeChoice, prefersDark: boolean): 'light' | 'dark' {
  return choice === 'system' ? (prefersDark ? 'dark' : 'light') : choice
}

/** The top bar's toggle: System, then Light, then Dark, then System again. */
export function nextTheme(choice: ThemeChoice): ThemeChoice {
  return THEMES[(THEMES.indexOf(choice) + 1) % THEMES.length]
}

export const THEME_LABELS: Record<ThemeChoice, string> = { system: 'System', light: 'Light', dark: 'Dark' }

/**
 * The choices of this page, shared by every component that shows or changes
 * one. Read from storage once; a change is kept here even when storage
 * refuses it, so it holds for the visit.
 */
const store = {
  prefs: undefined as Prefs | undefined,
  listeners: new Set<() => void>(),
  get(): Prefs {
    store.prefs ??= typeof window === 'undefined' ? DEFAULT_PREFS : readPrefs()
    return store.prefs
  },
  subscribe(listener: () => void): () => void {
    store.listeners.add(listener)
    return () => store.listeners.delete(listener)
  },
}

/** Changes one choice: stored, applied to <html> and shown everywhere. */
export function setPref<K extends keyof Prefs>(key: K, value: Prefs[K]): void {
  store.prefs = { ...store.get(), [key]: value }
  writeStored(PREF_KEYS[key], value)
  applyPrefs(store.prefs)
  for (const l of store.listeners) l()
}

/** Forgets the choices read, so the next read goes to storage again; for tests. */
export function resetPrefsForTest(): void {
  store.prefs = undefined
}

/** For tests: these choices, server rendering included, until resetPrefsForTest; such as Advanced mode on. */
export function setPrefsForTest(prefs: Partial<Prefs>): void {
  store.prefs = { ...DEFAULT_PREFS, ...prefs }
}

export function usePrefs(): Prefs {
  return useSyncExternalStore(store.subscribe, store.get, () => store.prefs ?? DEFAULT_PREFS)
}

/** Whether Advanced mode is on, and its switch: what later steps read to show Kubernetes (D1). */
export function useAdvanced(): [boolean, (on: boolean) => void] {
  const { advanced } = usePrefs()
  const set = useCallback((on: boolean) => setPref('advanced', on ? 'on' : 'off'), [])
  return [advanced === 'on', set]
}

/**
 * How a page says a sentence the model wrote with kind names (#572, D1): as
 * written with Advanced on, in the product's words (words.ts' plain) with it off.
 */
export function usePlain(): (text: string) => string {
  const [advanced] = useAdvanced()
  return advanced ? sameText : plain
}

const sameText = (text: string) => text

/** The role chosen in this browser, and its switch. */
export function useRole(): [RoleChoice, (role: RoleChoice) => void] {
  const { role } = usePrefs()
  const set = useCallback((next: RoleChoice) => setPref('role', next), [])
  return [role, set]
}

const DARK_QUERY = '(prefers-color-scheme: dark)'

/** Whether the device asks for a dark colour scheme, following it as it changes. */
export function usePrefersDark(): boolean {
  return useMediaQuery(DARK_QUERY)
}

/** Whether the viewport matches a media query, following it as it changes. */
export function useMediaQuery(query: string): boolean {
  const subscribe = useCallback(
    (listener: () => void) => {
      const list = mediaQuery(query)
      list?.addEventListener('change', listener)
      return () => list?.removeEventListener('change', listener)
    },
    [query],
  )
  return useSyncExternalStore(
    subscribe,
    () => mediaQuery(query)?.matches ?? false,
    () => false,
  )
}

/** What else the page keeps in this browser: the Needs you groups folded, and the projects without a daily budget by choice. */
export const STORED_KEYS = {
  needsFolded: 'thopus.needs.folded',
  noLimit: 'thopus.setup.noLimit',
}

/**
 * A set of names kept in this browser under `key`, such as the Needs you
 * groups folded; like the choices above, it holds for the visit when storage
 * refuses it.
 */
export function useStoredSet(key: string): [ReadonlySet<string>, (name: string, on: boolean) => void] {
  const [set, setSet] = useState<ReadonlySet<string>>(() => new Set(readList(key)))
  const toggle = useCallback(
    (name: string, on: boolean) =>
      setSet((prev) => {
        const next = new Set(prev)
        if (on) next.add(name)
        else next.delete(name)
        writeStored(key, JSON.stringify([...next]))
        return next
      }),
    [key],
  )
  return [set, toggle]
}

/** A yes or no kept in this browser under `key`. */
export function useStoredFlag(key: string, fallback: boolean): [boolean, (on: boolean) => void] {
  const [flag, setFlag] = useState(() => {
    const stored = readStored(key)
    return stored === 'true' ? true : stored === 'false' ? false : fallback
  })
  const set = useCallback(
    (on: boolean) => {
      setFlag(on)
      writeStored(key, String(on))
    },
    [key],
  )
  return [flag, set]
}

function readList(key: string): string[] {
  try {
    const list: unknown = JSON.parse(readStored(key) ?? '[]')
    return Array.isArray(list) ? list.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

function mediaQuery(query: string): MediaQueryList | undefined {
  try {
    return typeof window !== 'undefined' && window.matchMedia ? window.matchMedia(query) : undefined
  } catch {
    return undefined
  }
}
