import { useTranslation } from 'react-i18next'
import { Navigate, Outlet, useLocation } from 'react-router'
import { useSession } from '@/features/auth/api'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'

// ProtectedRoute wraps the routes that need a session. Without a session, it
// sends the person to the login and remembers where they wanted to go
// (state.from) to bring them back there after signing in.
export function ProtectedRoute() {
  const { t } = useTranslation()
  const session = useSession()
  const location = useLocation()

  if (session.isPending) {
    return <Loading text={t('auth.checkingSession')} fullScreen />
  }
  if (session.isError) {
    return <ErrorWithRetry error={session.error} onRetry={() => session.refetch()} fullScreen />
  }
  if (session.data === null) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  }
  // <Outlet /> renders the child route that matched (the products list, for example).
  return <Outlet />
}
