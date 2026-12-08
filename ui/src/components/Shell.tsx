// The page's shell (docs/plans/done/ui-shell.md, step 1): a sidebar with the role
// switcher and the role's places (docs/plans/ui-v2-roles.md, step 1; #567), the
// project switcher, About, Settings and the versions running; a top bar
// with where you are, the demo chip, how fresh the page is, search, the area's
// primary action and the theme; the area on screen; and an object's page in a
// drawer over it, or full width.

import { useId, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import type { FactoryHealth } from '../k8s/health'
import { troublesOf, readOf, type Connection, type FactoryData, type Trouble } from '../k8s/sources'
import { RESOURCES, type Chat } from '../k8s/types'
import { hrefFor, useActs, useNow, type SetUrl, type UrlState } from '../lib/hooks'
import {
  nextTheme,
  resolveTheme,
  setPref,
  THEME_LABELS,
  useAdvanced,
  usePrefersDark,
  usePrefs,
  useMediaQuery,
  type Density,
  type SidebarState,
  type ThemeChoice,
  type AdvancedState,
} from '../lib/prefs'
import { AREAS, crumbScope, inNamespace, type Area } from '../model/areas'
import {
  currentPlace,
  homeOf,
  isRole,
  navigationOf,
  placeLabel,
  ROLE_ABOUT,
  ROLES,
  type Place,
  type Role,
} from '../model/roles'
import { WORDS } from '../model/words'
import { absoluteTime, formatDuration } from '../model/format'
import type { PaletteCommand, PaletteItem } from '../model/search'
import { aboutLinks, type Versions } from '../model/versions'
import { Account } from './Account'
import { ChatPanel } from './ChatPanel'
import { HealthDashboard } from './factory/Health'
import { SlotsPanel } from './factory/Slots'
import { runningTasks, slotQueue } from '../model/factory'
import {
  AgentIcon,
  BoardIcon,
  CodeIcon,
  CoinsIcon,
  DashboardIcon,
  HumanIcon,
  PulseIcon,
  ProblemIcon,
  ChevronDownIcon,
  CrossIcon,
  ExpandIcon,
  ExternalLinkIcon,
  InboxIcon,
  InfoIcon,
  LoopIcon,
  MenuIcon,
  MonitorIcon,
  MoonIcon,
  SearchIcon,
  ServerIcon,
  SettingsIcon,
  SidebarIcon,
  SunIcon,
} from './icons'
import { ConnectionStatus } from './Status'
import { VersionLine } from './Versions'
import { CommandPalette } from './ui/CommandPalette'
import { Drawer } from './ui/Drawer'
import { useLayer } from './ui/layer'
import { Menu } from './ui/Menu'
import { Modal } from './ui/Modal'
import { usePopover } from './ui/popover'
import { usePaletteShortcut } from './ui/shortcuts'
import './factory.css'
import './shell.css'
import { Button, ButtonLink, Kbd } from './ui/kit'

export interface ShellProps {
  url: UrlState
  area: Area
  setUrl: SetUrl
  connection: Connection
  /** The project's namespace the Overview, Loop and Problems areas show. */
  namespace?: string
  versions: Versions
  onSignOut: () => Promise<void>
  /** The projects to switch between, oldest first. */
  projects: { namespace: string; title: string }[]
  /** How many things wait on a person, once known: the count beside Needs you. */
  needsCount?: number
  /** The trouble and warning banners. */
  banners: ReactNode
  /** What each area but About shows; Kubernetes, for Advanced mode, may be left out. */
  areas: Record<'needs' | 'overview' | 'loop' | 'problems' | 'work' | 'factory', ReactNode> & { kubernetes?: ReactNode }
  /** The object page the URL names, for kinds that have one. */
  objectPage?: ReactNode
  /** The area's one primary action, such as New problem, in the top bar. */
  primaryAction?: ReactNode
  /** What Search or jump finds. */
  paletteItems: PaletteItem[]
  /** The objects Search or jump finds are still loading. */
  paletteLoading?: boolean
  /** Opens what a Search or jump action names, such as the New problem form. */
  onPaletteCommand?: (command: PaletteCommand) => void
  /** The project's Chat, on About and in Settings; unset when its namespace has none. */
  chat?: Chat
  /** The failed read of the Chats, if it failed. */
  chatTroubles?: Trouble[]
}

/** Leaves an object page and the area's tab: the area alone. */
const AREA_ONLY: Partial<UrlState> = {
  ns: undefined,
  kind: undefined,
  name: undefined,
  full: undefined,
  tab: undefined,
}
/** Closes the object in the drawer; the area and its tab stay. */
const NO_OBJECT: Partial<UrlState> = { ns: undefined, kind: undefined, name: undefined, full: undefined }

const AREA_ICONS: Record<Area, (props: { size?: number }) => ReactNode> = {
  needs: InboxIcon,
  overview: DashboardIcon,
  loop: LoopIcon,
  problems: ProblemIcon,
  work: BoardIcon,
  factory: ServerIcon,
  kubernetes: CodeIcon,
  about: InfoIcon,
}

/** The icons of the roles' places that are not one of today's areas. */
const PLACE_ICONS: Record<string, (props: { size?: number }) => ReactNode> = {
  apps: ProblemIcon,
  decisions: InboxIcon,
  health: PulseIcon,
  agents: AgentIcon,
  cost: CoinsIcon,
}

/** Below this width the sidebar is a drawer behind the menu button. */
const PHONE = '(max-width: 767px)'

/** Whether the page runs on a Mac, for the shortcut's label. */
function onMac(): boolean {
  return typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)
}

