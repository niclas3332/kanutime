package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/securecookie"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
)

const (
	testWakatimeClientId     = "test-client-id"
	testWakatimeClientSecret = "test-client-secret"
	testWakatimeState        = "test-state"
	testWakatimeCode         = "test-code"
	testWakatimeAccessToken  = "test-access-token"
	testWakatimeRefreshToken = "test-refresh-token"
	testWakatimeCallbackUrl  = "http://localhost:3000/settings/oauth/wakatime/callback"
)

// useWakatimeOAuthConfig installs a config for one test and puts the previous one back
// afterwards. withClient controls whether the server has a WakaTime OAuth app.
func useWakatimeOAuthConfig(t *testing.T, withClient bool) *config.Config {
	t.Helper()
	previous := config.Get()
	cfg := config.Empty()
	cfg.Security.CookieKeyBytes = securecookie.GenerateRandomKey(128)
	cfg.Server.PublicUrl = "http://localhost:3000"
	if withClient {
		cfg.App.WakatimeClientId = testWakatimeClientId
		cfg.App.WakatimeClientSecret = testWakatimeClientSecret
	}
	config.Set(cfg)
	config.InitializeCookies()
	t.Cleanup(func() { config.Set(previous) })
	return cfg
}

// mockWakatimeEndpoint points one of WakaTime's OAuth urls at a test server.
func mockWakatimeEndpoint(t *testing.T, target *string, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	previous := *target
	*target = server.URL
	t.Cleanup(func() {
		*target = previous
		server.Close()
	})
}

func wakatimeOAuthHandler(userMock *mocks.UserServiceMock) *SettingsHandler {
	sut := NewSettingsHandler(userMock, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	return sut
}

func callbackRequest(user *models.User, query string) *http.Request {
	return newJsonRequest(http.MethodGet, "/settings/oauth/wakatime/callback?"+query, "", user)
}

func callbackResult(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	assert.Equal(t, http.StatusFound, rec.Code)
	location, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "/settings", location.Path)
	assert.Equal(t, "integrations", location.Query().Get("tab"))
	return location.Query().Get("wakatime")
}

// The settings payload tells the app whether the OAuth button can work at all.
func TestWakatimeOAuth_SettingsSayWhetherOAuthIsConfigured(t *testing.T) {
	for _, configured := range []bool{false, true} {
		useWakatimeOAuthConfig(t, configured)
		assert.Equal(t, configured, wakatimeOAuthHandler(nil).wakatimeOAuthConfig() != nil)
	}
}

func TestWakatimeOAuth_ConfigMatchesUpstream(t *testing.T) {
	useWakatimeOAuthConfig(t, true)

	oauthConfig := wakatimeOAuthHandler(nil).wakatimeOAuthConfig()

	require.NotNil(t, oauthConfig)
	assert.Equal(t, testWakatimeClientId, oauthConfig.ClientID)
	assert.Equal(t, testWakatimeClientSecret, oauthConfig.ClientSecret)
	assert.Equal(t, config.WakatimeOAuthScopes, oauthConfig.Scopes)
	assert.Equal(t, config.WakatimeOAuthAuthUrl, oauthConfig.Endpoint.AuthURL)
	assert.Equal(t, config.WakatimeOAuthTokenUrl, oauthConfig.Endpoint.TokenURL)
	// The same callback url as upstream, so an OAuth app registered for wakapi keeps working.
	assert.Equal(t, testWakatimeCallbackUrl, oauthConfig.RedirectURL)
}

