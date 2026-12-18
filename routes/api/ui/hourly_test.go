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
	routeutils "github.com/muety/wakapi/routes/utils"
)

func hourlyFor(t *testing.T, durations models.Durations) hourlyResponse {
	t.Helper()
	user := testUser()
	durationMock := new(mocks.DurationServiceMock)
	durationMock.On("Get", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, false).Return(durations, nil)
	aliasMock := new(mocks.AliasServiceMock)
	aliasMock.On("GetAliasOrDefault", user.ID, mock.Anything, mock.Anything).Return("kanu", nil)

	rec := httptest.NewRecorder()
	NewSummaryHandler(nil, durationMock, aliasMock, nil).GetHourly(rec, newRequest("/api/ui/summary/hourly?interval=today", user))
	assert.Equal(t, http.StatusOK, rec.Code)
	return decode[hourlyResponse](t, rec)
}

// Upstream f0e7cbd8 (muety/wakapi#952): segments of one project that are less than the
// heartbeat timeout apart are merged first, and the 200 limit applies to what is left.
// A day of agent work with hundreds of tiny segments is one block, not a hidden chart.
func TestHourly_MergesAdjacentSegmentsBeforeTheLimit(t *testing.T) {
	start := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	durations := models.Durations{}
	for i := 0; i < routeutils.HourlyBreakdownMaxDurations+50; i++ {
		durations = append(durations, &models.Duration{
			Time:     models.CustomTime(start.Add(time.Duration(i) * time.Minute)),
			Duration: 30 * time.Second,
			Project:  "kanu",
			Timeout:  2 * time.Minute,
		})
	}

	resp := hourlyFor(t, durations)

	assert.False(t, resp.Truncated)
	if assert.Len(t, resp.Items, 1) && assert.Len(t, resp.Items[0].Items, 1) {
		segment := resp.Items[0].Items[0]
		assert.True(t, start.Equal(segment.FromTime))
		// from the first start to the end of the last segment
		assert.InDelta(t, float64(routeutils.HourlyBreakdownMaxDurations+49)*60+30, segment.Seconds, 0.001)
	}
}

// Segments further apart than the timeout stay separate, and more than 200 of them still
// hide the chart.
func TestHourly_StillHidesTooManySeparateSegments(t *testing.T) {
	start := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	durations := models.Durations{}
	for i := 0; i < routeutils.HourlyBreakdownMaxDurations+1; i++ {
		durations = append(durations, &models.Duration{
			Time:     models.CustomTime(start.Add(time.Duration(i) * 5 * time.Minute)),
			Duration: 30 * time.Second,
			Project:  "kanu",
			Timeout:  time.Minute,
		})
	}

	resp := hourlyFor(t, durations)

	assert.True(t, resp.Truncated)
	assert.Empty(t, resp.Items)
}
