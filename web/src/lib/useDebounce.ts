import { useEffect, useState } from 'react'

// useDebounce returns the value, but only after it stops changing for `ms`
// milliseconds. While the person types "screw", there is not one search per
// letter: there is a single one when they pause.
export function useDebounce<T>(value: T, ms = 300): T {
  const [delayed, setDelayed] = useState(value)

  useEffect(() => {
    const id = setTimeout(() => setDelayed(value), ms)
    // If the value changes early, React runs this cleanup and the previous
    // timer is canceled.
    return () => clearTimeout(id)
  }, [value, ms])

  return delayed
}
