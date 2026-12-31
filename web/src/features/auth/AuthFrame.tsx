import type { ReactNode } from 'react'
import { Logo } from '../../components/Logo'

// MarcoAuth es el fondo común del login y del registro: logo arriba y una
// tarjeta centrada con el formulario.
export function MarcoAuth({ titulo, children }: { titulo: string; children: ReactNode }) {
  return (
    <div className="auth">
      <div className="auth__caja">
        <Logo variante="completo" className="auth__logo" />
        <div className="tarjeta">
          <h1 className="auth__titulo">{titulo}</h1>
          {children}
        </div>
      </div>
    </div>
  )
}
