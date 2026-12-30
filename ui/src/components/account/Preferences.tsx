// Preferences: the role, the appearance, the density, the sidebar and Advanced
// mode, kept in this browser (lib/prefs.ts). Each row says what is chosen;
// Change opens the choices under it.

import { useState, type ReactNode } from 'react'
import { setPref, usePrefs, type Density, type SidebarState, type ThemeChoice } from '../../lib/prefs'
import { homeOf, isRole, ROLES, type RoleChoice } from '../../model/roles'
import { WORDS } from '../../model/words'
import { MonitorIcon, MoonIcon, SunIcon } from '../icons'
import { SettingRow, SettingsCard } from '../settings/layout'
import { Button } from '../ui/kit'

type Open = 'role' | 'theme' | 'density' | 'sidebar'

const THEME_TEXT: Record<ThemeChoice, string> = { system: 'Same as this device', light: 'Light', dark: 'Dark' }
const DENSITY_TEXT: Record<Density, string> = {
  comfortable: 'Comfortable',
  compact: 'Compact: more fits on the screen',
}
const SIDEBAR_TEXT: Record<SidebarState, string> = { expanded: 'Expanded', collapsed: 'Icons only' }

export function Preferences({ id }: { id: string }) {
  const prefs = usePrefs()
  const [open, setOpen] = useState<Open>()
  const advanced = prefs.advanced === 'on'
  const row = (key: Open, label: string, value: string, choices: ReactNode) => (
    <SettingRow
      label={label}
      action={
        <Button
          variant="secondary"
          size="s"
          aria-expanded={open === key}
          onClick={() => setOpen(open === key ? undefined : key)}
        >
          {open === key ? 'Close' : 'Change'}
          <span className="visually-hidden"> {label}</span>
        </Button>
      }
      below={open === key ? choices : undefined}
    >
      {value}
    </SettingRow>
  )
  return (
    <SettingsCard id={id} title="Preferences" about="Kept in this browser only.">
      <ul className="setting-rows">
        {row(
          'role',
          WORDS.role,
          isRole(prefs.role)
            ? `${WORDS.roles[prefs.role]}: opens on ${homeOf(prefs.role).label}`
            : 'None: the sidebar lists every area',
          <Segmented<RoleChoice>
            legend={WORDS.role}
            name="role"
            value={prefs.role === 'unset' ? 'later' : prefs.role}
            options={[
              ...ROLES.map((r) => ({ value: r as RoleChoice, label: WORDS.roles[r] })),
              { value: 'later', label: 'None' },
            ]}
            onChange={(v) => setPref('role', v)}
          />,
        )}
        {row(
          'theme',
          'Appearance',
          THEME_TEXT[prefs.theme],
          <Segmented<ThemeChoice>
            legend="Appearance"
            name="theme"
            value={prefs.theme}
            options={[
              { value: 'system', label: 'System', icon: <MonitorIcon size={15} /> },
              { value: 'light', label: 'Light', icon: <SunIcon size={15} /> },
              { value: 'dark', label: 'Dark', icon: <MoonIcon size={15} /> },
            ]}
            onChange={(v) => setPref('theme', v)}
          />,
        )}
        {row(
          'density',
          'Density',
          DENSITY_TEXT[prefs.density],
          <Segmented<Density>
            legend="Density"
            name="density"
            value={prefs.density}
            options={[
              { value: 'comfortable', label: 'Comfortable' },
              { value: 'compact', label: 'Compact' },
            ]}
            onChange={(v) => setPref('density', v)}
          />,
        )}
        {row(
          'sidebar',
          'Sidebar',
          SIDEBAR_TEXT[prefs.sidebar],
          <Segmented<SidebarState>
            legend="Sidebar"
            name="sidebar"
            value={prefs.sidebar}
            options={[
              { value: 'expanded', label: 'Expanded' },
              { value: 'collapsed', label: 'Icons only' },
            ]}
            onChange={(v) => setPref('sidebar', v)}
          />,
        )}
        <SettingRow
          label={WORDS.advancedMode}
          action={
            <Button variant="secondary" size="s" onClick={() => setPref('advanced', advanced ? 'off' : 'on')}>
              Turn {advanced ? 'off' : 'on'}
              <span className="visually-hidden"> {WORDS.advancedMode}</span>
            </Button>
          }
        >
          {advanced ? 'On' : 'Off'}. It shows Kubernetes, at your own risk
        </SettingRow>
      </ul>
    </SettingsCard>
  )
}

function Segmented<T extends string>({
  legend,
  name,
  value,
  options,
  onChange,
}: {
  legend: string
  name: string
  value: T
  options: { value: T; label: string; icon?: ReactNode }[]
  onChange: (value: T) => void
}) {
  return (
    <fieldset className="setting">
      <legend className="visually-hidden">{legend}</legend>
      <div className="segmented">
        {options.map((o) => (
          <label key={o.value} className="segment">
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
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
