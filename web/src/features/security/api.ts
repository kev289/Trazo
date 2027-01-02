// The account security API: change the password, sign out everywhere and,
// for admins, the organization's sign-in log.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { sessionKey } from '@/features/auth/api'
import { api } from '@/lib/api'

export type AuthEventKind =
  | 'login_ok'
  | 'login_failed'
  | 'login_blocked'
  | 'password_changed'
  | 'logout_all'
  | 'support_granted'
  | 'support_revoked'

export type AuthEvent = {
  id: string
  kind: AuthEventKind
  email: string | null
  ip: string | null
  user_agent: string | null
  created_at: string
  user_id: string | null
  user_name: string | null
}

export function useAuthEvents(enabled: boolean) {
  return useQuery({
    queryKey: ['security', 'events'],
    queryFn: () => api<{ events: AuthEvent[] }>('/security/events').then((r) => r.events),
    enabled,
  })
}

// useSupportAccess is until when the company allows Trazo's support (null: not now).
export function useSupportAccess(enabled: boolean) {
  return useQuery({
    queryKey: ['security', 'support'],
    queryFn: () => api<{ until: string | null }>('/organization/support').then((r) => r.until),
    enabled,
  })
}

// useSetSupportAccess allows the support for some days, or takes it back with 0.
export function useSetSupportAccess() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (days: number) => api<{ until: string | null }>('/organization/support', { method: 'PUT', body: { days } }),
    onSuccess: (r) => {
      queryClient.setQueryData(['security', 'support'], r.until)
      queryClient.invalidateQueries({ queryKey: ['security', 'events'] })
    },
  })
}

// useChangePassword saves the new password. The API closes every other
// session of the user; this one stays open.
export function useChangePassword() {
  return useMutation({
    mutationFn: (input: { current_password: string; new_password: string }) =>
      api('/me/password', { method: 'POST', body: input }),
  })
}

// useLogoutAll signs the user out on every device, this one too, and clears
// the cache as a normal sign-out does.
export function useLogoutAll() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api('/auth/logout-all', { method: 'POST' }),
    onSuccess: () => {
      queryClient.clear()
      queryClient.setQueryData(sessionKey, null)
    },
  })
}

// deviceName turns a browser's user agent into a few readable words
// ("Chrome on Windows"). It is a guess: the user agent says what it wants.
export function deviceName(userAgent: string | null): string | null {
  if (!userAgent) return null
  const browser = /Edg\//.test(userAgent)
    ? 'Edge'
    : /Firefox\//.test(userAgent)
      ? 'Firefox'
      : /Chrome\//.test(userAgent)
        ? 'Chrome'
        : /Safari\//.test(userAgent)
          ? 'Safari'
          : null
  const system = /Android/.test(userAgent)
    ? 'Android'
    : /iPhone|iPad/.test(userAgent)
      ? 'iOS'
      : /Windows/.test(userAgent)
        ? 'Windows'
        : /Mac OS X/.test(userAgent)
          ? 'macOS'
          : /Linux/.test(userAgent)
            ? 'Linux'
            : null
  if (browser && system) return `${browser} · ${system}`
  return browser ?? system
}
