package ui

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/securecookie"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
)

// The api key sits in plain text in every editor's ~/.wakatime.cfg. The ui api can change
// the password, reset keys and delete the account, so the key alone must not open it -
// the same rule upstream applies to the server-rendered pages (muety/wakapi 58bbe4a).
func TestAuthMiddleware_RejectsApiKey(t *testing.T) {
	config.Set(config.Empty())

	r := httptest.NewRequest(http.MethodPost, "/api/ui/user/password", nil)
	r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("z5uig69cn9ut93n")))
	w := httptest.NewRecorder()

	userServiceMock := new(mocks.UserServiceMock)
	nextCalled := false
	NewAuthMiddleware(userServiceMock).ServeHTTP(w, r, func(_ http.ResponseWriter, _ *http.Request) {
		nextCalled = true
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.False(t, nextCalled)
	userServiceMock.AssertNotCalled(t, "GetUserByKey")
}

// useCookieConfig installs a config with a cookie key for one test.
func useCookieConfig(t *testing.T) {
	t.Helper()
	previous := config.Get()
	cfg := config.Empty()
	cfg.Security.CookieKeyBytes = securecookie.GenerateRandomKey(128)
	config.Set(cfg)
	config.InitializeCookies()
	t.Cleanup(func() { config.Set(previous) })
}

// muety/wakapi#1020: alice renames her account, someone else signs up as "alice". A
// login cookie alice still has (another browser, a stolen copy) names "alice" and must
// not open the new account. The cookie is bound to the password hash of the account it
// was issued for.
func TestAuthMiddleware_RejectsAStaleCookieAfterARename(t *testing.T) {
	useCookieConfig(t)
	cookie, err := routeutils.CreateAuthCookie("alice", "$argon2id$hash-of-the-old-alice")
	require.NoError(t, err)

	newAlice := &models.User{ID: "alice", Password: "$argon2id$hash-of-the-new-alice"}
	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", "alice").Return(newAlice, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/ui/settings", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	nextCalled := false
	NewAuthMiddleware(userServiceMock).ServeHTTP(w, r, func(_ http.ResponseWriter, _ *http.Request) {
		nextCalled = true
	})

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.False(t, nextCalled)
}

func TestAuthMiddleware_AcceptsTheCookieOfTheSameAccount(t *testing.T) {
	useCookieConfig(t)
	alice := &models.User{ID: "alice", Password: "$argon2id$hash-of-alice"}
	cookie, err := routeutils.CreateAuthCookie(alice.ID, alice.Password)
	require.NoError(t, err)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", "alice").Return(alice, nil)

	r := httptest.NewRequest(http.MethodGet, "/api/ui/settings", nil)
	r = r.WithContext(context.WithValue(r.Context(), config.KeySharedData, config.NewSharedData()))
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	nextCalled := false
	NewAuthMiddleware(userServiceMock).ServeHTTP(w, r, func(_ http.ResponseWriter, _ *http.Request) {
		nextCalled = true
	})

	assert.True(t, nextCalled)
}
