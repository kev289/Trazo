import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { Select } from '@/components/ui/Select'
import { ErrorWithRetry, Loading } from '@/components/ui/Status'
import { useIsAdmin } from '@/features/auth/components/AdminOnly'
import { useCategories } from '@/features/categories/api'
import { openCountId, useCounts, useCreateCount, type CountKind, type CountStatus } from '@/features/counts/api'
import { useCurrentSite } from '@/features/sites/currentSite'
import { errorMessage } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { cx, ui } from '@/lib/ui'

// The physical counts: the open ones to count, and the ones already closed.
// An admin opens a new one here.
export function CountsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const counts = useCounts()
  const isAdmin = useIsAdmin()

  return (
    <>
      <header className={ui.pageHeader}>
        <div>
          <h1>{t('counts.title')}</h1>
          <p className={ui.pageHeaderSub}>{t('counts.subtitle')}</p>
        </div>
      </header>

      {isAdmin && <NewCountForm />}

      {counts.isPending ? (
        <Loading text={t('counts.loading')} />
      ) : counts.isError ? (
        <ErrorWithRetry error={counts.error} onRetry={() => counts.refetch()} />
      ) : counts.data.length === 0 ? (
        <p className={ui.state}>{t('counts.empty')}</p>
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('counts.columns.site')}</th>
                <th>{t('counts.columns.scope')}</th>
                <th>{t('counts.columns.status')}</th>
                <th className={ui.numHead}>{t('counts.columns.progress')}</th>
                <th className="max-md:hidden">{t('counts.columns.created')}</th>
              </tr>
            </thead>
            <tbody>
              {counts.data.map((c) => (
                <tr key={c.id} className={ui.rowLink} onClick={() => navigate(`/counts/${c.id}`)}>
                  <td>
                    <Link to={`/counts/${c.id}`} onClick={(e) => e.stopPropagation()}>
                      {c.site_name}
                    </Link>
                  </td>
                  <td>
                    <CountScope kind={c.kind} category={c.category_name} prefix={c.location_prefix} />
                  </td>
                  <td>
                    <CountStatusBadge status={c.status} />
                  </td>
                  <td className={ui.numCell}>
                    {c.counted_count} / {c.line_count}
                  </td>
                  <td className="max-md:hidden">
                    {formatDateTime(c.created_at)} · {c.created_by_name}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}

// CountScope says what a count covers: the whole site, or the category
// and shelf of a cycle count.
export function CountScope({ kind, category, prefix }: { kind: CountKind; category: string | null; prefix: string | null }) {
  const { t } = useTranslation()
  if (kind === 'full') return <>{t('counts.kind.full')}</>
  const parts = [category, prefix && t('counts.shelf', { prefix })].filter(Boolean)
  return <>{`${t('counts.kind.cycle')}: ${parts.join(' · ')}`}</>
}

export function CountStatusBadge({ status }: { status: CountStatus }) {
  const { t } = useTranslation()
  return <span className={ui.badge(status === 'open' ? 'default' : 'muted')}>{t(`counts.status.${status}`)}</span>
}

function NewCountForm() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useCreateCount()
  const current = useCurrentSite()
  const categories = useCategories()
  const [siteId, setSiteId] = useState('')
  const [kind, setKind] = useState<CountKind>('full')
  const [categoryId, setCategoryId] = useState('')
  const [prefix, setPrefix] = useState('')
  const [note, setNote] = useState('')
  const site = siteId || current.siteId || ''
  const cycleMissing = kind === 'cycle' && !categoryId && !prefix.trim()

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!site || cycleMissing) return
    create.mutate(
      {
        site_id: site,
        kind,
        category_id: kind === 'cycle' && categoryId ? categoryId : null,
        location_prefix: kind === 'cycle' && prefix.trim() ? prefix.trim() : null,
        note: note.trim() || null,
      },
      {
        onSuccess: (c) => navigate(`/counts/${c.id}`),
        onError: (error) => {
          const open = openCountId(error)
          if (open) navigate(`/counts/${open}`)
        },
      },
    )
  }

  return (
    <form className={cx(ui.card, 'mb-6')} onSubmit={submit} aria-label={t('counts.new.title')}>
      <h2>{t('counts.new.title')}</h2>
      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor="count-site">{t('counts.new.site')}</label>
          <Select
            id="count-site"
            value={site}
            onChange={setSiteId}
            options={[{ value: '', label: t('counts.new.pickSite') }, ...current.sites.map((s) => ({ value: s.id, label: s.name }))]}
          />
        </div>
        <fieldset className={ui.field}>
          <legend className="mb-1.5 text-sm font-semibold">{t('counts.new.kind')}</legend>
          <div className={ui.segmented}>
            {(['full', 'cycle'] as const).map((k) => (
              <label key={k} className={ui.segmentedOption}>
                <input type="radio" name="count-kind" value={k} checked={kind === k} onChange={() => setKind(k)} />
                <span>{t(`counts.kind.${k}`)}</span>
              </label>
            ))}
          </div>
        </fieldset>
      </div>
      {kind === 'cycle' && (
        <div className={ui.formRow}>
          <div className={ui.field}>
            <label htmlFor="count-category">{t('counts.new.category')}</label>
            <Select
              id="count-category"
              value={categoryId}
              onChange={setCategoryId}
              options={[{ value: '', label: t('counts.new.anyCategory') }, ...(categories.data ?? []).map((c) => ({ value: c.id, label: c.name }))]}
            />
          </div>
          <div className={ui.field}>
            <label htmlFor="count-prefix">{t('counts.new.prefix')}</label>
            <input id="count-prefix" value={prefix} maxLength={40} placeholder="C07" onChange={(e) => setPrefix(e.target.value)} />
            <p className={ui.fieldHint}>{t('counts.new.prefixHint')}</p>
          </div>
        </div>
      )}
      <div className={ui.field}>
        <label htmlFor="count-note">
          {t('counts.new.note')} <span className="text-muted">({t('counts.new.optional')})</span>
        </label>
        <input id="count-note" value={note} maxLength={500} placeholder={t('counts.new.notePlaceholder')} onChange={(e) => setNote(e.target.value)} />
        <p className={ui.fieldHint}>{t('counts.new.noteHint')}</p>
      </div>
      {cycleMissing && <p className={ui.fieldHint}>{t('counts.new.cycleNeedsScope')}</p>}
      {create.isError && !openCountId(create.error) && (
        <p className={ui.notice('error')} role="alert">
          {errorMessage(create.error)}
        </p>
      )}
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={!site || cycleMissing || create.isPending}>
          {create.isPending ? t('counts.new.creating') : t('counts.new.create')}
        </button>
      </div>
    </form>
  )
}