func TestWakatimeOAuth_ConnectNeedsAConfiguredApp(t *testing.T) {
	useWakatimeOAuthConfig(t, false)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(nil).ConnectWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/connect", "", testUser()))

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

// The app calls this with fetch, which cannot follow a redirect to another origin, so the
// handler answers with the authorize url and the app navigates there itself.
func TestWakatimeOAuth_ConnectAnswersWithTheAuthorizeUrl(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	r := newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/connect", "", testUser())
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(nil).ConnectWakatimeOAuth(rec, r)

	assert.Equal(t, http.StatusOK, rec.Code)
	body := decode[map[string]string](t, rec)
	location, err := url.Parse(body["url"])
	require.NoError(t, err)
	assert.Equal(t, config.WakatimeOAuthAuthUrl, location.Scheme+"://"+location.Host+location.Path)
	assert.Equal(t, testWakatimeClientId, location.Query().Get("client_id"))
	assert.Equal(t, "code", location.Query().Get("response_type"))
	assert.Equal(t, testWakatimeCallbackUrl, location.Query().Get("redirect_uri"))
	assert.Equal(t, strings.Join(config.WakatimeOAuthScopes, " "), location.Query().Get("scope"))
	assert.NotEmpty(t, location.Query().Get("state"))

	// The state went into the session cookie, to be compared in the callback.
	assert.NotEmpty(t, rec.Result().Cookies())
	callback := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range rec.Result().Cookies() {
		callback.AddCookie(cookie)
	}
	assert.Equal(t, location.Query().Get("state"), routeutils.GetWakatimeOauthState(callback))
}

func TestWakatimeOAuth_ConnectConflictsWithAnApiKeyConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	user := testUser()
	user.WakatimeApiKey = "some-key"
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(nil).ConnectWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/connect", "", user))

	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestWakatimeOAuth_CallbackNeedsAConfiguredApp(t *testing.T) {
	useWakatimeOAuthConfig(t, false)
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, callbackRequest(testUser(), "code=x&state=y"))

	assert.Equal(t, "not_configured", callbackResult(t, rec))
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_CallbackRejectsAForeignState(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	userMock := new(mocks.UserServiceMock)
	r := callbackRequest(testUser(), "code="+testWakatimeCode+"&state=tampered")
	rec := httptest.NewRecorder()
	routeutils.SetWakatimeOauthState(testWakatimeState, r, rec)

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, r)

	assert.Equal(t, "invalid_state", callbackResult(t, rec))
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_CallbackReportsADeniedAccess(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, callbackRequest(testUser(), "error=access_denied"))

	assert.Equal(t, "denied", callbackResult(t, rec))
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_CallbackConflictsWithAnApiKeyConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	userMock := new(mocks.UserServiceMock)
	user := testUser()
	user.WakatimeApiKey = "some-key"
	r := callbackRequest(user, "code="+testWakatimeCode+"&state="+testWakatimeState)
	rec := httptest.NewRecorder()
	routeutils.SetWakatimeOauthState(testWakatimeState, r, rec)

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, r)

	assert.Equal(t, "conflict", callbackResult(t, rec))
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_CallbackReportsAFailedExchange(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	mockWakatimeEndpoint(t, &config.WakatimeOAuthTokenUrl, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error": "server_error"}`))
	})
	userMock := new(mocks.UserServiceMock)
	r := callbackRequest(testUser(), "code="+testWakatimeCode+"&state="+testWakatimeState)
	rec := httptest.NewRecorder()
	routeutils.SetWakatimeOauthState(testWakatimeState, r, rec)

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, r)

	assert.Equal(t, "exchange_failed", callbackResult(t, rec))
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_CallbackStoresTheTokens(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	tokenForm := make(chan url.Values, 1)
	mockWakatimeEndpoint(t, &config.WakatimeOAuthTokenUrl, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		tokenForm <- r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token": "` + testWakatimeAccessToken + `", "refresh_token": "` + testWakatimeRefreshToken + `", "token_type": "bearer"}`))
	})
	user := testUser()
	userMock := new(mocks.UserServiceMock)
	userMock.On("SetWakatimeOAuthCredentials", user, testWakatimeAccessToken, testWakatimeRefreshToken).Return(user, nil).Once()
	r := callbackRequest(user, "code="+testWakatimeCode+"&state="+testWakatimeState)
	rec := httptest.NewRecorder()
	routeutils.SetWakatimeOauthState(testWakatimeState, r, rec)

	wakatimeOAuthHandler(userMock).WakatimeOAuthCallback(rec, r)

	assert.Equal(t, "connected", callbackResult(t, rec))
	userMock.AssertNumberOfCalls(t, "SetWakatimeOAuthCredentials", 1)
	form := <-tokenForm
	assert.Equal(t, "authorization_code", form.Get("grant_type"))
	assert.Equal(t, testWakatimeCode, form.Get("code"))
	assert.Equal(t, testWakatimeClientId, form.Get("client_id"))
	assert.Equal(t, testWakatimeClientSecret, form.Get("client_secret"))
	assert.Equal(t, testWakatimeCallbackUrl, form.Get("redirect_uri"))
	// A state is good for one callback only.
	assert.Empty(t, routeutils.GetWakatimeOauthState(r))
}

// WakaTime sends the browser to /settings/oauth/wakatime/callback, a path below the
// app's /settings mount. The callback route must win over the app shell.
func TestWakatimeOAuth_CallbackRouteWinsOverTheAppMount(t *testing.T) {
	useWakatimeOAuthConfig(t, false)
	router := chi.NewRouter()
	app := chi.NewRouter()
	app.Get("/*", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("shell")) })
	router.Mount("/settings", app)
	passThrough := func(next http.Handler) http.Handler { return next }
	wakatimeOAuthHandler(nil).RegisterWakatimeOAuthCallback(router, passThrough)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newJsonRequest(http.MethodGet, "/settings/oauth/wakatime/callback", "", testUser()))
	assert.Equal(t, "not_configured", callbackResult(t, rec))

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/integrations", nil))
	assert.Equal(t, "shell", rec.Body.String())
}

