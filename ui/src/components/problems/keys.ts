// The composers' keys: ⌘↵ or Ctrl+↵ sends.

import type { KeyboardEvent } from 'react'

/** Whether a key press is ⌘↵ or Ctrl+↵, which sends a composer. */
export function isSendKey(e: KeyboardEvent): boolean {
  return e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing
}
