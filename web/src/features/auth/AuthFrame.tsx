import type { ReactNode } from 'react'
import { Logo } from '../../components/Logo'
import { LanguageSwitcher } from '../../components/LanguageSwitcher'
import { ui } from '../../lib/ui'

// AuthFrame is the shared background of sign-in and sign-up: logo on top, a
// centered card with the form and the language switcher below.
export function AuthFrame({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="grid min-h-screen place-items-center bg-surface-2 px-4 py-8">
      <div className="w-full max-w-[420px]">
        <Logo variant="full" className="mx-auto mb-5 block w-[200px] text-fg" />
        <div className={ui.card}>
          <h1 className="mb-5 text-[1.5rem]">{title}</h1>
          {children}
        </div>
        <LanguageSwitcher className="mt-4 justify-center" />
      </div>
    </div>
  )
}
