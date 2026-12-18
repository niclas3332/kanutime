package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// sessionsFixture: three sessions on two days, the middle one the longest.
func sessionsFixture(user *models.User) (*mocks.DurationServiceMock, *mocks.AliasServiceMock, *mocks.HeartbeatServiceMock) {
	at := func(day, hour, minute int) models.CustomTime {
		return models.CustomTime(time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC))
	}
	durations := models.Durations{
		{Time: at(1, 9, 0), Duration: 30 * time.Minute, Project: "kanu-old", Language: "Go", Branch: "main"},
		{Time: at(1, 9, 30), Duration: 10 * time.Minute, Project: "boat", Language: "Go", Branch: "main"},
		{Time: at(1, 14, 0), Duration: 2 * time.Hour, Project: "kanu-old", Language: "TypeScript", Branch: "ui"},
		{Time: at(2, 8, 0), Duration: 20 * time.Minute, Project: "boat", Language: "Go", Branch: "main"},
	}
	durationMock := new(mocks.DurationServiceMock)
	durationMock.On("Get", mock.Anything, mock.Anything, user, (*models.Filters)(nil), (*time.Duration)(nil), false).Return(durations, nil)

	aliasMock := new(mocks.AliasServiceMock)
	aliasMock.On("GetAliasOrDefault", user.ID, models.SummaryProject, "kanu-old").Return("kanu", nil)
	aliasMock.On("GetAliasOrDefault", user.ID, models.SummaryProject, "boat").Return("boat", nil)
	aliasMock.On("GetAliasOrDefault", user.ID, models.SummaryLanguage, "Go").Return("Go", nil)
	aliasMock.On("GetAliasOrDefault", user.ID, models.SummaryLanguage, "TypeScript").Return("TypeScript", nil)

	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetAIActivityWithin", mock.Anything, mock.Anything, user).Return([]*models.Heartbeat{
		{Time: at(1, 14, 5), Project: "kanu-old", Category: models.AICategory, AIPromptLength: 80, AILineChanges: 30},
		{Time: at(1, 14, 6), Project: "kanu-old", Category: "coding", HumanLineChanges: 10},
		{Time: at(1, 20, 0), Project: "kanu-old", Category: models.AICategory, AIPromptLength: 80},
		{Time: at(2, 8, 1), Project: "boat", Category: models.AICategory, AIPromptLength: 80},
	}, nil)

	return durationMock, aliasMock, heartbeatMock
}

func TestSessions_RequiresPrincipal(t *testing.T) {
	sut := NewSessionsHandler(nil, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?interval=today", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestSessions_ListsAPageButAggregatesTheWholeRange(t *testing.T) {
	user := testUser()
	durationMock, aliasMock, heartbeatMock := sessionsFixture(user)
	sut := NewSessionsHandler(durationMock, aliasMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-03&page=1&page_size=2", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[sessionsResponse](t, rec)

	assert.Equal(t, 3, resp.TotalSessions)
	assert.InDelta(t, (3 * time.Hour).Seconds(), resp.TotalSeconds, 0.001)
	assert.InDelta(t, (10 * time.Minute).Seconds(), resp.TimeoutSeconds, 0.001)

	// newest first, cut to the page
	if assert.Len(t, resp.Items, 2) {
		assert.Equal(t, time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC), resp.Items[0].Start.UTC())
		assert.Equal(t, time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC), resp.Items[1].Start.UTC())
	}
	assert.True(t, resp.HasMore)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 2, resp.PageSize)

	// the first session: two projects under their shown names, main language and branch
	rec = httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-03&page=2&page_size=2", user))
	page2 := decode[sessionsResponse](t, rec)
	if assert.Len(t, page2.Items, 1) {
		first := page2.Items[0]
		assert.Equal(t, []sessionShareDTO{{Name: "kanu", Seconds: 1800}, {Name: "boat", Seconds: 600}}, first.Projects)
		assert.Equal(t, "Go", first.Language)
		assert.Equal(t, "main", first.Branch)
		assert.InDelta(t, 2400, first.Seconds, 0.001)
	}
	assert.False(t, page2.HasMore)

	if assert.Len(t, resp.Longest, 3) {
		assert.InDelta(t, (2 * time.Hour).Seconds(), resp.Longest[0].Seconds, 0.001)
		assert.Equal(t, "TypeScript", resp.Longest[0].Language)
		assert.Equal(t, 1, resp.Longest[0].Prompts)
		assert.Equal(t, 30, resp.Longest[0].AILinesAdded)
		assert.Equal(t, 10, resp.Longest[0].HumanLinesAdded)
	}

	assert.Equal(t, []sessionDayDTO{
		{Date: "2026-12-01", Sessions: 2, Seconds: (2*time.Hour + 40*time.Minute).Seconds(), Switches: 1},
		{Date: "2026-12-02", Sessions: 1, Seconds: (20 * time.Minute).Seconds()},
	}, resp.Days)
	assert.Equal(t, 1, resp.TotalSwitches)
	assert.Equal(t, 2, resp.TotalPrompts)
	assert.Equal(t, 1, resp.PromptsOutside, "the prompt at 20:00 lies in no session")

	if assert.Len(t, resp.Heatmap, 7) {
		assert.InDelta(t, (40 * time.Minute).Seconds(), resp.Heatmap[time.Tuesday][9], 0.001)
		assert.InDelta(t, (time.Hour).Seconds(), resp.Heatmap[time.Tuesday][14], 0.001)
		assert.InDelta(t, (time.Hour).Seconds(), resp.Heatmap[time.Tuesday][15], 0.001)
		assert.InDelta(t, (20 * time.Minute).Seconds(), resp.Heatmap[time.Wednesday][8], 0.001)
	}
}

