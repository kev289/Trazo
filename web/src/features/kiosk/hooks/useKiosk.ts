// useKiosk is the kiosk's scan logic: a USB scanner "types" a code and presses
// Enter; the kiosk finds the product and shows it with its stock at the
// kiosk's site. A label's QR (a link with the product's id) works too.
import { useRef, useState } from 'react'
import { parseScan } from '@/features/scanner/parseScan'
import { findByCode, useProduct } from '@/features/products/api'
import { isApiError } from '@/lib/api'

export type KioskState =
  | { status: 'waiting' }
  | { status: 'looking'; text: string }
  | { status: 'found'; productId: string }
  | { status: 'not_found'; text: string }
  | { status: 'foreign' }
  | { status: 'error'; error: unknown }

export function useKiosk(siteId: string | null) {
  const [state, setState] = useState<KioskState>({ status: 'waiting' })
  const busy = useRef(false)
  // The product stays on screen after a "not found", so the last good scan is
  // not lost; it is replaced by the next product found.
  const [productId, setProductId] = useState('')
  const product = useProduct(productId)

  async function submit(raw: string) {
    const scan = parseScan(raw)
    if (!scan || busy.current) return
    if (scan.kind === 'foreign') {
      setState({ status: 'foreign' })
      return
    }
    if (scan.kind === 'product') {
      // The link already carries the id; useProduct checks that it exists.
      setProductId(scan.id)
      setState({ status: 'found', productId: scan.id })
      return
    }
    busy.current = true
    setState({ status: 'looking', text: scan.code })
    try {
      const found = await findByCode(scan.code)
      setProductId(found.id)
      setState({ status: 'found', productId: found.id })
    } catch (error) {
      setState(isApiError(error, 404) ? { status: 'not_found', text: scan.code } : { status: 'error', error })
    } finally {
      busy.current = false
    }
  }

  const detail = product.data
  const stock = detail?.stock_levels.find((level) => level.site_id === siteId)?.quantity ?? 0

  return {
    state,
    submit,
    product: detail ?? null,
    productMissing: product.isError && isApiError(product.error, 404),
    stock,
  }
}
