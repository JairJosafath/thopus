// Search or jump (docs/plans/done/ui-shell.md; restyled after the Figma file's
// "11 Command palette" in docs/plans/done/ui-overhaul.md): ⌘K or Ctrl+K anywhere, or /
// when not typing, opens a box that finds an area, a project, any object the
// page watches and what the page can do here (model/search.ts), in groups:
// Areas, Projects, Objects, Actions. The arrow keys move through what it found,
// Enter goes there or opens the action's form or page, and Esc closes it. In a
// project's area it searches that project's objects; Tab widens it to all
// projects and back. It never writes: an action opens the page or form that
// asks for the confirmation.
//
// By role (docs/plans/done/ui-v2-roles.md, decision 12; #575): with a role chosen
// in this browser, its places, objects and actions come first and its groups
// in its order (model/search.ts), named in the product's words; kinds and
// Advanced's areas only with Advanced mode on. It stays a layer: every entry
// lands on a page the navigation also reaches (D4).

import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { usePrefs } from '../../lib/prefs'
import type { Area } from '../../model/areas'
import {
  groupPalette,
  matchPalette,
  matchRanges,
  paletteGroups,
  paletteSearches,
  type PaletteItem,
} from '../../model/search'
import {
  AgentIcon,
  BoardIcon,
  CheckIcon,
  CodeIcon,
  CoinsIcon,
  CpuIcon,
  DashboardIcon,
  FileTextIcon,
  HumanIcon,
  InboxIcon,
  InfoIcon,
  PlusIcon,
  ProblemIcon,
  PulseIcon,
  RepoIcon,
  RocketIcon,
  SearchIcon,
  SettingsIcon,
  ShieldCheckIcon,
  TerminalIcon,
  type IconProps,
} from '../icons'
import { useLayer } from './layer'
import './ui.css'
import { Badge, Kbd } from './kit'

export interface CommandPaletteProps {
  open: boolean
  onClose: () => void
  items: PaletteItem[]
  onPick: (item: PaletteItem) => void
  /** The project the page shows: objects and actions of other projects wait for Tab. */
  scope?: { namespace: string; title: string }
  /** Objects are still on their way: skeleton rows stand in for them. */
  loading?: boolean
  /** The shortcut that opens it, for the footer: ⌘K or Ctrl K. */
  shortcut?: string
}

export function CommandPalette({ open, ...props }: CommandPaletteProps) {
  if (!open) return null
  return <PaletteBox {...props} />
}

type Icon = (props: IconProps) => ReactNode

const AREA_ICONS: Record<Area, Icon> = {
  decisions: InboxIcon,
  problems: ProblemIcon,
  health: PulseIcon,
  agents: AgentIcon,
  cost: CoinsIcon,
  kubernetes: CodeIcon,
  about: InfoIcon,
  settings: SettingsIcon,
  account: HumanIcon,
  signin: HumanIcon,
}

const KIND_ICONS: Record<string, Icon> = {
  Problem: ProblemIcon,
  Unit: RepoIcon,
  Crew: AgentIcon,
  Agent: AgentIcon,
  Task: BoardIcon,
  Session: TerminalIcon,
  Standard: FileTextIcon,
  Compute: CpuIcon,
  Deployment: RocketIcon,
  DeployTarget: RocketIcon,
  TestEnvironment: ShieldCheckIcon,
}

function iconOf(item: PaletteItem): Icon {
  if (item.type === 'area') return AREA_ICONS[item.target.area as Area] ?? InfoIcon
  if (item.type === 'project') return DashboardIcon
  if (item.type === 'action') return item.command ? PlusIcon : CheckIcon
  return KIND_ICONS[item.kind ?? ''] ?? CodeIcon
}

/** The row's title: an object's name, else its label. */
function titleOf(item: PaletteItem): string {
  return item.name ?? item.label
}

/** The row's description: an object's noun (its kind only in Advanced), display name and namespace; else its hint. */
function metaOf(item: PaletteItem): string {
  if (item.type !== 'object') return item.hint
  return [item.noun ?? item.kind, item.extra, item.hint].filter(Boolean).join(' · ')
}

/** The text with the query's words marked. */
function Marked({ text, query }: { text: string; query: string }) {
  const ranges = matchRanges(text, query)
  if (!ranges.length) return <>{text}</>
  const parts: ReactNode[] = []
  let at = 0
  for (const [start, end] of ranges) {
    if (start > at) parts.push(text.slice(at, start))
    parts.push(
      <mark key={start} className="palette-mark">
        {text.slice(start, end)}
      </mark>,
    )
    at = end
  }
  if (at < text.length) parts.push(text.slice(at))
  return <>{parts}</>
}

