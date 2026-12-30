import { useId, type InputHTMLAttributes } from 'react'

// Campo es un input con su etiqueta y su mensaje de error.
// Recibe cualquier prop de <input> (type, value, onChange, autoFocus...) y
// se la pasa tal cual con {...props}.
type Props = InputHTMLAttributes<HTMLInputElement> & {
  etiqueta: string
  error?: string
  ayuda?: string
}

export function Campo({ etiqueta, error, ayuda, ...props }: Props) {
  // useId genera un id único para unir label, input y mensajes (accesibilidad:
  // el lector de pantalla lee el error cuando el input tiene el foco).
  const id = useId()
  const idMensaje = `${id}-mensaje`

  return (
    <div className="campo">
      <label htmlFor={id}>{etiqueta}</label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={error || ayuda ? idMensaje : undefined}
        {...props}
      />
      {error ? (
        <p id={idMensaje} className="campo__error">
          {error}
        </p>
      ) : ayuda ? (
        <p id={idMensaje} className="campo__ayuda">
          {ayuda}
        </p>
      ) : null}
    </div>
  )
}
