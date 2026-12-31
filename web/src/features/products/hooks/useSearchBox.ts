// useSearchBox holds what is typed in the products search box and sends it to
// the URL with a small delay. When the page is visited from outside (Products
// in the dock, back or forward), the box shows the search of that address.
import { useEffect, useState } from 'react'
import { useLocation, useNavigationType } from 'react-router'
import { OWN_CHANGE } from './useProductFilters'
import { useDebounce } from '@/hooks/useDebounce'

export function useSearchBox(q: string, setQ: (value: string) => void) {
  const [text, setText] = useState(q)
  // The message under the box (no product with that exact code...).
  const [notice, setNotice] = useState('')
  const delayedText = useDebounce(text.trim(), 300)
  const location = useLocation()
  const navigation = useNavigationType()

  useEffect(() => {
    if (delayedText !== q) setQ(delayedText)
    // It only depends on what is typed: q is read as it is in this render.
  }, [delayedText])

  useEffect(() => {
    const own = navigation !== 'POP' && location.state?.productFilters === OWN_CHANGE.productFilters
    if (own) return
    setText(q)
    setNotice('')
  }, [location.key])

  return { text, setText, notice, setNotice }
}
