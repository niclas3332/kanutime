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

func startsAt(day time.Time) interface{} {
	return mock.MatchedBy(func(t time.Time) bool { return t.Equal(day) })
}

func projectSummary(items ...*models.SummaryItem) *models.Summary {
	return &models.Summary{Projects: items}
}

func seriesItem(key string, seconds time.Duration) *models.SummaryItem {
	// Summary item totals are a second count despite their time.Duration type.
	return &models.SummaryItem{Type: models.SummaryProject, Key: key, Total: seconds}
}

func TestSeries_RequiresPrincipal(t *testing.T) {
	sut := NewSummaryHandler(new(mocks.SummaryServiceMock), nil, nil, nil)
	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?interval=week", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// A short range gets one bucket per day, every project one value per bucket, days
// without work as zero, the busiest project first.
func TestSeries_ShortRangeIsPerDay(t *testing.T) {
	user := testUser()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", startsAt(day), mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("boat", 600), seriesItem("kanu", 3600)), nil)
	summaryMock.On("Aliased", startsAt(day.AddDate(0, 0, 1)), mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(), nil)
	summaryMock.On("Aliased", startsAt(day.AddDate(0, 0, 2)), mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("kanu", 1800)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(day.AddDate(-1, 0, 0), nil)

	sut := NewSummaryHandler(summaryMock, nil, nil, heartbeatMock)
	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from=2026-12-01&to=2026-12-04", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[seriesResponse](t, rec)
	assert.Equal(t, "day", resp.Bucket)
	if assert.Len(t, resp.Buckets, 3) {
		assert.True(t, resp.Buckets[0].Equal(day))
		assert.True(t, resp.Buckets[2].Equal(day.AddDate(0, 0, 2)))
	}
	if assert.Len(t, resp.Projects, 2) {
		assert.Equal(t, "kanu", resp.Projects[0].Project)
		assert.Equal(t, []float64{3600, 0, 1800}, resp.Projects[0].Seconds)
		assert.Equal(t, "boat", resp.Projects[1].Project)
		assert.Equal(t, []float64{600, 0, 0}, resp.Projects[1].Seconds)
	}
}

// Up to 31 weeks the days are summed into weeks counted from the start of the range;
// the last bucket may be shorter.
func TestSeries_MediumRangeIsPerWeek(t *testing.T) {
	user := testUser()
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("kanu", 60)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)

	sut := NewSummaryHandler(summaryMock, nil, nil, heartbeatMock)
	rec := httptest.NewRecorder()
	// 90 days: twelve full weeks and six days
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from=2026-09-01&to=2026-11-30", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[seriesResponse](t, rec)
	assert.Equal(t, "week", resp.Bucket)
	assert.Len(t, resp.Buckets, 13)
	assert.True(t, resp.Buckets[1].Equal(time.Date(2026, 9, 8, 0, 0, 0, 0, time.UTC)))
	if assert.Len(t, resp.Projects, 1) {
		assert.Equal(t, 420.0, resp.Projects[0].Seconds[0])
		assert.Equal(t, 360.0, resp.Projects[0].Seconds[12])
	}
}

// Longer ranges are summed into calendar months.
func TestSeries_LongRangeIsPerMonth(t *testing.T) {
	user := testUser()
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("kanu", 60)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)

	sut := NewSummaryHandler(summaryMock, nil, nil, heartbeatMock)
	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from=2026-01-15&to=2026-12-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[seriesResponse](t, rec)
	assert.Equal(t, "month", resp.Bucket)
	if assert.Len(t, resp.Buckets, 11) {
		assert.True(t, resp.Buckets[0].Equal(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)), "the first bucket starts with the range")
		assert.True(t, resp.Buckets[1].Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)))
	}
	if assert.Len(t, resp.Projects, 1) {
		assert.Equal(t, 17*60.0, resp.Projects[0].Seconds[0], "15 to 31 January")
		assert.Equal(t, 28*60.0, resp.Projects[0].Seconds[1])
		assert.Equal(t, 30*60.0, resp.Projects[0].Seconds[10])
	}
}

// All time starts at the first heartbeat, not at the unix epoch.
func TestSeries_AllTimeStartsWithTheFirstHeartbeat(t *testing.T) {
	user := testUser()
	first := time.Now().In(user.TZ()).AddDate(0, 0, -2)
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(projectSummary(seriesItem("kanu", 60)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(first, nil)

	sut := NewSummaryHandler(summaryMock, nil, nil, heartbeatMock)
	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[seriesResponse](t, rec)
	assert.Equal(t, "day", resp.Bucket)
	if assert.Len(t, resp.Buckets, 3, "the first day, yesterday and today") {
		y, m, d := first.Date()
		assert.True(t, resp.Buckets[0].Equal(time.Date(y, m, d, 0, 0, 0, 0, user.TZ())))
	}
	summaryMock.AssertNumberOfCalls(t, "Aliased", 3)
}

// Filters reach every per-day summary, each call with its own filter value: the
// summary service writes into the filters it gets, and the days run in parallel.
func TestSeries_PassesFiltersToEveryDay(t *testing.T) {
	user := testUser()
	summaryMock := new(mocks.SummaryServiceMock)
	var mu sync.Mutex
	var seen []*models.Filters
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything,
		mock.MatchedBy(func(f *models.Filters) bool { return f != nil && f.Project.MatchAny("kanu") }), mock.Anything, false).
		Run(func(args mock.Arguments) {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, args.Get(4).(*models.Filters))
		}).
		Return(projectSummary(seriesItem("kanu", 60)), nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)

	sut := NewSummaryHandler(summaryMock, nil, nil, heartbeatMock)
	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from=2026-12-01&to=2026-12-08&project=kanu", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	summaryMock.AssertNumberOfCalls(t, "Aliased", 7)
	for i := range seen {
		for j := i + 1; j < len(seen); j++ {
			assert.NotSame(t, seen[i], seen[j])
		}
	}
}
