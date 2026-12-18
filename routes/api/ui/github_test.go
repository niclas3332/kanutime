package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
)

func TestGitHub_WithoutSecretsKeySettingsSayWhy(t *testing.T) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("KeyStatus").Return(config.SecretsKeyMissing)
	sut := NewGitHubHandler(ghMock, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/github", testUser()))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[githubStateResponse](t, rec)
	assert.False(t, resp.Enabled)
	assert.Equal(t, config.SecretsKeyMissing, resp.DisabledReason)
	assert.False(t, resp.Connected)
	ghMock.AssertNotCalled(t, "GetConnection", mock.Anything)
}

// The stored token never leaves the server, not even encrypted.
func TestGitHub_StateNeverContainsTheToken(t *testing.T) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("KeyStatus").Return(config.SecretsKeyOK)
	ghMock.On("GetConnection", "alice").Return(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "SEALED-TOKEN", Status: models.GitHubStatusOK}, nil)
	ghMock.On("GetRepos", "alice").Return([]*models.GitHubRepo{{ID: 1, FullName: "octo/kanutime", CommitsETag: "W/etag"}}, nil)
	sut := NewGitHubHandler(ghMock, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/github", testUser()))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "SEALED-TOKEN")
	assert.NotContains(t, rec.Body.String(), "W/etag")
	resp := decode[githubStateResponse](t, rec)
	assert.True(t, resp.Connected)
	assert.Equal(t, "octo", resp.Login)
	if assert.Len(t, resp.Repos, 1) {
		assert.Equal(t, "kanutime", resp.Repos[0].EffectiveProject)
	}
}

func TestGitHub_ConnectAnswersWithoutTheToken(t *testing.T) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("Connect", "alice", "github_pat_x").Return(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "SEALED"}, nil)
	ghMock.On("KeyStatus").Return(config.SecretsKeyOK)
	ghMock.On("GetConnection", "alice").Return(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "SEALED", Status: models.GitHubStatusOK}, nil)
	ghMock.On("GetRepos", "alice").Return([]*models.GitHubRepo{}, nil)
	sut := NewGitHubHandler(ghMock, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.Connect(rec, jsonRequest(http.MethodPut, "/api/ui/github/token", `{"token":"github_pat_x"}`, testUser()))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "github_pat_x")
	assert.NotContains(t, rec.Body.String(), "SEALED")
}

func TestGitHub_ConnectErrors(t *testing.T) {
	cases := map[error]int{
		services.ErrGitHubUnauthorized: http.StatusBadRequest,
		services.ErrGitHubEmptyToken:   http.StatusBadRequest,
		services.ErrGitHubDisabled:     http.StatusConflict,
	}
	for err, status := range cases {
		ghMock := new(mocks.GitHubServiceMock)
		ghMock.On("Connect", "alice", "t").Return(nil, err)
		sut := NewGitHubHandler(ghMock, nil, nil, nil)

		rec := httptest.NewRecorder()
		sut.Connect(rec, jsonRequest(http.MethodPut, "/api/ui/github/token", `{"token":"t"}`, testUser()))

		assert.Equal(t, status, rec.Code, err.Error())
	}
}