export function Shell({
  url,
  area,
  setUrl,
  connection,
  namespace,
  versions,
  onSignOut,
  projects,
  needsCount,
  banners,
  areas,
  objectPage,
  primaryAction,
  paletteItems,
  paletteLoading,
  onPaletteCommand,
  chat,
  chatTroubles,
}: ShellProps) {
  const prefs = usePrefs()
  const [advanced] = useAdvanced()
  const groups = navigationOf(prefs.role, advanced)
  const here = currentPlace(groups, area, url.tab)
  const phone = useMediaQuery(PHONE)
  const [navOpen, setNavOpen] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const sidebar = useRef<HTMLDivElement>(null)
  const navShown = phone && navOpen
  useLayer(navShown, sidebar, () => setNavOpen(false))
  usePaletteShortcut(() => setPaletteOpen(true))

  const object = url.kind && url.name ? { ns: url.ns, kind: url.kind, name: url.name } : undefined
  const fullPage = Boolean(object && url.full)
  const collapsed = !phone && prefs.sidebar === 'collapsed'
  const scope = fullPage ? object!.ns : inNamespace(area) ? namespace : area === 'about' ? undefined : ''
  const projectTitle = projects.find((p) => p.namespace === namespace)?.title ?? namespace

  const go = (next: Partial<UrlState>) => {
    setUrl(next)
    setNavOpen(false)
    if (!next.kind || next.full) window.scrollTo(0, 0)
  }
  const closeObject = () => setUrl(NO_OBJECT)
  const pickProject = (ns: string) => go({ ...AREA_ONLY, project: ns, area: inNamespace(area) ? area : 'overview' })
  // A role chosen, from the switcher or the first visit's question, lands on its home.
  const pickRole = (role: Role) => {
    setPref('role', role)
    const home = homeOf(role)
    go({ ...AREA_ONLY, area: home.area, tab: home.tab })
  }

  const body = fullPage ? (
    (objectPage ?? <ObjectPlaceholder {...object!} />)
  ) : area === 'about' ? (
    <AboutArea versions={versions} chat={chat} chatTroubles={chatTroubles} />
  ) : area === 'kubernetes' ? (
    advanced ? (
      areas.kubernetes
    ) : (
      <AdvancedOff onTurnOn={() => setPref('advanced', 'on')} />
    )
  ) : (
    areas[area]
  )

  return (
    <div className={`app shell${collapsed ? ' sidebar-collapsed' : ''}${navShown ? ' nav-open' : ''}`}>
      <a className="skip-link" href="#content">
        Skip to content
      </a>
      <div
        id="sidebar"
        ref={sidebar}
        className="sidebar"
        // On a phone, open over the page, it is a dialog.
        {...(navShown ? { role: 'dialog', 'aria-modal': true, 'aria-label': 'Navigation' } : {})}
      >
        <div className="sidebar-head">
          {projects.length > 0 ? (
            <ProjectSwitcher projects={projects} namespace={namespace} onPick={pickProject} />
          ) : (
            <div className="brand">
              <BrandMark />
              <span className="brand-name">thopus</span>
            </div>
          )}
          {phone ? (
            <button
              type="button"
              className="icon-button sidebar-close"
              aria-label="Close navigation"
              onClick={() => setNavOpen(false)}
            >
              <CrossIcon size={16} />
            </button>
          ) : null}
        </div>
        <RoleSwitcher role={isRole(prefs.role) ? prefs.role : undefined} onPick={pickRole} />
        <SearchButton
          className="sidebar-search"
          title={collapsed ? 'Search or jump' : undefined}
          onOpen={() => {
            setNavOpen(false)
            setPaletteOpen(true)
          }}
        />
        <nav className="sidebar-nav" aria-label="Areas">
          {groups.map((group, i) => (
            <NavGroup key={group.label ?? i} label={group.label}>
              {group.places.map((p) => (
                <NavLink
                  key={p.key}
                  place={p}
                  current={p === here}
                  fullPage={fullPage}
                  count={p.area === 'needs' ? needsCount : undefined}
                  collapsed={collapsed}
                  onGo={() => go({ ...AREA_ONLY, area: p.area, tab: p.tab })}
                  same={p === here && !object && (p.tab === undefined || p.tab === url.tab)}
                />
              ))}
            </NavGroup>
          ))}
          <ul className="nav-list nav-bottom">
            {AREAS.filter((a) => a.group === 'bottom').map((a) => (
              <NavLink
                key={a.key}
                place={{ key: a.key, label: a.label, about: a.about, area: a.key }}
                current={a.key === area}
                fullPage={fullPage}
                collapsed={collapsed}
                onGo={() => go({ area: a.key, ...AREA_ONLY })}
                same={a.key === area && !object}
              />
            ))}
            <li>
              <button
                type="button"
                className="nav-link"
                title={collapsed ? 'Settings' : undefined}
                onClick={() => {
                  setNavOpen(false)
                  setSettingsOpen(true)
                }}
              >
                <SettingsIcon size={16} />
                <span className="nav-label">Settings</span>
              </button>
            </li>
          </ul>
        </nav>
        <footer className="sidebar-foot">
          <VersionLine versions={versions} compact />
          {phone ? null : (
            <button
              type="button"
              className="icon-button sidebar-toggle"
              aria-label={collapsed ? 'Expand the sidebar' : 'Collapse the sidebar'}
              title={collapsed ? 'Expand the sidebar' : 'Collapse the sidebar'}
              aria-expanded={!collapsed}
              aria-controls="sidebar"
              onClick={() => setPref('sidebar', collapsed ? 'expanded' : 'collapsed')}
            >
              <SidebarIcon size={16} />
            </button>
          )}
        </footer>
      </div>
      {navShown ? <div className="nav-backdrop" onClick={() => setNavOpen(false)} aria-hidden="true" /> : null}

      <div className="shell-main">
        <header className="topbar">
          <button
            type="button"
            className="icon-button topbar-menu"
            aria-label="Open navigation"
            aria-expanded={navShown}
            aria-controls="sidebar"
            onClick={() => setNavOpen(true)}
          >
            <MenuIcon size={18} />
          </button>
          <Crumbs
            area={area}
            label={placeLabel(prefs.role, advanced, area, url.tab)}
            project={projectTitle}
            object={fullPage ? object : undefined}
          />
          <div className="topbar-tools">
            {url.demo ? <DemoChip /> : null}
            <Freshness connection={connection} scope={scope} />
            <SearchButton className="topbar-search" compact onOpen={() => setPaletteOpen(true)} />
            {fullPage ? null : primaryAction}
            <ThemeToggle />
            <Account onSignOut={onSignOut} />
          </div>
        </header>
        {banners}
        {prefs.role === 'unset' ? <RoleQuestion onPick={pickRole} onLater={() => setPref('role', 'later')} /> : null}
        <main id="content" className={`content${fullPage ? ' content-object' : ''}`} tabIndex={-1}>
          {body}
        </main>
      </div>

      {object && !fullPage ? (
        <Drawer
          open
          onClose={closeObject}
          label={`${object.kind} ${object.name}`}
          contentKey={`${object.ns}/${object.kind}/${object.name}`}
          actions={
            <ButtonLink
              variant="ghost"
              size="s"
              className="drawer-full"
              href={hrefFor({ ...object, full: true })}
              icon={<ExpandIcon size={14} />}
            >
              Open full page
            </ButtonLink>
          }
        >
          {objectPage ?? <ObjectPlaceholder {...object} />}
        </Drawer>
      ) : null}
      <SettingsModal
        open={settingsOpen}
        onClose={() => setSettingsOpen(false)}
        chat={chat}
        chatTroubles={chatTroubles}
      />
      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        items={paletteItems}
        scope={inNamespace(area) && namespace ? { namespace, title: projectTitle ?? namespace } : undefined}
        loading={paletteLoading}
        shortcut={onMac() ? '⌘K' : 'Ctrl K'}
        onPick={(item) => (item.command ? onPaletteCommand?.(item.command) : go(item.target))}
      />
    </div>
  )
}

