package ui

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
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
