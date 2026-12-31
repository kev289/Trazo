// useScanResolver turns a scanned text into a product and goes to it.
// The scanner screen uses it for the camera and for the code field alike.
import { useQueryClient } from '@tanstack/react-query'
import { useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { parseScan } from '@/features/scanner/parseScan'
import { destinationFor, type ScanTarget } from '@/features/scanner/scanTarget'
import { api, isApiError } from '@/lib/api'
import { findByCode, productKeys, type ProductDetail } from '@/features/products/api'

export type ResolveState =
  | { status: 'idle' }
  | { status: 'looking'; text: string }
  | { status: 'not_found'; text: string }
  | { status: 'foreign'; text: string }
  | { status: 'error'; error: unknown }

export function useScanResolver(target: ScanTarget) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [state, setState] = useState<ResolveState>({ status: 'idle' })
  // The camera can read the same code several times per second: while one
  // lookup is running, the others are ignored.
  const busy = useRef(false)

  async function resolve(raw: string) {
    const scan = parseScan(raw)
    if (!scan || busy.current) return
    if (scan.kind === 'foreign') {
      setState({ status: 'foreign', text: scan.text })
      return
    }

    const text = scan.kind === 'code' ? scan.code : scan.id
    busy.current = true
    setState({ status: 'looking', text })
    try {
      let id: string
      if (scan.kind === 'product') {
        // A link brings the id: ask for the product to know it exists (and is
        // of this company). fetchQuery leaves it in the cache, so the next
        // page draws at once.
        const product = await queryClient.fetchQuery({
          queryKey: productKeys.detail(scan.id),
          queryFn: () => api<ProductDetail>(`/products/${scan.id}`),
        })
        id = product.id
      } else {
        id = (await findByCode(scan.code)).id
      }
      setState({ status: 'idle' })
      navigate(destinationFor(target, id))
    } catch (error) {
      setState(isApiError(error, 404) ? { status: 'not_found', text } : { status: 'error', error })
    } finally {
      busy.current = false
    }
  }

  return { resolve, state }
}
