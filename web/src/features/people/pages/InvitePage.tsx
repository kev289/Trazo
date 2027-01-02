import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { Field } from '@/components/ui/Field'
import { Loading } from '@/components/ui/Status'
import { useSession } from '@/features/auth/api'
import { AuthFrame } from '@/features/auth/components/AuthFrame'
import { useAcceptInvitation, useInvitationPreview } from '@/features/people/api'
import { ApiError } from '@/lib/api'
import { errorMessage, fieldErrorMessage } from '@/lib/errors'
import { ui } from '@/lib/ui'

// The page of an invitation link: it says which company invites and as
// what, and the person picks their name and password to come in.
export function InvitePage() {
  const { t } = useTranslation()
  const { token = '' } = useParams()
  const session = useSession()
  const preview = useInvitationPreview(token)
  const accept = useAcceptInvitation(token)
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')

  // Someone already signed in on this device opens the link: the invitation
  // is for another person, so it is not used here.
  if (session.data && !accept.isSuccess) {
    return (
      <AuthFrame title={t('invite.title')}>
        <p className={ui.notice('info')}>{t('invite.signedIn', { name: session.data.user.name })}</p>
        <Link to="/home">{t('invite.goHome')}</Link>
      </AuthFrame>
    )
  }
  if (accept.isSuccess) return <Navigate to="/home" replace />

  if (preview.isPending) {
    return (
      <AuthFrame title={t('invite.title')}>
        <Loading />
      </AuthFrame>
    )
  }
  if (preview.isError) {
    const unusable = preview.error instanceof ApiError && preview.error.status === 404
    return (
      <AuthFrame title={t('invite.title')}>
        <p className={ui.notice('error')} role="alert">
          {unusable ? t('invite.unusable') : errorMessage(preview.error)}
        </p>
        <Link to="/login">{t('auth.signup.loginLink')}</Link>
      </AuthFrame>
    )
  }

  const fields = accept.error instanceof ApiError && accept.error.code === 'invalid_input' ? accept.error.details : {}
  const mismatch = repeat !== '' && repeat !== password

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!name.trim() || password !== repeat) return
    accept.mutate({ name: name.trim(), password }, { onSuccess: () => navigate('/home', { replace: true }) })
  }

  const p = preview.data
  return (
    <AuthFrame title={t('invite.title')}>
      <p>
        {t(p.role === 'admin' ? 'invite.asAdmin' : 'invite.asOperator', { company: p.company, site: p.site_name ?? '' })}
      </p>
      <p className="text-muted">{t('invite.email', { email: p.email })}</p>
      <form onSubmit={submit} noValidate>
        <Field label={t('invite.name')} autoComplete="name" autoFocus value={name} onChange={(e) => setName(e.target.value)}
          error={fields.name && fieldErrorMessage(fields.name)} />
        <Field label={t('auth.password')} type="password" autoComplete="new-password" hint={t('auth.signup.passwordHint')}
          value={password} onChange={(e) => setPassword(e.target.value)} error={fields.password && fieldErrorMessage(fields.password)} />
        <Field label={t('invite.repeat')} type="password" autoComplete="new-password" value={repeat}
          onChange={(e) => setRepeat(e.target.value)} error={mismatch ? t('security.password.mismatch') : undefined} />
        {accept.isError && !Object.keys(fields).length && (
          <p className={ui.notice('error')} role="alert">
            {accept.error instanceof ApiError && accept.error.code === 'invitation_unusable' ? t('invite.unusable') : errorMessage(accept.error)}
          </p>
        )}
        <button type="submit" className={ui.button('primary', 'normal', true)} disabled={!name.trim() || !password || mismatch || accept.isPending}>
          {accept.isPending ? t('invite.joining') : t('invite.join')}
        </button>
      </form>
    </AuthFrame>
  )
}
