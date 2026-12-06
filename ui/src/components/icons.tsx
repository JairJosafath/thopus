// Small inline icons drawn with currentColor, so the UI needs no icon library.
//
// The Figma file's Icon/* set (Lucide, ISC) is drawn on a 16px grid with a 1.5
// stroke; those icons are copied from it path for path, and each says which
// Figma icon it is. The few the app needs that Figma has no icon for (theme,
// panels, the logo) are drawn on a 24px grid, stroked so they match at 16px.

import type { ReactNode, SVGProps } from 'react'

export type IconProps = SVGProps<SVGSVGElement> & { size?: number; title?: string }

function Icon({ size = 16, title, children, grid = 16, ...rest }: IconProps & { children: ReactNode; grid?: 16 | 24 }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${grid} ${grid}`}
      fill="none"
      stroke="currentColor"
      strokeWidth={grid === 16 ? 1.5 : 2.25}
      strokeLinecap="round"
      strokeLinejoin="round"
      role={title ? 'img' : undefined}
      aria-hidden={title ? undefined : true}
      {...rest}
    >
      {title ? <title>{title}</title> : null}
      {children}
    </svg>
  )
}

/** Figma Icon/bot: an AI agent at work. */
export function AgentIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M8 5.333V2.667H5.333" />
      <path d="M4 5.333h8c.736 0 1.333.597 1.333 1.334V12c0 .736-.597 1.333-1.333 1.333H4A1.333 1.333 0 0 1 2.667 12V6.667c0-.737.597-1.334 1.333-1.334Z" />
      <path d="M1.333 9.333h1.334M13.333 9.333h1.334M10 8.667V10M6 8.667V10" />
    </Icon>
  )
}

/** Figma Icon/user: a human at work. */
export function HumanIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12.667 14v-1.333A2.667 2.667 0 0 0 10 10H6a2.667 2.667 0 0 0-2.667 2.667V14" />
      <circle cx="8" cy="4.667" r="2.667" />
    </Icon>
  )
}

/** Figma Icon/external-link. */
export function ExternalLinkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 2h4v4M6.667 9.333 14 2" />
      <path d="M12 8.667v4A1.333 1.333 0 0 1 10.667 14H3.333A1.333 1.333 0 0 1 2 12.667V5.333A1.333 1.333 0 0 1 3.333 4h4" />
    </Icon>
  )
}

/** Figma Icon/check. */
export function CheckIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M13.333 4 6 11.333 2.667 8" />
    </Icon>
  )
}

/** Figma Icon/x. */
export function CrossIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 4 4 12M4 4l8 8" />
    </Icon>
  )
}

/** Figma Icon/clock. */
export function ClockIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="8" cy="8" r="6.667" />
      <path d="M8 4v4l2.667 1.333" />
    </Icon>
  )
}

export function QuestionIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <circle cx="12" cy="12" r="9" />
      <path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6v.6" />
      <circle cx="12" cy="17" r="0.6" fill="currentColor" />
    </Icon>
  )
}

/** Figma Icon/alert: something failed or needs a look. */
export function AlertIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="8" cy="8" r="6.667" />
      <path d="M8 5.333V8M8 10.667h.007" />
    </Icon>
  )
}

/** A warning: the same mark as AlertIcon. */
export const WarningIcon = AlertIcon

export function ArrowRightIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.333 8h9.334M8 3.333 12.667 8 8 12.667" />
    </Icon>
  )
}

/** Figma Icon/arrow-up. */
export function ArrowUpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.333 8 8 3.333 12.667 8M8 12.667V3.333" />
    </Icon>
  )
}

/** Figma Icon/git-branch: a repository and its branches. */
export function RepoIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 2v8" />
      <circle cx="12" cy="4" r="2" />
      <circle cx="4" cy="12" r="2" />
      <path d="M12 6a6 6 0 0 1-6 6" />
    </Icon>
  )
}

/** The mark in the top bar: three nested boxes, for the C4 levels. */
export function LogoMark(props: IconProps) {
  return (
    <Icon {...props} grid={24} strokeWidth={1.8}>
      <rect x="2.5" y="2.5" width="19" height="19" rx="4" />
      <rect x="6.5" y="6.5" width="11" height="11" rx="2.5" />
      <rect x="10" y="10" width="4" height="4" rx="1" fill="currentColor" stroke="none" />
    </Icon>
  )
}

/** Figma Icon/search. */
export function SearchIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="7.333" cy="7.333" r="5.333" />
      <path d="M14 14l-2.867-2.867" />
    </Icon>
  )
}

export function MenuIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M2.667 4.667h10.666M2.667 8h10.666M2.667 11.333h10.666" />
    </Icon>
  )
}

/** Figma Icon/plus. */
export function PlusIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.333 8h9.334M8 3.333v9.334" />
    </Icon>
  )
}

export function SunIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2.5v2M12 19.5v2M4.6 4.6L6 6M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4L6 18M18 6l1.4-1.4" />
    </Icon>
  )
}

export function MoonIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />
    </Icon>
  )
}

/** The device's own setting: a screen. */
export function MonitorIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <rect x="3" y="4" width="18" height="12" rx="2" />
      <path d="M8 20h8M12 16v4" />
    </Icon>
  )
}

/** Figma Icon/settings: sliders. */
export function SettingsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 2.667H9.333M6.667 2.667H2M14 8H8M5.333 8H2M14 13.333h-3.333M8 13.333H2M9.333 1.333V4M5.333 6.667v2.666M10.667 12v2.667" />
    </Icon>
  )
}

export function InfoIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="8" cy="8" r="6.667" />
      <path d="M8 7.333v3.334M8 5.333h.007" />
    </Icon>
  )
}

/** A panel on the right of the page. */
export function PanelRightIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <rect x="3" y="4" width="18" height="16" rx="2.5" />
      <path d="M15 4v16" />
    </Icon>
  )
}

/** The sidebar: shown or folded to its icons. */
export function SidebarIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <rect x="3" y="4" width="18" height="16" rx="2.5" />
      <path d="M9 4v16" />
    </Icon>
  )
}

/** Figma Icon/chevron-down. */
export function ChevronDownIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 6l4 4 4-4" />
    </Icon>
  )
}

/** Figma Icon/chevron-right. */
export function ChevronRightIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M6 12l4-4-4-4" />
    </Icon>
  )
}

/** A page opened to its full width. */
export function ExpandIcon(props: IconProps) {
  return (
    <Icon {...props} grid={24}>
      <path d="M14 4h6v6M10 20H4v-6M20 4l-7 7M4 20l7-7" />
    </Icon>
  )
}

/** Figma Icon/inbox. Needs you: an inbox of what waits. */
export function InboxIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14.667 8h-4l-1.334 2H6.667L5.333 8h-4" />
      <path d="M3.633 3.407 1.333 8v4a1.333 1.333 0 0 0 1.334 1.333h10.666A1.333 1.333 0 0 0 14.667 12V8l-2.3-4.593a1.333 1.333 0 0 0-1.194-.74H4.827a1.333 1.333 0 0 0-1.194.74Z" />
    </Icon>
  )
}

/** Figma Icon/dashboard. */
export function DashboardIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="2" width="4.667" height="6" rx="0.667" />
      <rect x="9.333" y="2" width="4.667" height="3.333" rx="0.667" />
      <rect x="9.333" y="8" width="4.667" height="6" rx="0.667" />
      <rect x="2" y="10.667" width="4.667" height="3.333" rx="0.667" />
    </Icon>
  )
}

/** Figma Icon/loop. The Loop: a cycle. */
export function LoopIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M2 8a6 6 0 0 1 6-6 6.5 6.5 0 0 1 4.493 1.827L14 5.333" />
      <path d="M14 2v3.333h-3.333" />
      <path d="M14 8a6 6 0 0 1-6 6 6.5 6.5 0 0 1-4.493-1.827L2 10.667" />
      <path d="M5.333 10.667H2V14" />
    </Icon>
  )
}

/** Figma Icon/lightbulb. Problems: an idea. */
export function ProblemIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 9.333c.133-.666.467-1.133 1-1.666.667-.6 1-1.467 1-2.334a4 4 0 0 0-8 0c0 .667.133 1.467 1 2.334.467.466.867 1 1 1.666" />
      <path d="M6 12h4M6.667 14.667h2.666" />
    </Icon>
  )
}

/** Figma Icon/network. Story: the model's boxes and lines. */
export function StoryIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="10.667" y="10.667" width="4" height="4" rx="0.667" />
      <rect x="1.333" y="10.667" width="4" height="4" rx="0.667" />
      <rect x="6" y="1.333" width="4" height="4" rx="0.667" />
      <path d="M3.333 10.667v-2A.667.667 0 0 1 4 8h8a.667.667 0 0 1 .667.667v2M8 8V5.333" />
    </Icon>
  )
}

/** Figma Icon/kanban. Work: a board of columns. */
export function BoardIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 3.333v7.334M8 3.333v4M12 3.333v9.334" />
    </Icon>
  )
}

/** Figma Icon/activity. The factory: its health as a pulse. */
export function PulseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14.667 8H12l-2 6-4-12-2 6H1.333" />
    </Icon>
  )
}

/** Figma Icon/server. The factory's cluster. */
export function ServerIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="1.333" y="1.333" width="13.333" height="5.333" rx="1.333" />
      <rect x="1.333" y="9.333" width="13.333" height="5.333" rx="1.333" />
      <path d="M4 4h.007M4 12h.007" />
    </Icon>
  )
}

/** Figma Icon/rocket. Releases. */
export function RocketIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 11c-1 .84-1.333 3.333-1.333 3.333S4.16 14 5 13c.473-.56.467-1.42-.06-1.94A1.454 1.454 0 0 0 3 11Z" />
      <path d="M8 10 6 8a14.667 14.667 0 0 1 1.333-2.633 8.587 8.587 0 0 1 7.334-4.034c0 1.814-.52 5-4 7.334A14.9 14.9 0 0 1 8 10Z" />
      <path d="M6 8H2.667s.366-2.02 1.333-2.667c1.08-.72 3.333 0 3.333 0M8 10v3.333s2.02-.366 2.667-1.333c.72-1.08 0-3.333 0-3.333" />
    </Icon>
  )
}

/** Figma Icon/pull-request. */
export function PullRequestIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="2" />
      <circle cx="4" cy="4" r="2" />
      <path d="M8.667 4h2A1.333 1.333 0 0 1 12 5.333V10M4 6v8" />
    </Icon>
  )
}

/** Figma Icon/pause. */
export function PauseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="9.333" y="2.667" width="2.667" height="10.667" rx="0.667" />
      <rect x="4" y="2.667" width="2.667" height="10.667" rx="0.667" />
    </Icon>
  )
}

/** Figma Icon/play. */
export function PlayIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 2l9.333 6L4 14V2Z" />
    </Icon>
  )
}

/** Figma Icon/terminal. */
export function TerminalIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M2.667 11.333l4-4-4-4M8 12.667h5.333" />
    </Icon>
  )
}

/** Figma Icon/file-text. */
export function FileTextIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 1.333H4a1.333 1.333 0 0 0-1.333 1.334v10.666A1.333 1.333 0 0 0 4 14.667h8a1.333 1.333 0 0 0 1.333-1.334V4.667L10 1.333Z" />
      <path d="M9.333 1.333V4a1.333 1.333 0 0 0 1.334 1.333h2.666M6.667 6H5.333M10.667 8.667H5.333M10.667 11.333H5.333" />
    </Icon>
  )
}

/** Figma Icon/message. */
export function MessageIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 10a1.333 1.333 0 0 1-1.333 1.333h-8L2 14V3.333A1.333 1.333 0 0 1 3.333 2h9.334A1.333 1.333 0 0 1 14 3.333V10Z" />
    </Icon>
  )
}

/** Figma Icon/shield-check. */
export function ShieldCheckIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M13.333 8.667c0 3.333-2.333 5-5.106 5.966a.667.667 0 0 1-.447-.006C5 13.667 2.667 12 2.667 8.667V4a.667.667 0 0 1 .666-.667c1.334 0 3-.8 4.16-1.813a.78.78 0 0 1 1.014 0c1.166 1.02 2.826 1.813 4.16 1.813a.667.667 0 0 1 .666.667v4.667Z" />
      <path d="M6 8l1.333 1.333L10 6.667" />
    </Icon>
  )
}

/** Figma Icon/eye. */
export function EyeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M1.375 8.232a.667.667 0 0 1 0-.464 7.167 7.167 0 0 1 13.25 0 .667.667 0 0 1 0 .464 7.167 7.167 0 0 1-13.25 0Z" />
      <circle cx="8" cy="8" r="2" />
    </Icon>
  )
}

/** Figma Icon/code. */
export function CodeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10.667 12l4-4-4-4M5.333 4l-4 4 4 4" />
    </Icon>
  )
}

/** Figma Icon/filter. */
export function FilterIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14.667 2H1.333l5.334 6.307v4.36L9.333 14V8.307L14.667 2Z" />
    </Icon>
  )
}

/** Figma Icon/more. */
export function MoreIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="8" cy="8" r="0.667" />
      <circle cx="12.667" cy="8" r="0.667" />
      <circle cx="3.333" cy="8" r="0.667" />
    </Icon>
  )
}

/** Figma Icon/cpu. */
export function CpuIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2.667" y="2.667" width="10.667" height="10.667" rx="1.333" />
      <rect x="6" y="6" width="4" height="4" rx="0.667" />
      <path d="M10 1.333v1.334M10 13.333v1.334M1.333 10h1.334M1.333 6h1.334M13.333 10h1.334M13.333 6h1.334M6 1.333v1.334M6 13.333v1.334" />
    </Icon>
  )
}

/** Figma Icon/coins. */
export function CoinsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="5.333" cy="5.333" r="4" />
      <path d="M12.06 6.913a4 4 0 1 1-5.167 5.087M4.667 4h.666v2.667M11.14 9.253l.467.474-1.88 1.88" />
    </Icon>
  )
}

/** Figma Icon/loader: a busy spinner (turn it with CSS). */
export function LoaderIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 8a6 6 0 1 1-4.146-5.707" />
    </Icon>
  )
}
