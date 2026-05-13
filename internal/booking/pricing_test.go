package booking_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
)

func mustTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func TestComputePricing_Hour(t *testing.T) {
	r := spot.AvailabilityRule{Unit: spot.UnitHour, PriceCents: 500}
	p := booking.ComputePricing(r, mustTime("2026-06-01 09:00"), mustTime("2026-06-01 11:30"), 1000)
	if p.AmountCents != 1500 { // ceil(2.5h)=3 * 500
		t.Fatalf("amount = %d, want 1500", p.AmountCents)
	}
	if p.DurationMinutes != 150 {
		t.Fatalf("duration = %d, want 150", p.DurationMinutes)
	}
	if p.Unit != spot.UnitHour || p.UnitPriceCents != 500 || p.OverdueRateCents != 1000 {
		t.Fatalf("snapshot wrong: %+v", p)
	}
}

func TestComputePricing_DayAndMonth(t *testing.T) {
	rd := spot.AvailabilityRule{Unit: spot.UnitDay, PriceCents: 3000}
	p := booking.ComputePricing(rd, mustTime("2026-06-01 09:00"), mustTime("2026-06-03 08:00"), 0)
	if p.AmountCents != 6000 { // ceil(47h/24)=2 * 3000
		t.Fatalf("day amount = %d, want 6000", p.AmountCents)
	}
	rm := spot.AvailabilityRule{Unit: spot.UnitMonth, PriceCents: 80000}
	p = booking.ComputePricing(rm, mustTime("2026-06-01 00:00"), mustTime("2026-08-01 00:00"), 0)
	if p.AmountCents != 240000 { // ceil(61d/30)=3 * 80000  (61 days = 1464h; 1464/720=2.033 -> ceil 3)
		t.Fatalf("month amount = %d, want 240000", p.AmountCents)
	}
}

func TestComputePricing_MinimumOne(t *testing.T) {
	r := spot.AvailabilityRule{Unit: spot.UnitHour, PriceCents: 500}
	p := booking.ComputePricing(r, mustTime("2026-06-01 09:00"), mustTime("2026-06-01 09:10"), 0)
	if p.AmountCents != 500 || p.DurationMinutes != 10 {
		t.Fatalf("min one: %+v", p)
	}
}

func TestOverdueSurcharge(t *testing.T) {
	if booking.OverdueSurchargeCents(1000, mustTime("2026-06-01 12:00"), mustTime("2026-06-01 11:00")) != 0 {
		t.Fatal("expected 0 when not overdue")
	}
	if got := booking.OverdueSurchargeCents(1000, mustTime("2026-06-01 12:00"), mustTime("2026-06-01 13:30")); got != 2000 {
		t.Fatalf("overdue surcharge = %d, want 2000", got) // ceil(1.5h)=2 * 1000
	}
}

func TestRandomCode(t *testing.T) {
	a, err := booking.RandomCode(16)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(a) != 32 {
		t.Fatalf("len = %d, want 32", len(a))
	}
	b, _ := booking.RandomCode(16)
	if a == b {
		t.Fatal("expected distinct codes")
	}
}
