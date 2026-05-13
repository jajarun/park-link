package booking

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"time"

	"github.com/majh/park-link/internal/spot"
)

type Pricing struct {
	Unit             string
	UnitPriceCents   int64
	DurationMinutes  int
	AmountCents      int64
	OverdueRateCents int64
}

func ceilAtLeastOne(x float64) int {
	n := int(math.Ceil(x))
	if n < 1 {
		return 1
	}
	return n
}

// ComputePricing snapshots the pricing for a booking of [start, end) under rule.
func ComputePricing(rule spot.AvailabilityRule, start, end time.Time, overdueRateCents int64) Pricing {
	dur := end.Sub(start)
	if dur < time.Minute {
		dur = time.Minute
	}
	var qty int
	switch rule.Unit {
	case spot.UnitHour:
		qty = ceilAtLeastOne(dur.Hours())
	case spot.UnitDay:
		qty = ceilAtLeastOne(dur.Hours() / 24)
	case spot.UnitMonth:
		qty = ceilAtLeastOne(dur.Hours() / (24 * 30))
	default:
		qty = 1
	}
	return Pricing{
		Unit:             rule.Unit,
		UnitPriceCents:   rule.PriceCents,
		DurationMinutes:  ceilAtLeastOne(dur.Minutes()),
		AmountCents:      int64(qty) * rule.PriceCents,
		OverdueRateCents: overdueRateCents,
	}
}

// OverdueSurchargeCents is the extra charge when actualEnd is past endAt.
func OverdueSurchargeCents(overdueRateCents int64, endAt, actualEnd time.Time) int64 {
	if !actualEnd.After(endAt) {
		return 0
	}
	return int64(ceilAtLeastOne(actualEnd.Sub(endAt).Hours())) * overdueRateCents
}

// RandomCode returns a hex string from nBytes of crypto/rand entropy.
func RandomCode(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
