package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/i18n"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// The endpoints below walk their range day by day, one summary lookup (or one pass over
// all spans and commits) per day. A range that reaches far into the future or the past
// must not turn into tens of thousands of days: the range ends with today, and what is
// still longer than ten years after the cut to the user's data is refused.

func rangeToday() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func rangeDay(t time.Time) string {
	return t.Format("2006-01-02")
}

func anySummaries(user *models.User) *mocks.SummaryServiceMock {
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Return(&models.Summary{}, nil)
	return summaryMock
}

func firstHeartbeatAt(user *models.User, first time.Time) *mocks.HeartbeatServiceMock {
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(first, nil)
	return heartbeatMock
}

func assertRangeTooLong(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "the range is too long: at most 10 years", decode[errorResponse](t, rec).Error)
}

// --- series ---

func TestSeries_RangeEndsWithToday(t *testing.T) {
	user := testUser()
	today := rangeToday()
	summaryMock := anySummaries(user)
	sut := NewSummaryHandler(summaryMock, nil, nil, firstHeartbeatAt(user, today.AddDate(-1, 0, 0)))

	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from="+rangeDay(today.AddDate(0, 0, -2))+"&to=2100-01-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[seriesResponse](t, rec)
	assert.True(t, resp.To.Equal(today.AddDate(0, 0, 1)), "to is midnight after today, got %s", resp.To)
	assert.Len(t, resp.Buckets, 3, "two days ago, yesterday and today")
	summaryMock.AssertNumberOfCalls(t, "Aliased", 3)
}

func TestSeries_RejectsRangesLongerThanTenYears(t *testing.T) {
	user := testUser()
	summaryMock := anySummaries(user)
	sut := NewSummaryHandler(summaryMock, nil, nil, firstHeartbeatAt(user, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)))

	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?from=1990-01-01&to=2026-12-01", user))

	assertRangeTooLong(t, rec)
	summaryMock.AssertNotCalled(t, "Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

// An account with years of data keeps its "all time".
func TestSeries_AllTimeWorksForYearsOfData(t *testing.T) {
	user := testUser()
	summaryMock := anySummaries(user)
	sut := NewSummaryHandler(summaryMock, nil, nil, firstHeartbeatAt(user, rangeToday().AddDate(-9, -11, 0)))

	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "month", decode[seriesResponse](t, rec).Bucket)
}

