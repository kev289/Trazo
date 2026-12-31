import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAllSites, useCreateSite, useRenameSite, useSetSiteActive, type Site } from './api'
import { Field } from '../../components/Field'
import { ErrorWithRetry, Loading } from '../../components/Status'
import { ApiError } from '../../lib/api'
import { errorMessage, fieldErrorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import i18n from '../../i18n'
import { cx, ui } from '../../lib/ui'

// Settings › Sites: add, rename, deactivate and reactivate sites (admin only).
export function SitesPage() {
  const { t } = useTranslation()
  const query = useAllSites()

  return (
    <>
      <Link to="/settings" className={ui.backLink}>
        {t('settings.backToSettings')}
      </Link>
      <header className={ui.pageHeader}>
        <h1>{t('sites.title')}</h1>
      </header>
      <p className="text-muted">{t('sites.intro')}</p>

      <NewSite />

      {query.isPending ? (
        <Loading text={t('sites.loading')} />
      ) : query.isError ? (
        <ErrorWithRetry error={query.error} onRetry={() => query.refetch()} />
      ) : (
        <section className={ui.cardTable}>
          <table className={ui.table}>
            <thead>
              <tr>
                <th>{t('sites.name')}</th>
                <th>{t('sites.status')}</th>
                <th className={ui.numHead}>{t('sites.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {query.data.map((site) => (
                <SiteRow key={site.id} site={site} />
              ))}
            </tbody>
          </table>
        </section>
      )}
    </>
  )
}

function NewSite() {
  const { t } = useTranslation()
  const create = useCreateSite()
  const [name, setName] = useState('')
  const [error, setError] = useState('')

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!name.trim()) {
      setError(t('sites.missingName'))
      return
    }
    setError('')
    create.mutate(name.trim(), {
      onSuccess: () => setName(''),
      onError: (err) => setError(siteError(err)),
    })
  }

  return (
    <form onSubmit={submit} noValidate className={cx(ui.card, ui.form, 'mb-4 flex items-start gap-4 max-sm:flex-col max-sm:items-stretch')}>
      <Field label={t('sites.newName')} value={name} onChange={(e) => setName(e.target.value)} error={error} />
      <div className={ui.formActions}>
        <button type="submit" className={ui.button('primary')} disabled={create.isPending}>
          {create.isPending ? t('sites.adding') : t('sites.add')}
        </button>
      </div>
    </form>
  )
}

function SiteRow({ site }: { site: Site }) {
  const { t } = useTranslation()
  const rename = useRenameSite()
  const setActive = useSetSiteActive()
  const [editing, setEditing] = useState(false)
  const [name, setName] = useState(site.name)
  const [error, setError] = useState('')

  function save(e: FormEvent) {
    e.preventDefault()
    if (!name.trim()) {
      setError(t('sites.missingName'))
      return
    }
    rename.mutate(
      { id: site.id, name: name.trim() },
      { onSuccess: () => (setEditing(false), setError('')), onError: (err) => setError(siteError(err)) },
    )
  }

  function toggle() {
    setError('')
    setActive.mutate({ id: site.id, active: !site.active }, { onError: (err) => setError(siteError(err)) })
  }

  return (
    <tr>
      <td>
        {editing ? (
          <form onSubmit={save} className="flex flex-wrap items-center gap-2 [&_input]:w-auto [&_input]:min-w-40 [&_input]:flex-1">
            <label className="sr-only" htmlFor={`site-${site.id}`}>
              {t('sites.name')}
            </label>
            <input id={`site-${site.id}`} value={name} onChange={(e) => setName(e.target.value)} autoFocus />
            <button type="submit" className={ui.button('primary', 'small')} disabled={rename.isPending}>
              {t('sites.save')}
            </button>
            <button
              type="button"
              className={ui.button('default', 'small')}
              onClick={() => (setEditing(false), setName(site.name), setError(''))}
            >
              {t('common.cancel')}
            </button>
          </form>
        ) : (
          site.name
        )}
        {error && (
          <p className={ui.fieldError} role="alert">
            {error}
          </p>
        )}
      </td>
      <td>
        <span className={ui.badge(site.active ? 'default' : 'muted')}>
          {site.active ? t('sites.active') : t('sites.inactive')}
        </span>
      </td>
      <td className={ui.numCell}>
        <div className="flex flex-wrap items-center justify-end gap-2">
          {!editing && (
            <button
              type="button"
              className={ui.button('default', 'small')}
              aria-label={t('sites.renameLabel', { name: site.name })}
              onClick={() => setEditing(true)}
            >
              {t('sites.rename')}
            </button>
          )}
          <button
            type="button"
            className={ui.button('default', 'small')}
            aria-label={
              site.active
                ? t('sites.deactivateLabel', { name: site.name })
                : t('sites.activateLabel', { name: site.name })
            }
            onClick={toggle}
            disabled={setActive.isPending}
          >
            {site.active ? t('sites.deactivate') : t('sites.activate')}
          </button>
        </div>
      </td>
    </tr>
  )
}

// siteError explains why a site could not be saved or closed, with the
// numbers the API sends in details (how many users, how much stock).
function siteError(error: Error): string {
  if (!(error instanceof ApiError)) return errorMessage(error)
  switch (error.code) {
    case 'site_has_users':
      return i18n.t('sites.errors.hasUsers', { count: Number(error.details.users ?? 0) })
    case 'site_has_stock':
      return i18n.t('sites.errors.hasStock', { quantity: formatNumber(Number(error.details.quantity ?? 0)) })
    case 'invalid_input':
      return error.details.name ? fieldErrorMessage(error.details.name) : errorMessage(error)
    default:
      return errorMessage(error)
  }
}
