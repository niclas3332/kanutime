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

func calendarSummaryMock(user *models.User) *mocks.SummaryServiceMock {
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, (*models.Filters)(nil), (*time.Duration)(nil), false).
		Return(&models.Summary{
			Projects: models.SummaryItems{
				{Type: models.SummaryProject, Key: "boat", Total: 2000},
				{Type: models.SummaryProject, Key: "kanu", Total: 1000},
			},
			Languages: models.SummaryItems{{Type: models.SummaryLanguage, Key: "Go", Total: 3000}},
		}, nil)
	return summaryMock
}

func calendarHeartbeatMock(user *models.User, first time.Time) *mocks.HeartbeatServiceMock {
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(first, nil)
	return heartbeatMock
}

func TestCalendar_RequiresPrincipal(t *testing.T) {
	sut := NewCalendarHandler(nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/calendar?from=2026-11-01&to=2026-12-01", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestCalendar_RejectsAnInvalidRange(t *testing.T) {
	sut := NewCalendarHandler(nil, nil, nil)

	for name, query := range map[string]string{
		"missing to":        "from=2026-11-01",
		"to before from":    "from=2026-11-10&to=2026-11-01",
		"empty range":       "from=2026-11-10&to=2026-11-10",
		"more than 6 weeks": "from=2026-01-01&to=2026-03-01",
	} {
		rec := httptest.NewRecorder()
		sut.Get(rec, newRequest("/api/ui/calendar?"+query, testUser()))
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
	}
}

// One request covers a whole month: time and projects per day, and how every
// daily goal went on that day. Weekly goals have no per-day verdict.
func TestCalendar_DaysOfAMonthWithTheirDailyGoals(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{
		{ID: 1, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 1800, Weekdays: models.GoalWorkdays},
		{ID: 2, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 1800, Weekdays: models.GoalWorkdays, ScopeType: models.GoalScopeProject, ScopeValue: "kanu"},
		{ID: 3, Period: models.GoalPeriodWeek, Direction: models.GoalAtLeast, TargetSeconds: 3600, Weekdays: models.GoalEveryDay},
	}, nil)
	sut := NewCalendarHandler(goalMock, calendarSummaryMock(user), calendarHeartbeatMock(user, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)))

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/calendar?from=2026-11-01&to=2026-12-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[calendarResponse](t, rec)
	if assert.Len(t, resp.Goals, 2, "only daily goals") {
		assert.Equal(t, uint(1), resp.Goals[0].ID)
		assert.Equal(t, uint(2), resp.Goals[1].ID)
	}
	if !assert.Len(t, resp.Days, 30) {
		return
	}

	sunday := resp.Days[0]
	assert.True(t, sunday.Date.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)))
	assert.Equal(t, 3000.0, sunday.Seconds)
	assert.Len(t, sunday.Projects, 2)
	assert.Empty(t, sunday.Goals, "a workday goal does not apply on Sunday")

	monday := resp.Days[1]
	if assert.Len(t, monday.Goals, 2) {
		assert.Equal(t, calendarGoalDTO{ID: 1, Seconds: 3000, State: models.GoalReached}, monday.Goals[0])
		assert.Equal(t, calendarGoalDTO{ID: 2, Seconds: 1000, State: models.GoalMissed}, monday.Goals[1])
	}
}

// The month total comes from one summary over the whole range, like the dashboard's
// total for the same range - not from adding up the days, which can differ by the
// durations that cross midnight.
func TestCalendar_TotalIsTheSummaryOfTheWholeRange(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{}, nil)
	monthStart := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	monthEnd := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	summaryMock := new(mocks.SummaryServiceMock)
	// The whole month in one call; registered first, so it wins over the per-day answer.
	summaryMock.On("Aliased",
		mock.MatchedBy(func(from time.Time) bool { return from.Equal(monthStart) }),
		mock.MatchedBy(func(to time.Time) bool { return to.Equal(monthEnd) }),
		user, mock.Anything, (*models.Filters)(nil), (*time.Duration)(nil), false).
		Return(&models.Summary{Projects: models.SummaryItems{{Type: models.SummaryProject, Key: "kanu", Total: 5000}}}, nil)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, (*models.Filters)(nil), (*time.Duration)(nil), false).
		Return(&models.Summary{Projects: models.SummaryItems{{Type: models.SummaryProject, Key: "kanu", Total: 200}}}, nil)
	sut := NewCalendarHandler(goalMock, summaryMock, calendarHeartbeatMock(user, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)))

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/calendar?from=2026-11-01&to=2026-12-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[calendarResponse](t, rec)
	assert.Equal(t, 5000.0, resp.TotalSeconds)
	assert.Len(t, resp.Days, 30)
	assert.Equal(t, 200.0, resp.Days[0].Seconds)
}

// The calendar does not invent data: days after today are left out, and today's
// goal can still be open.
func TestCalendar_StopsAtToday(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{
		{ID: 1, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 3600, Weekdays: models.GoalEveryDay},
	}, nil)
	sut := NewCalendarHandler(goalMock, calendarSummaryMock(user), calendarHeartbeatMock(user, time.Now().AddDate(-1, 0, 0)))

	today := time.Now().In(user.TZ())
	from := today.AddDate(0, 0, -1).Format("2006-01-02")
	to := today.AddDate(0, 0, 5).Format("2006-01-02")

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/calendar?from="+from+"&to="+to, user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[calendarResponse](t, rec)
	if assert.Len(t, resp.Days, 2, "yesterday and today") {
		assert.Equal(t, models.GoalMissed, resp.Days[0].Goals[0].State)
		assert.Equal(t, models.GoalOpen, resp.Days[1].Goals[0].State)
	}
}

// Days before the account tracked anything are not missed days.
func TestCalendar_NoGoalVerdictBeforeTheFirstHeartbeat(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{
		{ID: 1, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 60, Weekdays: models.GoalEveryDay},
	}, nil)
	sut := NewCalendarHandler(goalMock, calendarSummaryMock(user), calendarHeartbeatMock(user, time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC)))

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/calendar?from=2026-11-01&to=2026-12-01", user))

	resp := decode[calendarResponse](t, rec)
	if assert.Len(t, resp.Days, 30) {
		assert.Empty(t, resp.Days[8].Goals, "9 November")
		assert.Len(t, resp.Days[9].Goals, 1, "10 November, the first day with data")
	}
	assert.True(t, resp.FirstData.Equal(time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC)))
}
