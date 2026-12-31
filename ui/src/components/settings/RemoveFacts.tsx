// The second click of removing an app or a whole project (#994): what stops, what is lost and what stays, then
// its name to type, which the server compares too.

import { SettingsError } from '../../k8s/settings'
import type { Facts } from '../../model/removal'
import { FactsList } from './FactsList'
import { SettingForm } from './SettingForm'

export function RemoveFacts({
  facts,
  name,
  send,
  onClose,
}: {
  facts: Facts
  /** What the person types. */
  name: string
  send: (typed: string) => Promise<void>
  onClose: (said?: string) => void
}) {
  return (
    <SettingForm
      title={facts.title}
      about="This can’t be undone."
      fields={() => [{ key: 'name', label: `Type ${name} to remove it` }]}
      send={async (values) => {
        if (values.name !== name) throw new SettingsError(422, `That isn’t its name. Type ${name} to remove it`, 'form')
        await send(values.name)
      }}
      sendLabel={facts.sendLabel}
      sendingLabel={facts.sendingLabel}
      sendVariant="danger"
      onDone={() => onClose(facts.done)}
      onCancel={() => onClose()}
    >
      <FactsList facts={facts.facts} />
    </SettingForm>
  )
}
