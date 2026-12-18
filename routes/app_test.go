package routes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/securecookie"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
)

const testShellBody = `<div id="app"></div></body></html>`

// newAppRouter wires the app handler the way main.go does, with a fake built shell
// and a user service that knows user1.
func newAppRouter(t *testing.T, configure func(cfg *config.Config)) chi.Router {
	t.Helper()

	cfg := config.Empty()
	cfg.Security.CookieKeyBytes = securecookie.GenerateRandomKey(128)
	if configure != nil {
		configure(cfg)
	}
	config.Set(cfg)
	config.InitializeCookies()

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", user1.ID).Return(&user1, nil)

	handler := &AppHandler{
		config:       cfg,
		userSrvc:     userServiceMock,
		brandingSrvc: mocks.NewStaticBrandingServiceMock(&models.Branding{}),
		shell:        &appShell{head: []byte("<html><head>"), tail: []byte("</head><body>" + testShellBody)},
	}

	router := chi.NewRouter()
	router.Use(middlewares.NewSharedDataMiddleware())
	handler.RegisterRoutes(router)
	return router
}

func serve(router chi.Router, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func authenticatedRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	cookie, err := routeutils.CreateAuthCookie(user1.ID, user1.Password)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	return req
}

// After the cutover the app owns the real paths: every page, and everything below it,
// answers with the shell itself instead of a redirect.
func TestApp_ServesTheShellOnTheRealPaths(t *testing.T) {
	router := newAppRouter(t, nil)

	for _, path := range append(append([]string{}, appRoutes...), "/projects/wakapi", "/settings/anything") {
		t.Run(path, func(t *testing.T) {
			rec := serve(router, authenticatedRequest(t, path))

			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Body.String(), testShellBody)
			assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		})
	}
}

// Without a session the pages send the visitor to the landing page, which shows the
// "unauthorized" message - the same behaviour the server-rendered pages had.
func TestApp_RealPathsNeedALogin(t *testing.T) {
	router := newAppRouter(t, nil)

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/summary", nil))

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))
}

func TestApp_RealPathsNeedALoginUnderABasePath(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) { cfg.Server.BasePath = "/wakapi" })

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/summary", nil))

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/wakapi/", rec.Header().Get("Location"))
}

// The public leaderboard is the one app page that works without a session.
func TestApp_PublicLeaderboardWorksWithoutALogin(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) {
		cfg.App.LeaderboardEnabled = true
		cfg.App.LeaderboardRequireAuth = false
	})

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/leaderboard", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), testShellBody)
}

func TestApp_LeaderboardCanRequireALogin(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) {
		cfg.App.LeaderboardEnabled = true
		cfg.App.LeaderboardRequireAuth = true
	})

	assert.Equal(t, http.StatusFound, serve(router, httptest.NewRequest(http.MethodGet, "/leaderboard", nil)).Code)
	assert.Equal(t, http.StatusOK, serve(router, authenticatedRequest(t, "/leaderboard")).Code)
}

func TestApp_DisabledLeaderboardIsNotServed(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) { cfg.App.LeaderboardEnabled = false })

	assert.Equal(t, http.StatusNotFound, serve(router, authenticatedRequest(t, "/leaderboard")).Code)
}

// Bookmarks and links from the staging time (/app/...) keep working: a permanent
// redirect to the same page on its real path.
func TestApp_OldAppUrlsRedirectPermanently(t *testing.T) {
	router := newAppRouter(t, nil)

	for path, expected := range map[string]string{
		"/app":                  "/",
		"/app/":                 "/",
		"/app/summary":          "/summary",
		"/app/projects/wakapi":  "/projects/wakapi",
		"/app/settings":         "/settings",
		"/app/leaderboard":      "/leaderboard",
		"/app/wrapped/2026":     "/wrapped/2026",
		"/app/anything/unknown": "/anything/unknown",
	} {
		t.Run(path, func(t *testing.T) {
			rec := serve(router, httptest.NewRequest(http.MethodGet, path, nil))

			assert.Equal(t, http.StatusMovedPermanently, rec.Code)
			assert.Equal(t, expected, rec.Header().Get("Location"))
		})
	}
}

// A shared link carries its range and filters in the query string, so dropping it would
// turn a link to one project into a link to everything.
func TestApp_OldAppUrlRedirectKeepsTheQueryString(t *testing.T) {
	router := newAppRouter(t, nil)

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/app/summary?interval=any&project=wakapi", nil))

	assert.Equal(t, "/summary?interval=any&project=wakapi", rec.Header().Get("Location"))
}

