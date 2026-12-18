package ui

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func insightsMocks(user *models.User) (*mocks.SummaryServiceMock, *mocks.HeartbeatServiceMock) {
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(&models.Summary{}, nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)
	return summaryMock, heartbeatMock
}

// The comparison on the insights screen defaults to the period before the range,
// resolved by the same rules as the dashboard's.
func TestInsights_CarriesThePreviousPeriod(t *testing.T) {
	user := testUser()
	summaryMock, heartbeatMock := insightsMocks(user)
	sut := NewInsightsHandler(summaryMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?from=2026-12-01&to=2026-12-08", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[insightsResponse](t, rec)
	if assert.NotNil(t, resp.Previous) {
		assert.True(t, resp.Previous.From.Equal(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)))
		assert.True(t, resp.Previous.To.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)))
	}
}

// With a filter the figures describe only the matching time: the per-day summaries
// (active days, busiest day, daily series) as well as the merged total. Every call gets
// its own filters, because the summary service writes into them and the days run in
// parallel.
func TestInsights_AppliesFiltersToEveryDayAndTheTotal(t *testing.T) {
	user := testUser()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	endsAt := func(end time.Time) interface{} {
		return mock.MatchedBy(func(t time.Time) bool { return t.Equal(end) })
	}
	filtered := mock.MatchedBy(func(f *models.Filters) bool { return f != nil && f.Project.MatchAny("kanu") })

	var mu sync.Mutex
	var seen []*models.Filters
	record := func(args mock.Arguments) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, args.Get(4).(*models.Filters))
	}

	summaryMock := new(mocks.SummaryServiceMock)
	// The merged range: the project's total.
	summaryMock.On("Aliased", startsAt(day(1)), endsAt(day(4)), user, mock.Anything, filtered, mock.Anything, false).
		Run(record).Return(projectSummary(seriesItem("kanu", 2400)), nil)
	// Single days: nothing on the 1st, the project's busiest day is the 2nd.
	summaryMock.On("Aliased", startsAt(day(1)), endsAt(day(2)), user, mock.Anything, filtered, mock.Anything, false).
		Run(record).Return(projectSummary(), nil)
	summaryMock.On("Aliased", startsAt(day(2)), endsAt(day(3)), user, mock.Anything, filtered, mock.Anything, false).
		Run(record).Return(projectSummary(seriesItem("kanu", 1800)), nil)
	summaryMock.On("Aliased", startsAt(day(3)), endsAt(day(4)), user, mock.Anything, filtered, mock.Anything, false).
		Run(record).Return(projectSummary(seriesItem("kanu", 600)), nil)
	// Without the filter every day looks busy, the 1st the busiest.
	summaryMock.On("Aliased", startsAt(day(1)), endsAt(day(2)), user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("boat", 7200)), nil)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("kanu", 600), seriesItem("boat", 3600)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)
	sut := NewInsightsHandler(summaryMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?from=2026-12-01&to=2026-12-04&project=kanu", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[insightsResponse](t, rec)
	assert.Equal(t, 3, resp.DayCount)
	assert.Equal(t, 2, resp.ActiveDays, "1 December has no time on the project")
	if assert.Len(t, resp.Daily, 3) {
		assert.Equal(t, []float64{0, 1800, 600}, []float64{resp.Daily[0].Seconds, resp.Daily[1].Seconds, resp.Daily[2].Seconds})
	}
	if assert.NotNil(t, resp.MostActiveDay) {
		assert.True(t, resp.MostActiveDay.Date.Equal(day(2)))
	}
	assert.Equal(t, 2400.0, resp.TotalSeconds)
	assert.Equal(t, 800.0, resp.DailyAverage)
	if assert.Len(t, resp.Projects, 1) {
		assert.Equal(t, "kanu", resp.Projects[0].Key)
	}
	assert.Len(t, seen, 4, "three days and the merged total, all filtered")
	for i := range seen {
		for j := i + 1; j < len(seen); j++ {
			assert.NotSame(t, seen[i], seen[j])
		}
	}
}

func TestInsights_AllTimeHasNoPreviousPeriod(t *testing.T) {
	user := testUser()
	summaryMock, heartbeatMock := insightsMocks(user)
	heartbeatMock.ExpectedCalls = nil
	heartbeatMock.On("GetFirstByUser", user).Return(time.Now().AddDate(0, 0, -1), nil)
	sut := NewInsightsHandler(summaryMock, heartbeatMock, nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[insightsResponse](t, rec)
	assert.Nil(t, resp.Previous)
}
