import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { useSession } from '@/features/auth/api'
import { deviceName, useAuthEvents, useLogoutAll, useSetSupportAccess, useSupportAccess } from '@/features/security/api'
import { usePasswordForm } from '@/features/security/hooks/usePasswordForm'
import { ApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// The account's security: change the password, sign out on every device and,
// for an admin, who signed in to the organization and from where.
export function SecurityPage() {
  const { t } = useTranslation()
  const { data: profile } = useSession()
  const isAdmin = profile?.user.role === 'admin'

  return (
    <>
      <Link to="/settings" className={ui.backLink}>
        {t('settings.backToSettings')}
      </Link>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('security.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('security.subtitle')}</p>
        </div>
      </header>
      {profile?.user.email && <PasswordForm />}
      <SignOutEverywhere />
      {isAdmin && <SupportAccess />}
      {isAdmin && <SignInLog />}
    </>
  )
}

function PasswordForm() {
  const { t } = useTranslation()
  const form = usePasswordForm()
  const fields = form.change.error instanceof ApiError ? form.change.error.details : {}

  return (
    <form className={cx(ui.card, ui.form, 'mb-6')} onSubmit={form.submit} aria-label={t('security.password.title')}>
      <h2>{t('security.password.title')}</h2>
      <p className="text-muted">{t('security.password.hint')}</p>
      <div className={ui.field}>
        <label htmlFor="current-password">{t('security.password.current')}</label>
        <input
          id="current-password"
          type="password"
          autoComplete="current-password"
          value={form.current}
          aria-invalid={fields.current_password ? true : undefined}
          onChange={(e) => form.setCurrent(e.target.value)}
        />
        {fields.current_password && <p className={ui.fieldError}>{fieldErrorMessage(fields.current_password)}</p>}
      </div>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="new-password">{t('security.password.new')}</label>
          <input
            id="new-password"
            type="password"
            autoComplete="new-password"
            value={form.next}
            aria-invalid={fields.new_password ? true : undefined}
            onChange={(e) => form.setNext(e.target.value)}
          />
          {fields.new_password && <p className={ui.fieldError}>{fieldErrorMessage(fields.new_password)}</p>}
        </div>
        <div className={ui.field}>
          <label htmlFor="repeat-password">{t('security.password.repeat')}</label>
          <input
            id="repeat-password"
            type="password"
            autoComplete="new-password"
            value={form.repeat}
            aria-invalid={form.mismatch ? true : undefined}
            onChange={(e) => form.setRepeat(e.target.value)}
          />
          {form.mismatch && <p className={ui.fieldError}>{t('security.password.mismatch')}</p>}
        </div>
      </div>
      {form.change.isError && !Object.keys(fields).length && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(form.change.error)}
        </p>
      )}
      {form.change.isSuccess && (
        <p className={ui.notice('ok')} role="status">
          {t('security.password.done')}
        </p>
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={!form.ready || form.change.isPending}>
          {form.change.isPending ? t('security.password.saving') : t('security.password.save')}
        </button>
      </div>
    </form>
  )
}

function SignOutEverywhere() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const logoutAll = useLogoutAll()
  const [confirming, setConfirming] = useState(false)

  return (
    <section className={cx(ui.card, ui.form, 'mb-6')}>
      <h2>{t('security.everywhere.title')}</h2>
      <p className="text-muted">{t('security.everywhere.hint')}</p>
      {logoutAll.isError && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(logoutAll.error)}
        </p>
      )}
      <div className={ui.formActions}>
        {confirming ? (
          <>
            <button
              type="button"
              className={ui.button('danger')}
              disabled={logoutAll.isPending}
              onClick={() => logoutAll.mutate(undefined, { onSuccess: () => navigate('/login', { replace: true }) })}
            >
              {t('security.everywhere.confirm')}
            </button>
            <button type="button" className={ui.button()} onClick={() => setConfirming(false)}>
              {t('common.cancel')}
            </button>
          </>
        ) : (
          <button type="button" className={ui.button()} onClick={() => setConfirming(true)}>
            {t('security.everywhere.start')}
          </button>
        )}
      </div>
    </section>
  )
}

// SupportAccess: the company's admin decides whether Trazo's support may look
// at the account, for a few days. Only they can give it, and it is logged.
function SupportAccess() {
  const { t } = useTranslation()
  const support = useSupportAccess(true)
  const set = useSetSupportAccess()
  const until = support.data ?? null

  return (
    <section className={cx(ui.card, ui.form, 'mb-6')}>
      <h2>{t('security.support.title')}</h2>
      <p className="text-muted">{t('security.support.hint')}</p>
      {until ? (
        <p>{t('security.support.until', { date: formatDateTime(until) })}</p>
      ) : (
        support.isSuccess && <p>{t('security.support.none')}</p>
      )}
      {set.isError && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(set.error)}
        </p>
      )}
      <div className={ui.formActions}>
        {until ? (
          <button type="button" className={ui.button()} disabled={set.isPending} onClick={() => set.mutate(0)}>
            {t('security.support.revoke')}
          </button>
        ) : (
          <button type="button" className={ui.button()} disabled={set.isPending || !support.isSuccess} onClick={() => set.mutate(7)}>
            {t('security.support.grant')}
          </button>
        )}
      </div>
    </section>
  )
}

function SignInLog() {
  const { t } = useTranslation()
  const events = useAuthEvents(true)
  return (
    <section>
      <h2>{t('security.log.title')}</h2>
      <p className="text-muted">{t('security.log.hint')}</p>
      {events.isPending ? (
        <Loading />
      ) : events.isError ? (
        <ErrorWithRetry error={events.error} onRetry={() => events.refetch()} />
      ) : events.data.length === 0 ? (
        <p className={ui.state}>{t('security.log.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('security.log.when')}</th>
                <th>{t('security.log.who')}</th>
                <th>{t('security.log.what')}</th>
                <th className="max-md:hidden">{t('security.log.from')}</th>
              </tr>
            </thead>
            <tbody>
              {events.data.map((e) => (
                <tr key={e.id}>
                  <td>{formatDateTime(e.created_at)}</td>
                  <td>
                    {e.user_name ?? e.email}
                    {e.user_name && e.email && <div className="text-sm text-muted">{e.email}</div>}
                  </td>
                  <td>
                    <span className={ui.badge(e.kind === 'login_ok' || e.kind === 'password_changed' ? 'muted' : 'default')}>
                      {t(`security.log.kinds.${e.kind}`)}
                    </span>
                  </td>
                  <td className="max-md:hidden">
                    {e.ip ?? '—'}
                    {deviceName(e.user_agent) && <div className="text-sm text-muted">{deviceName(e.user_agent)}</div>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </section>
  )
}
