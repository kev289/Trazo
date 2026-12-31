// useToast shows a short message that hides by itself (the "movement saved"
// notice that floats at the bottom after the side panel closes).
import { useCallback, useEffect, useRef, useState } from 'react'

export const TOAST_MS = 4000

export function useToast(duration = TOAST_MS) {
  const [text, setText] = useState<string | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)

  const hide = useCallback(() => {
    clearTimeout(timer.current)
    setText(null)
  }, [])

  const show = useCallback(
    (message: string) => {
      clearTimeout(timer.current)
      setText(message)
      timer.current = setTimeout(() => setText(null), duration)
    },
    [duration],
  )

  useEffect(() => () => clearTimeout(timer.current), [])

  return { text, show, hide }
}
