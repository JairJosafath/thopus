// What stops, what is lost and what stays (#983), as every form that removes something shows it.

import type { Facts } from '../../model/removal'

export function FactsList({ facts }: { facts: Facts['facts'] }) {
  return (
    <dl className="settings-removal">
      {facts.map((f) => (
        <div key={f.label}>
          <dt>{f.label}</dt>
          <dd>{f.text}</dd>
        </div>
      ))}
    </dl>
  )
}
