package api

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/routes"
	"github.com/muety/wakapi/services"
)

// closedUser shares data like user1, but has the "Public API" switch off.
var closedUser = models.User{
	ID:                 "closed",
	ApiKey:             "closed-api-key",
	ShareDataMaxDays:   30,
	ShareLanguages:     true,
	ShareActivityChart: true,
	PublicApiDisabled:  true,
}

func newPublicApiRouter(t *testing.T) (*chi.Mux, *mocks.SummaryServiceMock) {
	t.Helper()
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", "closed").Return(&closedUser, nil)
	userServiceMock.On("GetUserByKey", "closed-api-key", false).Return(&closedUser, nil)

	summaryServiceMock := new(mocks.SummaryServiceMock)
	summaryServiceMock.On("Aliased", mock.Anything, mock.Anything, &closedUser, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(&summary1, nil)

	NewBadgeHandler(userServiceMock, summaryServiceMock, mocks.NewStaticBrandingServiceMock(&models.Branding{BadgeLabel: "kanutime", BadgeColor: "ffc53d"})).RegisterRoutes(apiRouter)
	NewActivityApiHandler(userServiceMock, &fakeActivityService{}).RegisterRoutes(apiRouter)
	return router, summaryServiceMock
}

// fakeActivityService renders a fixed chart. A mocks/ type is not possible here:
// mocks must not import services, whose own tests import mocks.
type fakeActivityService struct{}

func (f *fakeActivityService) GetChart(*models.User, services.ChartOptions) (string, error) {
	return "<svg></svg>", nil
}

func TestBadge_PublicApiOffForbidsAnonymousAccess(t *testing.T) {
	router, summaryMock := newPublicApiRouter(t)

	rec := httptest.NewRecorder()
	req := routes.WithUrlParam(httptest.NewRequest(http.MethodGet, "/api/badge/{user}/interval:week/language:go", nil), "user", "closed")
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.False(t, strings.HasPrefix(rec.Body.String(), "<svg"))
	summaryMock.AssertNotCalled(t, "Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestBadge_PublicApiOffStillServesTheOwner(t *testing.T) {
	router, _ := newPublicApiRouter(t)

	rec := httptest.NewRecorder()
	req := routes.WithUrlParam(httptest.NewRequest(http.MethodGet, "/api/badge/{user}/interval:week/language:go", nil), "user", "closed")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("closed-api-key")))
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, strings.HasPrefix(rec.Body.String(), "<svg"))
}

func TestActivityChart_PublicApiOffForbidsAnonymousAccess(t *testing.T) {
	router, _ := newPublicApiRouter(t)

	rec := httptest.NewRecorder()
	req := routes.WithUrlParam(httptest.NewRequest(http.MethodGet, "/api/activity/chart/{userWithExt}", nil), "userWithExt", "closed.svg")
	router.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}