/** A click the page handles itself; with a modifier or another button, the browser opens the link. */
function plainClick(e: MouseEvent) {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}

function NavGroup({ label, children }: { label?: string; children: ReactNode }) {
  const id = useId()
  return (
    <div className="nav-group">
      {label ? (
        <div className="nav-group-label" id={id}>
          {label}
        </div>
      ) : null}
      <ul className="nav-list" aria-labelledby={label ? id : undefined}>
        {children}
      </ul>
    </div>
  )
}

function NavLink({
  place,
  current,
  fullPage,
  count,
  collapsed,
  onGo,
  same,
}: {
  place: Place
  current: boolean
  fullPage: boolean
  count?: number
  collapsed: boolean
  onGo: () => void
  /** The area is on screen with nothing over it: a click adds no history entry. */
  same: boolean
}) {
  const Icon = PLACE_ICONS[place.key] ?? AREA_ICONS[place.area]
  return (
    <li>
      <a
        className="nav-link"
        href={hrefFor({ ...AREA_ONLY, area: place.area, tab: place.tab })}
        title={collapsed ? place.label : place.about}
        // The area under an object's full page is where you are, not the page itself.
        aria-current={current ? (fullPage ? 'true' : 'page') : undefined}
        onClick={(e) => {
          if (!plainClick(e)) return
          e.preventDefault()
          if (!same) onGo()
        }}
      >
        <Icon size={16} />
        <span className="nav-label">{place.label}</span>
        {count ? (
          <span className="nav-count count">
            <span className="visually-hidden">, </span>
            {count}
            <span className="visually-hidden"> waiting</span>
          </span>
        ) : null}
      </a>
    </li>
  )
}

