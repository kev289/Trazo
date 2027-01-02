import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { useSession } from '@/features/auth/api'
import { useDeactivateUser, useInvitations, useRevokeInvitation, useUsers, type User } from '@/features/people/api'
import { BadgeUserForm } from '@/features/people/components/BadgeUserForm'
import { InviteForm } from '@/features/people/components/InviteForm'
import { useSites } from '@/features/sites/api'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// The company's people: invite by email, the invitations still pending, the
// users, and operators who only use a badge.
export function PeoplePage() {
  const { t } = useTranslation()
  const sites = useSites()
  const users = useUsers()
  const invitations = useInvitations()
  const revoke = useRevokeInvitation()
  const activeSites = sites.data ?? []
  const siteName = (id: string | null) => (id ? (activeSites.find((s) => s.id === id)?.name ?? '—') : t('settings.allSites'))

  return (
    <>
      <Link to="/settings" className={ui.backLink}>
        {t('settings.backToSettings')}
      </Link>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('people.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('people.subtitle')}</p>
        </div>
      </header>

      <InviteForm sites={activeSites} />

      {invitations.data && invitations.data.length > 0 && (
        <section className="mb-6">
          <h2>{t('people.pending.title')}</h2>
          {revoke.isError && (
            <p className={ui.notice('error')} role="alert">
              {errorMessage(revoke.error)}
            </p>
          )}
          <section className={ui.cardTable}>
            <table className={ui.table}>
              <thead>
                <tr>
                  <th>{t('people.columns.email')}</th>
                  <th>{t('people.columns.role')}</th>
                  <th className="max-md:hidden">{t('people.pending.expires')}</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {invitations.data.map((i) => (
                  <tr key={i.id}>
                    <td>{i.email}</td>
                    <td>
                      {t(`settings.roles.${i.role}`)}
                      {i.site_name && <div className="text-sm text-muted">{i.site_name}</div>}
                    </td>
                    <td className="max-md:hidden">{formatDateTime(i.expires_at)}</td>
                    <td className="text-right">
                      <button type="button" className={ui.button('default', 'small')} disabled={revoke.isPending}
                        aria-label={t('people.pending.revokeLabel', { email: i.email })} onClick={() => revoke.mutate(i.id)}>
                        {t('people.pending.revoke')}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </section>
      )}

      <h2>{t('people.users.title')}</h2>
      {users.isPending ? (
        <Loading />
      ) : users.isError ? (
        <ErrorWithRetry error={users.error} onRetry={() => users.refetch()} />
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('people.columns.name')}</th>
                <th>{t('people.columns.role')}</th>
                <th className="max-md:hidden">{t('people.columns.access')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {users.data.map((u) => (
                <UserRow key={u.id} user={u} siteName={siteName(u.site_id)} />
              ))}
            </tbody>
          </table>
        </section>
      )}

      <BadgeUserForm sites={activeSites} />
    </>
  )
}

function UserRow({ user, siteName }: { user: User; siteName: string }) {
  const { t } = useTranslation()
  const { data: me } = useSession()
  const deactivate = useDeactivateUser()
  const [confirming, setConfirming] = useState(false)
  // Until the session loads, nobody can be deactivated: it could be oneself.
  const self = !me || me.user.id === user.id

  return (
    <tr className={cx(!user.active && 'text-muted')}>
      <td>
        {user.name}
        {!user.active && <span className={cx(ui.badge('muted'), 'ml-2')}>{t('people.users.inactive')}</span>}
      </td>
      <td>
        {t(`settings.roles.${user.role}`)}
        <div className="text-sm text-muted">{siteName}</div>
      </td>
      <td className="max-md:hidden">
        {user.email ?? (user.badge ? t('people.users.badge', { badge: user.badge }) : '—')}
      </td>
      <td className="text-right">
        {user.active && !self &&
          (confirming ? (
            <span className="inline-flex gap-2">
              <button type="button" className={ui.button('danger', 'small')} disabled={deactivate.isPending} onClick={() => deactivate.mutate(user.id)}>
                {t('people.users.confirmDeactivate')}
              </button>
              <button type="button" className={ui.button('default', 'small')} onClick={() => setConfirming(false)}>
                {t('common.cancel')}
              </button>
            </span>
          ) : (
            <button type="button" className={ui.button('default', 'small')} aria-label={t('people.users.deactivateLabel', { name: user.name })}
              onClick={() => setConfirming(true)}>
              {t('people.users.deactivate')}
            </button>
          ))}
        {deactivate.isError && <p className={ui.fieldError}>{errorMessage(deactivate.error)}</p>}
      </td>
    </tr>
  )
}
