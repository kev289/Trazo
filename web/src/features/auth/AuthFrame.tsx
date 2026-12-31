import type { ReactNode } from 'react'
import { Logo } from '../../components/Logo'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'

// AuthFrame is the shared background of sign-in and sign-up: logo on top, a
// centered card with the form and the language switcher below.
export function AuthFrame({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="auth">
      <div className="auth__box">
        <Logo variant="full" className="auth__logo" />
        <div className="card">
          <h1 className="auth__title">{title}</h1>
          {children}
        </div>
        <LanguageSwitcher className="auth__language" />
      </div>
    </div>
  )
}
