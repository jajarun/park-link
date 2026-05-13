import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import SpotDetailPage from '../src/pages/find/SpotDetailPage'
import { localInputToRFC3339 } from '../src/utils/time'

// Mock the API modules
vi.mock('../src/api/spots', () => ({
  getSpotDetail: vi.fn(),
}))
vi.mock('../src/api/users', () => ({
  listMyVehicles: vi.fn(),
}))
vi.mock('../src/api/bookings', () => ({
  createBooking: vi.fn(),
}))

import * as spotsApi from '../src/api/spots'
import * as usersApi from '../src/api/users'
import * as bookingsApi from '../src/api/bookings'

const mockSpotDetail = {
  spot: {
    id: 1,
    code: 'A-1',
    area: '1栋',
    owner_user_id: 99,
    ownership_status: 'confirmed' as const,
    status: 'active' as const,
    ref_owner_name: '',
  },
  owner_nickname: 'O',
  active_rules: [
    {
      id: 7,
      spot_id: 1,
      kind: 'one_off' as const,
      weekday: 0,
      start_minute: 0,
      end_minute: 0,
      start_at: '2026-06-01T08:00:00Z',
      end_at: '2026-06-01T20:00:00Z',
      deal_mode: 'auto' as const,
      unit: 'hour' as const,
      price_cents: 500,
      effective_from: null,
      effective_to: null,
      status: 'active' as const,
    },
  ],
}

const mockVehicles = [{ id: 11, plate_no: '京A1', note: '' }]

const mockBookingResult = {
  booking: {
    id: 42,
    spot_id: 1,
    renter_user_id: 1,
    vehicle_id: 11,
    visitor_name: '',
    visitor_phone: '',
    visitor_plate: '',
    source: 'renter' as const,
    start_at: '2026-06-01T01:00:00.000Z',
    end_at: '2026-06-01T04:00:00.000Z',
    status: 'confirmed' as const,
    unit: 'hour',
    unit_price_cents: 500,
    duration_minutes: 180,
    amount_cents: 1500,
    overdue_rate_cents: 0,
    deal_mode: 'auto',
    entered_at: null,
    exited_at: null,
    cancel_note: '',
    created_at: '2026-06-01T00:00:00Z',
  },
  pass: {
    id: 1,
    booking_id: 42,
    spot_code: 'A-1',
    plate_no: '京A1',
    valid_from: '2026-06-01T01:00:00Z',
    valid_to: '2026-06-01T04:00:00Z',
    pass_code: 'CODE42',
    status: 'valid' as const,
  },
}

function makeWrapper(url: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: 0 } } })
  return function Wrapper() {
    return (
      <MemoryRouter initialEntries={[url]}>
        <QueryClientProvider client={qc}>
          <Routes>
            <Route path="/spots/:id" element={<SpotDetailPage />} />
            <Route path="/bookings/:id" element={<div data-testid="booking-detail">BookingDetail</div>} />
          </Routes>
        </QueryClientProvider>
      </MemoryRouter>
    )
  }
}

describe('SpotDetailPage booking form', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(spotsApi.getSpotDetail).mockResolvedValue(mockSpotDetail)
    vi.mocked(usersApi.listMyVehicles).mockResolvedValue(mockVehicles)
    vi.mocked(bookingsApi.createBooking).mockResolvedValue(mockBookingResult)
  })

  it('loads spot and vehicles, submits booking with correct RFC3339 params', async () => {
    const fromLocal = '2026-06-01T09:00'
    const toLocal = '2026-06-01T12:00'
    const url = `/spots/1?from=${encodeURIComponent(fromLocal)}&to=${encodeURIComponent(toLocal)}`
    const Wrapper = makeWrapper(url)
    render(<Wrapper />)

    // Wait for spot and vehicles to load
    await waitFor(() => {
      expect(screen.getByText('A-1')).toBeInTheDocument()
    })

    // Vehicle select should be visible
    await waitFor(() => {
      expect(screen.getByRole('combobox')).toBeInTheDocument()
    })

    // Select the vehicle
    const select = screen.getByRole('combobox')
    await userEvent.selectOptions(select, '11')

    // Click the submit button
    const submitBtn = screen.getByRole('button', { name: '立即下单' })
    await userEvent.click(submitBtn)

    // Assert createBooking was called with correct args
    await waitFor(() => {
      expect(bookingsApi.createBooking).toHaveBeenCalledWith({
        spot_id: 1,
        vehicle_id: 11,
        start: localInputToRFC3339(fromLocal),
        end: localInputToRFC3339(toLocal),
      })
    })

    // After success, navigate to booking detail
    await waitFor(() => {
      expect(screen.getByTestId('booking-detail')).toBeInTheDocument()
    })
  })
})
