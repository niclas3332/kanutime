package utils

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/models"
)

func sessionTestTime(minute int) models.CustomTime {
	return models.CustomTime(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute))
}

func identityAlias(_ uint8, key string) string { return key }

func TestMergeSessions(t *testing.T) {
	at := sessionTestTime
	durations := models.Durations{
		{Time: at(0), Duration: 10 * time.Minute, Project: "kanu", Language: "Go", Branch: "main"},
		{Time: at(13), Duration: 5 * time.Minute, Project: "kanu", Language: "TypeScript", Branch: "main"},
		// another project 0 minutes after the last duration: same session
		{Time: at(18), Duration: 20 * time.Minute, Project: "boat", Language: "Go", Branch: "feat/x"},
		// 30 minutes of nothing: a new session
		{Time: at(68), Duration: 5 * time.Minute, Project: "kanu", Language: "Go", Branch: "main"},
	}

	sessions := MergeSessions(durations, 10*time.Minute, identityAlias)

	if assert.Len(t, sessions, 2) {
		first := sessions[0]
		assert.Equal(t, at(0).T(), first.Start)
		assert.Equal(t, at(38).T(), first.End)
		assert.Equal(t, 35*time.Minute, first.Duration, "the gap between the durations is no work")
		assert.Equal(t, map[string]time.Duration{"kanu": 15 * time.Minute, "boat": 20 * time.Minute}, first.Projects)
		assert.Equal(t, "Go", MainKey(first.Languages))
		assert.Equal(t, "feat/x", MainKey(first.Branches))

		assert.Equal(t, at(68).T(), sessions[1].Start)
		assert.Equal(t, 5*time.Minute, sessions[1].Duration)
	}
}

func TestMergeSessions_CountsLikeMergeBlocks(t *testing.T) {
	at := sessionTestTime
	durations := models.Durations{
		{Time: at(30), Duration: time.Minute, Project: "b"},
		{Time: at(0), Duration: 10 * time.Minute, Project: "a"},
		{Time: at(20), Duration: 5 * time.Minute, Project: "a"}, // exactly the timeout after the first: same session
		{Time: at(60), Duration: time.Minute, Project: "a"},
	}

	_, count := MergeBlocks(durations, 10*time.Minute, identityAlias)
	sessions := MergeSessions(durations, 10*time.Minute, identityAlias)

	assert.Len(t, sessions, count)
	assert.Equal(t, at(0).T(), sessions[0].Start, "input order does not matter")
}

func TestMergeSessions_AppliesAliases(t *testing.T) {
	durations := models.Durations{
		{Time: sessionTestTime(0), Duration: time.Minute, Project: "kanu-old", Language: "golang"},
		{Time: sessionTestTime(1), Duration: time.Minute, Project: "kanu", Language: "Go"},
	}
	alias := func(_ uint8, key string) string {
		switch key {
		case "kanu-old":
			return "kanu"
		case "golang":
			return "Go"
		}
		return key
	}

	sessions := MergeSessions(durations, 10*time.Minute, alias)

	assert.Equal(t, map[string]time.Duration{"kanu": 2 * time.Minute}, sessions[0].Projects)
	assert.Equal(t, map[string]time.Duration{"Go": 2 * time.Minute}, sessions[0].Languages)
}

func TestMainKey_PrefersTimeThenName(t *testing.T) {
	assert.Equal(t, "", MainKey(nil))
	assert.Equal(t, "b", MainKey(map[string]time.Duration{"a": time.Minute, "b": 2 * time.Minute}))
	assert.Equal(t, "a", MainKey(map[string]time.Duration{"b": time.Minute, "a": time.Minute}))
	assert.Equal(t, "", MainKey(map[string]time.Duration{"": time.Hour}), "an unknown value is no main value")
	assert.Equal(t, "Go", MainKey(map[string]time.Duration{"": time.Hour, "Go": time.Minute}))
}

