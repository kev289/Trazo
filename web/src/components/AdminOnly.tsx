import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSession } from '../features/auth/api'
import { ui } from '../lib/ui'

// AdminOnly shows its content only to an admin. It is for the screen; the API
// checks the role again on every request (403 for an operator).
export function AdminOnly({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const { data: profile } = useSession()
  if (!profile) return null
  if (profile.user.role !== 'admin') {
    return <p className={ui.state}>{t('settings.adminOnly')}</p>
  }
  return <>{children}</>
}

// useIsAdmin is for pieces of a screen that only an admin sees (a button, a link).
export function useIsAdmin() {
  const { data: profile } = useSession()
  return profile?.user.role === 'admin'
}
