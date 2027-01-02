import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation, useNavigate } from 'react-router'
import { useAuthConfig, useLogin, useSession } from '@/features/auth/api'
import { AuthFrame } from '@/features/auth/components/AuthFrame'
import { Field } from '@/components/ui/Field'
import { errorMessage } from '@/lib/errors'
import { ui } from '@/lib/ui'

export function LoginPage() {
  const { t } = useTranslation()
  const session = useSession()
  const login = useLogin()
  const config = useAuthConfig()
  const navigate = useNavigate()
  const location = useLocation()

  // Form state: one useState per field. They are "controlled inputs": React
  // keeps the value and the input only shows it.
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  // Where to go back to after signing in (ProtectedRoute saved it).
  const from: string = location.state?.from ?? '/products'

  // If there is already a session, the login makes no sense: straight to the app.
  if (session.data) {
    return <Navigate to={from} replace />
  }

  function submit(e: FormEvent) {
    e.preventDefault() // without this the browser reloads the page
    login.mutate({ email, password }, { onSuccess: () => navigate(from, { replace: true }) })
  }

  return (
    <AuthFrame title={t('auth.login.title')}>
      <form onSubmit={submit} noValidate>
        <Field
          label={t('auth.email')}
          type="email"
          autoComplete="email"
          autoFocus
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <Field
          label={t('auth.password')}
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />

        {/* The API answers with a code (invalid_credentials,
            too_many_attempts...) and errorMessage translates it. */}
        {login.isError && (
          <p className={ui.notice('error')} role="alert">
            {errorMessage(login.error)}
          </p>
        )}

        <button type="submit" className={ui.button('primary', 'normal', true)} disabled={login.isPending}>
          {login.isPending ? t('auth.login.submitting') : t('auth.login.submit')}
        </button>
      </form>

      {/* With the sign-up closed, people come in by an invitation from their admin. */}
      <p className="mt-5 text-center text-sm">
        {config.data?.signup_enabled ? (
          <>
            {t('auth.login.noAccount')} <Link to="/signup">{t('auth.login.signupLink')}</Link>
          </>
        ) : (
          <span className="text-muted">{t('auth.login.inviteOnly')}</span>
        )}
      </p>
    </AuthFrame>
  )
}
