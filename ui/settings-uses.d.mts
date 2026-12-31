import type {
  Agent,
  AlertSource,
  Benchmark,
  Chat,
  Crew,
  DeployTarget,
  GitProvider,
  K8sObject,
  Problem,
  Project,
  Scorer,
  Task,
  Unit,
} from './src/k8s/types'

/** The kinds of Settings that can be removed; an outside agent is one of `agents` here. */
export type RemovableKind = 'chats' | 'alerts' | 'environments' | 'git-hosts' | 'agents'

export interface UseLists {
  problems?: Problem[]
  units?: Unit[]
  crews?: Crew[]
  benchmarks?: Benchmark[]
  scorers?: Scorer[]
  tasks?: Task[]
}

/** One thing that names the entry. */
export interface Use {
  kind: 'Problem' | 'Unit' | 'Crew' | 'Benchmark' | 'Scorer' | 'Task'
  /** Its kind in the product's words. */
  what: 'app' | 'part' | 'crew' | 'comparison' | 'Scorer' | 'task'
  name: string
  title: string
  /** What an agent does there, such as "reviews". */
  as: string[]
}

export const USED_BY: Record<RemovableKind, (keyof UseLists)[]>
export function usesOf(kind: RemovableKind, namespace: string | undefined, name: string, lists: UseLists): Use[]
export function whyKept(
  kind: RemovableKind | 'projects',
  entry: Chat | AlertSource | DeployTarget | GitProvider | Agent | Project,
): string | undefined

/** One thing that a removal under way still waits for. */
export interface Left {
  what: 'app' | 'part' | 'agent' | 'machines'
  uid: string
  title: string
  /** Since when it goes; not yet, without one. */
  since?: string
  /** What it waits for outside the cluster, and until when at most. */
  waits?: 'git' | 'machines'
  until?: string
  /** Made after the removal began, so nobody said yes to losing it. */
  fresh?: boolean
}
export function leftOf(what: Left['what'], object: K8sObject & { spec?: object }): Left
