import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useNavigate } from 'react-router'
import { Field } from '@/components/ui/Field'
import { AuthFrame } from '@/features/auth/components/AuthFrame'
import { useConsoleAdmin, useConsoleLogin } from '@/features/console/api'
import { errorMessage } from '@/lib/errors'
import { ui } from '@/lib/ui'

// The console's sign-in, only for the people who run Trazo.
export function ConsoleLoginPage() {
  const { t } = useTranslation()
  const admin = useConsoleAdmin()
  const login = useConsoleLogin()
  const navigate = useNavigate()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  if (admin.data) return <Navigate to="/console" replace />

  function submit(e: FormEvent) {
    e.preventDefault()
    login.mutate({ email, password }, { onSuccess: () => navigate('/console', { replace: true }) })
  }

  return (
    <AuthFrame title={t('console.login.title')}>
      <p className="text-muted">{t('console.login.hint')}</p>
      <form onSubmit={submit} noValidate>
        <Field label={t('auth.email')} type="email" autoComplete="username" autoFocus value={email} onChange={(e) => setEmail(e.target.value)} />
        <Field label={t('auth.password')} type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        {login.isError && (
          <p className={ui.notice('error')} role="alert">
            {errorMessage(login.error)}
          </p>
        )}
        <button type="submit" className={ui.button('primary', 'normal', true)} disabled={login.isPending}>
          {login.isPending ? t('auth.login.submitting') : t('auth.login.submit')}
        </button>
      </form>
    </AuthFrame>
  )
}
