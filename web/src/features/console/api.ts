// The platform console API, for the people who run Trazo. Its session is a
// different cookie from the companies' session: being signed in to a
// company never opens the console.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, isApiError } from '@/lib/api'

export type ConsoleAdmin = { id: string; name: string; email: string }
export type Plan = 'pilot' | 'monthly' | 'on_premise'
export const PLANS: Plan[] = ['pilot', 'monthly', 'on_premise']

export type ConsoleOrg = {
  id: string
  name: string
  status: 'active' | 'suspended'
  plan: Plan
  created_at: string
  suspended_at: string | null
  support_access_until: string | null
  users: number
  sites: number
  last_used_at: string | null
}

export type ConsoleOrgDetail = ConsoleOrg & {
  admins: { id: string; name: string; email: string | null; active: boolean; last_sign_in: string | null }[]
  site_list: { id: string; name: string; active: boolean }[]
  invitations: { id: string; email: string; role: string; created_at: string; expires_at: string }[]
}

export type ConsoleEvent = {
  id: string
  kind: string
  email: string | null
  detail: string | null
  ip: string | null
  created_at: string
  admin_name: string | null
  org_name: string | null
  org_id: string | null
}

export const consoleMeKey = ['console', 'me'] as const

// useConsoleAdmin is who is signed in to the console, or null.
export function useConsoleAdmin() {
  return useQuery({
    queryKey: consoleMeKey,
    queryFn: async () => {
      try {
        return await api<ConsoleAdmin>('/console/me')
      } catch (error) {
        if (isApiError(error, 401)) return null
        throw error
      }
    },
  })
}

export function useConsoleLogin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { email: string; password: string }) => api<ConsoleAdmin>('/console/auth/login', { method: 'POST', body: input }),
    onSuccess: (admin) => queryClient.setQueryData(consoleMeKey, admin),
  })
}

export function useConsoleLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api('/console/auth/logout', { method: 'POST' }),
    onSettled: () => {
      queryClient.removeQueries({ queryKey: ['console'] })
      queryClient.setQueryData(consoleMeKey, null)
    },
  })
}

export function useConsoleOrgs() {
  return useQuery({
    queryKey: ['console', 'orgs'],
    queryFn: () => api<{ organizations: ConsoleOrg[] }>('/console/orgs').then((r) => r.organizations),
  })
}

export function useConsoleOrg(id: string) {
  return useQuery({ queryKey: ['console', 'org', id], queryFn: () => api<ConsoleOrgDetail>(`/console/orgs/${id}`) })
}

export function useConsoleEvents() {
  return useQuery({
    queryKey: ['console', 'events'],
    queryFn: () => api<{ events: ConsoleEvent[] }>('/console/events').then((r) => r.events),
  })
}

function useRefresh() {
  const queryClient = useQueryClient()
  return () => {
    for (const key of ['orgs', 'org', 'events']) queryClient.invalidateQueries({ queryKey: ['console', key] })
  }
}

// useCreateOrg creates a company and the invitation of its first admin. The
// link comes back only in this answer.
export function useCreateOrg() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (input: { company: string; site: string; admin_email: string; plan: Plan }) =>
      api<{ organization: ConsoleOrg; link: string }>('/console/orgs', { method: 'POST', body: input }),
    onSuccess: refresh,
  })
}

export function useInviteOrgAdmin(orgId: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (email: string) => api<{ organization: ConsoleOrg; link: string }>(`/console/orgs/${orgId}/admins`, { method: 'POST', body: { email } }),
    onSuccess: refresh,
  })
}

export function useSetOrgStatus(orgId: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (suspend: boolean) => api<ConsoleOrgDetail>(`/console/orgs/${orgId}/${suspend ? 'suspend' : 'reactivate'}`, { method: 'POST' }),
    onSuccess: refresh,
  })
}

export function useSetOrgPlan(orgId: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (plan: Plan) => api<ConsoleOrgDetail>(`/console/orgs/${orgId}/plan`, { method: 'PUT', body: { plan } }),
    onSuccess: refresh,
  })
}
