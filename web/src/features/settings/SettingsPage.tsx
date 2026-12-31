import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { useLogout, useSession } from '../auth/api'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'

// Settings shows the account, the language and sign out. An admin also gets
// links to manage the organization: categories and sites.
export function SettingsPage() {
  const { t } = useTranslation()
  const { data: profile } = useSession()
  const logout = useLogout()
  const navigate = useNavigate()

  function signOut() {
    logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })
  }

  return (
    <>
      <header className="page-header">
        <h1>{t('settings.title')}</h1>
      </header>

      {profile && (
        <section className="card form">
          <h2>{t('settings.account')}</h2>
          <dl className="data">
            <dt>{t('settings.name')}</dt>
            <dd>{profile.user.name}</dd>
            <dt>{t('settings.email')}</dt>
            <dd>{profile.user.email ?? t('common.none')}</dd>
            <dt>{t('settings.company')}</dt>
            <dd>{profile.organization.name}</dd>
            <dt>{t('settings.site')}</dt>
            <dd>{profile.site ? profile.site.name : t('settings.allSites')}</dd>
            <dt>{t('settings.role')}</dt>
            <dd>{t(`settings.roles.${profile.user.role}`)}</dd>
          </dl>
          <div className="form__actions">
            <button type="button" className="btn" onClick={signOut} disabled={logout.isPending}>
              {logout.isPending ? t('settings.loggingOut') : t('settings.logout')}
            </button>
          </div>
        </section>
      )}

      {profile?.user.role === 'admin' && (
        <section className="card form">
          <h2>{t('settings.organization')}</h2>
          <ul className="link-list">
            <li>
              <Link to="/settings/categories">{t('categories.title')}</Link>
              <p className="text-muted">{t('settings.categoriesHint')}</p>
            </li>
            <li>
              <Link to="/settings/sites">{t('sites.title')}</Link>
              <p className="text-muted">{t('settings.sitesHint')}</p>
            </li>
          </ul>
        </section>
      )}

      <section className="card form">
        <h2>{t('settings.preferences')}</h2>
        <p className="text-muted">{t('language.label')}</p>
        <LanguageSwitcher />
      </section>
    </>
  )
}