func TestAttachAIActivity(t *testing.T) {
	at := sessionTestTime
	timeout := 10 * time.Minute
	sessions := MergeSessions(models.Durations{
		{Time: at(0), Duration: 30 * time.Minute, Project: "kanu"},  // session 1: 0-30
		{Time: at(45), Duration: 30 * time.Minute, Project: "boat"}, // session 2: 45-75
	}, timeout, identityAlias)

	ai := func(minute int, project string, prompt, aiLines, humanLines int) *models.Heartbeat {
		return &models.Heartbeat{Time: at(minute), Project: project, Category: models.AICategory, AIPromptLength: prompt, AILineChanges: aiLines, HumanLineChanges: humanLines}
	}
	heartbeats := []*models.Heartbeat{
		ai(5, "kanu", 120, 40, 0),
		ai(-8, "kanu", 50, 0, 0),  // prompt shortly before the session started
		ai(36, "kanu", 50, 0, 0),  // 6 min after session 1, 9 min before session 2: nearer to session 1
		ai(40, "boat", 50, 0, 0),  // inside both windows, nearer to session 2
		ai(50, "boat", 0, -12, 0), // removed lines are no added lines
		{Time: at(55), Project: "boat", Category: "coding", HumanLineChanges: 7, AIPromptLength: 99}, // human work: lines count, the prompt length does not
		ai(100, "boat", 50, 0, 0), // after every session: outside
		// An agent reports prompts under the folder it was started in, which is often
		// not the project it edits, so the project does not decide; the time does.
		ai(20, "home", 50, 3, 0),
	}

	outside := AttachAIActivity(sessions, heartbeats, timeout)

	assert.Equal(t, 4, sessions[0].Prompts)
	assert.Equal(t, 43, sessions[0].AILinesAdded)
	assert.Equal(t, 0, sessions[0].HumanLinesAdded)
	assert.Equal(t, 1, sessions[1].Prompts)
	assert.Equal(t, 0, sessions[1].AILinesAdded)
	assert.Equal(t, 7, sessions[1].HumanLinesAdded)
	assert.Equal(t, 1, outside)
}

func TestContextSwitches(t *testing.T) {
	at := sessionTestTime
	berlin, _ := time.LoadLocation("Europe/Berlin")
	blocks := []Block{
		{Project: "kanu", Start: at(0).T(), End: at(60).T()},
		{Project: "boat", Start: at(30).T(), End: at(90).T()},                 // overlaps: a switch
		{Project: "boat", Start: at(100).T(), End: at(110).T()},               // same project: no switch
		{Project: "kanu", Start: at(169).T(), End: at(180).T()},               // 59 minutes later: a switch
		{Project: "boat", Start: at(250).T(), End: at(260).T()},               // 70 minutes later: no switch
		{Project: "kanu", Start: at(14*60 + 30).T(), End: at(14*60 + 40).T()}, // 23:30 UTC is the next day in Berlin
		{Project: "boat", Start: at(14*60 + 45).T(), End: at(14*60 + 50).T()},
	}

	switches := ContextSwitches(blocks, time.Hour, berlin)

	assert.Equal(t, map[string]int{"2026-12-07": 2, "2026-12-08": 1}, switches)
}

func TestHourWeekdayHeatmap_SplitsAtHourBoundaries(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	// 09:50 UTC on Monday 7 Dec 2026 is 10:50 in Berlin
	durations := models.Durations{
		{Time: sessionTestTime(50), Duration: 20 * time.Minute},
		// Sunday 6 Dec, 23:55 Berlin
		{Time: models.CustomTime(time.Date(2026, 12, 6, 22, 55, 0, 0, time.UTC)), Duration: 5 * time.Minute},
	}

	heatmap := HourWeekdayHeatmap(durations, berlin)

	assert.Equal(t, 10*time.Minute, heatmap[time.Monday][10])
	assert.Equal(t, 10*time.Minute, heatmap[time.Monday][11])
	assert.Equal(t, 5*time.Minute, heatmap[time.Sunday][23])
}

func TestTimePerDay(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	durations := models.Durations{
		{Time: sessionTestTime(0), Duration: 20 * time.Minute},
		{Time: models.CustomTime(time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC)), Duration: 5 * time.Minute},
	}

	assert.Equal(t, map[string]time.Duration{"2026-12-07": 20 * time.Minute, "2026-12-08": 5 * time.Minute}, TimePerDay(durations, berlin))
}

