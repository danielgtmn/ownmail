import type { KeyboardEvent } from 'react'

/** Escape in a form that replaced a value on the page puts the value back, unchanged. */
export function cancelOnEscape(onDone: () => void) {
  return (event: KeyboardEvent) => {
    if (event.key !== 'Escape' || event.defaultPrevented) return
    event.preventDefault()
    onDone()
  }
}
