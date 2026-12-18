package v1

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func newStatsRouter(user *models.User) (*chi.Mux, *mocks.SummaryServiceMock) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", user.ID).Return(user, nil)
	userServiceMock.On("GetUserByKey", user.ApiKey, false).Return(user, nil)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	summaryServiceMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&models.Summary{UserID: user.ID, User: user}, nil)

	NewStatsHandler(userServiceMock, summaryServiceMock).RegisterRoutes(apiRouter)
	return router, summaryServiceMock
}

func TestStats_PublicApiOnServesAnonymousRequests(t *testing.T) {
	open := &models.User{ID: "open", ApiKey: "open-key", ShareDataMaxDays: -1}
	router, _ := newStatsRouter(open)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/open/stats/last_7_days", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestStats_PublicApiOffForbidsAnonymousRequests(t *testing.T) {
	closed := &models.User{ID: "closed", ApiKey: "closed-key", ShareDataMaxDays: -1, PublicApiDisabled: true}
	router, summaryMock := newStatsRouter(closed)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/closed/stats/last_7_days", nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)
	summaryMock.AssertNotCalled(t, "Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	// the owner still reads their own stats with the api key
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/closed/stats/last_7_days", nil)
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("closed-key")))
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}
