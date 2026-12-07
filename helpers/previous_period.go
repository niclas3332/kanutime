package helpers

import (
	"time"

	"github.com/muety/wakapi/models"
)

// PreviousPeriod returns the period a range is compared against ("+12% vs. last
// week"). interval is nil for a custom from/to range.
//
//   - Rolling ranges (last 7/30 days, past 6/12 months, custom): the same length
//     directly before.
//   - Running calendar ranges (this week/month/year): the same elapsed part of the
//     unit before - this week Mon-Wed against last week Mon-Wed. It never runs past
//     the end of that unit (31 March compares with all of February).
//   - Yesterday: the day before. Today: the same weekday last week, up to now.
//   - All time: none.
func PreviousPeriod(interval *models.IntervalKey, from, to time.Time) (time.Time, time.Time, bool) {
	shifted := func(years, months, days int) (time.Time, time.Time, bool) {
		prevFrom := from.AddDate(years, months, days)
		prevTo := to.AddDate(years, months, days)
		if prevTo.After(from) {
			prevTo = from
		}
		return prevFrom, prevTo, true
	}

	switch interval {
	case models.IntervalAny:
		return time.Time{}, time.Time{}, false
	case models.IntervalToday, models.IntervalThisWeek, models.IntervalLastWeek:
		return shifted(0, 0, -7)
	case models.IntervalYesterday:
		return shifted(0, 0, -1)
	case models.IntervalThisMonth, models.IntervalLastMonth:
		// AddDate normalises 31 Feb to 3 Mar; for a range starting on the 1st the
		// clamp above keeps the end inside February.
		return shifted(0, -1, 0)
	case models.IntervalThisYear:
		return shifted(-1, 0, 0)
	}

	length := to.Sub(from)
	if length <= 0 {
		return time.Time{}, time.Time{}, false
	}
	// Ranges of whole days step by calendar days, so a daylight saving switch inside
	// them cannot move the previous range off midnight.
	if from.Hour() == to.Hour() && from.Minute() == to.Minute() && from.Second() == to.Second() {
		days := int(length.Round(24*time.Hour) / (24 * time.Hour))
		return from.AddDate(0, 0, -days), from, true
	}
	return from.Add(-length), from, true
}
