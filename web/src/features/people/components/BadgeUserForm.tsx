import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Select } from '@/components/ui/Select'
import { useCreateBadgeUser } from '@/features/people/api'
import type { Site } from '@/features/sites/api'
import { errorMessage } from '@/lib/errors'
import { cx, ui } from '@/lib/ui'

// BadgeUserForm adds an operator who has no email and only identifies with
// a badge at the kiosk, as before the invitations existed.
export function BadgeUserForm({ sites }: { sites: Site[] }) {
  const { t } = useTranslation()
  const create = useCreateBadgeUser()
  const [name, setName] = useState('')
  const [badge, setBadge] = useState('')
  const [siteId, setSiteId] = useState('')
  const ready = name.trim() !== '' && badge.trim() !== '' && siteId !== ''

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!ready) return
    create.mutate(
      { name: name.trim(), badge: badge.trim(), site_id: siteId },
      {
        onSuccess: () => {
          setName('')
          setBadge('')
        },
      },
    )
  }

  return (
    <form className={cx(ui.card, 'mt-6')} onSubmit={submit} aria-label={t('people.badge.title')}>
      <h2>{t('people.badge.title')}</h2>
      <p className="text-muted">{t('people.badge.hint')}</p>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="badge-name">{t('people.badge.name')}</label>
          <input id="badge-name" value={name} maxLength={120} onChange={(e) => setName(e.target.value)} />
        </div>
        <div className={ui.field}>
          <label htmlFor="badge-code">{t('people.badge.badge')}</label>
          <input id="badge-code" value={badge} maxLength={60} onChange={(e) => setBadge(e.target.value)} />
        </div>
        <div className={ui.field}>
          <label htmlFor="badge-site">{t('people.badge.site')}</label>
          <Select
            id="badge-site"
            value={siteId}
            onChange={setSiteId}
            options={[{ value: '', label: t('people.invite.pickSite') }, ...sites.map((s) => ({ value: s.id, label: s.name }))]}
          />
        </div>
      </div>
      {create.isError && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(create.error)}
        </p>
      )}
      {create.isSuccess && (
        <p className={ui.notice('ok')} role="status">
          {t('people.badge.done', { name: create.data.name })}
        </p>
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button()} disabled={!ready || create.isPending}>
          {t('people.badge.submit')}
        </button>
      </div>
    </form>
  )
}