// A new account has nothing in any range; its "all time" answers instead of walking
// every day since 1970 or being refused as too long.
func TestSeries_AllTimeWithoutHeartbeatsIsCheap(t *testing.T) {
	user := testUser()
	summaryMock := anySummaries(user)
	sut := NewSummaryHandler(summaryMock, nil, nil, firstHeartbeatAt(user, time.Time{}))

	rec := httptest.NewRecorder()
	sut.GetSeries(rec, newRequest("/api/ui/summary/series?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.LessOrEqual(t, len(summaryMock.Calls), 1)
}

// --- insights ---

func TestInsights_RangeEndsWithToday(t *testing.T) {
	user := testUser()
	today := rangeToday()
	sut := NewInsightsHandler(anySummaries(user), firstHeartbeatAt(user, today.AddDate(-1, 0, 0)), nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?from="+rangeDay(today.AddDate(0, 0, -1))+"&to=2100-01-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[insightsResponse](t, rec)
	assert.Equal(t, 2, resp.DayCount, "yesterday and today")
	assert.True(t, resp.To.Equal(today.AddDate(0, 0, 1)), "to is midnight after today, got %s", resp.To)
}

func TestInsights_RejectsRangesLongerThanTenYears(t *testing.T) {
	user := testUser()
	summaryMock := anySummaries(user)
	sut := NewInsightsHandler(summaryMock, firstHeartbeatAt(user, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)), nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?from=1990-01-01&to=2026-12-01", user))

	assertRangeTooLong(t, rec)
	summaryMock.AssertNotCalled(t, "Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestInsights_AllTimeWithoutHeartbeatsIsCheap(t *testing.T) {
	user := testUser()
	summaryMock := anySummaries(user)
	sut := NewInsightsHandler(summaryMock, firstHeartbeatAt(user, time.Time{}), nil)

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, newRequest("/api/ui/insights?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.LessOrEqual(t, len(summaryMock.Calls), 2, "today and the merged total")
}

// The message comes in the language of the app.
func TestRanges_TooLongIsTranslated(t *testing.T) {
	user := testUser()
	sut := NewInsightsHandler(anySummaries(user), firstHeartbeatAt(user, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)), nil)
	req := newRequest("/api/ui/insights?from=1990-01-01&to=2026-12-01", user)
	req.AddCookie(&http.Cookie{Name: i18n.CookieName, Value: "de"})

	rec := httptest.NewRecorder()
	sut.GetInsights(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "Der Zeitraum ist zu lang: höchstens 10 Jahre.", decode[errorResponse](t, rec).Error)
}

// --- github stats ---

func githubStatsMocks(user *models.User) (*mocks.GitHubServiceMock, *mocks.DurationServiceMock) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("GetConnection", user.ID).Return(&models.GitHubConnection{UserID: user.ID, Login: "octo"}, nil)
	ghMock.On("GetRepos", user.ID).Return([]*models.GitHubRepo{}, nil)
	ghMock.On("GetCommitsWithin", user.ID, mock.Anything, mock.Anything).Return([]*models.GitHubCommit{}, nil)
	ghMock.On("GetPullRequestsWithin", user.ID, mock.Anything, mock.Anything).Return([]*models.GitHubPullRequest{}, nil)
	durationMock := new(mocks.DurationServiceMock)
	durationMock.On("Get", mock.Anything, mock.Anything, user, (*models.Filters)(nil), (*time.Duration)(nil), false).Return(models.Durations{}, nil)
	return ghMock, durationMock
}

// "All time" starts at the unix epoch; the days start with the first heartbeat.
func TestGitHub_StatsAllTimeStartsWithTheFirstHeartbeat(t *testing.T) {
	user := testUser()
	today := rangeToday()
	ghMock, durationMock := githubStatsMocks(user)
	sut := NewGitHubHandler(ghMock, durationMock, new(mocks.AliasServiceMock), firstHeartbeatAt(user, today.AddDate(0, 0, -2).Add(15*time.Hour)))

	rec := httptest.NewRecorder()
	sut.GetStats(rec, newRequest("/api/ui/github/stats?interval=any", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[githubStatsResponse](t, rec)
	if assert.Len(t, resp.Daily, 3, "the first day, yesterday and today") {
		assert.True(t, resp.Daily[0].Date.Equal(today.AddDate(0, 0, -2)), "the first day starts at midnight, got %s", resp.Daily[0].Date)
	}
}

func TestGitHub_StatsRangeEndsWithToday(t *testing.T) {
	user := testUser()
	today := rangeToday()
	ghMock, durationMock := githubStatsMocks(user)
	sut := NewGitHubHandler(ghMock, durationMock, new(mocks.AliasServiceMock), firstHeartbeatAt(user, today.AddDate(-1, 0, 0)))

	rec := httptest.NewRecorder()
	sut.GetStats(rec, newRequest("/api/ui/github/stats?from="+rangeDay(today.AddDate(0, 0, -1))+"&to=2100-01-01", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[githubStatsResponse](t, rec)
	assert.Len(t, resp.Daily, 2, "yesterday and today")
	assert.True(t, resp.To.Equal(today.AddDate(0, 0, 1)), "to is midnight after today, got %s", resp.To)
}

func TestGitHub_StatsRejectRangesLongerThanTenYears(t *testing.T) {
	user := testUser()
	ghMock, durationMock := githubStatsMocks(user)
	sut := NewGitHubHandler(ghMock, durationMock, new(mocks.AliasServiceMock), firstHeartbeatAt(user, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)))

	rec := httptest.NewRecorder()
	sut.GetStats(rec, newRequest("/api/ui/github/stats?from=1990-01-01&to=2026-12-01", user))

	assertRangeTooLong(t, rec)
	durationMock.AssertNotCalled(t, "Get", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}
