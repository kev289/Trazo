// Sites of the organization. The movements and users forms list only the
// active ones (GET /sites); Settings lists them all, inactive included, and
// lets an admin add, rename, deactivate and reactivate them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'

export type Site = { id: string; name: string; active: boolean; created_at: string }

export const siteKeys = {
  all: ['sites'] as const,
  active: ['sites', 'active'] as const,
  withInactive: ['sites', 'all'] as const,
}

export function useSites() {
  return useQuery({
    queryKey: siteKeys.active,
    queryFn: async () => (await api<{ sites: Site[] }>('/sites')).sites,
    // Sites hardly ever change: no need to ask again for 10 minutes.
    staleTime: 10 * 60 * 1000,
  })
}

export function useAllSites() {
  return useQuery({
    queryKey: siteKeys.withInactive,
    queryFn: async () => (await api<{ sites: Site[] }>('/sites?include_inactive=true')).sites,
  })
}

// Every write refreshes both lists (both keys start with "sites").
function useSiteMutation<TInput>(request: (input: TInput) => Promise<Site>) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: request,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: siteKeys.all }),
  })
}

export function useCreateSite() {
  return useSiteMutation((name: string) => api<Site>('/sites', { method: 'POST', body: { name } }))
}

export function useRenameSite() {
  return useSiteMutation(({ id, name }: { id: string; name: string }) =>
    api<Site>(`/sites/${id}`, { method: 'PUT', body: { name } }),
  )
}

export function useSetSiteActive() {
  return useSiteMutation(({ id, active }: { id: string; active: boolean }) =>
    api<Site>(`/sites/${id}/${active ? 'activate' : 'deactivate'}`, { method: 'POST' }),
  )
}