/** The open palette; mounted fresh each time, so it opens empty and scoped. */
function PaletteBox({ onClose, items, onPick, scope, loading, shortcut = '⌘K' }: Omit<CommandPaletteProps, 'open'>) {
  const id = useId()
  const ref = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const [wide, setWide] = useState(false)
  const { role, advanced } = usePrefs()
  const order = useMemo(() => paletteGroups(role, advanced === 'on'), [role, advanced])
  const searches = paletteSearches(role, advanced === 'on')
  useLayer(true, ref, onClose, { initialFocus: input })
  const scoped = scope && !wide ? scope : undefined
  const groups = useMemo(() => {
    const shown = scoped
      ? items.filter((i) => (i.type !== 'object' && i.type !== 'action') || i.namespace === scoped.namespace)
      : items
    // The Actions are matched apart, so a long list of objects never pushes them out.
    const found = [
      ...matchPalette(
        query,
        shown.filter((i) => i.type !== 'action'),
      ),
      ...matchPalette(
        query,
        shown.filter((i) => i.type === 'action'),
      ),
    ]
    return groupPalette(found, order)
  }, [items, query, scoped, order])
  const found = useMemo(() => groups.flatMap((g) => g.items), [groups])
  const current = Math.min(active, Math.max(found.length - 1, 0))

  useEffect(() => {
    document.getElementById(`${id}-opt-${current}`)?.scrollIntoView?.({ block: 'nearest' })
  }, [id, current])

  function pick(item: PaletteItem | undefined) {
    if (!item) return
    onClose()
    onPick(item)
  }

  function widen() {
    setWide((w) => !w)
    setActive(0)
    input.current?.focus()
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Tab' && !e.shiftKey && scope) {
      e.preventDefault()
      widen()
      return
    }
    if (!found.length) return
    if (e.key === 'ArrowDown') setActive((current + 1) % found.length)
    else if (e.key === 'ArrowUp') setActive((current - 1 + found.length) % found.length)
    else if (e.key === 'Home' && e.ctrlKey) setActive(0)
    else if (e.key === 'End' && e.ctrlKey) setActive(found.length - 1)
    else if (e.key === 'Enter') pick(found[current])
    else return
    e.preventDefault()
  }

  let index = 0
  const where = scoped ? scoped.title : 'all projects'
  return createPortal(
    <div
      className="overlay overlay-top"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div ref={ref} className="palette" role="dialog" aria-modal="true" aria-label="Search or jump">
        <div className="palette-search">
          <SearchIcon size={18} />
          <input
            ref={input}
            className="palette-input"
            type="text"
            role="combobox"
            aria-expanded="true"
            aria-controls={`${id}-list`}
            aria-autocomplete="list"
            aria-activedescendant={found.length ? `${id}-opt-${current}` : undefined}
            aria-label={`Search ${searches} in ${where}`}
            placeholder={`Search ${searches}…`}
            spellCheck={false}
            autoComplete="off"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setActive(0)
            }}
            onKeyDown={onKeyDown}
          />
          {scope ? (
            <button
              type="button"
              className="palette-scope"
              onClick={widen}
              aria-label={
                scoped
                  ? `Searching ${scoped.title}; search all projects (Tab)`
                  : `Searching all projects; search only ${scope.title} (Tab)`
              }
            >
              {scoped ? scoped.title : 'All projects'}
            </button>
          ) : null}
          <Kbd className="palette-esc">esc</Kbd>
        </div>
        <div className="palette-results">
          <div className="palette-list" id={`${id}-list`} role="listbox" aria-label="Results">
            {groups.map((g) => (
              <div key={g.type} role="group" aria-labelledby={`${id}-group-${g.type}`} className="palette-group">
                <div className="palette-group-label" id={`${id}-group-${g.type}`} role="presentation">
                  {g.label}
                </div>
                {g.items.map((item) => {
                  const i = index++
                  const Icon = iconOf(item)
                  return (
                    <div
                      key={item.key}
                      id={`${id}-opt-${i}`}
                      role="option"
                      aria-selected={i === current}
                      className={`palette-option palette-option-${item.type}`}
                      onMouseMove={() => i !== current && setActive(i)}
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={() => pick(item)}
                    >
                      <span className="palette-icon" aria-hidden="true">
                        <Icon size={16} />
                      </span>
                      <span className="palette-label">
                        <Marked text={titleOf(item)} query={query} />
                      </span>
                      <span className="palette-meta">
                        <Marked text={metaOf(item)} query={query} />
                      </span>
                      {item.status ? (
                        <Badge tone={item.status.tone} className="palette-badge">
                          {item.status.label}
                        </Badge>
                      ) : null}
                    </div>
                  )
                })}
              </div>
            ))}
          </div>
          {loading ? (
            <div className="palette-loading" role="status">
              <div className="palette-skeleton" aria-hidden="true">
                {[0, 1, 2].map((n) => (
                  <div key={n} className="palette-skeleton-row">
                    <span />
                    <span />
                    <span />
                  </div>
                ))}
              </div>
              <p className="palette-note">
                Searching objects… Areas show at once; objects come in as the watch catches up.
              </p>
            </div>
          ) : null}
          {found.length || loading ? null : (
            <div className="palette-empty" role="status">
              <p>
                No matches for “{query}” in {where}
              </p>
              {scoped ? (
                <button type="button" className="palette-widen" onClick={widen}>
                  Search all projects <Kbd hidden>Tab</Kbd>
                </button>
              ) : null}
            </div>
          )}
        </div>
        <div className="palette-foot" aria-hidden="true">
          <span className="palette-hint">
            <Kbd>↑↓</Kbd> move
          </span>
          <span className="palette-hint">
            <Kbd>↵</Kbd> open
          </span>
          <span className="palette-hint">
            <Kbd>esc</Kbd> close
          </span>
          {scope ? (
            <span className="palette-hint">
              <Kbd>Tab</Kbd> {scoped ? 'all projects' : scope.title}
            </span>
          ) : null}
          <span className="palette-hint palette-anywhere">
            open anywhere <Kbd>{shortcut}</Kbd>
          </span>
        </div>
      </div>
    </div>,
    document.body,
  )
}