/**
 * The role switcher, at the top of the sidebar under the project (decision 9):
 * the three roles, each with what it is for; picking one opens its home.
 * Anyone picks any role (D6).
 */
function RoleSwitcher({ role, onPick }: { role?: Role; onPick: (role: Role) => void }) {
  const shown = role ? WORDS.roles[role] : 'Pick a role'
  return (
    <div className="role-switcher">
      <Menu
        label="Roles"
        buttonClassName="role-button"
        button={
          <>
            <HumanIcon size={16} />
            <span className="role-text">
              <span className="role-caption">{WORDS.role}</span> <span className="role-title">{shown}</span>
              <span className="visually-hidden">. Switch role</span>
            </span>
            <ChevronDownIcon size={16} />
          </>
        }
        items={ROLES.map((r) => ({
          id: r,
          label: WORDS.roles[r],
          hint: ROLE_ABOUT[r],
          checked: r === role,
          onSelect: () => onPick(r),
        }))}
      />
    </div>
  )
}

/**
 * The first visit's question (decision 9): which role, once. Until it is
 * answered, or put off with Not now, the sidebar lists today's areas.
 */
function RoleQuestion({ onPick, onLater }: { onPick: (role: Role) => void; onLater: () => void }) {
  const id = useId()
  return (
    <section className="role-question" aria-labelledby={id}>
      <div className="role-question-head">
        <p className="role-question-title" id={id}>
          What do you come to thopus for?
        </p>
        <p className="role-question-hint">
          Each role has its own places and home. Anyone can take any role and switch at the top of the sidebar.
        </p>
      </div>
      <ul className="role-choices">
        {ROLES.map((r) => (
          <li key={r}>
            <button type="button" className="role-choice" onClick={() => onPick(r)}>
              <span className="role-choice-name">{WORDS.roles[r]}</span>
              <span className="role-choice-about">{ROLE_ABOUT[r]}</span>
            </button>
          </li>
        ))}
      </ul>
      <Button variant="ghost" size="s" className="role-later" onClick={onLater}>
        Not now
      </Button>
    </section>
  )
}

