// A read the API server refused or failed, said in the panel that would show
// the kind, so an optional kind's failure is never hidden.

import type { Trouble } from '../../k8s/sources'

export function ReadTrouble({ trouble }: { trouble: Trouble }) {
  return (
    <p className="read-trouble" role="status">
      Could not read {trouble.what}
      {trouble.code ? ` (${trouble.code})` : ''}: {trouble.message}
    </p>
  )
}
