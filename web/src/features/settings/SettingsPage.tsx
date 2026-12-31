import { useNavigate } from 'react-router'
import { useLogout, useSesion } from '../auth/api'

// Por ahora Ajustes muestra la cuenta y permite cerrar sesión (antes eso
// estaba al pie de la barra lateral, que ahora es el dock).
export function AjustesPage() {
  const { data: perfil } = useSesion()
  const logout = useLogout()
  const navigate = useNavigate()

  function salir() {
    logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })
  }

  return (
    <>
      <header className="encabezado">
        <h1>Ajustes</h1>
      </header>

      {perfil && (
        <section className="tarjeta formulario">
          <h2>Tu cuenta</h2>
          <dl className="datos">
            <dt>Nombre</dt>
            <dd>{perfil.usuario.nombre}</dd>
            <dt>Correo</dt>
            <dd>{perfil.usuario.correo ?? '—'}</dd>
            <dt>Empresa</dt>
            <dd>{perfil.organizacion.nombre}</dd>
            <dt>Sede</dt>
            <dd>{perfil.sede ? perfil.sede.nombre : 'Todas las sedes'}</dd>
            <dt>Rol</dt>
            <dd>{perfil.usuario.rol}</dd>
          </dl>
          <div className="formulario__acciones">
            <button type="button" className="boton" onClick={salir} disabled={logout.isPending}>
              {logout.isPending ? 'Saliendo…' : 'Cerrar sesión'}
            </button>
          </div>
        </section>
      )}
    </>
  )
}
