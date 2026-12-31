// Where to go after a scan: straight to the movements form (the fastest way
// to record) or to the product's page. The choice is saved in the browser, so
// a kiosk keeps it after a reload.
import { useCallback, useState } from 'react'

export type ScanTarget = 'movement' | 'product'

const STORAGE_KEY = 'trazo.scan.target'

export function readScanTarget(): ScanTarget {
  try {
    return localStorage.getItem(STORAGE_KEY) === 'product' ? 'product' : 'movement'
  } catch {
    return 'movement' // private mode or storage blocked
  }
}

export function useScanTarget() {
  const [target, setTarget] = useState<ScanTarget>(readScanTarget)
  const change = useCallback((next: ScanTarget) => {
    setTarget(next)
    try {
      localStorage.setItem(STORAGE_KEY, next)
    } catch {
      // Without storage the choice lasts until the page is closed.
    }
  }, [])
  return [target, change] as const
}

export function destinationFor(target: ScanTarget, productId: string) {
  return target === 'movement' ? `/movements?product=${productId}` : `/products/${productId}`
}