/** Advanced ▸ Kubernetes by address while Advanced mode is off: says so, and turns it on (D1, D6). */
function AdvancedOff({ onTurnOn }: { onTurnOn: () => void }) {
  return (
    <div className="shell-page">
      <section className="panel">
        <h1 className="panel-title">{WORDS.kubernetes}</h1>
        <p className="panel-text">
          This page shows the factory&apos;s Kubernetes objects. It is part of {WORDS.advancedMode}, which is off in
          this browser. Anyone can turn it on, here or in Settings.
        </p>
        <Button variant="secondary" size="s" onClick={onTurnOn}>
          Turn on {WORDS.advancedMode}
        </Button>
      </section>
    </div>
  )
}

/** The project the areas of one project show, and the others to switch to. */
function ProjectSwitcher({
  projects,
  namespace,
  onPick,
}: {
  projects: { namespace: string; title: string }[]
  namespace?: string
  onPick: (ns: string) => void
}) {
  const current = projects.find((p) => p.namespace === namespace)
  const title = current?.title ?? namespace ?? 'Pick a project'
  return (
    <div className="project-switcher">
      <Menu
        label="Projects"
        buttonClassName="project-button"
        // The name is what the button shows, so it holds its visible text (WCAG 2.5.3);
        // folded to the rail, the text stays for screen readers and the tooltip.
        button={
          <>
            <BrandMark />
            <span className="project-text">
              <span className="visually-hidden">Project: </span>
              <span className="project-title">{title}</span>{' '}
              <span className="project-caption">thopus · {namespace ?? 'no project'}</span>
              <span className="visually-hidden">. Switch project</span>
            </span>
            <ChevronDownIcon size={16} />
          </>
        }
        items={projects.map((p) => ({
          id: p.namespace,
          label: p.title,
          hint: p.namespace,
          checked: p.namespace === namespace,
          onSelect: () => onPick(p.namespace),
        }))}
      />
    </div>
  )
}

/**
 * Where you are, as the top bar's breadcrumb (Figma's Top bar, the UX review's
 * R-013 and R-025): the scope, then the area, then an object's full page. The
 * scope is the project for an area of one project, All projects for one that
 * shows every project, and nothing for About. Every segment but the last is a
 * link where it leads somewhere; the last is where you are.
 */
