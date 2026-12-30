// What Settings and Account settings share (#933): the page's head, the list
// of its sections, a section's card, and how a section without a form says who
// changes it. A section asks the person to sign in with SignInButton, where
// its own button would be.

import { useEffect, useId, useRef, type ReactNode } from 'react'
import { hrefFor } from '../../lib/hooks'
import type { Section } from '../../model/areas'
import { cx } from '../ui/kitClasses'
import { ExternalLinkIcon } from '../icons'
import '../factory.css'
import '../operator.css'
import './settings.css'

export function SettingsPage<K extends string>({
  area,
  title,
  about,
  sections,
  current,
  notes = {},
  children,
}: {
  area: 'settings' | 'account'
  title: string
  about: string
  sections: Section<K>[]
  current: K
  /** Said beside a section's name in the list, such as "3 left". */
  notes?: Partial<Record<K, string>>
  children: ReactNode
}) {
  // On a phone the list scrolls sideways: bring the section on screen into it.
  const nav = useRef<HTMLElement>(null)
  useEffect(() => {
    const link = nav.current?.querySelector<HTMLElement>('[aria-current]')
    if (nav.current && link) nav.current.scrollLeft = link.offsetLeft - nav.current.offsetLeft - 16
  }, [current])
  return (
    <>
      <header className="work-head">
        <h1 className="work-title">{title}</h1>
        <p className="work-desc">{about}</p>
      </header>
      <div className="settings-page">
        <nav ref={nav} className="settings-nav" aria-label={`${title}: sections`}>
          <ul>
            {sections.map((s) => (
              <li key={s.key}>
                <a
                  href={hrefFor({ area, tab: s.key, kind: undefined, name: undefined, ns: undefined, full: undefined })}
                  aria-current={s.key === current ? 'true' : undefined}
                >
                  <span>{s.label}</span>
                  {notes[s.key] ? <span className="settings-nav-note">{notes[s.key]}</span> : null}
                </a>
              </li>
            ))}
          </ul>
        </nav>
        <div className="settings-body">{children}</div>
      </div>
    </>
  )
}

/** A section's card. */
export function SettingsCard({
  id,
  title,
  about,
  small,
  className,
  children,
}: {
  id?: string
  title: string
  about?: ReactNode
  /** A card under the section's own, such as a form: its title is a step smaller. */
  small?: boolean
  className?: string
  children?: ReactNode
}) {
  const titleId = useId()
  return (
    <section className={cx('panel', 'settings-card', className)} id={id} aria-labelledby={titleId}>
      <h2 className={cx('panel-title', small && 'small-title')} id={titleId}>
        {title}
      </h2>
      {about ? <p className="panel-caption">{about}</p> : null}
      {children}
    </section>
  )
}

/** How a section without a form is changed today, and the guide that says how. */
export function HowToChange({ guide, children }: { guide: string; children: ReactNode }) {
  return (
    <p className="settings-how">
      {children}{' '}
      <a href={guide} target="_blank" rel="noreferrer">
        Read how <ExternalLinkIcon size={12} />
      </a>
    </p>
  )
}

/** A name, what it is now, and what the person can do about it. */
export function SettingRow({
  label,
  action,
  children,
  below,
}: {
  label: string
  action?: ReactNode
  children: ReactNode
  /** Opened under the row, such as the choices of a preference. */
  below?: ReactNode
}) {
  return (
    <li className="setting-row">
      <div className="setting-row-line">
        <span className="setting-row-label">{label}</span>
        <span className="setting-row-value">{children}</span>
        {action ? <span className="setting-row-action">{action}</span> : null}
      </div>
      {below}
    </li>
  )
}
