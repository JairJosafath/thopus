// The one form a section has open, and where the focus goes when it closes (#940).

import { useEffect, useRef, useState, type RefObject } from 'react'

export interface OpenForm<T> {
  open: T | undefined
  /** What the last form did, said under the list. */
  done: string | undefined
  /** On the element that says it, which takes the focus. */
  doneRef: RefObject<HTMLParagraphElement | null>
  show: (next: T) => void
  close: (said?: string) => void
}

export function useOpenForm<T>(): OpenForm<T> {
  const [open, setOpen] = useState<T>()
  const [done, setDone] = useState<string>()
  const doneRef = useRef<HTMLParagraphElement>(null)
  const opener = useRef<HTMLElement>(null)
  useEffect(() => {
    if (done) doneRef.current?.focus()
  }, [done])
  return {
    open,
    done,
    doneRef,
    show: (next) => {
      // The button pressed: a cancelled form gives the focus back to it.
      opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
      setDone(undefined)
      setOpen(() => next)
    },
    close: (said) => {
      setOpen(undefined)
      setDone(said)
      if (!said) opener.current?.focus()
    },
  }
}
