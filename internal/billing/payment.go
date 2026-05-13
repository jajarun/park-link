package billing

import "context"

// ChargeRequest holds the parameters for a billing charge operation.
type ChargeRequest struct {
	BookingID    uint
	RenterUserID uint
	OwnerUserID  uint
	AmountCents  int64
	Period       string
}

// ChargeResult holds the result of a successful charge.
type ChargeResult struct {
	BillingRecord *BillingRecord // populated by AccountingPayment; future providers may use ExternalID etc.
}

// PaymentProvider abstracts the payment/settlement layer.
type PaymentProvider interface {
	Charge(ctx context.Context, req ChargeRequest) (*ChargeResult, error)
}

// AccountingPayment is a simple ledger-only PaymentProvider that records charges
// in billing_records without calling any external payment gateway.
type AccountingPayment struct {
	repo *BillingRepository
}

// NewAccountingPayment constructs an AccountingPayment backed by the given repo.
func NewAccountingPayment(repo *BillingRepository) *AccountingPayment {
	return &AccountingPayment{repo: repo}
}

// Charge is idempotent: if a record already exists for the booking it is
// returned as-is; otherwise a new BillingRecord is created.
func (p *AccountingPayment) Charge(_ context.Context, req ChargeRequest) (*ChargeResult, error) {
	existing, err := p.repo.FindByBookingID(req.BookingID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &ChargeResult{BillingRecord: existing}, nil
	}
	rec := &BillingRecord{
		BookingID:             req.BookingID,
		RenterUserID:          req.RenterUserID,
		OwnerUserID:           req.OwnerUserID,
		RenterPayableCents:    req.AmountCents,
		OwnerReceivableCents:  req.AmountCents,
		PlatformRetainedCents: 0,
		AmountCents:           req.AmountCents,
		Period:                req.Period,
	}
	if err := p.repo.Create(rec); err != nil {
		return nil, err
	}
	return &ChargeResult{BillingRecord: rec}, nil
}
