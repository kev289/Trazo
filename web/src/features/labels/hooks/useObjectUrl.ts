import { useEffect, useState } from 'react'

// useObjectUrl gives a temporary address (blob:...) for a file in memory, so
// a link can open it. The address is freed when the file changes or the page
// closes; otherwise the PDF would stay in memory.
export function useObjectUrl(blob: Blob | undefined) {
  const [url, setUrl] = useState<string>()
  useEffect(() => {
    if (!blob) {
      setUrl(undefined)
      return
    }
    const next = URL.createObjectURL(blob)
    setUrl(next)
    return () => URL.revokeObjectURL(next)
  }, [blob])
  return url
}
