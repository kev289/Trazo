import { Navigate, Outlet, Route, Routes } from 'react-router'
import { AdminOnly } from './components/AdminOnly'
import { Layout } from './components/Layout'
import { LoginPage } from './features/auth/LoginPage'
import { CategoriesPage } from './features/categories/CategoriesPage'
import { CategoryFormPage } from './features/categories/CategoryFormPage'
import { HomePage } from './features/home/HomePage'
import { ProtectedRoute } from './features/auth/ProtectedRoute'
import { SignupPage } from './features/auth/SignupPage'
import { MovementsPage } from './features/movements/MovementsPage'
import { ProductDetailPage } from './features/products/ProductDetailPage'
import { ProductFormPage } from './features/products/ProductFormPage'
import { ProductsPage } from './features/products/ProductsPage'
import { LabelsPage } from './features/labels/LabelsPage'
import { AlertsPage } from './features/alerts/AlertsPage'
import { KioskPage } from './features/kiosk/KioskPage'
import { MovementPanelProvider } from './features/movements/MovementPanel'
import { QrRedirect } from './features/scanner/QrRedirect'
import { ScannerPage } from './features/scanner/ScannerPage'
import { SettingsPage } from './features/settings/SettingsPage'
import { SitesPage } from './features/sites/SitesPage'

// The app's route map. Nested routes inherit from their parent: everything
// inside <ProtectedRoute> requires a session, and everything inside <Layout>
// is drawn with the dock. The kiosk is signed in but has no dock; it shares
// the movement side panel with the rest of the app.
function WithMovementPanel() {
  return (
    <MovementPanelProvider>
      <Outlet />
    </MovementPanelProvider>
  )
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/signup" element={<SignupPage />} />

      <Route element={<ProtectedRoute />}>
        {/* The link inside the QR of a printed label. Keep it stable. */}
        <Route path="/q/:id" element={<QrRedirect />} />
        <Route element={<WithMovementPanel />}>
          <Route path="/kiosk" element={<KioskPage />} />
          <Route element={<Layout />}>
            <Route path="/products" element={<ProductsPage />} />
            <Route path="/products/new" element={<ProductFormPage />} />
            <Route path="/products/:id" element={<ProductDetailPage />} />
            <Route path="/products/:id/edit" element={<ProductFormPage />} />
            <Route path="/movements" element={<MovementsPage />} />
            <Route path="/scan" element={<ScannerPage />} />
            <Route path="/labels" element={<LabelsPage />} />
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="/settings/categories" element={<AdminOnly><CategoriesPage /></AdminOnly>} />
            <Route path="/settings/categories/new" element={<AdminOnly><CategoryFormPage /></AdminOnly>} />
            <Route path="/settings/categories/:id" element={<AdminOnly><CategoryFormPage /></AdminOnly>} />
            <Route path="/settings/sites" element={<AdminOnly><SitesPage /></AdminOnly>} />
            <Route path="/alerts" element={<AlertsPage />} />
            <Route path="/home" element={<HomePage />} />
          </Route>
        </Route>
      </Route>

      {/* Any other route (including "/") goes to products. */}
      <Route path="*" element={<Navigate to="/products" replace />} />
    </Routes>
  )
}
