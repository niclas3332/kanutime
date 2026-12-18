package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func day(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02", s, time.UTC)
	return t
}

// Days are Mon 30.11. to Mon 07.12.2026; today is Monday 07.12.
func goalDays(seconds ...float64) []GoalDay {
	days := make([]GoalDay, len(seconds))
	for i, s := range seconds {
		days[i] = GoalDay{Date: day("2026-11-30").AddDate(0, 0, i), Seconds: s}
	}
	return days
}

func TestGoal_DailyAtLeast(t *testing.T) {
	goal := &Goal{Period: GoalPeriodDay, Direction: GoalAtLeast, TargetSeconds: 3600, Weekdays: GoalWorkdays}
	//                  Mo    Tu    We  Th    Fr    Sa  Su  Mo(today)
	days := goalDays(4000, 3600, 100, 3700, 3600, 0, 0, 1200)

	progress := EvaluateGoal(goal, days, time.Monday)

	states := []GoalState{}
	for _, period := range progress.History {
		states = append(states, period.State)
	}
	assert.Equal(t, []GoalState{
		GoalReached, GoalReached, GoalMissed, GoalReached, GoalReached, GoalOff, GoalOff, GoalOpen,
	}, states)
	assert.Equal(t, 1200.0, progress.CurrentSeconds)
	assert.False(t, progress.Reached)
	assert.True(t, progress.AppliesNow)
	assert.Equal(t, 2, progress.Streak, "weekend days are off, today is still open: Thu + Fri")
}

func TestGoal_DailyAtMostIsAnOverworkGuard(t *testing.T) {
	goal := &Goal{Period: GoalPeriodDay, Direction: GoalAtMost, TargetSeconds: 8 * 3600, Weekdays: GoalEveryDay}
	days := goalDays(9*3600, 3600, 3600, 9*3600)

	progress := EvaluateGoal(goal, days, time.Monday)

	assert.Equal(t, GoalMissed, progress.History[3].State, "today is already over the limit")
	assert.Equal(t, 0, progress.Streak)
	assert.False(t, progress.Reached)

	progress = EvaluateGoal(goal, goalDays(9*3600, 3600, 3600, 600), time.Monday)
	assert.Equal(t, GoalOpen, progress.History[3].State, "below the limit, but the day is not over")
	assert.Equal(t, 2, progress.Streak)
	assert.True(t, progress.Reached, "within the limit so far")
}

func TestGoal_WeeklyCountsWholeWeeksFromTheStartOfWeek(t *testing.T) {
	goal := &Goal{Period: GoalPeriodWeek, Direction: GoalAtLeast, TargetSeconds: 10 * 3600}
	// Mon 23.11. to Mon 07.12.: two complete weeks and the current Monday.
	days := make([]GoalDay, 15)
	for i := range days {
		days[i] = GoalDay{Date: day("2026-11-23").AddDate(0, 0, i), Seconds: 2 * 3600}
	}

	progress := EvaluateGoal(goal, days, time.Monday)

	if assert.Len(t, progress.History, 3) {
		assert.Equal(t, day("2026-11-23"), progress.History[0].From)
		assert.Equal(t, 14.0*3600, progress.History[0].Seconds)
		assert.Equal(t, GoalReached, progress.History[0].State)
		assert.Equal(t, GoalOpen, progress.History[2].State)
	}
	assert.Equal(t, 2.0*3600, progress.CurrentSeconds)
	assert.Equal(t, 2, progress.Streak)
}

// StateOn rates one single day, as the calendar shows it: a finished day is reached
// or missed, only the running day can still be open.
func TestGoal_StateOnRatesOneDay(t *testing.T) {
	atLeast := &Goal{Period: GoalPeriodDay, Direction: GoalAtLeast, TargetSeconds: 3600, Weekdays: GoalWorkdays}
	assert.Equal(t, GoalReached, atLeast.StateOn(time.Monday, 3600, false))
	assert.Equal(t, GoalMissed, atLeast.StateOn(time.Monday, 3599, false), "a finished day below target is missed, not open")
	assert.Equal(t, GoalOpen, atLeast.StateOn(time.Monday, 100, true))
	assert.Equal(t, GoalReached, atLeast.StateOn(time.Monday, 4000, true))
	assert.Equal(t, GoalOff, atLeast.StateOn(time.Sunday, 4000, false))

	atMost := &Goal{Period: GoalPeriodDay, Direction: GoalAtMost, TargetSeconds: 3600, Weekdays: GoalEveryDay}
	assert.Equal(t, GoalReached, atMost.StateOn(time.Sunday, 3000, false))
	assert.Equal(t, GoalOpen, atMost.StateOn(time.Sunday, 3000, true))
	assert.Equal(t, GoalMissed, atMost.StateOn(time.Sunday, 4000, true))
}

func TestGoal_Validation(t *testing.T) {
	valid := Goal{Period: GoalPeriodDay, Direction: GoalAtLeast, TargetSeconds: 60, Weekdays: GoalEveryDay}
	assert.True(t, valid.IsValid())

	for name, change := range map[string]func(g *Goal){
		"unknown period":        func(g *Goal) { g.Period = "month" },
		"unknown direction":     func(g *Goal) { g.Direction = "exactly" },
		"no target":             func(g *Goal) { g.TargetSeconds = 0 },
		"no weekday":            func(g *Goal) { g.Weekdays = 0 },
		"unknown scope":         func(g *Goal) { g.ScopeType = "editor"; g.ScopeValue = "vim" },
		"scope without a value": func(g *Goal) { g.ScopeType = GoalScopeProject },
		"value without a scope": func(g *Goal) { g.ScopeValue = "kanu" },
		"more than a week":      func(g *Goal) { g.TargetSeconds = 8 * 24 * 3600 },
	} {
		g := valid
		change(&g)
		assert.False(t, g.IsValid(), name)
	}
}
