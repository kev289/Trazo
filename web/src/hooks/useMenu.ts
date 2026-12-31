// useMenu holds a menu of actions that hangs from a button, with the keyboard
// behavior of the WAI-ARIA "menu button" pattern:
//   - Enter, Space or an arrow on the button opens it and focuses an item
//     (the last one with the up arrow).
//   - The arrows, Home and End move between the items.
//   - Escape closes it and gives the focus back to the button; Tab or a press
//     outside closes it too.
// The items are the elements with role="menuitem" inside `list`.
import { useEffect, useRef, type KeyboardEvent } from 'react'
import { usePopover } from './usePopover'

export function useMenu() {
  const { open, toggle, close, root, trigger } = usePopover<HTMLDivElement>()
  const list = useRef<HTMLDivElement>(null)
  const startAtEnd = useRef(false)

  const items = () => [...(list.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]

  useEffect(() => {
    if (!open) return
    const all = items()
    all[startAtEnd.current ? all.length - 1 : 0]?.focus()
    startAtEnd.current = false
  }, [open])

  function onTriggerKeyDown(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    startAtEnd.current = e.key === 'ArrowUp'
    if (!open) toggle()
  }

  function onMenuKeyDown(e: KeyboardEvent) {
    if (e.key === 'Tab') {
      // Back to the button first, so the focus moves on from there.
      close(true)
      return
    }
    const all = items()
    const at = all.indexOf(document.activeElement as HTMLElement)
    const next = {
      ArrowDown: (at + 1) % all.length,
      ArrowUp: (at - 1 + all.length) % all.length,
      Home: 0,
      End: all.length - 1,
    }[e.key]
    if (next === undefined) return
    e.preventDefault()
    all[next]?.focus()
  }

  return { open, toggle, close, root, trigger, list, onTriggerKeyDown, onMenuKeyDown }
}
