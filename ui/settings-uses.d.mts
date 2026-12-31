import type {
  Agent,
  Benchmark,
  Chat,
  Crew,
  DeployTarget,
  GitProvider,
  Problem,
  Scorer,
  Task,
  Unit,
} from './src/k8s/types'

/** The kinds of Settings that can be removed; an outside agent is one of `agents` here. */
export type RemovableKind = 'chats' | 'environments' | 'git-hosts' | 'agents'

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
export function whyKept(kind: RemovableKind, entry: Chat | DeployTarget | GitProvider | Agent): string | undefined
