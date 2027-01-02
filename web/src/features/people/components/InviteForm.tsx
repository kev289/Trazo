import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Select } from '@/components/ui/Select'
import { useInvite, type Role } from '@/features/people/api'
import type { Site } from '@/features/sites/api'
import { ApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import { cx, ui } from '@/lib/ui'

// InviteForm invites someone by email. The link comes back once: the admin
// copies it and sends it however they like, since Trazo does not mail it yet.
export function InviteForm({ sites }: { sites: Site[] }) {
  const { t } = useTranslation()
  const invite = useInvite()
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('operator')
  const [siteId, setSiteId] = useState('')
  const [copied, setCopied] = useState(false)
  const needsSite = role === 'operator' && !siteId
  const fields = invite.error instanceof ApiError && invite.error.code === 'invalid_input' ? invite.error.details : {}

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!email.trim() || needsSite) return
    setCopied(false)
    invite.mutate(
      { email: email.trim(), role, site_id: role === 'operator' ? siteId : null },
      { onSuccess: () => setEmail('') },
    )
  }

  async function copy(link: string) {
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }

  return (
    <form className={cx(ui.card, 'mb-6')} onSubmit={submit} aria-label={t('people.invite.title')}>
      <h2>{t('people.invite.title')}</h2>
      <p className="text-muted">{t('people.invite.hint')}</p>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="invite-email">{t('people.invite.email')}</label>
          <input id="invite-email" type="email" autoComplete="off" value={email} onChange={(e) => setEmail(e.target.value)}
            aria-invalid={fields.email ? true : undefined} />
          {fields.email && <p className={ui.fieldError}>{fieldErrorMessage(fields.email)}</p>}
        </div>
        <fieldset className={ui.field}>
          <legend className="mb-1.5 text-sm font-semibold">{t('people.invite.role')}</legend>
          <div className={ui.segmented}>
            {(['operator', 'admin'] as const).map((r) => (
              <label key={r} className={ui.segmentedOption}>
                <input type="radio" name="invite-role" value={r} checked={role === r} onChange={() => setRole(r)} />
                <span>{t(`settings.roles.${r}`)}</span>
              </label>
            ))}
          </div>
        </fieldset>
      </div>
      {role === 'operator' && (
        <div className={ui.field}>
          <label htmlFor="invite-site">{t('people.invite.site')}</label>
          <Select
            id="invite-site"
            value={siteId}
            onChange={setSiteId}
            options={[{ value: '', label: t('people.invite.pickSite') }, ...sites.map((s) => ({ value: s.id, label: s.name }))]}
          />
        </div>
      )}
      {invite.isError && !Object.keys(fields).length && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(invite.error)}
        </p>
      )}
      {invite.isSuccess && (
        <div className={ui.notice('ok')} role="status">
          <p className="mt-0">{t('people.invite.ready', { email: invite.data.invitation.email })}</p>
          <p className="break-all font-mono text-sm">{invite.data.link}</p>
          <button type="button" className={ui.button('default', 'small')} onClick={() => copy(invite.data.link)}>
            {copied ? t('people.invite.copied') : t('people.invite.copy')}
          </button>
        </div>
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={!email.trim() || needsSite || invite.isPending}>
          {invite.isPending ? t('people.invite.sending') : t('people.invite.submit')}
        </button>
      </div>
    </form>
  )
}
