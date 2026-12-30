import type { Crew } from '../../k8s/types'

/** Who puts the label risk/high on an issue of these crews. */
export const riskWords = (crews: Crew[]): string =>
  crews.length && crews.every((c) => c.spec.triager)
    ? 'You put it on, or the agent that sorts new issues does.'
    : crews.some((c) => c.spec.triager)
      ? 'You put it on. In some crews an agent sorts new issues, and can do it too.'
      : 'You put it on: no agent sorts new issues here, which could do it for you.'
