package services

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/repositories"
)

const (
	fakeToken    = "github_pat_fake_for_tests_only"
	commitsETag  = `W/"commits-v1"`
	pullsETag    = `W/"pulls-v1"`
	kanutimeRepo = int64(1001)
)

// fakeGitHub serves the recorded responses in testdata/github and counts requests.
type fakeGitHub struct {
	t        *testing.T
	server   *httptest.Server
	mu       sync.Mutex
	calls    map[string]int
	status   int // when set, every request answers with it
	headers  map[string]string
	login    string // overrides the login of /user
	lastAuth string
	hook     func(*http.Request) // runs before a request is answered, e.g. to hold it
}

func (f *fakeGitHub) setHook(hook func(*http.Request)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hook = hook
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{t: t, calls: map[string]int{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeGitHub) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func (f *fakeGitHub) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		n += c
	}
	return n
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls[r.URL.Path]++
	f.lastAuth = r.Header.Get("Authorization")
	status, headers, login, hook := f.status, f.headers, f.login, f.hook
	f.mu.Unlock()
	if hook != nil {
		hook(r)
	}

	for k, v := range headers {
		w.Header().Set(k, v)
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"error"}`))
		return
	}
	w.Header().Set("X-RateLimit-Remaining", "4000")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))

	switch r.URL.Path {
	case "/user":
		body := githubFixture(f.t, "user.json")
		if login != "" {
			body = bytes.Replace(body, []byte(`"octo-kanu"`), []byte(`"`+login+`"`), 1)
		}
		_, _ = w.Write(body)
	case "/user/repos":
		_, _ = w.Write(githubFixture(f.t, "user_repos.json"))
	case "/repos/octo-kanu/kanutime/commits":
		q := r.URL.Query()
		assert.Equal(f.t, "master", q.Get("sha"))
		assert.Equal(f.t, "octo-kanu", q.Get("author"))
		assert.NotEmpty(f.t, q.Get("since"))
		if r.Header.Get("If-None-Match") == commitsETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", commitsETag)
		w.Header().Set("Link", `<`+f.server.URL+`/repositories/1001/commits?page=2>; rel="next"`)
		_, _ = w.Write(githubFixture(f.t, "commits_page1.json"))
	case "/repositories/1001/commits":
		_, _ = w.Write(githubFixture(f.t, "commits_page2.json"))
	case "/repos/octo-kanu/kanutime/commits/c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3":
		_, _ = w.Write(githubFixture(f.t, "commit_c3.json"))
	case "/repos/octo-kanu/kanutime/commits/b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2":
		_, _ = w.Write(githubFixture(f.t, "commit_b2.json"))
	case "/repos/octo-kanu/kanutime/pulls":
		if r.Header.Get("If-None-Match") == pullsETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", pullsETag)
		_, _ = w.Write(githubFixture(f.t, "pulls.json"))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}
}

type githubFixtureEnv struct {
	db   *gorm.DB
	repo *repositories.GitHubRepository
	srv  *GitHubService
	gh   *fakeGitHub
	cfg  *config.Config
}

func newGitHubEnv(t *testing.T, key []byte) *githubFixtureEnv {
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	cfg.Security.SecretsKeyBytes = key
	if key != nil {
		cfg.Security.SecretsKey = "set"
	}
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "github_service_test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.GitHubConnection{}, &models.GitHubRepo{}, &models.GitHubCommit{}, &models.GitHubPullRequest{}))
	require.NoError(t, db.Create(&models.User{ID: "alice"}).Error)

	gh := newFakeGitHub(t)
	repo := repositories.NewGitHubRepository(db)
	srv := NewGitHubService(repo)
	srv.apiURL = gh.server.URL
	srv.now = func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) }
	srv.dispatch = func(func()) {} // syncs run explicitly in these tests
	return &githubFixtureEnv{db: db, repo: repo, srv: srv, gh: gh, cfg: cfg}
}

func secretsKey(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, 32)
}

func (env *githubFixtureEnv) connectAndPick(t *testing.T) {
	_, err := env.srv.Connect("alice", fakeToken)
	require.NoError(t, err)
	_, err = env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: kanutimeRepo}})
	require.NoError(t, err)
}

func TestGitHubService_WithoutSecretsKeyTheFeatureIsOff(t *testing.T) {
	env := newGitHubEnv(t, nil)

	_, err := env.srv.Connect("alice", fakeToken)

	assert.ErrorIs(t, err, ErrGitHubDisabled)
	assert.Equal(t, 0, env.gh.total())
}

// The token is checked against GitHub, stored encrypted and never in plain text.
func TestGitHubService_ConnectStoresTheTokenEncrypted(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))

	conn, err := env.srv.Connect("alice", "  "+fakeToken+"  ")

	require.NoError(t, err)
	assert.Equal(t, "octo-kanu", conn.Login)
	assert.Equal(t, "Bearer "+fakeToken, env.gh.lastAuth)

	var stored models.GitHubConnection
	require.NoError(t, env.db.First(&stored, "user_id = ?", "alice").Error)
	assert.NotEmpty(t, stored.TokenSealed)
	assert.NotContains(t, stored.TokenSealed, fakeToken)
	assert.Equal(t, models.GitHubStatusOK, stored.Status)
}

func TestGitHubService_ConnectRejectsATokenGitHubRejects(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.gh.status = http.StatusUnauthorized

	_, err := env.srv.Connect("alice", fakeToken)

	assert.ErrorIs(t, err, ErrGitHubUnauthorized)
	conn, _ := env.repo.GetConnection("alice")
	assert.Nil(t, conn)
}

// A changed secrets key cannot open the stored token: the user has to reconnect.
func TestGitHubService_ChangedKeyMakesTheTokenUnreadable(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)

	env.cfg.Security.SecretsKeyBytes = secretsKey(2)
	conn, err := env.srv.GetConnection("alice")
	require.NoError(t, err)
	assert.Equal(t, models.GitHubStatusTokenUnreadable, conn.Status)

	calls := env.gh.total()
	assert.ErrorIs(t, env.srv.SyncUser("alice"), ErrGitHubTokenUnreadable)
	assert.Equal(t, calls, env.gh.total(), "no request without a readable token")

	// Reconnecting with the new key keeps the synced repos of the same account.
	_, err = env.srv.Connect("alice", fakeToken)
	require.NoError(t, err)
	conn, _ = env.srv.GetConnection("alice")
	assert.Equal(t, models.GitHubStatusOK, conn.Status)
	repos, _ := env.repo.GetRepos("alice")
	assert.Len(t, repos, 1)
}

func TestGitHubService_SetReposOnlyAcceptsReposOfTheToken(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	_, err := env.srv.Connect("alice", fakeToken)
	require.NoError(t, err)

	_, err = env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: 999}})
	assert.ErrorIs(t, err, ErrGitHubUnknownRepo)

	repos, err := env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: kanutimeRepo, Project: "wakapi"}, {GitHubID: 1002, Project: "dotfiles"}})
	require.NoError(t, err)
	if assert.Len(t, repos, 2) {
		assert.Equal(t, "octo-kanu/dotfiles", repos[0].FullName)
		assert.Equal(t, "", repos[0].Project, "an override equal to the repo name means: by name")
		assert.Equal(t, "octo-kanu/kanutime", repos[1].FullName)
		assert.Equal(t, "wakapi", repos[1].Project)
		assert.Equal(t, "master", repos[1].DefaultBranch)
		assert.Equal(t, models.GitHubFullHistory, repos[1].HistoryFrom.T().UTC(), "the whole history (owner's decision 2026-12-18)")
	}

	// Dropping a repo from the selection removes it.
	repos, err = env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: kanutimeRepo}})
	require.NoError(t, err)
	if assert.Len(t, repos, 1) {
		assert.Equal(t, "", repos[0].Project)
	}
}

func TestGitHubService_FirstSyncFillsCommitsPullsAndStats(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)

	require.NoError(t, env.srv.SyncUser("alice"))

	var commits []models.GitHubCommit
	require.NoError(t, env.db.Order("committed_at asc").Find(&commits).Error)
	if assert.Len(t, commits, 2, "the merge commit is not counted") {
		assert.Equal(t, "fix: activity chart crash", commits[0].Message)
		assert.Equal(t, 9, *commits[0].Additions)
		assert.Equal(t, 3, *commits[0].Deletions)
		assert.Equal(t, "feat: goals page", commits[1].Message, "first line only")
		assert.Equal(t, time.Date(2026, 12, 3, 15, 30, 0, 0, time.UTC), commits[1].CommittedAt.T().UTC(), "author date")
		assert.Equal(t, 140, *commits[1].Additions)
	}

	var pulls []models.GitHubPullRequest
	require.NoError(t, env.db.Order("number asc").Find(&pulls).Error)
	if assert.Len(t, pulls, 3, "only the user's own pull requests, the whole history (owner's decision 2026-12-18)") {
		assert.Equal(t, 3, pulls[0].Number, "the old one from 2025 too")
		assert.Equal(t, 7, pulls[1].Number)
		assert.NotNil(t, pulls[1].MergedAt)
		assert.Equal(t, 9, pulls[2].Number)
		assert.True(t, pulls[2].Draft)
		assert.Equal(t, "open", pulls[2].State)
	}

	conn, _ := env.srv.GetConnection("alice")
	assert.NotNil(t, conn.LastSyncAt)
	assert.Empty(t, conn.LastError)
}

// The next sync sends the stored ETags; GitHub answers 304 and nothing else is
// requested - 304s do not count against the rate limit.
func TestGitHubService_NextSyncIsConditional(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)
	require.NoError(t, env.srv.SyncUser("alice"))
	page2 := env.gh.count("/repositories/1001/commits")
	stats := env.gh.count("/repos/octo-kanu/kanutime/commits/c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")

	require.NoError(t, env.srv.SyncUser("alice"))

	assert.Equal(t, 2, env.gh.count("/repos/octo-kanu/kanutime/commits"))
	assert.Equal(t, page2, env.gh.count("/repositories/1001/commits"), "a 304 on page one ends the walk")
	assert.Equal(t, stats, env.gh.count("/repos/octo-kanu/kanutime/commits/c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"), "stats are fetched once")
	var count int64
	env.db.Model(&models.GitHubCommit{}).Count(&count)
	assert.Equal(t, int64(2), count)
}

func TestGitHubService_RevokedTokenStopsTheSync(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)
	env.gh.status = http.StatusUnauthorized

	assert.ErrorIs(t, env.srv.SyncUser("alice"), ErrGitHubUnauthorized)
	conn, _ := env.srv.GetConnection("alice")
	assert.Equal(t, models.GitHubStatusTokenInvalid, conn.Status)

	calls := env.gh.total()
	assert.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, calls, env.gh.total(), "no more requests until the user reconnects")
}

func TestGitHubService_RateLimitPausesTheSync(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)
	env.gh.status = http.StatusTooManyRequests
	env.gh.headers = map[string]string{"Retry-After": "600"}

	err := env.srv.SyncUser("alice")
	var limited *GitHubRateLimitError
	require.ErrorAs(t, err, &limited)
	conn, _ := env.srv.GetConnection("alice")
	require.NotNil(t, conn.PausedUntil)
	assert.True(t, conn.PausedUntil.T().After(time.Now().Add(9*time.Minute)))

	env.gh.status = 0
	env.gh.headers = nil
	calls := env.gh.total()
	assert.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, calls, env.gh.total(), "paused: no request")
}

func TestGitHubService_DisconnectDeletesEverything(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)
	require.NoError(t, env.srv.SyncUser("alice"))

	require.NoError(t, env.srv.Disconnect("alice"))

	for _, model := range []interface{}{&models.GitHubConnection{}, &models.GitHubRepo{}, &models.GitHubCommit{}, &models.GitHubPullRequest{}} {
		var count int64
		env.db.Model(model).Count(&count)
		assert.Zero(t, count)
	}
}

// Another GitHub account is a fresh start: the old account's repos are not visible
// to the new token.
func TestGitHubService_ConnectingAnotherAccountDropsTheOldData(t *testing.T) {
	env := newGitHubEnv(t, secretsKey(1))
	env.connectAndPick(t)

	env.gh.login = "someone-else"
	conn, err := env.srv.Connect("alice", fakeToken)
	require.NoError(t, err)

	assert.Equal(t, "someone-else", conn.Login)
	repos, _ := env.repo.GetRepos("alice")
	assert.Empty(t, repos)
}
