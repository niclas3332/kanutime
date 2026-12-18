package v1

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func newShieldsRouter(user *models.User) *chi.Mux {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", user.ID).Return(user, nil)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	summaryServiceMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&models.Summary{UserID: user.ID, Languages: []*models.SummaryItem{{Type: models.SummaryLanguage, Key: "go", Total: 12 * time.Minute / time.Second}}}, nil)

	NewBadgeHandler(summaryServiceMock, userServiceMock, mocks.NewStaticBrandingServiceMock(&models.Branding{BadgeLabel: "kanutime", BadgeColor: "ffc53d"})).RegisterRoutes(apiRouter)
	return router
}

func TestShieldsBadge_PublicApiSwitch(t *testing.T) {
	open := &models.User{ID: "open", ShareDataMaxDays: 30, ShareLanguages: true}
	closed := &models.User{ID: "closed", ShareDataMaxDays: 30, ShareLanguages: true, PublicApiDisabled: true}

	rec := httptest.NewRecorder()
	newShieldsRouter(open).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/compat/shields/v1/open/interval:week/language:go", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "0 hrs 12 mins")

	rec = httptest.NewRecorder()
	newShieldsRouter(closed).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/compat/shields/v1/closed/interval:week/language:go", nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.NotContains(t, rec.Body.String(), "12 mins")
}
