// Everything the frontend knows about the auth API: types and TanStack Query hooks.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, isApiError } from '@/lib/api'

// Profile is what GET /me, login and sign-up return.
export type Profile = {
  user: {
    id: string
    name: string
    email: string | null
    role: 'admin' | 'operator'
    site_id: string | null
  }
  organization: { id: string; name: string }
  site: { id: string; name: string } | null // null = admin of every site
}

export type LoginInput = { email: string; password: string }

export type SignupInput = {
  company: string
  site: string // optional: if empty, the API uses "Main site"
  name: string
  email: string
  password: string
}

// The session lives in the TanStack Query cache under this key.
//   - undefined: we do not know yet (loading)
//   - null: there is no session
//   - Profile: there is a session
export const sessionKey = ['session'] as const

// useSession asks GET /me who is signed in. A 401 is not an error for this
// query: it only means "no session", so it returns null.
export function useSession() {
  return useQuery({
    queryKey: sessionKey,
    queryFn: async () => {
      try {
        return await api<Profile>('/me')
      } catch (error) {
        if (isApiError(error, 401)) return null
        throw error
      }
    },
    staleTime: 5 * 60 * 1000, // it does not ask again for 5 minutes
  })
}

// useAuthConfig asks whether the public sign-up is open. Until the answer
// arrives, or if it fails, the screens take it as closed.
export function useAuthConfig() {
  return useQuery({
    queryKey: ['auth', 'config'],
    queryFn: () => api<{ signup_enabled: boolean }>('/auth/config'),
    staleTime: Infinity,
  })
}

// useLogin sends email and password. If it works, the API sets the cookie and
// we store the profile in the cache: that way /me is not requested again.
export function useLogin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: LoginInput) => api<Profile>('/auth/login', { method: 'POST', body: input }),
    onSuccess: (profile) => queryClient.setQueryData(sessionKey, profile),
  })
}

export function useSignup() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: SignupInput) => api<Profile>('/auth/signup', { method: 'POST', body: input }),
    onSuccess: (profile) => queryClient.setQueryData(sessionKey, profile),
  })
}

// useLogout ends the session and clears the whole cache, so if another person
// signs in on the same device they do not see the previous one's data for a moment.
export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api('/auth/logout', { method: 'POST' }),
    // onSettled runs whether it works or not: even if the API fails, the
    // session counts as ended in this browser.
    onSettled: () => {
      queryClient.clear()
      queryClient.setQueryData(sessionKey, null)
    },
  })
}
