package spot

import "time"

// RuleCovers reports whether the window [from, to) lies entirely within what the
// rule permits. The rule must be active; effective_from/effective_to (date,
// inclusive, UTC) are honored. Weekly rules only cover windows that stay within a
// single UTC calendar day.
func RuleCovers(r AvailabilityRule, from, to time.Time) bool {
	if r.Status != SpotActive {
		return false
	}
	if !from.Before(to) {
		return false
	}
	from, to = from.UTC(), to.UTC()
	if r.EffectiveFrom != nil && from.Truncate(24*time.Hour).Before(r.EffectiveFrom.UTC().Truncate(24*time.Hour)) {
		return false
	}
	if r.EffectiveTo != nil {
		// to is exclusive; the last covered instant is just before `to`.
		lastDay := to.Add(-time.Nanosecond).UTC().Truncate(24 * time.Hour)
		if lastDay.After(r.EffectiveTo.UTC().Truncate(24 * time.Hour)) {
			return false
		}
	}
	switch r.Kind {
	case RuleOneOff:
		if r.StartAt == nil || r.EndAt == nil {
			return false
		}
		return !from.Before(r.StartAt.UTC()) && !to.After(r.EndAt.UTC())
	case RuleWeekly:
		if int(from.Weekday()) != r.Weekday {
			return false
		}
		start := minutesOf(from)
		end, ok := endMinutes(from, to)
		if !ok {
			return false
		}
		return start >= r.StartMinute && end <= r.EndMinute
	default:
		return false
	}
}

func minutesOf(t time.Time) int { return t.Hour()*60 + t.Minute() }

// endMinutes returns the window's end expressed as minutes-from-from's-midnight,
// and false if the window leaves from's calendar day (other than ending exactly
// at the next midnight).
func endMinutes(from, to time.Time) (int, bool) {
	fromDay := from.Truncate(24 * time.Hour)
	toDay := to.Truncate(24 * time.Hour)
	switch {
	case toDay.Equal(fromDay):
		return minutesOf(to), true
	case toDay.Equal(fromDay.Add(24*time.Hour)) && to.Equal(toDay):
		return 1440, true
	default:
		return 0, false
	}
}
