package spot_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/spot"
)

// shanghaiLoc matches the timezone RuleCovers uses for weekday/minute math.
var shanghaiLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// ts parses "YYYY-MM-DD HH:MM" as Asia/Shanghai local time (which is how
// renters/owners think when picking time windows in the UI).
func ts(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, shanghaiLoc)
	if err != nil {
		panic(err)
	}
	return t
}
func tp(s string) *time.Time { v := ts(s); return &v }
func dp(s string) *time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	v := t.UTC()
	return &v
}

func TestRuleCovers_OneOff(t *testing.T) {
	r := spot.AvailabilityRule{
		Kind: spot.RuleOneOff, Status: spot.SpotActive,
		StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00"),
		DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500,
	}
	if !spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 12:00")) {
		t.Fatal("expected covered")
	}
	if spot.RuleCovers(r, ts("2026-06-01 07:00"), ts("2026-06-01 09:00")) {
		t.Fatal("expected not covered (starts too early)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 18:00"), ts("2026-06-01 21:00")) {
		t.Fatal("expected not covered (ends too late)")
	}
	if spot.RuleCovers(r, ts("2026-06-02 09:00"), ts("2026-06-02 12:00")) {
		t.Fatal("expected not covered (wrong day)")
	}
}

func TestRuleCovers_Weekly(t *testing.T) {
	// 2026-06-01 is a Monday => weekday 1
	r := spot.AvailabilityRule{
		Kind: spot.RuleWeekly, Status: spot.SpotActive,
		Weekday: 1, StartMinute: 8 * 60, EndMinute: 18 * 60,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 600,
	}
	if !spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 17:00")) {
		t.Fatal("expected covered")
	}
	if !spot.RuleCovers(r, ts("2026-06-08 08:00"), ts("2026-06-08 18:00")) { // next Monday, exact bounds
		t.Fatal("expected covered (boundaries inclusive)")
	}
	if spot.RuleCovers(r, ts("2026-06-02 09:00"), ts("2026-06-02 17:00")) { // Tuesday
		t.Fatal("expected not covered (wrong weekday)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 07:30"), ts("2026-06-01 09:00")) {
		t.Fatal("expected not covered (too early)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-02 09:00")) { // spans 2 days
		t.Fatal("expected not covered (multi-day)")
	}
}

func TestRuleCovers_EffectiveWindow(t *testing.T) {
	r := spot.AvailabilityRule{
		Kind: spot.RuleWeekly, Status: spot.SpotActive,
		Weekday: 1, StartMinute: 0, EndMinute: 1440,
		DealMode: spot.DealAuto, Unit: spot.UnitDay, PriceCents: 1000,
		EffectiveFrom: dp("2026-06-08"), EffectiveTo: dp("2026-06-30"),
	}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 10:00")) {
		t.Fatal("expected not covered (before effective_from)")
	}
	if !spot.RuleCovers(r, ts("2026-06-08 09:00"), ts("2026-06-08 10:00")) {
		t.Fatal("expected covered (in window)")
	}
}

func TestRuleCovers_InactiveOrBadInput(t *testing.T) {
	r := spot.AvailabilityRule{Kind: spot.RuleOneOff, Status: spot.SpotDisabled, StartAt: tp("2026-06-01 00:00"), EndAt: tp("2026-06-02 00:00")}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 10:00")) {
		t.Fatal("expected not covered (rule disabled)")
	}
	r2 := spot.AvailabilityRule{Kind: spot.RuleOneOff, Status: spot.SpotActive, StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00")}
	if spot.RuleCovers(r2, ts("2026-06-01 12:00"), ts("2026-06-01 12:00")) {
		t.Fatal("expected not covered (zero-length window)")
	}
}
