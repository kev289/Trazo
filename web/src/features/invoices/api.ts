// The supplier invoices API. An admin uploads the DIAN electronic invoice
// (.zip or .xml), checks which product each line is and how many units
// entered, and receives it: every line with a product becomes an entry
// linked to its invoice line. The original file stays for later.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '@/lib/api'

export type InvoiceStatus = 'draft' | 'received'

export type InvoiceSummary = {
  id: string
  site_id: string
  site_name: string
  number: string
  supplier_nit: string
  supplier_name: string
  issue_date: string | null
  total: number
  currency: string
  status: InvoiceStatus
  created_at: string
  line_count: number
  matched_count: number
}

export type InvoiceLine = {
  id: string
  line_number: number
  description: string
  seller_code: string | null
  standard_code: string | null
  quantity: number
  unit_code: string | null
  unit_price: number
  line_total: number
  tax_amount: number
  tax_percent: number
  product_id: string | null
  product_sku: string | null
  product_name: string | null
  product_unit: string | null
  entry_quantity: number | null
  // Cost and VAT of each unit that entered.
  unit_cost: number | null
  unit_tax: number | null
  movement_id: string | null
}

export type Invoice = {
  id: string
  site_id: string
  site_name: string
  number: string
  cufe: string
  issue_date: string | null
  currency: string
  supplier_nit: string
  supplier_name: string
  buyer_nit: string | null
  subtotal: number
  tax_total: number
  total: number
  file_name: string
  status: InvoiceStatus
  created_at: string
  created_by_name: string
  received_at: string | null
  received_by_name: string | null
  lines: InvoiceLine[]
}

export const invoiceKeys = {
  all: ['invoices'] as const,
  lists: () => [...invoiceKeys.all, 'lists'] as const,
  detail: (id: string) => [...invoiceKeys.all, 'detail', id] as const,
}

export function useInvoices() {
  return useQuery({
    queryKey: invoiceKeys.lists(),
    queryFn: () => api<{ invoices: InvoiceSummary[] }>('/invoices').then((r) => r.invoices),
  })
}

export function useInvoice(id: string) {
  return useQuery({ queryKey: invoiceKeys.detail(id), queryFn: () => api<Invoice>(`/invoices/${id}`) })
}

// The upload sends the file itself (multipart), which lib/api.ts does not
// speak, so it calls fetch here.
async function upload(file: File, siteId: string): Promise<Invoice> {
  const form = new FormData()
  form.set('file', file)
  form.set('site_id', siteId)
  let response: Response
  try {
    response = await fetch('/api/invoices', { method: 'POST', body: form, credentials: 'same-origin' })
  } catch {
    throw new ApiError(0, { code: 'no_connection', message: 'Cannot reach the server' })
  }
  const body = await response.json().catch(() => ({}))
  if (!response.ok) throw new ApiError(response.status, body)
  return body as Invoice
}

function useInvoiceMutation<V>(fn: (vars: V) => Promise<Invoice>, touchesStock = false) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: (invoice) => {
      queryClient.setQueryData(invoiceKeys.detail(invoice.id), invoice)
      queryClient.invalidateQueries({ queryKey: invoiceKeys.lists() })
      if (touchesStock) {
        for (const key of ['products', 'movements', 'alerts']) queryClient.invalidateQueries({ queryKey: [key] })
      }
    },
  })
}

export function useUploadInvoice() {
  return useInvoiceMutation(({ file, siteId }: { file: File; siteId: string }) => upload(file, siteId))
}

// uploadedInvoiceId reads the invoice already uploaded from an "invoice_exists" conflict.
export function uploadedInvoiceId(error: unknown): string | null {
  return error instanceof ApiError && error.code === 'invoice_exists' ? (error.details.invoice_id ?? null) : null
}

export function useSetInvoiceLine(invoiceId: string) {
  return useInvoiceMutation(
    ({ lineId, productId, entryQuantity }: { lineId: string; productId: string | null; entryQuantity: number | null }) =>
      api<Invoice>(`/invoices/${invoiceId}/lines/${lineId}`, {
        method: 'PUT',
        body: { product_id: productId, entry_quantity: entryQuantity },
      }),
  )
}

export function useReceiveInvoice(invoiceId: string) {
  return useInvoiceMutation(() => api<Invoice>(`/invoices/${invoiceId}/receive`, { method: 'POST' }), true)
}

export function useDeleteInvoice(invoiceId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api(`/invoices/${invoiceId}`, { method: 'DELETE' }),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: invoiceKeys.detail(invoiceId) })
      queryClient.invalidateQueries({ queryKey: invoiceKeys.lists() })
    },
  })
}

export function invoiceFileUrl(id: string) {
  return `/api/invoices/${id}/file`
}

// willEnter says whether receiving the invoice enters this line.
export function willEnter(line: InvoiceLine) {
  return line.product_id !== null && (line.entry_quantity ?? 0) > 0
}
