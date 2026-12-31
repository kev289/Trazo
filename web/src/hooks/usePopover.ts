// usePopover holds the open / closed state of a small menu that hangs from a
// button (the site selector). It closes when:
//   - the person presses Escape (focus goes back to the button),
//   - the keyboard focus moves to something outside it,
//   - they press or click anywhere outside the menu and its button.
import { useCallback, useEffect, useRef, useState } from 'react'

export function usePopover<T extends HTMLElement = HTMLDivElement>() {
  const [open, setOpen] = useState(false)
  // The element that holds both the button and the menu.
  const root = useRef<T>(null)
  const trigger = useRef<HTMLButtonElement>(null)

  const close = useCallback((returnFocus = false) => {
    setOpen(false)
    if (returnFocus) trigger.current?.focus()
  }, [])

  useEffect(() => {
    if (!open) return
    function onPointerDown(e: PointerEvent | MouseEvent) {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false)
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.stopPropagation()
        close(true)
      }
    }
    function onFocusOut(e: FocusEvent) {
      const box = root.current
      // Without a new target (a press on plain page, a browser that does not
      // focus buttons on click) the menu stays: onPointerDown sees those.
      const next = e.relatedTarget as Node | null
      if (box && next && box.contains(e.target as Node) && !box.contains(next)) setOpen(false)
    }
    document.addEventListener('mousedown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('focusout', onFocusOut)
    return () => {
      document.removeEventListener('mousedown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('focusout', onFocusOut)
    }
  }, [open, close])

  return { open, toggle: () => setOpen((o) => !o), close, root, trigger }
}
