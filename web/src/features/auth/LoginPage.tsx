import { useState, type FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router'
import { useLogin, useSesion } from './api'
import { MarcoAuth } from './MarcoAuth'
import { Campo } from '../../components/Campo'
import { mensajeDe } from '../../components/Estado'

export function LoginPage() {
  const sesion = useSesion()
  const login = useLogin()
  const navigate = useNavigate()
  const location = useLocation()

  // Estado del formulario: un useState por campo. Son "inputs controlados":
  // React guarda el valor y el input solo lo muestra.
  const [correo, setCorreo] = useState('')
  const [contrasena, setContrasena] = useState('')

  // A dónde volver después de entrar (lo guardó RutaProtegida).
  const desde: string = location.state?.desde ?? '/productos'

  // Si ya hay sesión, el login no tiene sentido: directo a la app.
  if (sesion.data) {
    return <Navigate to={desde} replace />
  }

  function enviar(e: FormEvent) {
    e.preventDefault() // sin esto el navegador recarga la página
    login.mutate({ correo, contrasena }, { onSuccess: () => navigate(desde, { replace: true }) })
  }

  return (
    <MarcoAuth titulo="Inicia sesión">
      <form onSubmit={enviar} noValidate>
        <Campo
          etiqueta="Correo"
          type="email"
          autoComplete="email"
          autoFocus
          required
          value={correo}
          onChange={(e) => setCorreo(e.target.value)}
        />
        <Campo
          etiqueta="Contraseña"
          type="password"
          autoComplete="current-password"
          required
          value={contrasena}
          onChange={(e) => setContrasena(e.target.value)}
        />

        {/* El backend ya manda mensajes claros: "correo o contraseña
            incorrectos", "demasiados intentos fallidos..." */}
        {login.isError && (
          <p className="aviso aviso--error" role="alert">
            {mensajeDe(login.error)}
          </p>
        )}

        <button type="submit" className="boton boton--principal boton--ancho" disabled={login.isPending}>
          {login.isPending ? 'Entrando…' : 'Entrar'}
        </button>
      </form>

      <p className="auth__pie">
        ¿Tu empresa aún no usa Trazo? <Link to="/registro">Regístrala</Link>
      </p>
    </MarcoAuth>
  )
}
