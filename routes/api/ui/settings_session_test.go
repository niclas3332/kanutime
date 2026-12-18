package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
	"github.com/muety/wakapi/utils"
)

// The login cookie is bound to the password hash (muety/wakapi#1020). A new password
// therefore ends every session that was opened with the old one - and would end this
// one too, logging the user out right after "Password changed.". The handler hands out
// a cookie bound to the new hash instead.
func TestChangePassword_KeepsTheCurrentSession(t *testing.T) {
	useCookieConfig(t)
	oldHash, err := utils.HashPassword("old-password", "")
	require.NoError(t, err)
	user := &models.User{ID: "alice", AuthType: "local", Password: oldHash}
	oldCookie, err := routeutils.CreateAuthCookie(user.ID, user.Password)
	require.NoError(t, err)

	userMock := new(mocks.UserServiceMock)
	userMock.On("Update", user).Return(user, nil)
	sut := &SettingsHandler{config: settingsHandler().config, userSrvc: userMock}

	r := newJsonRequest(http.MethodPost, "/api/ui/user/password", `{"password_old":"old-password","password_new":"new-password","password_repeat":"new-password"}`, user)
	r.AddCookie(oldCookie)
	rec := httptest.NewRecorder()
	sut.ChangePassword(rec, r)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotEqual(t, oldHash, user.Password)

	var issued *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == models.AuthCookieKey {
			issued = cookie
		}
	}
	require.NotNil(t, issued, "no new login cookie was set")
	next := httptest.NewRequest(http.MethodGet, "/", nil)
	next.AddCookie(issued)
	data, err := routeutils.ExtractCookieAuthData(next)
	require.NoError(t, err)
	assert.Equal(t, "alice", data.Username)
	assert.Equal(t, routeutils.HashPasswordBinding(user.Password), data.PasswordHash)
}

// Without a login cookie (OIDC, trusted header) there is no session to carry over, and
// handing out a cookie would add a login method the user did not use.
func TestChangePassword_DoesNotAddACookieWithoutOne(t *testing.T) {
	useCookieConfig(t)
	oldHash, err := utils.HashPassword("old-password", "")
	require.NoError(t, err)
	user := &models.User{ID: "alice", AuthType: "local", Password: oldHash}

	userMock := new(mocks.UserServiceMock)
	userMock.On("Update", user).Return(user, nil)
	sut := &SettingsHandler{config: settingsHandler().config, userSrvc: userMock}

	rec := httptest.NewRecorder()
	sut.ChangePassword(rec, newJsonRequest(http.MethodPost, "/api/ui/user/password", `{"password_old":"old-password","password_new":"new-password","password_repeat":"new-password"}`, user))

	require.Equal(t, http.StatusOK, rec.Code)
	for _, cookie := range rec.Result().Cookies() {
		assert.NotEqual(t, models.AuthCookieKey, cookie.Name)
	}
}
