export interface ApiResponse<T> { data: T }
export interface ApiError { code: string; message: string }

export interface User { id: number; nickname: string; avatar_url: string; status: 'active'|'frozen'; credit_score: number; roles: string[] }
export interface Vehicle { id: number; plate_no: string; note: string }
export interface ParkingSpotView { id: number; code: string; area: string; ref_owner_name: string; owner_user_id: number; ownership_status: 'unclaimed'|'pending'|'confirmed'|'frozen'; status: 'active'|'disabled' }
export interface ClaimView { id: number; spot_id: number; user_id: number; proof: string; status: 'pending'|'approved'|'rejected'; reviewer_user_id: number; review_note: string; reviewed_at: string|null; created_at: string }
export interface RuleView {
  id: number; spot_id: number; kind: 'weekly'|'one_off'; weekday: number; start_minute: number; end_minute: number;
  start_at: string|null; end_at: string|null;
  deal_mode: 'auto'|'approval'; unit: 'hour'|'day'|'month'; price_cents: number;
  effective_from: string|null; effective_to: string|null; status: 'active'|'disabled'
}
export interface AvailableSpotView { spot: ParkingSpotView; owner_nickname: string; matched_rules: RuleView[] }
export interface SpotDetailView { spot: ParkingSpotView; owner_nickname: string; active_rules: RuleView[] }

export type BookingStatus = 'pending_approval'|'confirmed'|'in_progress'|'completed'|'cancelled'|'rejected'|'overdue'
export interface BookingView { id: number; spot_id: number; renter_user_id: number; vehicle_id: number; visitor_name: string; visitor_phone: string; visitor_plate: string; source: 'renter'|'visitor_link'; start_at: string; end_at: string; status: BookingStatus; unit: string; unit_price_cents: number; duration_minutes: number; amount_cents: number; overdue_rate_cents: number; deal_mode: string; entered_at: string|null; exited_at: string|null; cancel_note: string; created_at: string }
export interface PassView { id: number; booking_id: number; spot_code: string; plate_no: string; valid_from: string; valid_to: string; pass_code: string; status: 'valid'|'used'|'expired'|'revoked' }
export interface BookingWithPass { booking: BookingView; pass: PassView | null }

export interface VisitorLinkView { id: number; token: string; spot_id: number; max_uses: number; used_count: number; expires_at: string; status: 'active'|'disabled' }

export interface NotificationView { id: number; template: string; content: string; status: 'sent'|'failed'; created_at: string }

export interface CreditEventView { id: number; type: string; delta: number; booking_id: number; note: string; created_at: string }
export interface MyCreditView { score: number; events: CreditEventView[] }

export interface BillingRecordView { id: number; booking_id: number; renter_user_id: number; owner_user_id: number; amount_cents: number; period: string; created_at: string }
export interface BillingStatsView { period: string; total_records: number; total_renter_payable_cents: number; total_owner_receivable_cents: number }

export interface DisputeView { id: number; initiator_user_id: number; booking_id: number; handler_user_id: number; description: string; status: 'open'|'processing'|'resolved'; resolution: string; created_at: string; resolved_at: string|null }

export interface AuditLogView { id: number; actor_user_id: number; target_id: number; action: string; target_type: string; detail: string; created_at: string }