// Project detail and calendar link here with a project filter. The filter value is the
// name the dashboard shows, which can be an alias of what the plugin sent.
func TestSessions_FiltersByTheShownProjectName(t *testing.T) {
	user := testUser()
	durationMock, aliasMock, heartbeatMock := sessionsFixture(user)
	sut := NewSessionsHandler(durationMock, aliasMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-03&project=kanu", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[sessionsResponse](t, rec)

	assert.Equal(t, 2, resp.TotalSessions)
	assert.InDelta(t, (2*time.Hour + 30*time.Minute).Seconds(), resp.TotalSeconds, 0.001)
	for _, item := range resp.Items {
		if assert.Len(t, item.Projects, 1) {
			assert.Equal(t, "kanu", item.Projects[0].Name)
		}
	}
	assert.Equal(t, 0, resp.TotalSwitches, "one project cannot switch")
	assert.Equal(t, 1, resp.TotalPrompts)
	assert.Equal(t, 1, resp.PromptsOutside, "the boat prompt is filtered out, not outside")
}

func TestSessions_LabelFilterUsesProjectLabels(t *testing.T) {
	user := testUser()
	durationMock, aliasMock, heartbeatMock := sessionsFixture(user)
	labelMock := new(mocks.ProjectLabelServiceMock)
	labelMock.On("GetByUser", user.ID).Return([]*models.ProjectLabel{{ProjectKey: "boat", Label: "work"}}, nil)
	sut := NewSessionsHandler(durationMock, aliasMock, heartbeatMock, labelMock)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-03&label=work", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[sessionsResponse](t, rec)
	assert.Equal(t, 2, resp.TotalSessions)
	assert.InDelta(t, (30 * time.Minute).Seconds(), resp.TotalSeconds, 0.001)
}

// A session of one heartbeat has no worked time (owner's decision 2026-12-18: hidden).
// It is in no list, count, day or heatmap; a prompt next to it lies in no session.
func TestSessions_HidesZeroLengthSessions(t *testing.T) {
	user := testUser()
	at := func(day, hour, minute int) models.CustomTime {
		return models.CustomTime(time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC))
	}
	durationMock := new(mocks.DurationServiceMock)
	durationMock.On("Get", mock.Anything, mock.Anything, user, (*models.Filters)(nil), (*time.Duration)(nil), false).Return(models.Durations{
		{Time: at(1, 9, 0), Duration: 30 * time.Minute, Project: "kanu", Language: "Go"},
		{Time: at(1, 10, 0), Duration: 0, Project: "boat", Language: "Go"}, // alone, 30 min after kanu: hidden
		{Time: at(2, 8, 0), Duration: 0, Project: "kanu", Language: "Go"},  // a day with only a hidden session
	}, nil)
	aliasMock := new(mocks.AliasServiceMock)
	for _, value := range []string{"kanu", "boat", "Go"} {
		aliasMock.On("GetAliasOrDefault", user.ID, mock.Anything, value).Return(value, nil)
	}
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetAIActivityWithin", mock.Anything, mock.Anything, user).Return([]*models.Heartbeat{
		{Time: at(1, 10, 1), Project: "boat", Category: models.AICategory, AIPromptLength: 80},
	}, nil)
	sut := NewSessionsHandler(durationMock, aliasMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-03", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[sessionsResponse](t, rec)

	assert.Equal(t, 1, resp.TotalSessions)
	assert.Len(t, resp.Items, 1)
	assert.Len(t, resp.Longest, 1)
	assert.Equal(t, []sessionDayDTO{{Date: "2026-12-01", Sessions: 1, Seconds: (30 * time.Minute).Seconds()}}, resp.Days)
	assert.Equal(t, 0, resp.TotalSwitches, "a hidden session is no context switch")
	assert.Equal(t, 0, resp.TotalPrompts)
	assert.Equal(t, 1, resp.PromptsOutside)
}

