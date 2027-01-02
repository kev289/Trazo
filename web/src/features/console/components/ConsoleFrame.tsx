import { useTranslation } from 'react-i18next'
import { Link, Navigate, Outlet, useNavigate } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { Logo } from '@/components/ui/Logo'
import { useConsoleAdmin, useConsoleLogout } from '@/features/console/api'
import { ui } from '@/lib/ui'

// ConsoleFrame wraps the console's pages: it asks for the console session
// (not the company one) and draws a plain header, without the app's dock.
export function ConsoleFrame() {
  const { t } = useTranslation()
  const admin = useConsoleAdmin()
  const logout = useConsoleLogout()
  const navigate = useNavigate()

  if (admin.isPending) return <Loading fullScreen />
  if (admin.isError) return <ErrorWithRetry error={admin.error} onRetry={() => admin.refetch()} fullScreen />
  if (admin.data === null) return <Navigate to="/console/login" replace />

  return (
    <div className="min-h-screen bg-surface-2">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-line bg-surface px-5 py-3">
        <Link to="/console" className="flex items-center gap-3 no-underline">
          <Logo variant="full" className="w-[96px] text-fg" />
          <span className="font-display font-semibold">{t('console.title')}</span>
        </Link>
        <div className="flex items-center gap-3 text-sm">
          <span className="text-muted">{admin.data.name}</span>
          <button type="button" className={ui.button('default', 'small')} disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/console/login', { replace: true }) })}>
            {t('settings.logout')}
          </button>
        </div>
      </header>
      <main className="mx-auto max-w-[1100px] px-5 py-7">
        <Outlet />
      </main>
    </div>
  )
}
