import type { ReactNode } from 'react'
import type { OutsidePlan } from '../../model/planOutside'

/** What an app's page shows of who plans it (#962), built once for its two forms. */
export interface AppPlan {
  /** The round that is planned outside, while one is. */
  plan?: OutsidePlan
  /** How far its offer is, or the plan that waits, with what a person does about it. */
  waits?: ReactNode
  /** Who plans it, when that is an AI outside. */
  by?: ReactNode
  /** Who plans it, among the settings. */
  setting?: ReactNode
}
