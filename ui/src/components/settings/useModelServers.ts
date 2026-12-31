// The model servers as Model servers and Agents know them (#994): read when one of the two is on
// screen for a person who may change them, and again after each change.

import { useCallback, useEffect, useState } from 'react'
import { LIVE_SERVERS, type ModelServers, type ModelServerStore } from '../../k8s/modelServers'

export interface ModelServersState {
  store: ModelServerStore
  list?: ModelServers
  trouble?: string
  reload: () => void
}

export function useModelServers(store: ModelServerStore | undefined, wanted: boolean): ModelServersState {
  const [state, setState] = useState<{ store?: ModelServerStore; list?: ModelServers; trouble?: string }>({})
  const [turn, setTurn] = useState(0)
  useEffect(() => {
    if (!wanted || !store) return
    let live = true
    store.load().then(
      (list) => live && setState({ store, list }),
      (err: unknown) => live && setState({ store, trouble: err instanceof Error ? err.message : String(err) }),
    )
    return () => {
      live = false
    }
  }, [store, wanted, turn])
  const reload = useCallback(() => setTurn((n) => n + 1), [])
  // Another store's answer, such as the demo's after leaving it, is not this one's.
  const now = state.store === store ? { list: state.list, trouble: state.trouble } : {}
  return { store: store ?? LIVE_SERVERS, ...now, reload }
}
