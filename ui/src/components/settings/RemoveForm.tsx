// The second click of a removal in Settings and Account settings (#983, #994). It can't be undone, so
// the person first reads what stops, what is lost and what stays. While something uses the entry
// there is no button: the list names it, and goes as the page sees it go. The server looks again.

import { usesOf, type UseLists } from '../../../settings-uses.mjs'
import type { Agent, Chat, DeployTarget, GitProvider } from '../../k8s/types'
import { usedAs, type Removal } from '../../model/removal'
import { pageHref } from '../objects/links'
import { SettingForm } from './SettingForm'
import type { SettingsAccess } from './useSettings'

export function RemoveForm({
  removal,
  entry,
  data,
  access,
  onClose,
}: {
  removal: Removal
  /** The one the person pressed at: its settings as they were go along. */
  entry: Chat | DeployTarget | GitProvider | Agent
  data: UseLists
  access: SettingsAccess
  onClose: (said?: string) => void
}) {
  const { name, namespace = '' } = entry.metadata
  const { kind, title, facts, first, sendLabel, sendingLabel, done } = removal
  const uses = usesOf(kind === 'outside-agents' ? 'agents' : kind, namespace, name, data)
  return (
    <SettingForm
      title={title}
      about={uses.length ? 'It can’t be removed now, as it is still used:' : 'This can’t be undone.'}
      fields={() => []}
      send={() => access.writer.remove(kind, entry)}
      sendLabel={sendLabel}
      sendingLabel={sendingLabel}
      sendVariant="danger"
      blocked={uses.length > 0}
      onDone={() => onClose(done)}
      onCancel={() => onClose()}
    >
      {uses.length ? (
        <>
          <ul className="settings-uses">
            {uses.map((u) => {
              const { before, after } = usedAs(u)
              const href = pageHref(namespace, u.kind, u.name)
              return (
                <li key={`${u.kind}/${u.name}`}>
                  {before}
                  {href ? <a href={href}>{u.title}</a> : u.title}
                  {after}
                </li>
              )
            })}
          </ul>
          <p className="panel-text">{first}</p>
        </>
      ) : (
        <dl className="settings-removal">
          {facts.map((f) => (
            <div key={f.label}>
              <dt>{f.label}</dt>
              <dd>{f.text}</dd>
            </div>
          ))}
        </dl>
      )}
    </SettingForm>
  )
}