function Crumbs({
  area,
  label,
  project,
  object,
}: {
  area: Area
  /** The role's word for the place, such as Decisions, else the area's name. */
  label: string
  project?: string
  object?: { ns?: string; kind: string; name: string }
}) {
  const scope = crumbScope(area, project)
  return (
    <nav className="topbar-crumbs" aria-label="You are here">
      <ol>
        {scope ? <li className="crumb crumb-scope">{scope}</li> : null}
        <li className="crumb">
          {object ? (
            <a href={hrefFor({ area, ...NO_OBJECT })}>{label}</a>
          ) : (
            <span className="crumb-current" aria-current="page">
              {label}
            </span>
          )}
        </li>
        {object ? (
          <li className="crumb">
            <span className="crumb-current" aria-current="page">
              {object.kind} <span className="mono">{object.name}</span>
            </span>
          </li>
        ) : null}
      </ol>
    </nav>
  )
}

/** Says, compactly, that the page shows demo data; its popover says what that means and how to leave. */
function DemoChip() {
  const id = useId()
  const [open, setOpen] = useState(false)
  const wrapper = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  usePopover(open, () => setOpen(false), wrapper, button)
  return (
    <div className="demo-chip" ref={wrapper}>
      <button
        ref={button}
        type="button"
        className="status status-demo"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        title="Built-in example data, not a cluster. Nothing here is live."
        onClick={() => setOpen((o) => !o)}
      >
        <span className="status-dot" aria-hidden="true" />
        Demo data
      </button>
      {open ? (
        <div className="popover demo-popover" id={id}>
          <p>
            <strong>Demo mode.</strong> You are looking at built-in example data, not a cluster. Nothing here is live.
          </p>
          <ButtonLink href="?" className="demo-leave">
            Leave demo
          </ButtonLink>
        </div>
      ) : null}
    </div>
  )
}

/**
 * How fresh the page is: the connection, when the data last changed, and the
 * namespace in view. `scope` is a namespace, '' for every namespace, or
 * undefined where the area shows none. In demo mode the demo chip speaks for
 * the connection.
 */
function Freshness({ connection, scope }: { connection: Connection; scope?: string }) {
  const demo = connection.phase === 'demo'
  return (
    <div className="freshness">
      {demo ? null : <ConnectionStatus connection={connection} />}
      <span className="freshness-detail">
        {connection.updatedAt ? (
          <span>
            Updated <Ago at={connection.updatedAt} />
          </span>
        ) : demo ? null : (
          <span>Not loaded yet</span>
        )}
        {scope === undefined ? null : scope ? (
          <span>
            Namespace <code>{scope}</code>
          </span>
        ) : (
          <span>All namespaces</span>
        )}
      </span>
    </div>
  )
}

/** "just now", "12 s ago": the one part of the line that follows the clock. */
function Ago({ at }: { at: number }) {
  const now = useNow()
  const ms = now - at
  return (
    <time dateTime={new Date(at).toISOString()} title={absoluteTime(at)}>
      {ms < 1000 ? 'just now' : `${formatDuration(ms)} ago`}
      <span className="visually-hidden"> ({absoluteTime(at)})</span>
    </time>
  )
}

/** thopus's mark, as Figma's Logo: a "t" on the primary action's colour. Decoration only. */
function BrandMark() {
  return <span className="brand-mark" aria-hidden="true" />
}

/**
 * Search or jump: in the sidebar under the project, as Figma draws it, with its
 * shortcut; on a phone, where the sidebar hides, an icon in the top bar.
 */
function SearchButton({
  className,
  compact,
  title,
  onOpen,
}: {
  className: string
  compact?: boolean
  title?: string
  onOpen: () => void
}) {
  const shortcut = onMac() ? '⌘K' : 'Ctrl K'
  return (
    <button
      type="button"
      className={`search-button ${className}`}
      onClick={onOpen}
      title={title}
      aria-keyshortcuts="Meta+K Control+K /"
      // The name holds all the button shows, its shortcut too (WCAG 2.5.3, label in name).
      aria-label={`Search or jump ${shortcut}`}
    >
      <SearchIcon size={16} />
      {compact ? null : (
        <>
          <span className="search-label" aria-hidden="true">
            Search or jump
          </span>{' '}
          <Kbd className="search-kbd" hidden>
            {shortcut}
          </Kbd>
        </>
      )}
    </button>
  )
}

