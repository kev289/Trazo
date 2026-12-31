import { useState, type ChangeEvent, type FormEvent } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { useRegistro, useSesion, type DatosRegistro } from './api'
import { MarcoAuth } from './MarcoAuth'
import { Campo } from '../../components/Campo'
import { mensajeDe } from '../../components/Estado'
import { ApiError } from '../../lib/api'

const vacio: DatosRegistro = { empresa: '', sede: '', nombre: '', correo: '', contrasena: '' }

// Errores por campo: { correo: "no es un correo válido", ... }
type Errores = Partial<Record<keyof DatosRegistro, string>>

export function RegistroPage() {
  const sesion = useSesion()
  const registro = useRegistro()
  const navigate = useNavigate()

  // Aquí el formulario es un solo objeto en vez de un useState por campo,
  // porque son cinco campos y así se cambian todos con la misma función.
  const [datos, setDatos] = useState<DatosRegistro>(vacio)
  const [errores, setErrores] = useState<Errores>({})

  if (sesion.data) {
    return <Navigate to="/productos" replace />
  }

  // cambiar devuelve un onChange para el campo indicado.
  function cambiar(campo: keyof DatosRegistro) {
    return (e: ChangeEvent<HTMLInputElement>) => setDatos({ ...datos, [campo]: e.target.value })
  }

  function enviar(e: FormEvent) {
    e.preventDefault()

    // Validación rápida en el navegador. El backend igual valida todo: esto
    // solo evita un viaje a la API por errores obvios.
    const nuevos = validar(datos)
    setErrores(nuevos)
    if (Object.keys(nuevos).length > 0) return

    registro.mutate(datos, {
      onSuccess: () => navigate('/productos', { replace: true }),
      onError: (error) => {
        // 400 datos_invalidos trae "detalles" con un mensaje por campo.
        if (error instanceof ApiError && error.codigo === 'datos_invalidos') {
          setErrores(error.detalles)
        }
        // 409 correo_en_uso: lo ponemos debajo del campo de correo.
        if (error instanceof ApiError && error.codigo === 'correo_en_uso') {
          setErrores({ correo: error.message })
        }
      },
    })
  }

  // El aviso general solo se muestra si el error no quedó en un campo.
  const errorGeneral =
    registro.isError &&
    !(registro.error instanceof ApiError && ['datos_invalidos', 'correo_en_uso'].includes(registro.error.codigo))

  return (
    <MarcoAuth titulo="Registra tu empresa">
      <form onSubmit={enviar} noValidate>
        <Campo etiqueta="Empresa" autoFocus value={datos.empresa} onChange={cambiar('empresa')} error={errores.empresa} />
        <Campo
          etiqueta="Primera sede"
          placeholder="Sede principal"
          ayuda="Opcional. Después puedes agregar más."
          value={datos.sede}
          onChange={cambiar('sede')}
          error={errores.sede}
        />
        <Campo etiqueta="Tu nombre" autoComplete="name" value={datos.nombre} onChange={cambiar('nombre')} error={errores.nombre} />
        <Campo
          etiqueta="Correo"
          type="email"
          autoComplete="email"
          value={datos.correo}
          onChange={cambiar('correo')}
          error={errores.correo}
        />
        <Campo
          etiqueta="Contraseña"
          type="password"
          autoComplete="new-password"
          ayuda="Mínimo 8 caracteres."
          value={datos.contrasena}
          onChange={cambiar('contrasena')}
          error={errores.contrasena}
        />

        {errorGeneral && (
          <p className="aviso aviso--error" role="alert">
            {mensajeDe(registro.error)}
          </p>
        )}

        <button type="submit" className="boton boton--principal boton--ancho" disabled={registro.isPending}>
          {registro.isPending ? 'Creando…' : 'Crear empresa'}
        </button>
      </form>

      <p className="auth__pie">
        ¿Ya tienes cuenta? <Link to="/login">Inicia sesión</Link>
      </p>
    </MarcoAuth>
  )
}

function validar(d: DatosRegistro): Errores {
  const errores: Errores = {}
  if (!d.empresa.trim()) errores.empresa = 'Escribe el nombre de la empresa'
  if (!d.nombre.trim()) errores.nombre = 'Escribe tu nombre'
  if (!d.correo.trim()) errores.correo = 'Escribe tu correo'
  if (d.contrasena.length < 8) errores.contrasena = 'Tiene que tener al menos 8 caracteres'
  return errores
}
