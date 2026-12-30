import { Navigate, Route, Routes } from 'react-router'
import { Layout } from './components/Layout'
import { LoginPage } from './features/auth/LoginPage'
import { RegistroPage } from './features/auth/RegistroPage'
import { RutaProtegida } from './features/auth/RutaProtegida'
import { ProductoDetallePage } from './features/productos/ProductoDetallePage'
import { ProductoFormPage } from './features/productos/ProductoFormPage'
import { ProductosPage } from './features/productos/ProductosPage'

// Mapa de rutas de la app. Las rutas anidadas heredan lo de su padre:
// todo lo que está dentro de <RutaProtegida> exige sesión, y todo lo que está
// dentro de <Layout> se pinta con la barra lateral.
export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/registro" element={<RegistroPage />} />

      <Route element={<RutaProtegida />}>
        <Route element={<Layout />}>
          <Route path="/productos" element={<ProductosPage />} />
          <Route path="/productos/nuevo" element={<ProductoFormPage />} />
          <Route path="/productos/:id" element={<ProductoDetallePage />} />
          <Route path="/productos/:id/editar" element={<ProductoFormPage />} />
        </Route>
      </Route>

      {/* Cualquier otra ruta (incluida "/") lleva a productos. */}
      <Route path="*" element={<Navigate to="/productos" replace />} />
    </Routes>
  )
}