const THEME_ICONS: Record<ThemeChoice, (props: { size?: number }) => ReactNode> = {
  system: MonitorIcon,
  light: SunIcon,
  dark: MoonIcon,
}

/** The top bar's theme button: says the theme chosen, and goes to the next. */
export function ThemeToggle() {
  const { theme } = usePrefs()
  const dark = usePrefersDark()
  const next = nextTheme(theme)
  const shown = theme === 'system' ? ` (${resolveTheme(theme, dark)} now)` : ''
  const label = `Theme: ${THEME_LABELS[theme]}${shown}. Switch to ${THEME_LABELS[next]}`
  const Icon = THEME_ICONS[theme]
  return (
    <button
      type="button"
      className="icon-button theme-toggle"
      aria-label={label}
      title={label}
      onClick={() => setPref('theme', next)}
    >
      <Icon size={16} />
    </button>
  )
}

function Segmented<T extends string>({
  legend,
  hint,
  name,
  value,
  options,
  onChange,
  autoFocus,
}: {
  legend: string
  hint: string
  name: string
  value: T
  options: { value: T; label: string; icon?: ReactNode }[]
  onChange: (value: T) => void
  autoFocus?: boolean
}) {
  return (
    <fieldset className="setting">
      <legend className="setting-legend">{legend}</legend>
      <p className="setting-hint">{hint}</p>
      <div className="segmented">
        {options.map((o) => (
          <label key={o.value} className="segment">
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
              data-autofocus={autoFocus && o.value === value ? true : undefined}
            />
            <span className="segment-face">
              {o.icon}
              {o.label}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/**
 * Settings: the theme, the density, how the sidebar opens and Advanced mode,
 * kept in this browser; and the project's Chat, read only.
 */
export function SettingsModal({
  open,
  onClose,
  chat,
  chatTroubles,
}: {
  open: boolean
  onClose: () => void
  chat?: Chat
  chatTroubles?: Trouble[]
}) {
  const prefs = usePrefs()
  return (
    <Modal open={open} onClose={onClose} title="Settings" description="Kept in this browser only." size="narrow">
      <Segmented<ThemeChoice>
        legend="Appearance"
        hint="System follows your device's light or dark setting."
        name="theme"
        value={prefs.theme}
        autoFocus
        options={[
          { value: 'system', label: 'System', icon: <MonitorIcon size={15} /> },
          { value: 'light', label: 'Light', icon: <SunIcon size={15} /> },
          { value: 'dark', label: 'Dark', icon: <MoonIcon size={15} /> },
        ]}
        onChange={(v) => setPref('theme', v)}
      />
      <Segmented<Density>
        legend="Density"
        hint="Compact fits more on the screen."
        name="density"
        value={prefs.density}
        options={[
          { value: 'comfortable', label: 'Comfortable' },
          { value: 'compact', label: 'Compact' },
        ]}
        onChange={(v) => setPref('density', v)}
      />
      <Segmented<SidebarState>
        legend="Sidebar"
        hint="How the sidebar opens on a wide screen; its button changes it too."
        name="sidebar"
        value={prefs.sidebar}
        options={[
          { value: 'expanded', label: 'Expanded' },
          { value: 'collapsed', label: 'Icons only' },
        ]}
        onChange={(v) => setPref('sidebar', v)}
      />
      <Segmented<AdvancedState>
        legend={WORDS.advancedMode}
        hint="Shows Kubernetes: the Operator's navigation gains Advanced ▸ Kubernetes. Open to anyone."
        name="advanced"
        value={prefs.advanced}
        options={[
          { value: 'off', label: 'Off' },
          { value: 'on', label: 'On' },
        ]}
        onChange={(v) => setPref('advanced', v)}
      />
      <ChatPanel chat={chat} troubles={chatTroubles} />
    </Modal>
  )
}

/** The versions running, what the page can change, where to read about them, and the project's Chat. */
function AboutArea({ versions, chat, chatTroubles }: { versions: Versions; chat?: Chat; chatTroubles?: Trouble[] }) {
  const acts = useActs()
  const links = aboutLinks(versions)
  return (
    <div className="shell-page">
      <section className="panel about">
        <h1 className="panel-title">About this factory</h1>
        <p className="panel-text about-text">
          This page reads the thopus resources in the cluster and updates as they change.{' '}
          {acts === 'none'
            ? 'It can change only three things: create a Problem from an app idea, add a prompt to a Problem, and pause or resume a Problem.'
            : "With actions on, it also changes Problem and Crew settings, retries a Unit, reruns a release, starts a Task and moves a Standard's template ref."}{' '}
          The cluster decides what it accepts.
        </p>
        <dl className="facts about-versions">
          <dt>UI</dt>
          <dd>{versions.ui}</dd>
          <dt>Operator</dt>
          <dd>{versions.operator ?? 'unknown'}</dd>
          <dt>Chart</dt>
          <dd>{versions.chart ?? 'unknown'}</dd>
          <dt>API</dt>
          <dd>{versions.api}</dd>
        </dl>
        <ul className="about-links">
          <li>
            <ExternalLink href={links.docs}>The design: what the factory does, and why</ExternalLink>
          </li>
          <li>
            <ExternalLink href={links.releaseNotes}>Release notes</ExternalLink>
          </li>
          <li>
            <ExternalLink href={links.repo}>The repository</ExternalLink>
          </li>
        </ul>
        <ChatPanel chat={chat} troubles={chatTroubles} />
      </section>
    </div>
  )
}

function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noreferrer">
      {children} <ExternalLinkIcon size={12} />
    </a>
  )
}

/** The page of a kind the UI shows no page for, such as a link typed by hand. */
function ObjectPlaceholder({ ns, kind, name }: { ns?: string; kind: string; name: string }) {
  return (
    <div className="shell-page">
      <section className="panel">
        <div className="eyebrow">
          {kind}
          {ns ? ` · ${ns}` : ''}
        </div>
        <h1 className="panel-title">{name}</h1>
        <p className="panel-text">The UI has no page for a {kind}.</p>
      </section>
    </div>
  )
}

/** The factory's health and agent slots: the Factory area, a dashboard grid. */
export function FactoryArea({
  data,
  connection,
  health,
  healthLoaded,
  healthTroubles,
  onSelectTask,
}: {
  data: FactoryData
  connection: Connection
  health?: FactoryHealth
  healthLoaded: boolean
  healthTroubles: Trouble[]
  onSelectTask: (key: string) => void
}) {
  const now = useNow()
  const queue = slotQueue(data.tasks)
  const oldest = queue.reduce<number | undefined>((most, t) => {
    const since = Date.parse(t.status?.slotWaitSince ?? '')
    return Number.isNaN(since) ? most : Math.max(most ?? 0, now - since)
  }, undefined)
  return (
    <div className="shell-page">
      <HealthDashboard
        health={health}
        loaded={healthLoaded}
        troubles={healthTroubles}
        now={now}
        slotUse={{
          loaded: readOf(connection, RESOURCES.tasks),
          running: runningTasks(data.tasks).length,
          queued: queue.length,
          oldestWaitMs: oldest,
        }}
        slots={
          <SlotsPanel
            tasks={data.tasks}
            loaded={readOf(connection, RESOURCES.tasks)}
            troubles={troublesOf(connection, RESOURCES.tasks)}
            health={health}
            now={now}
            onSelectTask={onSelectTask}
          />
        }
      />
    </div>
  )
}
