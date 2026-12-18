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
