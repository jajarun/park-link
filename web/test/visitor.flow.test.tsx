import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import VisitorPublicPage from '../src/pages/visitor/VisitorPublicPage'

vi.mock('../src/api/visitor', () => ({
  publicGetLink: vi.fn(),
  publicCreateBooking: vi.fn(),
  publicGetPass: vi.fn(),
}))

import * as visitorApi from '../src/api/visitor'

const mockLink = {
  id: 1,
  token: 'tok1',
  spot_id: 5,
  max_uses: 3,
  used_count: 0,
  expires_at: '2099-01-01T00:00:00Z',
  status: 'active' as const,
}

const mockBookingResult = {
  booking: {
    id: 77,
    spot_id: 5,
    renter_user_id: 0,
    vehicle_id: 0,
    visitor_name: '张三',
    visitor_phone: '',
    visitor_plate: '京A8',
    source: 'visitor_link' as const,
    start_at: '2026-06-01T01:00:00Z',
    end_at: '2026-06-01T04:00:00Z',
    status: 'confirmed' as const,
    unit: 'hour',
    unit_price_cents: 0,
    duration_minutes: 180,
    amount_cents: 0,
    overdue_rate_cents: 0,
    deal_mode: 'auto',
    entered_at: null,
    exited_at: null,
    cancel_note: '',
    created_at: '2026-06-01T00:00:00Z',
  },
  pass: {
    id: 10,
    booking_id: 77,
    spot_code: 'B-2',
    plate_no: '京A8',
    valid_from: '2026-06-01T01:00:00Z',
    valid_to: '2026-06-01T04:00:00Z',
    pass_code: 'PASSXYZ',
    status: 'valid' as const,
  },
}

function makeWrapper(token: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: 0 } } })
  return function Wrapper() {
    return (
      <MemoryRouter initialEntries={[`/visitor/${token}`]}>
        <QueryClientProvider client={qc}>
          <Routes>
            <Route path="/visitor/:token" element={<VisitorPublicPage />} />
            <Route
              path="/visitor/passes/:passCode"
              element={<div data-testid="pass-page">PASS_PAGE</div>}
            />
          </Routes>
        </QueryClientProvider>
      </MemoryRouter>
    )
  }
}

describe('VisitorPublicPage flow', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(visitorApi.publicGetLink).mockResolvedValue(mockLink)
    vi.mocked(visitorApi.publicCreateBooking).mockResolvedValue(mockBookingResult)
  })

  it('fills form and navigates to pass page after successful booking', async () => {
    const Wrapper = makeWrapper('tok1')
    render(<Wrapper />)

    // Wait for form to render (link loaded)
    await waitFor(() => {
      expect(screen.getByPlaceholderText('请输入真实姓名')).toBeInTheDocument()
    })

    // Fill in visitor name
    await userEvent.type(screen.getByPlaceholderText('请输入真实姓名'), '张三')

    // Fill in plate number
    await userEvent.type(screen.getByPlaceholderText('例：粤A12345'), '京A8')

    // Fill in start and end datetime-local inputs via fireEvent
    // (userEvent doesn't fully support datetime-local in jsdom)
    const datetimeInputs = document.querySelectorAll('input[type="datetime-local"]')
    const [startInput, endInput] = Array.from(datetimeInputs)
    fireEvent.change(startInput, { target: { value: '2026-06-01T09:00' } })
    fireEvent.change(endInput, { target: { value: '2026-06-01T12:00' } })

    // Submit the form
    const submitBtn = screen.getByRole('button', { name: '确认预约' })
    await userEvent.click(submitBtn)

    // Assert navigation to pass page
    await waitFor(() => {
      expect(screen.getByTestId('pass-page')).toBeInTheDocument()
    })

    // Assert publicCreateBooking was called with correct fields
    expect(visitorApi.publicCreateBooking).toHaveBeenCalledWith(
      'tok1',
      expect.objectContaining({
        visitor_name: '张三',
        visitor_plate: '京A8',
      }),
    )
  })
})
