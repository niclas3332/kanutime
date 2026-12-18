package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func useLeaderboardConfig(t *testing.T, requireAuth bool) {
	t.Helper()
	previous := config.Get()
	cfg := config.Empty()
	cfg.App.LeaderboardEnabled = true
	cfg.App.LeaderboardRequireAuth = requireAuth
	config.Set(cfg)
	t.Cleanup(func() { config.Set(previous) })
}

// muety/wakapi#1023: with leaderboard_require_auth the ranking is for signed-in users
// only. main.go makes the login optional for this route only when the server allows a
// public leaderboard; the handler checks it as well, so a wiring mistake cannot open it.
func TestLeaderboard_RequiresALoginWhenTheServerSaysSo(t *testing.T) {
	useLeaderboardConfig(t, true)
	leaderboardMock := new(mocks.LeaderboardServiceMock)

	rec := httptest.NewRecorder()
	NewLeaderboardHandler(leaderboardMock).Get(rec, newRequest("/api/ui/leaderboard", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	leaderboardMock.AssertNotCalled(t, "GetByInterval", mock.Anything, mock.Anything, mock.Anything)
}

func TestLeaderboard_IsPublicWhenTheServerAllowsIt(t *testing.T) {
	useLeaderboardConfig(t, false)
	leaderboardMock := new(mocks.LeaderboardServiceMock)
	leaderboardMock.On("GetDefaultScope").Return(models.IntervalPast7Days)
	leaderboardMock.On("GetByInterval", mock.Anything, mock.Anything, true).Return(models.Leaderboard{}, nil)

	rec := httptest.NewRecorder()
	NewLeaderboardHandler(leaderboardMock).Get(rec, newRequest("/api/ui/leaderboard", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
}

// muety/wakapi#1023 also stopped the leaders endpoint from handing out e-mail addresses,
// time zones and avatars that embed the address. An entry here names the user and
// nothing else about them.
func TestLeaderboard_EntriesCarryNoUserDetails(t *testing.T) {
	useLeaderboardConfig(t, false)
	board := models.Leaderboard{
		{LeaderboardItem: models.LeaderboardItem{
			UserID: "bob",
			User:   &models.User{ID: "bob", Email: "bob@example.org", Location: "Europe/Berlin", ApiKey: "secret"},
			Total:  time.Hour,
		}, Rank: 1},
	}
	leaderboardMock := new(mocks.LeaderboardServiceMock)
	leaderboardMock.On("GetDefaultScope").Return(models.IntervalPast7Days)
	leaderboardMock.On("GetByInterval", mock.Anything, mock.Anything, true).Return(board, nil)

	rec := httptest.NewRecorder()
	NewLeaderboardHandler(leaderboardMock).Get(rec, newRequest("/api/ui/leaderboard", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "bob@example.org")
	assert.NotContains(t, rec.Body.String(), "Europe/Berlin")
	assert.NotContains(t, rec.Body.String(), "secret")

	var body struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Items, 1)
	keys := make([]string, 0, len(body.Items[0]))
	for key := range body.Items[0] {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	assert.Equal(t, []string{"is_me", "key", "rank", "seconds", "user_id"}, keys)
}
