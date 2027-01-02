// The spreadsheet import and export API. The import sends the file itself
// (multipart), so it does not go through lib/api.ts, which only speaks JSON.
import { useMutation } from '@tanstack/react-query'
import { useQueryClient } from '@tanstack/react-query'
import { ApiError } from '@/lib/api'
import { currentLanguage } from '@/i18n'

// The fields a column can be mapped to, in the order the wizard shows them
// (the same list as the API's sheets.Fields).
export const FIELDS = [
  'sku',
  'name',
  'unit',
  'category',
  'site',
  'location',
  'quantity',
  'min_stock',
  'target_stock',
  'supplier',
  'barcode',
] as const
export type Field = (typeof FIELDS)[number]
export const REQUIRED_FIELDS: Field[] = ['sku', 'name']

export type Mapping = Partial<Record<Field, number>>

export type Preview = {
  headers: string[]
  sample: string[][]
  row_count: number
  mapping: Mapping
}

export type RowProblem = { line: number; sku: string; name: string; problems: Record<string, string> }

export type ImportResult = {
  applied: boolean
  rows: number
  products: number
  entries: number
  categories_created: string[]
  problem_count: number
  problems: RowProblem[]
}

export type ImportOptions = { mapping: Mapping; default_site_id: string | null; default_unit: string }

async function send<T>(path: string, form: FormData): Promise<{ status: number; body: T }> {
  let response: Response
  try {
    response = await fetch(`/api${path}`, { method: 'POST', body: form, credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, { code: 'no_connection', message: 'Cannot reach the server' })
  }
  const body = await response.json().catch(() => ({}))
  if (!response.ok) {
    // A failing row stops an import that does not skip them: the answer
    // still carries the result, so the screen can list the rows.
    if (response.status === 409 && body.code === 'import_has_problems') {
      throw new ImportProblems(body.result as ImportResult)
    }
    throw new ApiError(response.status, body)
  }
  return { status: response.status, body: body as T }
}

export class ImportProblems extends ApiError {
  result: ImportResult
  constructor(result: ImportResult) {
    super(409, { code: 'import_has_problems' })
    this.result = result
  }
}

export function usePreviewImport() {
  return useMutation({
    mutationFn: async (file: File) => {
      const form = new FormData()
      form.set('file', file)
      return (await send<Preview>('/imports/products/preview', form)).body
    },
  })
}

// useRunImport checks the file (dryRun) or imports it. Importing creates
// products and stock, so those caches are refetched.
export function useRunImport() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async ({ file, options, dryRun, skipInvalid }: { file: File; options: ImportOptions; dryRun: boolean; skipInvalid: boolean }) => {
      const form = new FormData()
      form.set('file', file)
      form.set('options', JSON.stringify(options))
      if (dryRun) form.set('dry_run', 'true')
      if (skipInvalid) form.set('skip_invalid', 'true')
      return (await send<ImportResult>('/imports/products', form)).body
    },
    onSuccess: (result) => {
      if (!result.applied) return
      for (const key of ['products', 'movements', 'categories', 'alerts']) {
        queryClient.invalidateQueries({ queryKey: [key] })
      }
    },
  })
}

// exportUrl is the address of an export; the browser downloads it by itself.
export function exportUrl(kind: 'products' | 'movements', format: 'xlsx' | 'csv', siteId: string | null) {
  const params = new URLSearchParams({ format, lang: currentLanguage() })
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  if (tz) params.set('tz', tz)
  if (siteId) params.set('site_id', siteId)
  return `/api/exports/${kind}?${params.toString()}`
}