// A file filter needs durations split per file: stored durations keep only the most
// prominent file of each stretch. The handler asks the duration service with the file
// filter, which computes them live (see DurationService.Get), and still checks it.
func TestSessions_FiltersByFile(t *testing.T) {
	user := testUser()
	at := func(hour, minute int) models.CustomTime {
		return models.CustomTime(time.Date(2026, 12, 1, hour, minute, 0, 0, time.UTC))
	}
	durationMock := new(mocks.DurationServiceMock)
	hasFileFilter := mock.MatchedBy(func(f *models.Filters) bool {
		return f != nil && f.Entity.MatchAny("/src/main.go") && !f.Project.Exists()
	})
	durationMock.On("Get", mock.Anything, mock.Anything, user, hasFileFilter, (*time.Duration)(nil), false).Return(models.Durations{
		{Time: at(9, 0), Duration: 30 * time.Minute, Project: "kanu", Language: "Go", Entity: "/src/main.go"},
		{Time: at(9, 30), Duration: 10 * time.Minute, Project: "kanu", Language: "Go", Entity: "/src/other.go"}, // the service filters too; the handler must not rely on it
		{Time: at(14, 0), Duration: 20 * time.Minute, Project: "kanu", Language: "Go", Entity: "/src/main.go"},
	}, nil)
	aliasMock := new(mocks.AliasServiceMock)
	for _, value := range []string{"kanu", "Go"} {
		aliasMock.On("GetAliasOrDefault", user.ID, mock.Anything, value).Return(value, nil)
	}
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetAIActivityWithin", mock.Anything, mock.Anything, user).Return([]*models.Heartbeat{
		{Time: at(9, 5), Project: "kanu", Entity: "/src/main.go", Category: models.AICategory, AILineChanges: 5},
		{Time: at(9, 6), Project: "kanu", Entity: "/src/other.go", Category: models.AICategory, AILineChanges: 7},
	}, nil)
	sut := NewSessionsHandler(durationMock, aliasMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?from=2026-12-01&to=2026-12-02&project=kanu&entity=/src/main.go", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[sessionsResponse](t, rec)
	assert.Equal(t, 2, resp.TotalSessions)
	assert.InDelta(t, (50 * time.Minute).Seconds(), resp.TotalSeconds, 0.001)
	aiLines := 0
	for _, item := range resp.Items {
		aiLines += item.AILinesAdded
	}
	assert.Equal(t, 5, aiLines, "only the AI lines of the filtered file")
	durationMock.AssertExpectations(t)
}

func TestSessions_RejectsAnInvalidRange(t *testing.T) {
	user := testUser()
	sut := NewSessionsHandler(nil, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/sessions?interval=nonsense", user))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
