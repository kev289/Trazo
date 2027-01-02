import { Navigate, Outlet, Route, Routes } from 'react-router'
import { AdminOnly } from '@/features/auth/components/AdminOnly'
import { Layout } from '@/components/layout/Layout'
import { LoginPage } from '@/features/auth/pages/LoginPage'
import { CategoriesPage } from '@/features/categories/pages/CategoriesPage'
import { CategoryFormPage } from '@/features/categories/pages/CategoryFormPage'
import { HomePage } from '@/features/home/pages/HomePage'
import { ProtectedRoute } from '@/features/auth/components/ProtectedRoute'
import { SignupPage } from '@/features/auth/pages/SignupPage'
import { MovementsPage } from '@/features/movements/pages/MovementsPage'
import { ProductDetailPage } from '@/features/products/pages/ProductDetailPage'
import { ProductFormPage } from '@/features/products/pages/ProductFormPage'
import { ProductsPage } from '@/features/products/pages/ProductsPage'
import { LabelsPage } from '@/features/labels/pages/LabelsPage'
import { AlertsPage } from '@/features/alerts/pages/AlertsPage'
import { KioskPage } from '@/features/kiosk/pages/KioskPage'
import { PurchaseListPage } from '@/features/purchases/pages/PurchaseListPage'
import { PurchaseListsPage } from '@/features/purchases/pages/PurchaseListsPage'
import { InvoicePage } from '@/features/invoices/pages/InvoicePage'
import { InvoicesPage } from '@/features/invoices/pages/InvoicesPage'
import { SecurityPage } from '@/features/security/pages/SecurityPage'
import { InvitePage } from '@/features/people/pages/InvitePage'
import { PeoplePage } from '@/features/people/pages/PeoplePage'
import { ConsoleFrame } from '@/features/console/components/ConsoleFrame'
import { ConsoleLoginPage } from '@/features/console/pages/ConsoleLoginPage'
import { ConsoleOrgPage } from '@/features/console/pages/ConsoleOrgPage'
import { ConsoleOrgsPage } from '@/features/console/pages/ConsoleOrgsPage'
import { MovementPanelProvider } from '@/features/movements/components/MovementPanel'
import { QrRedirect } from '@/features/scanner/pages/QrRedirect'
import { ScannerPage } from '@/features/scanner/pages/ScannerPage'
import { SettingsPage } from '@/features/settings/pages/SettingsPage'
import { SitesPage } from '@/features/sites/pages/SitesPage'
import { DataPage } from '@/features/sheets/pages/DataPage'
import { CountPage } from '@/features/counts/pages/CountPage'
import { CountsPage } from '@/features/counts/pages/CountsPage'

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
      {/* The link of an invitation: public, the person has no session yet. */}
      <Route path="/invite/:token" element={<InvitePage />} />

      {/* The platform console: its own sign-in and session, no dock. */}
      <Route path="/console/login" element={<ConsoleLoginPage />} />
      <Route element={<ConsoleFrame />}>
        <Route path="/console" element={<ConsoleOrgsPage />} />
        <Route path="/console/orgs/:id" element={<ConsoleOrgPage />} />
      </Route>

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
            <Route path="/counts" element={<CountsPage />} />
            <Route path="/counts/:id" element={<CountPage />} />
            <Route path="/scan" element={<ScannerPage />} />
            <Route path="/labels" element={<LabelsPage />} />
            <Route path="/settings" element={<SettingsPage />} />
            <Route path="/settings/categories" element={<AdminOnly><CategoriesPage /></AdminOnly>} />
            <Route path="/settings/categories/new" element={<AdminOnly><CategoryFormPage /></AdminOnly>} />
            <Route path="/settings/categories/:id" element={<AdminOnly><CategoryFormPage /></AdminOnly>} />
            <Route path="/settings/sites" element={<AdminOnly><SitesPage /></AdminOnly>} />
            <Route path="/settings/data" element={<AdminOnly><DataPage /></AdminOnly>} />
            <Route path="/settings/security" element={<SecurityPage />} />
            <Route path="/settings/people" element={<AdminOnly><PeoplePage /></AdminOnly>} />
            <Route path="/alerts" element={<AlertsPage />} />
            <Route path="/purchases" element={<AdminOnly><PurchaseListsPage /></AdminOnly>} />
            <Route path="/purchases/:id" element={<AdminOnly><PurchaseListPage /></AdminOnly>} />
            <Route path="/invoices" element={<AdminOnly><InvoicesPage /></AdminOnly>} />
            <Route path="/invoices/:id" element={<AdminOnly><InvoicePage /></AdminOnly>} />
            <Route path="/home" element={<HomePage />} />
          </Route>
        </Route>
      </Route>

      {/* Any other route (including "/") goes to products. */}
      <Route path="*" element={<Navigate to="/products" replace />} />
    </Routes>
  )
}
