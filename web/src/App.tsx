import { Navigate, Route, Routes } from 'react-router'
import { Layout } from './components/Layout'
import { Pronto } from './components/Pronto'
import { AjustesPage } from './features/ajustes/AjustesPage'
import { LoginPage } from './features/auth/LoginPage'
import { RegistroPage } from './features/auth/RegistroPage'
import { RutaProtegida } from './features/auth/RutaProtegida'
import { ProductoDetallePage } from './features/productos/ProductoDetallePage'
import { ProductoFormPage } from './features/productos/ProductoFormPage'
import { ProductosPage } from './features/productos/ProductosPage'

// Mapa de rutas de la app. Las rutas anidadas heredan lo de su padre:
// todo lo que está dentro de <RutaProtegida> exige sesión, y todo lo que está
// dentro de <Layout> se pinta con el dock.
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
          <Route path="/ajustes" element={<AjustesPage />} />

          {/* Secciones del dock que todavía no están hechas. */}
          <Route path="/inicio" element={<Pronto titulo="Inicio" texto="Aquí irá el resumen del inventario: lo que está bajo el mínimo y los últimos movimientos." />} />
          <Route path="/movimientos" element={<Pronto titulo="Movimientos" texto="Aquí se registrarán las entradas, salidas y transferencias entre sedes." />} />
          <Route path="/escanear" element={<Pronto titulo="Escanear" texto="Aquí se registrará un movimiento con la cámara o con un lector de código." />} />
          <Route path="/alertas" element={<Pronto titulo="Alertas" texto="Aquí saldrán los productos agotados o por debajo del stock mínimo." />} />
        </Route>
      </Route>

      {/* Cualquier otra ruta (incluida "/") lleva a productos. */}
      <Route path="*" element={<Navigate to="/productos" replace />} />
    </Routes>
  )
}
