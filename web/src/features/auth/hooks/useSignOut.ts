import { useNavigate } from 'react-router'
import { useLogout } from '@/features/auth/api'

// useSignOut ends the session (POST /auth/logout) and goes to the login. The
// top bar's user menu and Settings share it.
export function useSignOut() {
  const logout = useLogout()
  const navigate = useNavigate()

  function signOut() {
    logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })
  }

  return { signOut, pending: logout.isPending }
}
