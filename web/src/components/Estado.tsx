// Piezas pequeñas para los estados de una pantalla: cargando y error.
import { ApiError } from '../lib/api'

type ConPantalla = { pantallaCompleta?: boolean }

export function Cargando({ texto = 'Cargando…', pantallaCompleta }: { texto?: string } & ConPantalla) {
  return (
    <div className={pantallaCompleta ? 'estado estado--pantalla' : 'estado'} role="status">
      <span className="spinner" aria-hidden="true" />
      {texto}
    </div>
  )
}

export function ErrorConReintento({
  error,
  onReintentar,
  pantallaCompleta,
}: { error: Error; onReintentar: () => void } & ConPantalla) {
  return (
    <div className={pantallaCompleta ? 'estado estado--pantalla' : 'estado'} role="alert">
      <p>{mensajeDe(error)}</p>
      <button type="button" className="boton" onClick={onReintentar}>
        Reintentar
      </button>
    </div>
  )
}

// mensajeDe saca un texto legible de cualquier error. Los de la API ya traen
// un mensaje en español pensado para personas.
export function mensajeDe(error: unknown): string {
  if (error instanceof ApiError) return error.message
  return 'Algo salió mal, intenta de nuevo'
}
