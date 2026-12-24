import { describe, expect, it } from 'vitest'
import { OPERATOR_REASONS } from './operatorReasons'

// The operator's Go code, as text. The UI's check runs when it changes: .github/workflows/ui.yml and
// hack/check-cache.sh name these directories.
const source = Object.entries(
  import.meta.glob<string>(
    [
      '../../../api/v1beta1/*.go',
      '../../../internal/controller/*.go',
      '../../../internal/engine/*.go',
      '../../../internal/model/*.go',
      '!**/*_test.go',
    ],
    { query: '?raw', import: 'default', eager: true },
  ),
)

describe('the reasons listed as the operator’s', () => {
  it('are words of its Go code (#685)', () => {
    for (const dir of ['api/v1beta1', 'internal/controller', 'internal/engine', 'internal/model'])
      expect(source.filter(([file]) => file.includes(`/${dir}/`)).length, dir).toBeGreaterThan(0)
    const words = new Set(source.flatMap(([, go]) => [...go.matchAll(/"([A-Z]\w*)"/g)].map((m) => m[1])))
    const unknown = Object.entries(OPERATOR_REASONS).flatMap(([type, reasons]) =>
      reasons.filter((r) => !words.has(r)).map((r) => `${type}: ${r}`),
    )
    // Renamed or gone in the operator: change it in the demo and in operatorReasons.ts.
    expect(unknown).toEqual([])
  })
})
