import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { LinkReveal } from '@/components/ui/LinkReveal'
import { Select } from '@/components/ui/Select'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { PLANS, useConsoleEvents, useConsoleOrgs, useCreateOrg, type ConsoleOrg, type Plan } from '@/features/console/api'
import { ApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// The companies on Trazo: create one, and see how each one is used.
export function ConsoleOrgsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const orgs = useConsoleOrgs()

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('console.orgs.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('console.orgs.subtitle')}</p>
        </div>
      </header>
      <NewOrgForm />
      {orgs.isPending ? (
        <Loading />
      ) : orgs.isError ? (
        <ErrorWithRetry error={orgs.error} onRetry={() => orgs.refetch()} />
      ) : orgs.data.length === 0 ? (
        <p className={ui.state}>{t('console.orgs.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('console.columns.company')}</th>
                <th>{t('console.columns.status')}</th>
                <th className={ui.numHead}>{t('console.columns.users')}</th>
                <th className="max-md:hidden">{t('console.columns.lastUse')}</th>
              </tr>
            </thead>
            <tbody>
              {orgs.data.map((o) => (
                <tr key={o.id} className={ui.rowLink} onClick={() => navigate(`/console/orgs/${o.id}`)}>
                  <td>
                    <Link to={`/console/orgs/${o.id}`} onClick={(e) => e.stopPropagation()}>
                      {o.name}
                    </Link>
                    <div className="text-sm text-muted">{t(`console.plans.${o.plan}`)}</div>
                  </td>
                  <td>
                    <OrgStatus org={o} />
                  </td>
                  <td className={ui.numCell}>
                    {o.users}
                    <div className="text-sm text-muted">{t('console.orgs.sites', { count: o.sites })}</div>
                  </td>
                  <td className="max-md:hidden">{o.last_used_at ? formatDateTime(o.last_used_at) : t('console.orgs.neverUsed')}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
      <RecentActivity />
    </>
  )
}

export function OrgStatus({ org }: { org: ConsoleOrg }) {
  const { t } = useTranslation()
  return (
    <span className="inline-flex flex-wrap gap-1">
      <span className={ui.badge(org.status === 'active' ? 'muted' : 'out')}>{t(`console.status.${org.status}`)}</span>
      {org.support_access_until && <span className={ui.badge('default')}>{t('console.support.badge')}</span>}
    </span>
  )
}

function NewOrgForm() {
  const { t } = useTranslation()
  const create = useCreateOrg()
  const [company, setCompany] = useState('')
  const [site, setSite] = useState('')
  const [email, setEmail] = useState('')
  const [plan, setPlan] = useState<Plan>('pilot')
  const fields = create.error instanceof ApiError && create.error.code === 'invalid_input' ? create.error.details : {}

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!company.trim() || !email.trim()) return
    create.mutate(
      { company: company.trim(), site: site.trim(), admin_email: email.trim(), plan },
      {
        onSuccess: () => {
          setCompany('')
          setSite('')
          setEmail('')
        },
      },
    )
  }

  return (
    <form className={cx(ui.card, 'mb-6')} onSubmit={submit} aria-label={t('console.new.title')}>
      <h2>{t('console.new.title')}</h2>
      <p className="text-muted">{t('console.new.hint')}</p>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="org-company">{t('console.new.company')}</label>
          <input id="org-company" value={company} maxLength={120} onChange={(e) => setCompany(e.target.value)} />
          {fields.company && <p className={ui.fieldError}>{fieldErrorMessage(fields.company)}</p>}
        </div>
        <div className={ui.field}>
          <label htmlFor="org-site">{t('console.new.site')}</label>
          <input id="org-site" value={site} maxLength={120} placeholder={t('auth.signup.sitePlaceholder')} onChange={(e) => setSite(e.target.value)} />
        </div>
      </div>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="org-email">{t('console.new.adminEmail')}</label>
          <input id="org-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)} />
          {fields.admin_email && <p className={ui.fieldError}>{fieldErrorMessage(fields.admin_email)}</p>}
        </div>
        <div className={ui.field}>
          <label htmlFor="org-plan">{t('console.new.plan')}</label>
          <Select id="org-plan" value={plan} onChange={(v) => setPlan(v as Plan)} options={PLANS.map((p) => ({ value: p, label: t(`console.plans.${p}`) }))} />
        </div>
      </div>
      {create.isError && !Object.keys(fields).length && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(create.error)}
        </p>
      )}
      {create.isSuccess && (
        <LinkReveal key={create.data.link} message={t('console.new.ready', { company: create.data.organization.name })} link={create.data.link} />
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={!company.trim() || !email.trim() || create.isPending}>
          {create.isPending ? t('console.new.creating') : t('console.new.submit')}
        </button>
      </div>
    </form>
  )
}

function RecentActivity() {
  const { t } = useTranslation()
  const events = useConsoleEvents()
  if (!events.data || events.data.length === 0) return null
  return (
    <section className="mt-8">
      <h2>{t('console.activity.title')}</h2>
      <ul className="m-0 grid list-none gap-2 p-0">
        {events.data.slice(0, 20).map((e) => (
          <li key={e.id} className="border-b border-line pb-2 text-sm">
            <span className="text-muted">{formatDateTime(e.created_at)}</span> · {t(`console.activity.kinds.${kindKey(e.kind)}`)}
            {e.org_name && ` · ${e.org_name}`}
            {e.email && ` · ${e.email}`}
            {e.admin_name && <span className="text-muted"> · {e.admin_name}</span>}
          </li>
        ))}
      </ul>
    </section>
  )
}

const KINDS = ['login_ok', 'login_failed', 'login_blocked', 'org_created', 'org_suspended', 'org_reactivated', 'plan_changed', 'admin_invited'] as const

function kindKey(kind: string): (typeof KINDS)[number] {
  return (KINDS as readonly string[]).includes(kind) ? (kind as (typeof KINDS)[number]) : 'login_ok'
}
