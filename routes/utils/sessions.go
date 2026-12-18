package utils

import (
	"sort"
	"time"

	"github.com/muety/wakapi/models"
)

// dayKeyLayout is how a calendar day is keyed: the day in the user's time zone.
const dayKeyLayout = "2006-01-02"

// Session is one working session: a run of durations of any project whose gaps stay
// below the heartbeat timeout - the same rule MergeBlocks counts sessions by.
// Duration is the time actually worked, which can be less than End - Start.
type Session struct {
	Start    time.Time
	End      time.Time
	Duration time.Duration
	// Time per project, language and branch within the session. Projects and languages
	// carry the user's aliases; an empty key means the plugin did not send a value.
	Projects  map[string]time.Duration
	Languages map[string]time.Duration
	Branches  map[string]time.Duration
	// Filled by AttachAIActivity.
	AILinesAdded    int
	HumanLinesAdded int
	Prompts         int
}

// MergeSessions joins durations into sessions, in chronological order. Sessions without
// worked time are left out, the same as MergeBlocks does.
func MergeSessions(durations models.Durations, timeout time.Duration, resolve models.AliasResolver) []*Session {
	sorted := make([]*models.Duration, len(durations))
	copy(sorted, durations)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Time.T().Before(sorted[j].Time.T()) })

	sessions := []*Session{}
	var current *Session

	for _, d := range sorted {
		start := d.Time.T()
		end := start.Add(d.Duration)

		if current == nil || start.Sub(current.End) > timeout {
			current = &Session{
				Start:     start,
				End:       end,
				Projects:  map[string]time.Duration{},
				Languages: map[string]time.Duration{},
				Branches:  map[string]time.Duration{},
			}
			sessions = append(sessions, current)
		}
		if end.After(current.End) {
			current.End = end
		}

		current.Duration += d.Duration
		current.Projects[resolve(models.SummaryProject, d.Project)] += d.Duration
		current.Languages[resolve(models.SummaryLanguage, d.Language)] += d.Duration
		current.Branches[d.Branch] += d.Duration
	}

	// A session without worked time is a single heartbeat (or several at the same
	// moment). It is hidden everywhere (owner's decision 2026-12-18).
	worked := sessions[:0]
	for _, session := range sessions {
		if session.Duration > 0 {
			worked = append(worked, session)
		}
	}
	return worked
}

// MainKey returns the key with the most time. Ties go to the alphabetically first key,
// so the answer does not change between requests. An empty key (no value sent) only
// wins when there is nothing else.
func MainKey(times map[string]time.Duration) string {
	best := ""
	var bestTime time.Duration
	for key, value := range times {
		if key == "" {
			continue
		}
		if best == "" || value > bestTime || (value == bestTime && key < best) {
			best, bestTime = key, value
		}
	}
	return best
}

// AttachAIActivity adds AI lines, human lines and prompts of the given heartbeats to the
// sessions they belong to, and returns the number of prompts that belong to none.
//
// A heartbeat belongs to a session when it lies within the session or at most one
// timeout before or after it (the same tolerance that joins durations into a session).
// Prompts are mostly sent as "app" heartbeats, which never become durations, so they
// often sit just before the work they start. When two neighbouring sessions qualify,
// the nearer one wins. The project does not decide: an agent reports its prompts under
// the folder it was started in, which is often not the project it edits. Filters are
// applied to the heartbeats before, by the caller.
//
// The rules for what counts mirror the AI statistics (services.AIStatsService): prompts
// and AI lines only on AI heartbeats, a prompt only where its length is reported, and
// only added lines.
func AttachAIActivity(sessions []*Session, heartbeats []*models.Heartbeat, timeout time.Duration) int {
	outside := 0

	for _, h := range heartbeats {
		isAI := h.IsAI()
		isPrompt := isAI && h.AIPromptLength > 0
		at := h.Time.T()

		// The first session that has not ended more than one timeout before the heartbeat.
		i := sort.Search(len(sessions), func(i int) bool { return !sessions[i].End.Add(timeout).Before(at) })

		var target *Session
		var targetDistance time.Duration
		for j := i; j < len(sessions) && j <= i+1; j++ {
			session := sessions[j]
			if at.Before(session.Start.Add(-timeout)) || at.After(session.End.Add(timeout)) {
				continue
			}
			distance := distanceTo(session, at)
			if target == nil || distance < targetDistance {
				target, targetDistance = session, distance
			}
		}

		if target == nil {
			if isPrompt {
				outside++
			}
			continue
		}

		if h.HumanLineChanges > 0 {
			target.HumanLinesAdded += h.HumanLineChanges
		}
		if !isAI {
			continue
		}
		if h.AILineChanges > 0 {
			target.AILinesAdded += h.AILineChanges
		}
		if isPrompt {
			target.Prompts++
		}
	}

	return outside
}

