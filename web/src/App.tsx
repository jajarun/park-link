import { Routes, Route } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { RequireAuth, RequireAdmin } from './auth/ProtectedRoute'
import LoginPage from './pages/LoginPage'
import AppShell from './layout/AppShell'
import AdminShell from './layout/AdminShell'
import HomePage from './pages/home/HomePage'
import MePage from './pages/me/MePage'
import VehiclesPage from './pages/me/VehiclesPage'
import ProfilePage from './pages/me/ProfilePage'
import NotificationsPage from './pages/me/NotificationsPage'
import CreditPage from './pages/me/CreditPage'
import MyDisputesPage from './pages/me/MyDisputesPage'
import MyBillingPage from './pages/me/MyBillingPage'
import FindSpotsPage from './pages/find/FindSpotsPage'
import SpotDetailPage from './pages/find/SpotDetailPage'
import MyBookingsPage from './pages/bookings/MyBookingsPage'
import BookingDetailPage from './pages/bookings/BookingDetailPage'
import MySpotsPage from './pages/owner/MySpotsPage'
import SubmitClaimPage from './pages/owner/SubmitClaimPage'
import MyClaimsPage from './pages/owner/MyClaimsPage'
import VisitorLinksPage from './pages/owner/VisitorLinksPage'
import VisitorPublicPage from './pages/visitor/VisitorPublicPage'
import VisitorPassPage from './pages/visitor/VisitorPassPage'
import AdminDashboardPage from './pages/admin/AdminDashboardPage'
import AdminUsersPage from './pages/admin/AdminUsersPage'
import AdminSpotsPage from './pages/admin/AdminSpotsPage'
import AdminClaimsPage from './pages/admin/AdminClaimsPage'
import AdminBookingsPage from './pages/admin/AdminBookingsPage'
import AdminPassScannerPage from './pages/admin/AdminPassScannerPage'
import AdminBillingPage from './pages/admin/AdminBillingPage'
import AdminDisputesPage from './pages/admin/AdminDisputesPage'
import AdminAuditPage from './pages/admin/AdminAuditPage'

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/visitor/:token" element={<VisitorPublicPage />} />
        <Route path="/visitor/passes/:passCode" element={<VisitorPassPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route path="/" element={<HomePage />} />
            <Route path="/find" element={<FindSpotsPage />} />
            <Route path="/spots/:id" element={<SpotDetailPage />} />
            <Route path="/bookings" element={<MyBookingsPage />} />
            <Route path="/bookings/:id" element={<BookingDetailPage />} />
            <Route path="/me" element={<MePage />} />
            <Route path="/me/vehicles" element={<VehiclesPage />} />
            <Route path="/me/profile" element={<ProfilePage />} />
            <Route path="/me/notifications" element={<NotificationsPage />} />
            <Route path="/me/credit" element={<CreditPage />} />
            <Route path="/me/disputes" element={<MyDisputesPage />} />
            <Route path="/me/billing" element={<MyBillingPage />} />
            <Route path="/owner/spots" element={<MySpotsPage />} />
            <Route path="/owner/spots/:id/visitor-links" element={<VisitorLinksPage />} />
            <Route path="/owner/claims/new" element={<SubmitClaimPage />} />
            <Route path="/owner/claims" element={<MyClaimsPage />} />
          </Route>
        </Route>
        <Route element={<RequireAdmin />}>
          <Route element={<AdminShell />}>
            <Route path="/admin" element={<AdminDashboardPage />} />
            <Route path="/admin/users" element={<AdminUsersPage />} />
            <Route path="/admin/spots" element={<AdminSpotsPage />} />
            <Route path="/admin/claims" element={<AdminClaimsPage />} />
            <Route path="/admin/bookings" element={<AdminBookingsPage />} />
            <Route path="/admin/passes" element={<AdminPassScannerPage />} />
            <Route path="/admin/billing" element={<AdminBillingPage />} />
            <Route path="/admin/disputes" element={<AdminDisputesPage />} />
            <Route path="/admin/audit" element={<AdminAuditPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  )
}
