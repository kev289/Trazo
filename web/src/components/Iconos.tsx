// Íconos del dock: trazos simples de 24×24 que toman el color del texto.
import type { ReactNode } from 'react'

function Icono({ children }: { children: ReactNode }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {children}
    </svg>
  )
}

export const IconoInicio = () => (
  <Icono>
    <path d="M4 11 12 4l8 7" />
    <path d="M6 9.5V20h12V9.5" />
    <path d="M10 20v-5h4v5" />
  </Icono>
)

export const IconoProductos = () => (
  <Icono>
    <path d="M12 3 20 7.5v9L12 21l-8-4.5v-9Z" />
    <path d="M4 7.5 12 12l8-4.5" />
    <path d="M12 12v9" />
  </Icono>
)

export const IconoMovimientos = () => (
  <Icono>
    <path d="M7 20V5" />
    <path d="M3.5 8.5 7 5l3.5 3.5" />
    <path d="M17 4v15" />
    <path d="M13.5 15.5 17 19l3.5-3.5" />
  </Icono>
)

export const IconoEscanear = () => (
  <Icono>
    <path d="M4 8V5h3M17 5h3v3M20 16v3h-3M7 19H4v-3" />
    <path d="M8 9v6M11 9v6M13.5 9v6M16 9v6" />
  </Icono>
)

export const IconoAlertas = () => (
  <Icono>
    <path d="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15Z" />
    <path d="M10 20.5a2 2 0 0 0 4 0" />
  </Icono>
)

export const IconoAjustes = () => (
  <Icono>
    <circle cx="12" cy="12" r="3" />
    <path d="M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M5.6 18.4l1.8-1.8M16.6 7.4l1.8-1.8" />
  </Icono>
)
