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

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route path="/" element={<HomePage />} />
            <Route path="/find" element={<div className="p-6">占位</div>} />
            <Route path="/bookings" element={<div className="p-6">占位</div>} />
            <Route path="/me" element={<MePage />} />
            <Route path="/me/vehicles" element={<VehiclesPage />} />
            <Route path="/me/profile" element={<ProfilePage />} />
            <Route path="/me/notifications" element={<NotificationsPage />} />
            <Route path="/me/credit" element={<CreditPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  )
}
