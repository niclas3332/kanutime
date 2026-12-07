package routes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// newRedirectRouter wires only the legacy redirects, which is all these tests are about.
func newRedirectRouter(t *testing.T, basePath string) chi.Router {
	t.Helper()

	cfg := config.Empty()
	cfg.Server.BasePath = basePath
	config.Set(cfg)

	handler := &AppHandler{
		config:       cfg,
		userSrvc:     new(mocks.UserServiceMock),
		brandingSrvc: mocks.NewStaticBrandingServiceMock(&models.Branding{}),
	}

	router := chi.NewRouter()
	handler.registerLegacyRedirects(router)
	return router
}

func TestApp_LegacyPagesRedirectIntoTheApp(t *testing.T) {
	router := newRedirectRouter(t, "")

	for path, expected := range map[string]string{
		"/summary":     "/app/summary",
		"/projects":    "/app/projects",
		"/settings":    "/app/settings",
		"/leaderboard": "/app/leaderboard",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

			assert.Equal(t, http.StatusFound, rec.Code)
			assert.Equal(t, expected, rec.Header().Get("Location"))
		})
	}
}

// A shared link carries its range and filters in the query string, so dropping it would
// turn a link to one project into a link to everything.
func TestApp_RedirectKeepsTheQueryString(t *testing.T) {
	router := newRedirectRouter(t, "")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/summary?interval=any&project=wakapi", nil))

	assert.Equal(t, "/app/summary?interval=any&project=wakapi", rec.Header().Get("Location"))
}

func TestApp_RedirectKeepsSubPaths(t *testing.T) {
	router := newRedirectRouter(t, "")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/anything", nil))

	assert.Equal(t, "/app/settings/anything", rec.Header().Get("Location"))
}

// Behind a proxy that strips the deployment prefix, r.URL.Path arrives without it, so
// the target has to put it back or the redirect leaves the deployment.
func TestApp_RedirectRestoresTheBasePath(t *testing.T) {
	router := newRedirectRouter(t, "/wakapi")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/summary", nil))

	assert.Equal(t, "/wakapi/app/summary", rec.Header().Get("Location"))
}

// 302, not 301: a permanent redirect is cached until the browser is cleared, which
// would make putting the old pages back impossible to test.
func TestApp_RedirectIsTemporary(t *testing.T) {
	router := newRedirectRouter(t, "")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/summary", nil))

	assert.Equal(t, http.StatusFound, rec.Code)
}

// The app tab shows the instance icon, under any base_path.
func TestApp_HeadBlockLinksTheIcon(t *testing.T) {
	cfg := config.Empty()
	cfg.Server.BasePath = "/wakapi"
	config.Set(cfg)
	handler := &AppHandler{config: cfg, brandingSrvc: mocks.NewStaticBrandingServiceMock(&models.Branding{})}

	head := string(handler.headBlock())

	assert.Contains(t, head, `<link rel="icon" type="image/svg+xml" href="/wakapi/assets/images/icon.svg">`)
	assert.Contains(t, head, `<link rel="manifest" href="/wakapi/assets/site.webmanifest">`)
}

// Every page of the React router must be served by the server too, or a reload on it
// answers 404.
func TestApp_ServesEveryClientRoute(t *testing.T) {
	source, err := os.ReadFile("../frontend/src/app/router.tsx")
	if err != nil {
		t.Skip("frontend sources not available")
	}
	paths := regexp.MustCompile(`path: '([a-z-]+)'`).FindAllStringSubmatch(string(source), -1)
	assert.NotEmpty(t, paths)
	// The leaderboard is mounted on its own, because it can be public.
	mountedSeparately := map[string]bool{"/leaderboard": true}
	for _, match := range paths {
		if mountedSeparately["/"+match[1]] {
			continue
		}
		assert.Contains(t, appRoutes, "/"+match[1], "router.tsx has /%s, appRoutes does not", match[1])
	}
}
