import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { LinkReveal } from '@/components/ui/LinkReveal'
import { Select } from '@/components/ui/Select'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { OrgStatus } from '@/features/console/pages/ConsoleOrgsPage'
import { PLANS, useConsoleOrg, useInviteOrgAdmin, useSetOrgPlan, useSetOrgStatus, type ConsoleOrgDetail, type Plan } from '@/features/console/api'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

export function ConsoleOrgPage() {
  const { t } = useTranslation()
  const { id = '' } = useParams()
  const org = useConsoleOrg(id)
  return (
    <>
      <Link to="/console" className={ui.backLink}>
        ← {t('console.orgs.title')}
      </Link>
      {org.isPending ? <Loading /> : org.isError ? <ErrorWithRetry error={org.error} onRetry={() => org.refetch()} /> : <OrgView org={org.data} />}
    </>
  )
}

function OrgView({ org }: { org: ConsoleOrgDetail }) {
  const { t } = useTranslation()
  const status = useSetOrgStatus(org.id)
  const plan = useSetOrgPlan(org.id)
  const [confirming, setConfirming] = useState(false)
  const failed = [status, plan].find((m) => m.isError)?.error
  const suspended = org.status === 'suspended'

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{org.name}</h1>
          <p className={ui.pageHeaderSub}>
            <OrgStatus org={org} /> {t('console.org.since', { date: formatDateTime(org.created_at) })}
          </p>
          <p className="text-muted">
            {org.last_used_at ? t('console.org.lastUse', { date: formatDateTime(org.last_used_at) }) : t('console.orgs.neverUsed')}
            {org.support_access_until && ` · ${t('console.support.until', { date: formatDateTime(org.support_access_until) })}`}
          </p>
        </div>
      </header>

      {failed && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(failed)}
        </p>
      )}

      <section className={cx(ui.card, 'mb-6')}>
        <h2>{t('console.org.account')}</h2>
        <div className={ui.field}>
          <label htmlFor="org-plan">{t('console.new.plan')}</label>
          <Select id="org-plan" value={org.plan} disabled={plan.isPending} onChange={(v) => plan.mutate(v as Plan)}
            options={PLANS.map((p) => ({ value: p, label: t(`console.plans.${p}`) }))} />
        </div>
        <p className="text-muted">{t(suspended ? 'console.org.suspendedHint' : 'console.org.suspendHint')}</p>
        <div className={ui.formActions}>
          {suspended ? (
            <button type="button" className={ui.button('primary')} disabled={status.isPending} onClick={() => status.mutate(false)}>
              {t('console.org.reactivate')}
            </button>
          ) : confirming ? (
            <>
              <button type="button" className={ui.button('danger')} disabled={status.isPending}
                onClick={() => status.mutate(true, { onSettled: () => setConfirming(false) })}>
                {t('console.org.confirmSuspend', { company: org.name })}
              </button>
              <button type="button" className={ui.button()} onClick={() => setConfirming(false)}>
                {t('common.cancel')}
              </button>
            </>
          ) : (
            <button type="button" className={ui.button()} onClick={() => setConfirming(true)}>
              {t('console.org.suspend')}
            </button>
          )}
        </div>
      </section>

      <section className="mb-6">
        <h2>{t('console.org.admins')}</h2>
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('people.columns.name')}</th>
                <th>{t('people.columns.email')}</th>
                <th className="max-md:hidden">{t('console.org.lastSignIn')}</th>
              </tr>
            </thead>
            <tbody>
              {org.admins.map((a) => (
                <tr key={a.id} className={cx(!a.active && 'text-muted')}>
                  <td>{a.name}</td>
                  <td>{a.email}</td>
                  <td className="max-md:hidden">{a.last_sign_in ? formatDateTime(a.last_sign_in) : '—'}</td>
                </tr>
              ))}
              {org.invitations.map((i) => (
                <tr key={i.id} className="text-muted">
                  <td>{t('console.org.invited')}</td>
                  <td>{i.email}</td>
                  <td className="max-md:hidden">{t('console.org.expires', { date: formatDateTime(i.expires_at) })}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
        <InviteAdmin orgId={org.id} />
      </section>

      <section>
        <h2>{t('console.org.sites', { count: org.sites })}</h2>
        <ul className="m-0 list-none p-0">
          {org.site_list.map((s) => (
            <li key={s.id} className={cx('border-b border-line py-2', !s.active && 'text-muted')}>
              {s.name}
            </li>
          ))}
        </ul>
        <p className="mt-4 text-sm text-muted">{t('console.org.privacy')}</p>
      </section>
    </>
  )
}

function InviteAdmin({ orgId }: { orgId: string }) {
  const { t } = useTranslation()
  const invite = useInviteOrgAdmin(orgId)
  const [email, setEmail] = useState('')

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!email.trim()) return
    invite.mutate(email.trim(), { onSuccess: () => setEmail('') })
  }

  return (
    <form className="mt-4 flex flex-wrap items-end gap-3 [&>div]:mb-0" onSubmit={submit}>
      <div className={cx(ui.field, 'min-w-[240px] flex-1')}>
        <label htmlFor="admin-email">{t('console.org.inviteAdmin')}</label>
        <input id="admin-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
      </div>
      <button type="submit" className={ui.button()} disabled={!email.trim() || invite.isPending}>
        {t('console.org.invite')}
      </button>
      {invite.isError && (
        <p className={cx(ui.notice('error'), 'basis-full')} role="alert">
          {errorMessage(invite.error)}
        </p>
      )}
      {invite.isSuccess && (
        <div className="basis-full">
          <LinkReveal key={invite.data.link} message={t('console.org.inviteReady')} link={invite.data.link} />
        </div>
      )}
    </form>
  )
}
