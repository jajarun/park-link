import { Routes, Route } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { RequireAuth } from './auth/ProtectedRoute'
import LoginPage from './pages/LoginPage'
import AppShell from './layout/AppShell'
import HomePage from './pages/home/HomePage'
import MePage from './pages/me/MePage'
import VehiclesPage from './pages/me/VehiclesPage'
import ProfilePage from './pages/me/ProfilePage'
import NotificationsPage from './pages/me/NotificationsPage'
import CreditPage from './pages/me/CreditPage'
import FindSpotsPage from './pages/find/FindSpotsPage'
import SpotDetailPage from './pages/find/SpotDetailPage'
import MyBookingsPage from './pages/bookings/MyBookingsPage'
import BookingDetailPage from './pages/bookings/BookingDetailPage'
import MySpotsPage from './pages/owner/MySpotsPage'
import SubmitClaimPage from './pages/owner/SubmitClaimPage'
import MyClaimsPage from './pages/owner/MyClaimsPage'
import VisitorLinksPage from './pages/owner/VisitorLinksPage'

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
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
            <Route path="/owner/spots" element={<MySpotsPage />} />
            <Route path="/owner/spots/:id/visitor-links" element={<VisitorLinksPage />} />
            <Route path="/owner/claims/new" element={<SubmitClaimPage />} />
            <Route path="/owner/claims" element={<MyClaimsPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  )
}
