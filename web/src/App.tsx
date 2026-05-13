import { Routes, Route } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { RequireAuth } from './auth/ProtectedRoute'
import LoginPage from './pages/LoginPage'
import AppShell from './layout/AppShell'
import HomePage from './pages/home/HomePage'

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
            <Route path="/me" element={<div className="p-6">占位</div>} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  )
}
