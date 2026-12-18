package models

import (
	"time"

	"github.com/duke-git/lancet/v2/datetime"
)

const (
	GoalPeriodDay  = "day"
	GoalPeriodWeek = "week"

	GoalAtLeast = "at_least"
	// GoalAtMost is the overwork guard: stay below the target.
	GoalAtMost = "at_most"

	GoalScopeProject  = "project"
	GoalScopeLanguage = "language"
	GoalScopeLabel    = "label"
	GoalScopeCategory = "category"

	// Weekdays is a bit set over time.Weekday: bit 0 is Sunday.
	GoalEveryDay = 0b1111111
	GoalWorkdays = 0b0111110
)

// Goal is a user-defined target for coding time per day or week, optionally limited
// to one project, language, label or category. Progress is computed from summaries
// on request; nothing about it is stored.
type Goal struct {
	ID            uint       `json:"id" gorm:"primary_key"`
	User          *User      `json:"-" gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID        string     `json:"-" gorm:"not null; index:idx_goal_user"`
	Title         string     `json:"title" gorm:"type:varchar(128)"`
	Period        string     `json:"period" gorm:"type:varchar(8); not null"`
	TargetSeconds int        `json:"target_seconds" gorm:"not null"`
	Direction     string     `json:"direction" gorm:"type:varchar(16); not null"`
	ScopeType     string     `json:"scope_type" gorm:"type:varchar(16)"`
	ScopeValue    string     `json:"scope_value" gorm:"type:varchar(255)"`
	Weekdays      int        `json:"weekdays" gorm:"not null; default:127"`
	CreatedAt     CustomTime `json:"-" gorm:"timeScale:3"`
}

func (g *Goal) IsValid() bool {
	if g.Period != GoalPeriodDay && g.Period != GoalPeriodWeek {
		return false
	}
	if g.Direction != GoalAtLeast && g.Direction != GoalAtMost {
		return false
	}
	if g.TargetSeconds <= 0 || g.TargetSeconds > 7*24*3600 {
		return false
	}
	if g.Weekdays <= 0 || g.Weekdays > GoalEveryDay {
		return false
	}
	switch g.ScopeType {
	case "":
		return g.ScopeValue == ""
	case GoalScopeProject, GoalScopeLanguage, GoalScopeLabel, GoalScopeCategory:
		return g.ScopeValue != ""
	}
	return false
}

// AppliesOn reports whether a daily goal counts on that weekday. Weekly goals always
// apply.
func (g *Goal) AppliesOn(weekday time.Weekday) bool {
	return g.Period == GoalPeriodWeek || g.Weekdays&(1<<uint(weekday)) != 0
}

func (g *Goal) met(seconds float64) bool {
	if g.Direction == GoalAtMost {
		return seconds <= float64(g.TargetSeconds)
	}
	return seconds >= float64(g.TargetSeconds)
}

type GoalState string

const (
	GoalReached GoalState = "reached"
	GoalMissed  GoalState = "missed"
	// GoalOpen is the running period that has not decided yet.
	GoalOpen GoalState = "open"
	// GoalOff is a day the goal does not apply on.
	GoalOff GoalState = "off"
)

// GoalDay is the time that counts for a goal on one day (midnight in the user's
// time zone), already narrowed to the goal's scope.
type GoalDay struct {
	Date    time.Time
	Seconds float64
}

type GoalPeriod struct {
	From    time.Time `json:"from"`
	Seconds float64   `json:"seconds"`
	State   GoalState `json:"state"`
}

type GoalProgress struct {
	CurrentSeconds float64 `json:"current_seconds"`
	// Reached is true when the running period already meets the goal - for an
	// "at most" goal: when it is still within the limit.
	Reached    bool         `json:"reached"`
	AppliesNow bool         `json:"applies_now"`
	Streak     int          `json:"streak"`
	History    []GoalPeriod `json:"history"`
}

// StateOn rates one period that starts on weekday with seconds counted. A running
// period is "open" unless it has already decided: an "at least" goal that is
// reached, or an "at most" goal that is exceeded.
func (g *Goal) StateOn(weekday time.Weekday, seconds float64, running bool) GoalState {
	switch {
	case !g.AppliesOn(weekday):
		return GoalOff
	case running && g.Direction == GoalAtLeast && !g.met(seconds):
		return GoalOpen
	case running && g.Direction == GoalAtMost && g.met(seconds):
		return GoalOpen
	case g.met(seconds):
		return GoalReached
	default:
		return GoalMissed
	}
}

// EvaluateGoal rates every period covered by days, oldest first; the last day is
// today. A running period is "open" unless it has already decided: an "at least"
// goal that is reached, or an "at most" goal that is exceeded. The streak counts
// reached periods back from the newest, passing over open and off periods.
func EvaluateGoal(goal *Goal, days []GoalDay, startOfWeek time.Weekday) GoalProgress {
	periods := []GoalPeriod{}
	if goal.Period == GoalPeriodWeek {
		for _, d := range days {
			from := datetime.BeginOfWeek(d.Date, startOfWeek)
			if n := len(periods); n > 0 && periods[n-1].From.Equal(from) {
				periods[n-1].Seconds += d.Seconds
				continue
			}
			periods = append(periods, GoalPeriod{From: from, Seconds: d.Seconds})
		}
	} else {
		for _, d := range days {
			periods = append(periods, GoalPeriod{From: d.Date, Seconds: d.Seconds})
		}
	}

	for i := range periods {
		p := &periods[i]
		p.State = goal.StateOn(p.From.Weekday(), p.Seconds, i == len(periods)-1)
	}

	progress := GoalProgress{History: periods}
	if n := len(periods); n > 0 {
		current := periods[n-1]
		progress.CurrentSeconds = current.Seconds
		progress.AppliesNow = current.State != GoalOff
		progress.Reached = goal.met(current.Seconds)
	}
	for i := len(periods) - 1; i >= 0; i-- {
		state := periods[i].State
		if state == GoalOpen || state == GoalOff {
			continue
		}
		if state == GoalMissed {
			break
		}
		progress.Streak++
	}
	return progress
}
