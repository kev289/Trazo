import type { ReactNode } from 'react'
import logoClaro from '../../assets/logo-claro.svg'

// MarcoAuth es el fondo común del login y del registro: logo arriba y una
// tarjeta centrada con el formulario.
export function MarcoAuth({ titulo, children }: { titulo: string; children: ReactNode }) {
  return (
    <div className="auth">
      <div className="auth__caja">
        <img src={logoClaro} alt="Trazo" className="auth__logo" />
        <div className="tarjeta">
          <h1 className="auth__titulo">{titulo}</h1>
          {children}
        </div>
      </div>
    </div>
  )
}
