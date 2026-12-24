import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'
// The CRD as `make manifests` wrote it.
import taskCRD from '../../../config/crd/bases/factory.thopus.io_tasks.yaml?raw'
import { runningTasks, slotQueue } from '../model/factory'
import { demoFactory, demoHealth } from './factoryFixture'

const NOW = Date.parse('2026-12-08T12:00:00Z')

/** The Task CRD's create-time rules on a whole spec: the ones that don't read the old object. */
function createRules(): { rule: string; message: string }[] {
  const version = parse(taskCRD).spec.versions.find((v: { name: string }) => v.name === 'v1beta1')
  const spec = version.schema.openAPIV3Schema.properties.spec
  return spec['x-kubernetes-validations'].filter((v: { rule: string }) => !v.rule.includes('oldSelf'))
}

describe('the demo factory', () => {
  it('has only Tasks the Task CRD accepts: a Triage Task has no reviewer', () => {
    const rules = createRules()
    expect(rules.map((r) => r.message)).toContain('a Triage Task has no reviewerRef and no allowedProtectedPaths')
    // These rules use only has(), comparisons and boolean operators, which read the same in JavaScript.
    const has = (value: unknown) => value !== undefined
    const refused = demoFactory(NOW).tasks.flatMap((task) =>
      rules
        .filter(({ rule }) => !new Function('self', 'has', `return ${rule}`)(task.spec, has))
        .map(({ message }) => `${task.metadata.name}: ${message}`),
    )
    expect(refused).toEqual([])
  })

  it('has no more agents at work than slots, no free slot while a Task waits for one, and a sandbox per agent', () => {
    const { tasks } = demoFactory(NOW)
    const { maxSandboxes, sandboxes } = demoHealth(NOW).agents
    const running = runningTasks(tasks)
    expect(running.length).toBeLessThanOrEqual(maxSandboxes)
    if (slotQueue(tasks).length) expect(running.length).toBe(maxSandboxes)
    expect(sandboxes.map((s) => s.name).sort()).toEqual(running.map((t) => t.status?.sandbox).sort())
  })
})