func TestGitHub_SetReposRejectsReposTheTokenCannotSee(t *testing.T) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("SetRepos", "alice", []models.GitHubRepoSelection{{GitHubID: 5, Project: "kanu"}}).Return(nil, services.ErrGitHubUnknownRepo)
	sut := NewGitHubHandler(ghMock, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.SetRepos(rec, jsonRequest(http.MethodPut, "/api/ui/github/repos", `{"repos":[{"github_id":5,"project":"kanu"}]}`, testUser()))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGitHub_StatsWhenNotConnected(t *testing.T) {
	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("GetConnection", "alice").Return(nil, nil)
	sut := NewGitHubHandler(ghMock, nil, nil, nil)

	rec := httptest.NewRecorder()
	sut.GetStats(rec, newRequest("/api/ui/github/stats?from=2026-12-01&to=2026-12-03", testUser()))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[githubStatsResponse](t, rec)
	assert.False(t, resp.Connected)
}

// Two days, one linked repo (project "kanu"), one unlinked project ("notes"):
//
//	Dec 1  08:00-10:00 kanu, commit a at 10:00
//	Dec 2  08:00-09:00 kanu, commit b at 09:00, 09:00-10:30 kanu (not committed)
//	Dec 2  12:00-12:30 notes
//
// The commit before the range was on Nov 30 at 20:00.
func TestGitHub_StatsCombineCommitsWithCodingTime(t *testing.T) {
	user := testUser()
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	from, to := day(1, 0, 0), day(3, 0, 0)
	repo := &models.GitHubRepo{ID: 1, FullName: "octo/kanu"}

	ghMock := new(mocks.GitHubServiceMock)
	ghMock.On("GetConnection", "alice").Return(&models.GitHubConnection{UserID: "alice", Login: "octo"}, nil)
	ghMock.On("GetRepos", "alice").Return([]*models.GitHubRepo{repo}, nil)
	ghMock.On("GetCommitsWithin", "alice", from, to).Return([]*models.GitHubCommit{
		{ID: 1, RepoID: 1, Sha: "aaaa", Message: "first", CommittedAt: models.CustomTime(day(1, 10, 0)), Additions: intPtr(10), Deletions: intPtr(2)},
		{ID: 2, RepoID: 1, Sha: "bbbb", Message: "second", CommittedAt: models.CustomTime(day(2, 9, 0))},
	}, nil)
	ghMock.On("GetLatestCommitBefore", uint(1), from).Return(&models.GitHubCommit{RepoID: 1, CommittedAt: models.CustomTime(day(30, 20, 0).AddDate(0, -1, 0))}, nil)
	merged := models.CustomTime(day(2, 12, 0))
	ghMock.On("GetPullRequestsWithin", "alice", from, to).Return([]*models.GitHubPullRequest{
		{RepoID: 1, Number: 4, Title: "merged", State: "closed", OpenedAt: models.CustomTime(day(1, 12, 0)), MergedAt: &merged, ClosedAt: &merged},
		{RepoID: 1, Number: 5, Title: "open", State: "open", OpenedAt: models.CustomTime(day(2, 13, 0))},
	}, nil)

	durationMock := new(mocks.DurationServiceMock)
	durationMock.On("Get", mock.Anything, to, user, (*models.Filters)(nil), (*time.Duration)(nil), false).Return(models.Durations{
		{Project: "kanu", Time: models.CustomTime(day(1, 8, 0)), Duration: 2 * time.Hour},
		{Project: "kanu", Time: models.CustomTime(day(2, 8, 0)), Duration: time.Hour},
		{Project: "kanu", Time: models.CustomTime(day(2, 9, 0)), Duration: 90 * time.Minute},
		{Project: "notes", Time: models.CustomTime(day(2, 12, 0)), Duration: 30 * time.Minute},
	}, nil)
	aliasMock := new(mocks.AliasServiceMock)
	aliasMock.On("GetAliasOrDefault", "alice", models.SummaryProject, "kanu").Return("kanu", nil)
	aliasMock.On("GetAliasOrDefault", "alice", models.SummaryProject, "notes").Return("notes", nil)

	sut := NewGitHubHandler(ghMock, durationMock, aliasMock, nil)
	rec := httptest.NewRecorder()
	sut.GetStats(rec, newRequest("/api/ui/github/stats?from=2026-12-01&to=2026-12-03", user))

	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	resp := decode[githubStatsResponse](t, rec)
	assert.True(t, resp.Connected)

	assert.Equal(t, 2, resp.Totals.Commits)
	assert.Equal(t, 10, resp.Totals.Additions)
	assert.Equal(t, 1, resp.Totals.CommitsWithLines)
	assert.Equal(t, (2*60+60+90+30)*60.0, resp.Totals.CodedSeconds)
	assert.Equal(t, (2*60+60+90)*60.0, resp.Totals.LinkedSeconds)
	assert.Equal(t, 90*60.0, resp.Totals.UncommittedSeconds)
	if assert.NotNil(t, resp.Totals.SecondsPerCommit) {
		assert.Equal(t, (120+60)/2*60.0, *resp.Totals.SecondsPerCommit)
	}

	assert.Equal(t, 2, resp.Totals.PullRequestsOpened)
	assert.Equal(t, 1, resp.Totals.PullRequestsMerged)
	assert.Equal(t, 1, resp.Totals.PullRequestsOpen)
	if assert.NotNil(t, resp.Totals.MedianMergeSeconds) {
		assert.Equal(t, 24*3600.0, *resp.Totals.MedianMergeSeconds)
	}

	if assert.Len(t, resp.Commits, 2) {
		assert.Equal(t, "bbbb", resp.Commits[0].Sha, "newest first")
		assert.Equal(t, 60*60.0, resp.Commits[0].Seconds)
		assert.Equal(t, 120*60.0, resp.Commits[1].Seconds)
		assert.Equal(t, "octo/kanu", resp.Commits[1].Repo)
	}

	if assert.Len(t, resp.Daily, 2) {
		assert.Equal(t, 1, resp.Daily[0].Commits)
		assert.Equal(t, 120*60.0, resp.Daily[0].Seconds)
		assert.Equal(t, (60+90+30)*60.0, resp.Daily[1].Seconds)
		assert.Equal(t, (60+90)*60.0, resp.Daily[1].LinkedSeconds)
	}

	if assert.Len(t, resp.Uncommitted, 1) {
		assert.Equal(t, "kanu", resp.Uncommitted[0].Project)
		assert.Equal(t, 90*60.0, resp.Uncommitted[0].Seconds)
	}
	if assert.Len(t, resp.Unlinked, 1) {
		assert.Equal(t, "notes", resp.Unlinked[0].Project)
	}
}

func intPtr(v int) *int {
	return &v
}