// Behind a proxy that strips the deployment prefix, r.URL.Path arrives without it, so
// the target has to put it back or the redirect leaves the deployment.
func TestApp_OldAppUrlRedirectRestoresTheBasePath(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) { cfg.Server.BasePath = "/wakapi" })

	assert.Equal(t, "/wakapi/summary", serve(router, httptest.NewRequest(http.MethodGet, "/app/summary", nil)).Header().Get("Location"))
	assert.Equal(t, "/wakapi/", serve(router, httptest.NewRequest(http.MethodGet, "/app", nil)).Header().Get("Location"))
}

// The tail after /app comes from the client. A tail that starts with a second slash or a
// backslash would turn the target into a protocol-relative url (//evil.example) that
// browsers follow to another host, so the redirect has to stay on this origin.
func TestApp_OldAppUrlRedirectNeverLeavesTheHost(t *testing.T) {
	for _, basePath := range []string{"", "/wakapi"} {
		router := newAppRouter(t, func(cfg *config.Config) { cfg.Server.BasePath = basePath })

		for path, expected := range map[string]string{
			"/app//evil.example/x?y=1":        "/evil.example/x?y=1",
			"/app//evil.example":              "/evil.example",
			"/app///evil.example":             "/evil.example",
			"/app/%5Cevil.example":            "/evil.example",
			"/app/%5C%5Cevil.example":         "/evil.example",
			"/app/%5C/evil.example":           "/evil.example",
			"/app/%2F%2Fevil.example":         "/evil.example",
			"/app/%2F%5Cevil.example":         "/evil.example",
			"/app/x/../%5Cevil.example":       "/evil.example",
			"/app/x/..//evil.example":         "/evil.example",
			"/app/summary/%5C%5Cevil.example": "/summary/evil.example",
			"/app":                            "/",
			"/app/":                           "/",
			"/app//":                          "/",
			"/app/summary":                    "/summary",
			"/app/summary?interval=any":       "/summary?interval=any",
			"/app/projects/wakapi":            "/projects/wakapi",
		} {
			t.Run(basePath+path, func(t *testing.T) {
				rec := serve(router, httptest.NewRequest(http.MethodGet, path, nil))

				assert.Equal(t, http.StatusMovedPermanently, rec.Code)
				location := rec.Header().Get("Location")
				assert.Equal(t, basePath+expected, location)
				assert.False(t, strings.HasPrefix(location, "//"), "protocol-relative target %q", location)
				assert.NotContains(t, location, `\`)
			})
		}
	}
}

// The spec names the dashboard /dashboard; the app's dashboard lives at /summary, so
// /dashboard leads there.
func TestApp_DashboardLeadsToTheSummary(t *testing.T) {
	router := newAppRouter(t, func(cfg *config.Config) { cfg.Server.BasePath = "/wakapi" })

	rec := serve(router, httptest.NewRequest(http.MethodGet, "/dashboard?interval=today", nil))

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/wakapi/summary?interval=today", rec.Header().Get("Location"))
}

// The app now shares the root router with the server-rendered pages. chi panics when two
// handlers claim the same pattern, so registering everything the way main.go does is the
// collision check.
func TestApp_SharesTheRootRouterWithTheServerPages(t *testing.T) {
	cfg := config.Empty()
	cfg.App.LeaderboardEnabled = true
	cfg.Security.LoginMaxRate = "10/1m"
	cfg.Security.SignupMaxRate = "10/1m"
	cfg.Security.PasswordResetMaxRate = "10/1m"
	config.Set(cfg)

	userServiceMock := new(mocks.UserServiceMock)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	router := chi.NewRouter()

	assert.NotPanics(t, func() {
		NewAppHandler(userServiceMock, mocks.NewStaticBrandingServiceMock(&models.Branding{}), os.DirFS(t.TempDir())).RegisterRoutes(router)
		NewHomeHandler(userServiceMock, keyValueServiceMock).RegisterRoutes(router)
		NewLoginHandler(userServiceMock, nil, keyValueServiceMock, nil).RegisterRoutes(router)
		NewImprintHandler(keyValueServiceMock).RegisterRoutes(router)
		NewSetupHandler(userServiceMock).RegisterRoutes(router)
		NewSubscriptionHandler(userServiceMock, nil, keyValueServiceMock).RegisterRoutes(router)
		NewMiscHandler(userServiceMock).RegisterRoutes(router)
	})
}

// The client-side router is mounted at the deployment base path itself now.
func TestApp_AppBaseIsTheBasePath(t *testing.T) {
	for _, basePath := range []string{"", "/wakapi"} {
		cfg := config.Empty()
		cfg.Server.BasePath = basePath
		config.Set(cfg)
		handler := &AppHandler{config: cfg, brandingSrvc: mocks.NewStaticBrandingServiceMock(&models.Branding{})}

		assert.Equal(t, basePath, handler.serverConfig().AppBase)
		assert.Contains(t, string(handler.headBlock()), `<base href="`+basePath+`/assets/app/">`)
	}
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
