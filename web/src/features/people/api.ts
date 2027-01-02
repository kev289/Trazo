// The people of a company: its users, created by an admin (operators with
// only a badge) or by invitation (anyone with an email), and the pending
// invitations. Accepting an invitation is in features/auth/pages/InvitePage.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { sessionKey, type Profile } from '@/features/auth/api'
import { api } from '@/lib/api'

export type Role = 'admin' | 'operator'

export type User = {
  id: string
  site_id: string | null
  name: string
  badge: string | null
  role: Role
  email: string | null
  active: boolean
  created_at: string
}

export type Invitation = {
  id: string
  email: string
  role: Role
  site_id: string | null
  site_name: string | null
  created_at: string
  expires_at: string
  created_by_name: string | null
}

export type InvitationPreview = { company: string; email: string; role: Role; site_name: string | null }

const keys = {
  users: ['people', 'users'] as const,
  invitations: ['people', 'invitations'] as const,
}

export function useUsers() {
  return useQuery({ queryKey: keys.users, queryFn: () => api<{ users: User[] }>('/users').then((r) => r.users) })
}

export function useInvitations() {
  return useQuery({
    queryKey: keys.invitations,
    queryFn: () => api<{ invitations: Invitation[] }>('/invitations').then((r) => r.invitations),
  })
}

function useRefresh() {
  const queryClient = useQueryClient()
  return () => queryClient.invalidateQueries({ queryKey: ['people'] })
}

// useCreateBadgeUser adds an operator who only signs in with a badge at the kiosk.
export function useCreateBadgeUser() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (input: { name: string; badge: string; site_id: string }) =>
      api<User>('/users', { method: 'POST', body: { ...input, role: 'operator' } }),
    onSuccess: refresh,
  })
}

export function useDeactivateUser() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) => api<User>(`/users/${id}/deactivate`, { method: 'POST' }),
    onSuccess: refresh,
  })
}

// useInvite makes an invitation. Its link comes back only in this answer.
export function useInvite() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (input: { email: string; role: Role; site_id: string | null }) =>
      api<{ invitation: Invitation; link: string }>('/invitations', { method: 'POST', body: input }),
    onSuccess: refresh,
  })
}

export function useRevokeInvitation() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) => api(`/invitations/${id}`, { method: 'DELETE' }),
    onSuccess: refresh,
  })
}

export function useInvitationPreview(token: string) {
  return useQuery({
    queryKey: ['invitation', token],
    queryFn: () => api<InvitationPreview>(`/auth/invitations/${encodeURIComponent(token)}`),
    retry: false,
  })
}

// useAcceptInvitation creates the user and leaves their session open.
export function useAcceptInvitation(token: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { name: string; password: string }) =>
      api<Profile>(`/auth/invitations/${encodeURIComponent(token)}/accept`, { method: 'POST', body: input }),
    onSuccess: (profile) => queryClient.setQueryData(sessionKey, profile),
  })
}
