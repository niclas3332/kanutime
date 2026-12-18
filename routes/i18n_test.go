package routes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/i18n"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func newLandingRouter(t *testing.T) chi.Router {
	t.Helper()
	config.Set(config.Empty())
	config.Get().Env = "dev"
	if cwd, _ := os.Getwd(); strings.HasSuffix(cwd, "routes") {
		os.Chdir("..")
	}

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("CountCurrentlyOnline").Return(3, nil)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	for _, key := range []string{config.KeyLatestTotalTime, config.KeyLatestTotalUsers, config.KeyNewsbox} {
		keyValueServiceMock.On("GetString", key).Return(&models.KeyStringValue{Key: key, Value: ""}, nil)
	}

	router := chi.NewRouter()
	router.Use(middlewares.NewSharedDataMiddleware())
	NewHomeHandler(userServiceMock, keyValueServiceMock).RegisterRoutes(router)
	return router
}

func TestServerPages_EnglishByDefault(t *testing.T) {
	router := newLandingRouter(t)

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `<html lang="en">`)
	assert.Contains(t, rec.Body.String(), "3 currently active users")
}

func TestServerPages_GermanForAGermanBrowser(t *testing.T) {
	router := newLandingRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8")

	rec := serve(router, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `<html lang="de">`)
	assert.Contains(t, rec.Body.String(), "3 gerade aktive Nutzer")
	assert.Contains(t, rec.Body.String(), "Anmelden")
}

// The language chosen in the app wins over the browser.
func TestServerPages_FollowTheLanguageChosenInTheApp(t *testing.T) {
	router := newLandingRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "de-DE")
	req.AddCookie(&http.Cookie{Name: i18n.CookieName, Value: "en"})

	rec := serve(router, req)

	assert.Contains(t, rec.Body.String(), `<html lang="en">`)
	assert.Contains(t, rec.Body.String(), "3 currently active users")
}
