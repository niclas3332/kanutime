package services

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
)

const kanutimePullsPath = "/repos/octo-kanu/kanutime/pulls"

// holdAt makes the fake GitHub hold the first request for path until release is
// closed or the client gives up. reached is closed when that request arrived.
func (f *fakeGitHub) holdAt(path string) (reached, release chan struct{}) {
	reached, release = make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.setHook(func(r *http.Request) {
		if r.URL.Path != path {
			return
		}
		first := false
		once.Do(func() { first = true; close(reached) })
		if !first {
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	return reached, release
}

func waitFor[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

func (env *githubFixtureEnv) count(t *testing.T, model interface{}, where string, args ...interface{}) int64 {
	t.Helper()
	var n int64
	require.NoError(t, env.db.Model(model).Where(where, args...).Count(&n).Error)
	return n
}

// Disconnect deletes the token and all GitHub data (owner's decision). A sync that
// runs at that moment must not write any of it back.
func TestGitHubService_DisconnectDuringASyncLeavesNothingBehind(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)
	reached, release := env.gh.holdAt(kanutimePullsPath)

	synced := make(chan error, 1)
	go func() { synced <- env.srv.SyncUser("alice") }()
	waitFor(t, reached, "the sync to reach the pull requests")
	require.Positive(t, env.count(t, &models.GitHubCommit{}, "user_id = ?", "alice"), "commits are stored before the pause")

	disconnected := make(chan error, 1)
	go func() { disconnected <- env.srv.Disconnect("alice") }()
	require.NoError(t, waitFor(t, disconnected, "the disconnect"))
	close(release)
	waitFor(t, synced, "the sync to end")

	for _, model := range []interface{}{&models.GitHubConnection{}, &models.GitHubRepo{}, &models.GitHubCommit{}, &models.GitHubPullRequest{}} {
		assert.Zero(t, env.count(t, model, "user_id = ?", "alice"), "%T", model)
	}
}

// A repo removed from the selection while a sync reads it stays removed, with its
// commits and pull requests.
func TestGitHubService_UnpickedRepoIsNotCreatedAgainByARunningSync(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	_, err := env.srv.Connect("alice", fakeToken)
	require.NoError(t, err)
	_, err = env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: kanutimeRepo}, {GitHubID: 1002}})
	require.NoError(t, err)
	repos, _ := env.repo.GetRepos("alice")
	var kanutimeId uint
	for _, repo := range repos {
		if repo.GitHubID == kanutimeRepo {
			kanutimeId = repo.ID
		}
	}
	require.NotZero(t, kanutimeId)
	reached, release := env.gh.holdAt(kanutimePullsPath)

	synced := make(chan error, 1)
	go func() { synced <- env.srv.SyncUser("alice") }()
	waitFor(t, reached, "the sync to reach the pull requests")

	picked := make(chan error, 1)
	go func() {
		_, err := env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: 1002}})
		picked <- err
	}()
	require.NoError(t, waitFor(t, picked, "the new selection"))
	close(release)
	waitFor(t, synced, "the sync to end")

	repos, _ = env.repo.GetRepos("alice")
	if assert.Len(t, repos, 1) {
		assert.Equal(t, int64(1002), repos[0].GitHubID)
	}
	assert.Zero(t, env.count(t, &models.GitHubRepo{}, "id = ?", kanutimeId))
	assert.Zero(t, env.count(t, &models.GitHubCommit{}, "repo_id = ?", kanutimeId))
	assert.Zero(t, env.count(t, &models.GitHubPullRequest{}, "repo_id = ?", kanutimeId))
}

// A panic in a sync job must not stop the server.
func TestGitHubService_PanickingSyncJobIsRecovered(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.SecretsKeyBytes = secretsKey(1)
	cfg.Security.SecretsKey = "set"
	config.Set(cfg)
	srv := NewGitHubService(nil) // no repository: the first database call panics
	done := make(chan struct{})
	srv.dispatch = func(job func()) {
		go func() {
			defer close(done)
			job()
		}()
	}

	srv.RequestSync("alice")

	// Without a recover the panic ends the test binary before this point.
	waitFor(t, done, "the sync job")
}
