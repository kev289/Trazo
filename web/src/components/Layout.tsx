import { NavLink, Outlet, useNavigate } from 'react-router'
import { useLogout, useSesion } from '../features/auth/api'
import logoOscuro from '../assets/logo-oscuro.svg'

// Layout es el marco de la app con sesión: barra lateral negra a la izquierda
// y el contenido de cada pantalla a la derecha (<Outlet />).
export function Layout() {
  const { data: perfil } = useSesion()
  const logout = useLogout()
  const navigate = useNavigate()

  function salir() {
    logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })
  }

  return (
    <div className="app">
      <aside className="barra">
        <img src={logoOscuro} alt="Trazo" className="barra__logo" />

        <nav className="barra__nav" aria-label="Principal">
          {/* NavLink pone la clase "active" cuando la ruta coincide. */}
          <NavLink to="/productos">Productos</NavLink>
        </nav>

        {perfil && (
          <div className="barra__usuario">
            <p className="barra__nombre">{perfil.usuario.nombre}</p>
            <p className="barra__detalle">
              {perfil.organizacion.nombre} · {perfil.sede ? perfil.sede.nombre : 'Todas las sedes'}
            </p>
            <button type="button" className="boton boton--claro" onClick={salir} disabled={logout.isPending}>
              {logout.isPending ? 'Saliendo…' : 'Cerrar sesión'}
            </button>
          </div>
        )}
      </aside>

      <main className="contenido">
        <Outlet />
      </main>
    </div>
  )
}
