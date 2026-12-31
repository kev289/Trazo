// useDialog gives a modal (the side panel) its keyboard behavior:
//   - Escape closes it.
//   - Tab and Shift+Tab stay inside it while it is open.
//   - The page behind does not scroll.
//   - When it closes, focus goes back to whatever had it before (the button
//     that opened it), so a keyboard or scanner user does not get lost.
import { useEffect, useRef } from 'react'

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

export function useDialog<T extends HTMLElement>(onClose: () => void) {
  const ref = useRef<T>(null)
  // The latest onClose, without re-running the effect when it changes.
  const close = useRef(onClose)
  close.current = onClose
  // Read on the first render, before the dialog's own fields take the focus.
  const opener = useRef(document.activeElement as HTMLElement | null)

  useEffect(() => {
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault()
        close.current()
        return
      }
      if (e.key !== 'Tab' || !ref.current) return
      const items = [...ref.current.querySelectorAll<HTMLElement>(FOCUSABLE)]
      if (items.length === 0) return
      const first = items[0]
      const last = items[items.length - 1]
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault()
        last.focus()
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault()
        first.focus()
      }
    }

    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.body.style.overflow = overflow
      opener.current?.focus?.()
    }
  }, [])

  return ref
}
