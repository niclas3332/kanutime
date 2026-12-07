package helpers

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/models"
)

func TestPreviousPeriod(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	at := func(s string) time.Time {
		parsed, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}

	cases := []struct {
		name             string
		interval         *models.IntervalKey
		from, to         string
		wantFrom, wantTo string
	}{
		// Running calendar ranges: the same elapsed part of the unit before.
		{"this week, Mon-Wed", models.IntervalThisWeek, "2026-12-07 00:00", "2026-12-09 15:00", "2026-11-30 00:00", "2026-12-02 15:00"},
		{"this month", models.IntervalThisMonth, "2026-12-01 00:00", "2026-12-07 17:00", "2026-11-01 00:00", "2026-11-07 17:00"},
		{"this year", models.IntervalThisYear, "2026-01-01 00:00", "2026-12-07 17:00", "2025-01-01 00:00", "2025-12-07 17:00"},
		// 31 March has no 31 February: the previous part ends with the previous unit.
		{"this month on the 31st", models.IntervalThisMonth, "2026-03-01 00:00", "2026-03-31 12:00", "2026-02-01 00:00", "2026-03-01 00:00"},
		// Today compares with the same weekday last week, up to the same time.
		{"today", models.IntervalToday, "2026-12-07 00:00", "2026-12-07 17:00", "2026-11-30 00:00", "2026-11-30 17:00"},
		// A finished day compares with the day before.
		{"yesterday", models.IntervalYesterday, "2026-12-06 00:00", "2026-12-07 00:00", "2026-12-05 00:00", "2026-12-06 00:00"},
		// Rolling ranges: the same length directly before.
		{"last 7 days", models.IntervalPast7Days, "2026-11-30 17:00", "2026-12-07 17:00", "2026-11-23 17:00", "2026-11-30 17:00"},
		{"custom range", nil, "2026-11-01 00:00", "2026-11-11 00:00", "2026-10-22 00:00", "2026-11-01 00:00"},
	}

	for _, c := range cases {
		from, to, ok := PreviousPeriod(c.interval, at(c.from), at(c.to))
		assert.True(t, ok, c.name)
		assert.Equal(t, at(c.wantFrom), from, c.name+": from")
		assert.Equal(t, at(c.wantTo), to, c.name+": to")
	}
}

func TestPreviousPeriod_AllTimeHasNone(t *testing.T) {
	_, _, ok := PreviousPeriod(models.IntervalAny, time.Unix(0, 0), time.Now())
	assert.False(t, ok)
}
