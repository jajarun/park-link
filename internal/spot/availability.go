package spot

import "time"

// localLoc is the timezone used for weekly-rule weekday/minute math and for
// effective_from/effective_to date boundaries. Users author rules thinking in
// Asia/Shanghai; storage is UTC.
var localLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// RuleCovers reports whether the window [from, to) lies entirely within what the
// rule permits. The rule must be active. effective_from/effective_to are
// interpreted as Asia/Shanghai calendar dates. Weekly rules also use
// Asia/Shanghai for weekday and minute-of-day, and only cover windows that stay
// within a single local calendar day.
func RuleCovers(r AvailabilityRule, from, to time.Time) bool {
	if r.Status != SpotActive {
		return false
	}
	if !from.Before(to) {
		return false
	}
	if r.EffectiveFrom != nil && dateBefore(from, *r.EffectiveFrom) {
		return false
	}
	if r.EffectiveTo != nil {
		// to is exclusive; the last covered instant is just before `to`.
		if dateAfter(to.Add(-time.Nanosecond), *r.EffectiveTo) {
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
		fl, tl := from.In(localLoc), to.In(localLoc)
		if int(fl.Weekday()) != r.Weekday {
			return false
		}
		start := minutesOf(fl)
		end, ok := endMinutes(fl, tl)
		if !ok {
			return false
		}
		return start >= r.StartMinute && end <= r.EndMinute
	default:
		return false
	}
}

func minutesOf(t time.Time) int { return t.Hour()*60 + t.Minute() }

// endMinutes returns the window's end expressed as minutes-from-from's-midnight
// (in from's location), or false if the window leaves from's calendar day
// (other than ending exactly at the next midnight).
func endMinutes(from, to time.Time) (int, bool) {
	fy, fm, fd := from.Date()
	ty, tm, td := to.Date()
	if fy == ty && fm == tm && fd == td {
		return minutesOf(to), true
	}
	next := from.AddDate(0, 0, 1)
	ny, nm, nd := next.Date()
	if ty == ny && tm == nm && td == nd &&
		to.Hour() == 0 && to.Minute() == 0 && to.Second() == 0 && to.Nanosecond() == 0 {
		return 1440, true
	}
	return 0, false
}

// dateBefore reports whether t's calendar date in localLoc is strictly before
// d's calendar date in localLoc.
func dateBefore(t, d time.Time) bool {
	ay, am, ad := t.In(localLoc).Date()
	by, bm, bd := d.In(localLoc).Date()
	if ay != by {
		return ay < by
	}
	if am != bm {
		return am < bm
	}
	return ad < bd
}

// dateAfter reports whether t's calendar date in localLoc is strictly after
// d's calendar date in localLoc.
func dateAfter(t, d time.Time) bool {
	ay, am, ad := t.In(localLoc).Date()
	by, bm, bd := d.In(localLoc).Date()
	if ay != by {
		return ay > by
	}
	if am != bm {
		return am > bm
	}
	return ad > bd
}
