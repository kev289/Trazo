import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useLogout, useSession } from '../auth/api'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'

// For now Settings shows the account, the language and lets the person sign out.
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

      <section className="card form">
        <h2>{t('settings.preferences')}</h2>
        <p className="text-muted">{t('language.label')}</p>
        <LanguageSwitcher />
      </section>
    </>
  )
}
