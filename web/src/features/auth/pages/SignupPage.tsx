import { useState, type ChangeEvent, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useNavigate } from 'react-router'
import { useAuthConfig, useSession, useSignup, type SignupInput } from '@/features/auth/api'
import { AuthFrame } from '@/features/auth/components/AuthFrame'
import { Field } from '@/components/ui/Field'
import { ApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import i18n from '@/i18n'
import { ui } from '@/lib/ui'

const empty: SignupInput = { company: '', site: '', name: '', email: '', password: '' }

// Errors per field: { email: "It is not a valid email", ... }
type FieldErrors = Partial<Record<keyof SignupInput, string>>

export function SignupPage() {
  const { t } = useTranslation()
  const session = useSession()
  const signup = useSignup()
  const config = useAuthConfig()
  const navigate = useNavigate()

  // Here the form is a single object instead of one useState per field,
  // because there are five fields and this way the same function changes them all.
  const [input, setInput] = useState<SignupInput>(empty)
  const [errors, setErrors] = useState<FieldErrors>({})

  if (session.data) {
    return <Navigate to="/products" replace />
  }

  // Closed sign-up: companies are created by Trazo and people are invited.
  if (config.isSuccess && !config.data.signup_enabled) {
    return (
      <AuthFrame title={t('auth.signup.title')}>
        <p className={ui.notice('info')}>{t('auth.signup.closed')}</p>
        <p className="mt-5 text-center text-sm">
          {t('auth.signup.haveAccount')} <Link to="/login">{t('auth.signup.loginLink')}</Link>
        </p>
      </AuthFrame>
    )
  }

  // change returns an onChange for the given field.
  function change(field: keyof SignupInput) {
    return (e: ChangeEvent<HTMLInputElement>) => setInput({ ...input, [field]: e.target.value })
  }

  function submit(e: FormEvent) {
    e.preventDefault()

    // Quick check in the browser. The backend still validates everything:
    // this only saves a trip to the API for obvious mistakes.
    const found = validate(input)
    setErrors(found)
    if (Object.keys(found).length > 0) return

    // If the first site is left empty, it is sent with the placeholder's name
    // in the current language ("Sede principal" or "Main site").
    const body = { ...input, site: input.site.trim() || t('auth.signup.sitePlaceholder') }

    signup.mutate(body, {
      onSuccess: () => navigate('/products', { replace: true }),
      onError: (error) => {
        // 400 invalid_input brings "details" with a problem code per field.
        if (error instanceof ApiError && error.code === 'invalid_input') {
          const byField: FieldErrors = {}
          for (const [field, code] of Object.entries(error.details)) {
            byField[field as keyof SignupInput] = fieldErrorMessage(code)
          }
          setErrors(byField)
        }
        // 409 email_in_use: shown under the email field.
        if (error instanceof ApiError && error.code === 'email_in_use') {
          setErrors({ email: errorMessage(error) })
        }
      },
    })
  }

  // The general notice only shows if the error did not land on a field.
  const generalError =
    signup.isError &&
    !(signup.error instanceof ApiError && ['invalid_input', 'email_in_use'].includes(signup.error.code))

  return (
    <AuthFrame title={t('auth.signup.title')}>
      <form onSubmit={submit} noValidate>
        <Field label={t('auth.signup.company')} autoFocus value={input.company} onChange={change('company')} error={errors.company} />
        <Field
          label={t('auth.signup.site')}
          placeholder={t('auth.signup.sitePlaceholder')}
          hint={t('auth.signup.siteHint')}
          value={input.site}
          onChange={change('site')}
          error={errors.site}
        />
        <Field label={t('auth.signup.name')} autoComplete="name" value={input.name} onChange={change('name')} error={errors.name} />
        <Field
          label={t('auth.email')}
          type="email"
          autoComplete="email"
          value={input.email}
          onChange={change('email')}
          error={errors.email}
        />
        <Field
          label={t('auth.password')}
          type="password"
          autoComplete="new-password"
          hint={t('auth.signup.passwordHint')}
          value={input.password}
          onChange={change('password')}
          error={errors.password}
        />

        {generalError && (
          <p className={ui.notice('error')} role="alert">
            {errorMessage(signup.error)}
          </p>
        )}

        <button type="submit" className={ui.button('primary', 'normal', true)} disabled={signup.isPending}>
          {signup.isPending ? t('auth.signup.submitting') : t('auth.signup.submit')}
        </button>
      </form>

      <p className="mt-5 text-center text-sm">
        {t('auth.signup.haveAccount')} <Link to="/login">{t('auth.signup.loginLink')}</Link>
      </p>
    </AuthFrame>
  )
}

// validate runs when the form is sent, so it reads the texts with i18n.t
// (outside a component there is no useTranslation).
function validate(input: SignupInput): FieldErrors {
  const errors: FieldErrors = {}
  if (!input.company.trim()) errors.company = i18n.t('auth.signup.missingCompany')
  if (!input.name.trim()) errors.name = i18n.t('auth.signup.missingName')
  if (!input.email.trim()) errors.email = i18n.t('auth.signup.missingEmail')
  if (input.password.length < 8) errors.password = i18n.t('fieldErrors.password_too_short')
  return errors
}