func distanceTo(session *Session, at time.Time) time.Duration {
	if at.Before(session.Start) {
		return session.Start.Sub(at)
	}
	if at.After(session.End) {
		return at.Sub(session.End)
	}
	return 0
}

// ContextSwitches counts changes of project between blocks, keyed by the day (in the
// given time zone) the new block starts. A change counts when the next block starts at
// most `window` after the previous block ended, or while it still runs. Blocks come from
// MergeBlocks, so back and forth between two projects within the heartbeat timeout (an
// agent working on one, the user on the other) is one switch, not one per heartbeat.
func ContextSwitches(blocks []Block, window time.Duration, tz *time.Location) map[string]int {
	sorted := make([]Block, len(blocks))
	copy(sorted, blocks)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start.Before(sorted[j].Start) })

	switches := map[string]int{}
	for i := 1; i < len(sorted); i++ {
		previous, next := sorted[i-1], sorted[i]
		if previous.Project == next.Project || next.Start.Sub(previous.End) > window {
			continue
		}
		switches[next.Start.In(tz).Format(dayKeyLayout)]++
	}
	return switches
}

// HourWeekdayHeatmap sums worked time per weekday and hour of day in the given time
// zone, indexed [time.Weekday][hour]. A duration that crosses an hour is split at it.
func HourWeekdayHeatmap(durations models.Durations, tz *time.Location) [7][24]time.Duration {
	var heatmap [7][24]time.Duration
	for _, d := range durations {
		start := d.Time.T().In(tz)
		end := start.Add(d.Duration)
		for start.Before(end) {
			hourEnd := time.Date(start.Year(), start.Month(), start.Day(), start.Hour(), 0, 0, 0, tz).Add(time.Hour)
			if hourEnd.After(end) {
				hourEnd = end
			}
			heatmap[start.Weekday()][start.Hour()] += hourEnd.Sub(start)
			start = hourEnd
		}
	}
	return heatmap
}

// TimePerDay sums worked time per calendar day in the given time zone. Durations never
// cross midnight (the server splits them there), so each counts for the day it starts.
func TimePerDay(durations models.Durations, tz *time.Location) map[string]time.Duration {
	days := map[string]time.Duration{}
	for _, d := range durations {
		days[d.Time.T().In(tz).Format(dayKeyLayout)] += d.Duration
	}
	return days
}

// DayKey is the calendar day of a moment in the given time zone, as used by the
// functions above.
func DayKey(at time.Time, tz *time.Location) string {
	return at.In(tz).Format(dayKeyLayout)
}

// MatchesFilters reports whether a duration belongs to the filtered view.
//
// Filter values are names as the dashboard shows them, that is after the user's
// aliases, so a duration matches by its raw name or by its alias. A label matches the
// projects that carry it (labels maps a project, after aliases, to its labels), and
// "unknown" matches a missing value - the same meaning the summaries give them.
func MatchesFilters(d *models.Duration, filters *models.Filters, resolve models.AliasResolver, labels map[string][]string) bool {
	if filters == nil {
		return true
	}

	matches := func(filter models.OrFilter, summaryType uint8, raw string, aliased bool) bool {
		if !filter.Exists() {
			return true
		}
		if filter.MatchAny(raw) || (raw == "" && filter.MatchAny(models.UnknownSummaryKey)) {
			return true
		}
		return aliased && filter.MatchAny(resolve(summaryType, raw))
	}

	if !matches(filters.Project, models.SummaryProject, d.Project, true) ||
		!matches(filters.Language, models.SummaryLanguage, d.Language, true) ||
		!matches(filters.Editor, models.SummaryEditor, d.Editor, true) ||
		!matches(filters.OS, models.SummaryOS, d.OperatingSystem, true) ||
		!matches(filters.Machine, models.SummaryMachine, d.Machine, true) ||
		!matches(filters.Category, models.SummaryCategory, d.Category, false) ||
		!matches(filters.Branch, models.SummaryBranch, d.Branch, false) ||
		!matches(filters.Entity, models.SummaryEntity, d.Entity, false) {
		return false
	}

	if filters.Label.Exists() {
		for _, label := range labels[resolve(models.SummaryProject, d.Project)] {
			if filters.Label.MatchAny(label) {
				return true
			}
		}
		return false
	}
	return true
}
