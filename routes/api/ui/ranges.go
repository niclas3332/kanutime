package ui

import (
	"net/http"
	"time"

	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/utils"
)

// rangeMaxYears is the longest range the endpoints that walk a range day by day accept
// (series, insights, GitHub stats). Every day costs a summary lookup or a pass over the
// range's spans and commits, and the range comes from the client: from=1990-01-01 or
// to=2100-01-01 would mean tens of thousands of them. No real account has more history
// than this, so a longer range is refused instead of being worked through.
const rangeMaxYears = 10

// boundRange limits a range before a handler walks it day by day. The handler has
// already moved from to the user's first heartbeat, the way it did before.
//
//   - to ends at midnight after today in the user's time zone at the latest: later
//     days cannot hold data.
//   - noData means the user has no heartbeat at all, so no range can show anything. A
//     range of theirs that is too long ("all time" starts at the unix epoch) is cut to
//     today instead of refused, so "all time" still answers on a new account.
//   - from never ends up after to; a range that lies entirely after today is empty.
//
// ok is false when the range still spans more than rangeMaxYears.
func boundRange(user *models.User, from, to time.Time, noData bool) (time.Time, time.Time, bool) {
	tz := user.TZ()
	today := utils.BeginOfToday(tz)
	if end := today.AddDate(0, 0, 1); to.After(end) {
		to = end
	}
	if noData && rangeTooLong(from, to) {
		from = today
	}
	if from.After(to) {
		from = to
	}
	return from, to, !rangeTooLong(from, to)
}

func rangeTooLong(from, to time.Time) bool {
	return to.After(from.AddDate(rangeMaxYears, 0, 0))
}

func respondRangeTooLong(w http.ResponseWriter, r *http.Request) {
	respondError(w, r, http.StatusBadRequest, "the range is too long: at most 10 years")
}
