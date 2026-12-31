// Everything the frontend knows about the categories API: types, cache keys
// and TanStack Query hooks.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { productKeys } from '@/features/products/api'

export type FieldType = 'number' | 'text' | 'option'

// One field of a category's template. Label, unit and options are data that
// the organization writes in its own language: the app shows them as they are.
export type TemplateField = {
  key: string
  label: string
  type: FieldType
  unit?: string // only for "number"
  required: boolean
  options?: string[] // only for "option"
}

export type Category = {
  id: string
  name: string
  attribute_schema: TemplateField[]
  product_count: number
  created_at: string
}

export type CategoryInput = {
  name: string
  attribute_schema: TemplateField[]
}

export const categoryKeys = {
  all: ['categories'] as const,
  detail: (id: string) => ['categories', 'detail', id] as const,
}

export function useCategories() {
  return useQuery({
    queryKey: categoryKeys.all,
    queryFn: async () => (await api<{ categories: Category[] }>('/categories')).categories,
    // Templates change rarely; the product form reads them often.
    staleTime: 5 * 60 * 1000,
  })
}

// With an empty id the query waits (the "new category" screen).
export function useCategory(id: string) {
  return useQuery({
    queryKey: categoryKeys.detail(id),
    queryFn: () => api<Category>(`/categories/${id}`),
    enabled: id !== '',
  })
}

// A saved template changes how products are shown and validated, so every
// write refreshes categories and products.
function useInvalidateCatalog() {
  const queryClient = useQueryClient()
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: categoryKeys.all }),
      queryClient.invalidateQueries({ queryKey: productKeys.all }),
    ])
}

export function useCreateCategory() {
  const invalidate = useInvalidateCatalog()
  return useMutation({
    mutationFn: (input: CategoryInput) => api<Category>('/categories', { method: 'POST', body: input }),
    onSuccess: invalidate,
  })
}

export function useUpdateCategory(id: string) {
  const invalidate = useInvalidateCatalog()
  return useMutation({
    mutationFn: (input: CategoryInput) => api<Category>(`/categories/${id}`, { method: 'PUT', body: input }),
    onSuccess: invalidate,
  })
}

export function useDeleteCategory() {
  const invalidate = useInvalidateCatalog()
  return useMutation({
    mutationFn: (id: string) => api(`/categories/${id}`, { method: 'DELETE' }),
    onSuccess: invalidate,
  })
}
