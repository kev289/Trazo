// The labels API (GET /labels) answers with a PDF, not JSON, so it does not go
// through lib/api.ts: it reads the answer as a Blob (a file in memory).
import { useMutation } from '@tanstack/react-query'
import { ApiError } from '../../lib/api'

// The sheets the API knows (api/internal/labels/layout.go).
export const LAYOUTS = [
  { id: 'letter-2x5', perPage: 10 },
  { id: 'letter-3x10', perPage: 30 },
] as const

export type LayoutId = (typeof LAYOUTS)[number]['id']

export type LabelsRequest = {
  productIds?: string[]
  siteId?: string
  categoryId?: string
  layout: LayoutId
  start: number
}

export function labelsQuery(req: LabelsRequest) {
  const params = new URLSearchParams({ layout: req.layout, start: String(req.start) })
  if (req.productIds?.length) params.set('products', req.productIds.join(','))
  if (req.siteId) params.set('site_id', req.siteId)
  if (req.categoryId) params.set('category_id', req.categoryId)
  return params.toString()
}

export type LabelsFile = { blob: Blob; count: number }

export async function fetchLabels(req: LabelsRequest): Promise<LabelsFile> {
  let response: Response
  try {
    response = await fetch(`/api/labels?${labelsQuery(req)}`, { credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, { code: 'no_connection', message: 'Cannot reach the server' })
  }
  if (!response.ok) {
    // Errors are JSON like the rest of the API.
    throw new ApiError(response.status, await response.json().catch(() => ({})))
  }
  return {
    blob: await response.blob(),
    count: Number(response.headers.get('X-Label-Count') ?? 0),
  }
}

export function useGenerateLabels() {
  return useMutation({ mutationFn: fetchLabels })
}