func TestWakatimeOAuth_DisconnectNeedsAConfiguredApp(t *testing.T) {
	useWakatimeOAuthConfig(t, false)
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).DisconnectWakatimeOAuth(rec, newJsonRequest(http.MethodDelete, "/api/ui/integrations/wakatime/oauth", "", user))

	assert.Equal(t, http.StatusForbidden, rec.Code)
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_DisconnectNeedsAConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).DisconnectWakatimeOAuth(rec, newJsonRequest(http.MethodDelete, "/api/ui/integrations/wakatime/oauth", "", testUser()))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

func TestWakatimeOAuth_DisconnectRevokesTheTokenFirst(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	revokeForm := make(chan url.Values, 1)
	mockWakatimeEndpoint(t, &config.WakatimeOAuthRevokeUrl, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		revokeForm <- r.PostForm
		w.WriteHeader(http.StatusOK)
	})
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	user.WakatimeRefreshToken = testWakatimeRefreshToken
	userMock := new(mocks.UserServiceMock)
	userMock.On("SetWakatimeOAuthCredentials", user, "", "").Return(user, nil).Once()
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).DisconnectWakatimeOAuth(rec, newJsonRequest(http.MethodDelete, "/api/ui/integrations/wakatime/oauth", "", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	userMock.AssertNumberOfCalls(t, "SetWakatimeOAuthCredentials", 1)
	form := <-revokeForm
	assert.Equal(t, testWakatimeClientId, form.Get("client_id"))
	assert.Equal(t, testWakatimeClientSecret, form.Get("client_secret"))
	assert.Equal(t, testWakatimeAccessToken, form.Get("token"))
}

// A failed revocation keeps the token, so the user can retry instead of leaving a live
// token behind at WakaTime.
func TestWakatimeOAuth_DisconnectKeepsTheTokenWhenRevocationFails(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	mockWakatimeEndpoint(t, &config.WakatimeOAuthRevokeUrl, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).DisconnectWakatimeOAuth(rec, newJsonRequest(http.MethodDelete, "/api/ui/integrations/wakatime/oauth", "", user))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

// 400, 401 and 403 from the revocation endpoint mean the token is dead at WakaTime, so the
// local copy is removed instead of leaving the user stuck with it.
func TestWakatimeOAuth_DisconnectClearsATokenWakatimeRejects(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			useWakatimeOAuthConfig(t, true)
			mockWakatimeEndpoint(t, &config.WakatimeOAuthRevokeUrl, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			})
			user := testUser()
			user.WakatimeAccessToken = testWakatimeAccessToken
			userMock := new(mocks.UserServiceMock)
			userMock.On("SetWakatimeOAuthCredentials", user, "", "").Return(user, nil).Once()
			rec := httptest.NewRecorder()

			wakatimeOAuthHandler(userMock).DisconnectWakatimeOAuth(rec, newJsonRequest(http.MethodDelete, "/api/ui/integrations/wakatime/oauth", "", user))

			assert.Equal(t, http.StatusOK, rec.Code)
			userMock.AssertNumberOfCalls(t, "SetWakatimeOAuthCredentials", 1)
		})
	}
}

// mockWakatimeUserEndpoint stands in for GET {api}/users/current. The check always asks
// the official api, so the test swaps the handler's client transport.
func checkHandlerAgainst(t *testing.T, userMock *mocks.UserServiceMock, handler http.HandlerFunc) *SettingsHandler {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	sut := wakatimeOAuthHandler(userMock)
	target, _ := url.Parse(server.URL)
	sut.httpClient.Transport = rewriteHost{target: target}
	return sut
}

type rewriteHost struct{ target *url.URL }

func (rt rewriteHost) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme = rt.target.Scheme
	r.URL.Host = rt.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

func TestWakatimeOAuth_CheckNeedsAConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(nil).CheckWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/check", "", testUser()))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestWakatimeOAuth_CheckNamesTheWakatimeAccount(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	var authHeader string
	sut := checkHandlerAgainst(t, nil, func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		assert.Equal(t, "/api/v1/users/current", r.URL.Path)
		_, _ = w.Write([]byte(`{"data": {"id": "abc", "email": "someone@example.org"}}`))
	})
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	rec := httptest.NewRecorder()

	sut.CheckWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/check", "", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "Bearer "+testWakatimeAccessToken, authHeader)
	var body messageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Contains(t, body.Message, "someone@example.org")
}

