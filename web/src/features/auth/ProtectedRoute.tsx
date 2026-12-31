import { Navigate, Outlet, useLocation } from 'react-router'
import { useSesion } from './api'
import { Cargando, ErrorConReintento } from '../../components/Estado'

// RutaProtegida envuelve las rutas que necesitan sesión. Si no hay sesión,
// manda al login y recuerda a dónde quería ir la persona (state.desde) para
// devolverla ahí después de entrar.
export function RutaProtegida() {
  const sesion = useSesion()
  const location = useLocation()

  if (sesion.isPending) {
    return <Cargando texto="Revisando tu sesión…" pantallaCompleta />
  }
  if (sesion.isError) {
    return <ErrorConReintento error={sesion.error} onReintentar={() => sesion.refetch()} pantallaCompleta />
  }
  if (sesion.data === null) {
    return <Navigate to="/login" replace state={{ desde: location.pathname + location.search }} />
  }
  // <Outlet /> pinta la ruta hija que coincidió (por ejemplo la lista de productos).
  return <Outlet />
}
