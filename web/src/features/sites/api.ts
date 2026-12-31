// Sites of the organization (GET /sites). The movements screen uses them to
// pick where a movement happens and where a transfer goes.
import { useQuery } from '@tanstack/react-query'
import { api } from '../../lib/api'

export type Site = { id: string; name: string; created_at: string }

export const siteKeys = {
  all: ['sites'] as const,
}

export function useSites() {
  return useQuery({
    queryKey: siteKeys.all,
    queryFn: async () => (await api<{ sites: Site[] }>('/sites')).sites,
    // Sites hardly ever change: no need to ask again for 10 minutes.
    staleTime: 10 * 60 * 1000,
  })
}