func TestMatchesFilters(t *testing.T) {
	alias := func(t uint8, key string) string {
		if t == models.SummaryProject && key == "kanu-old" {
			return "kanu"
		}
		return key
	}
	labels := map[string][]string{"kanu": {"work"}}
	old := &models.Duration{Project: "kanu-old", Language: "Go", Category: "coding"}
	boat := &models.Duration{Project: "boat", Language: "Go"}
	unknown := &models.Duration{Project: ""}

	assert.True(t, MatchesFilters(old, nil, alias, labels))
	assert.True(t, MatchesFilters(old, &models.Filters{}, alias, labels))
	assert.True(t, MatchesFilters(old, models.NewFiltersWith(models.SummaryProject, "kanu"), alias, labels), "the shown name of an alias matches")
	assert.True(t, MatchesFilters(old, models.NewFiltersWith(models.SummaryProject, "kanu-old"), alias, labels), "the raw name still matches")
	assert.False(t, MatchesFilters(boat, models.NewFiltersWith(models.SummaryProject, "kanu"), alias, labels))
	assert.True(t, MatchesFilters(old, models.NewFiltersWith(models.SummaryLabel, "work"), alias, labels))
	assert.False(t, MatchesFilters(boat, models.NewFiltersWith(models.SummaryLabel, "work"), alias, labels))
	assert.True(t, MatchesFilters(old, models.NewFiltersWith(models.SummaryLanguage, "Go").With(models.SummaryCategory, "coding"), alias, labels))
	assert.False(t, MatchesFilters(boat, models.NewFiltersWith(models.SummaryCategory, "coding"), alias, labels))
	assert.True(t, MatchesFilters(unknown, models.NewFiltersWith(models.SummaryProject, models.UnknownSummaryKey), alias, labels))
}

// The entity query parameter is a file filter; "-" matches durations without a file,
// the same as models.Filters.MatchDuration.
func TestMatchesFilters_ChecksTheFile(t *testing.T) {
	main := &models.Duration{Project: "kanu", Entity: "/src/main.go", Branch: "main"}
	none := &models.Duration{Project: "kanu"}

	assert.True(t, MatchesFilters(main, models.NewFiltersWith(models.SummaryEntity, "/src/main.go"), identityAlias, nil))
	assert.False(t, MatchesFilters(main, models.NewFiltersWith(models.SummaryEntity, "/src/other.go"), identityAlias, nil))
	assert.False(t, MatchesFilters(none, models.NewFiltersWith(models.SummaryEntity, "/src/main.go"), identityAlias, nil))
	assert.True(t, MatchesFilters(none, models.NewFiltersWith(models.SummaryEntity, "-"), identityAlias, nil))
	assert.False(t, MatchesFilters(main, models.NewFiltersWith(models.SummaryEntity, "-"), identityAlias, nil))
	assert.False(t, MatchesFilters(main, models.NewFiltersWith(models.SummaryEntity, "/src/main.go").With(models.SummaryBranch, "dev"), identityAlias, nil))
}

func TestMergeSessions_HidesZeroLengthSessions(t *testing.T) {
	at := sessionTestTime
	durations := models.Durations{
		{Time: at(0), Duration: 0, Project: "lone"}, // a single heartbeat: hidden
		{Time: at(30), Duration: 10 * time.Minute, Project: "kanu"},
		{Time: at(42), Duration: 0, Project: "boat"}, // inside a real session: part of it
		{Time: at(90), Duration: 0, Project: "kanu"}, // hidden
		{Time: at(91), Duration: 0, Project: "boat"}, // hidden
	}

	sessions := MergeSessions(durations, 10*time.Minute, identityAlias)
	_, count := MergeBlocks(durations, 10*time.Minute, identityAlias)

	if assert.Len(t, sessions, 1) {
		assert.Equal(t, at(30).T(), sessions[0].Start)
		assert.Equal(t, at(42).T(), sessions[0].End)
		assert.Equal(t, map[string]time.Duration{"kanu": 10 * time.Minute, "boat": 0}, sessions[0].Projects)
	}
	assert.Equal(t, len(sessions), count, "the dashboard counts the same sessions")
}