// A rejected token is outdated; clearing it lets the user connect again from scratch.
func TestWakatimeOAuth_CheckClearsARejectedToken(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			useWakatimeOAuthConfig(t, true)
			user := testUser()
			user.WakatimeAccessToken = testWakatimeAccessToken
			userMock := new(mocks.UserServiceMock)
			userMock.On("SetWakatimeOAuthCredentials", user, "", "").Return(user, nil).Once()
			sut := checkHandlerAgainst(t, userMock, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			})
			rec := httptest.NewRecorder()

			sut.CheckWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/check", "", user))

			assert.Equal(t, status, rec.Code)
			userMock.AssertNumberOfCalls(t, "SetWakatimeOAuthCredentials", 1)
		})
	}
}

func TestWakatimeOAuth_CheckKeepsTheTokenOnOtherErrors(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	userMock := new(mocks.UserServiceMock)
	sut := checkHandlerAgainst(t, userMock, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	rec := httptest.NewRecorder()

	sut.CheckWakatimeOAuth(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/oauth/check", "", user))

	assert.Equal(t, http.StatusBadGateway, rec.Code)
	userMock.AssertNotCalled(t, "SetWakatimeOAuthCredentials", mock.Anything, mock.Anything, mock.Anything)
}

// Only one connection at a time: an API key cannot be added while OAuth is connected ...
func TestWakatimeApiKey_ConflictsWithAnOAuthConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	userMock := new(mocks.UserServiceMock)
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).UpdateWakatimeIntegration(rec, newJsonRequest(http.MethodPut, "/api/ui/integrations/wakatime", `{"api_key":"some-key","api_url":""}`, user))

	assert.Equal(t, http.StatusConflict, rec.Code)
	userMock.AssertNotCalled(t, "SetWakatimeApiCredentials", mock.Anything, mock.Anything, mock.Anything)
}

// ... but removing a stored key always works.
func TestWakatimeApiKey_DisconnectWorksDespiteAnOAuthConnection(t *testing.T) {
	useWakatimeOAuthConfig(t, true)
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	userMock := new(mocks.UserServiceMock)
	userMock.On("SetWakatimeApiCredentials", user, "", "").Return(user, nil).Once()
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(userMock).UpdateWakatimeIntegration(rec, newJsonRequest(http.MethodPut, "/api/ui/integrations/wakatime", `{"api_key":"","api_url":""}`, user))

	assert.Equal(t, http.StatusOK, rec.Code)
	userMock.AssertNumberOfCalls(t, "SetWakatimeApiCredentials", 1)
}

// The import works with either connection. An OAuth-only user used to be told to
// connect first, because the check looked at the API key only.
func TestWakatimeImport_AcceptsAnOAuthConnection(t *testing.T) {
	cfg := useWakatimeOAuthConfig(t, true)
	cfg.App.ImportEnabled = true
	cfg.Server.PublicNetUrl, _ = url.Parse(cfg.Server.PublicUrl)
	user := testUser()
	user.WakatimeAccessToken = testWakatimeAccessToken
	// An internal address fails the importer's url check, which runs after the
	// connection check: the request gets as far as that, and no import starts.
	user.WakatimeApiUrl = "https://127.0.0.1/api/v1"
	rec := httptest.NewRecorder()

	wakatimeOAuthHandler(nil).ImportWakatime(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/import", `{}`, user))

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.NotContains(t, rec.Body.String(), "connect your WakaTime account first")
	assert.Contains(t, rec.Body.String(), "cannot import")
}

// The user payload tells the app which connection exists, never the secrets.
func TestWakatimeConnection_UserPayload(t *testing.T) {
	useWakatimeOAuthConfig(t, true)

	none := testUser()
	assert.Equal(t, "", newUserResponse(none).WakatimeConnection)
	assert.False(t, newUserResponse(none).WakatimeConnected)

	oauth := testUser()
	oauth.WakatimeAccessToken = testWakatimeAccessToken
	assert.Equal(t, "oauth", newUserResponse(oauth).WakatimeConnection)
	assert.True(t, newUserResponse(oauth).WakatimeConnected)
	assert.False(t, newUserResponse(oauth).WakatimeApiKeyDeprecated)

	// An API key for the official WakaTime is deprecated there (upstream shows a warning).
	official := testUser()
	official.WakatimeApiKey = "some-key"
	assert.Equal(t, "api_key", newUserResponse(official).WakatimeConnection)
	assert.True(t, newUserResponse(official).WakatimeApiKeyDeprecated)

	// An API key for another wakapi instance is the supported way to relay there.
	other := testUser()
	other.WakatimeApiKey = "some-key"
	other.WakatimeApiUrl = "https://wakapi.example.org/api/compat/wakatime/v1"
	assert.False(t, newUserResponse(other).WakatimeApiKeyDeprecated)

	payload, err := json.Marshal(newUserResponse(oauth))
	require.NoError(t, err)
	assert.NotContains(t, string(payload), testWakatimeAccessToken)
}
