package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/models"
)

// historyGitHub is a fake GitHub with a long history: lists of commits and pull
// requests (newest first) served in pages of perPage, an hourly request budget that
// runs down with every answered request (a 304 is free, as on GitHub), and a count of
// how often every page was answered.
type historyGitHub struct {
	t       *testing.T
	server  *httptest.Server
	mu      sync.Mutex
	perPage int
	commits []ghCommit
	pulls   []ghPull
	budget  int
	pages   map[string]int // "commits:3" -> answers with a body
	since   []string       // the since parameter of every commits request
}

func newHistoryGitHub(t *testing.T, perPage, commits, pulls int) *historyGitHub {
	f := &historyGitHub{t: t, perPage: perPage, budget: 5000, pages: map[string]int{}}
	newest := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	for i := 0; i < commits; i++ {
		f.commits = append(f.commits, fakeHistoryCommit(fmt.Sprintf("old%037d", i), newest.Add(-time.Duration(i)*time.Hour)))
	}
	for i := 0; i < pulls; i++ {
		f.pulls = append(f.pulls, fakeHistoryPull(pulls-i, newest.Add(-time.Duration(i)*time.Hour)))
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func fakeHistoryCommit(sha string, at time.Time) ghCommit {
	var c ghCommit
	c.Sha = sha
	c.Commit.Author.Date = at
	c.Commit.Message = "commit " + sha
	return c
}

func fakeHistoryPull(number int, updated time.Time) ghPull {
	p := ghPull{Number: number, State: "closed", Title: fmt.Sprintf("pr %d", number), CreatedAt: updated.Add(-time.Hour), UpdatedAt: updated}
	p.User.Login = "octo-kanu"
	return p
}

// prependCommits puts new commits on top of the list, as a push does.
func (f *historyGitHub) prependCommits(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	newest := f.commits[0].Commit.Author.Date
	fresh := make([]ghCommit, 0, n+len(f.commits))
	for i := n; i > 0; i-- {
		fresh = append(fresh, fakeHistoryCommit(fmt.Sprintf("new%037d", i), newest.Add(time.Duration(i)*time.Minute)))
	}
	f.commits = append(fresh, f.commits...)
}

func (f *historyGitHub) answered(list string, page int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pages[list+":"+strconv.Itoa(page)]
}

func (f *historyGitHub) setBudget(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.budget = n
}

func (f *historyGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	reset := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	w.Header().Set("X-RateLimit-Reset", reset)
	if f.budget <= 0 {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	// paged answers one page of a list with an ETag on page one that changes with the list.
	paged := func(list string, length int, items func(from, to int) interface{}) {
		etag := fmt.Sprintf(`W/"%s-%d"`, list, length)
		if page == 1 && r.Header.Get("If-None-Match") == etag {
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(f.budget))
			w.WriteHeader(http.StatusNotModified)
			return
		}
		f.budget--
		f.pages[list+":"+strconv.Itoa(page)]++
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(f.budget))
		if page == 1 {
			w.Header().Set("ETag", etag)
		}
		from := (page - 1) * f.perPage
		to := from + f.perPage
		if from > length {
			from = length
		}
		if to > length {
			to = length
		}
		if to < length {
			next := *r.URL
			query := next.Query()
			query.Set("page", strconv.Itoa(page+1))
			next.RawQuery = query.Encode()
			w.Header().Set("Link", `<`+f.server.URL+next.String()+`>; rel="next"`)
		}
		body, _ := json.Marshal(items(from, to))
		_, _ = w.Write(body)
	}

	switch r.URL.Path {
	case "/user":
		f.budget--
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(f.budget))
		_, _ = w.Write(githubFixture(f.t, "user.json"))
	case "/user/repos":
		f.budget--
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(f.budget))
		_, _ = w.Write(githubFixture(f.t, "user_repos.json"))
	case "/repos/octo-kanu/kanutime/commits":
		f.since = append(f.since, r.URL.Query().Get("since"))
		paged("commits", len(f.commits), func(from, to int) interface{} { return f.commits[from:to] })
	case "/repos/octo-kanu/kanutime/pulls":
		paged("pulls", len(f.pulls), func(from, to int) interface{} { return f.pulls[from:to] })
	default:
		// the details of one commit: /repos/octo-kanu/kanutime/commits/{sha}
		f.budget--
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(f.budget))
		_, _ = w.Write([]byte(`{"stats":{"additions":1,"deletions":0}}`))
	}
}

func newHistoryEnv(t *testing.T, perPage, commits, pulls int) (*githubFixtureEnv, *historyGitHub) {
	env := newGitHubEnv(t, secretsKey(1))
	gh := newHistoryGitHub(t, perPage, commits, pulls)
	env.srv.apiURL = gh.server.URL
	env.connectAndPick(t)
	return env, gh
}

func (env *githubFixtureEnv) countRows(t *testing.T, model interface{}) int {
	var count int64
	require.NoError(t, env.db.Model(model).Count(&count).Error)
	return int(count)
}

// The first sync reads a repo's whole history (owner's decision 2026-12-18), not only
// the last 90 days. A history longer than one run's page budget continues in the next
// runs where the last one stopped; no page is read twice.
func TestGitHubService_FirstSyncReadsTheWholeHistoryAcrossRuns(t *testing.T) {
	commitPages, pullPages := githubMaxCommitPages+5, githubMaxListPages+2
	env, gh := newHistoryEnv(t, 2, commitPages*2, pullPages*2)

	repos, _ := env.repo.GetRepos("alice")
	require.Len(t, repos, 1)
	assert.Equal(t, models.GitHubFullHistory, repos[0].HistoryFrom.T().UTC(), "a new repo reaches back to the beginning")

	require.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, githubMaxCommitPages*2, env.countRows(t, &models.GitHubCommit{}), "one run reads at most its page budget")
	assert.Equal(t, githubMaxListPages*2, env.countRows(t, &models.GitHubPullRequest{}))

	require.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, commitPages*2, env.countRows(t, &models.GitHubCommit{}), "the next run goes on where the last one stopped")
	assert.Equal(t, pullPages*2, env.countRows(t, &models.GitHubPullRequest{}))

	for page := 1; page <= commitPages; page++ {
		assert.Equal(t, 1, gh.answered("commits", page), "commits page %d", page)
	}
	for page := 1; page <= pullPages; page++ {
		assert.Equal(t, 1, gh.answered("pulls", page), "pulls page %d", page)
	}

	// The history is complete: a third run only asks page one, which is unchanged (304).
	require.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, 1, gh.answered("commits", 1))
	assert.Equal(t, 1, gh.answered("commits", commitPages))
	assert.Equal(t, 1, gh.answered("pulls", 1))

	for _, since := range gh.since {
		assert.Equal(t, models.GitHubFullHistory.Format(time.RFC3339), since)
	}
	var withoutStats int64
	env.db.Model(&models.GitHubCommit{}).Where("additions IS NULL").Count(&withoutStats)
	assert.Zero(t, withoutStats, "line counts are filled in batches over the runs")
}

// When the hourly budget is down to the reserve, the run stops before GitHub refuses
// anything; after the pause the next run goes on from the page where it stopped.
func TestGitHubService_HistoryResumesAfterTheRateLimitPause(t *testing.T) {
	env, gh := newHistoryEnv(t, 2, 20, 2)
	gh.setBudget(githubRateReserve + 4)

	err := env.srv.SyncUser("alice")
	var limited *GitHubRateLimitError
	require.ErrorAs(t, err, &limited)
	assert.Equal(t, 10, env.countRows(t, &models.GitHubCommit{}), "pages 1-5 are kept")
	assert.Equal(t, 0, gh.answered("commits", 6))
	conn, _ := env.srv.GetConnection("alice")
	require.NotNil(t, conn.PausedUntil)

	// an hour later
	gh.setBudget(5000)
	require.NoError(t, env.db.Model(&models.GitHubConnection{}).Where("user_id = ?", "alice").Update("paused_until", nil).Error)

	require.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, 20, env.countRows(t, &models.GitHubCommit{}))
	assert.Equal(t, 2, env.countRows(t, &models.GitHubPullRequest{}))
	for page := 1; page <= 10; page++ {
		assert.Equal(t, 1, gh.answered("commits", page), "commits page %d", page)
	}
}

// More new commits than one run's page budget (e.g. after a long pause): the rest is
// read in the next run, nothing in between is lost.
func TestGitHubService_ManyNewCommitsContinueInTheNextRun(t *testing.T) {
	env, gh := newHistoryEnv(t, 2, 4, 0)
	require.NoError(t, env.srv.SyncUser("alice"))
	require.Equal(t, 4, env.countRows(t, &models.GitHubCommit{}))

	gh.prependCommits((githubMaxCommitPages + 3) * 2)

	require.NoError(t, env.srv.SyncUser("alice"))
	require.NoError(t, env.srv.SyncUser("alice"))
	assert.Equal(t, 4+(githubMaxCommitPages+3)*2, env.countRows(t, &models.GitHubCommit{}))
}

// Disconnect deletes all GitHub data of the user (owner's decision 2026-12-18), the
// history included, and nothing of other users.
func TestGitHubService_DisconnectDeletesTheHistoryOfThisUserOnly(t *testing.T) {
	env, _ := newHistoryEnv(t, 2, 6, 4)
	require.NoError(t, env.srv.SyncUser("alice"))
	require.NoError(t, env.db.Create(&models.User{ID: "bob"}).Error)
	bobRepo := &models.GitHubRepo{UserID: "bob", GitHubID: 7, FullName: "bob/r", DefaultBranch: "main", HistoryFrom: models.CustomTime(models.GitHubFullHistory)}
	require.NoError(t, env.repo.SaveConnection(&models.GitHubConnection{UserID: "bob", Login: "bob", TokenSealed: "x", Status: models.GitHubStatusOK}))
	require.NoError(t, env.repo.InsertRepo(bobRepo))
	require.NoError(t, env.repo.InsertCommits([]*models.GitHubCommit{{UserID: "bob", RepoID: bobRepo.ID, Sha: "b0b", CommittedAt: models.CustomTime(time.Now())}}))
	require.Equal(t, 7, env.countRows(t, &models.GitHubCommit{}))

	require.NoError(t, env.srv.Disconnect("alice"))

	for _, model := range []interface{}{&models.GitHubConnection{}, &models.GitHubRepo{}, &models.GitHubCommit{}} {
		var mine, others int64
		env.db.Model(model).Where("user_id = ?", "alice").Count(&mine)
		env.db.Model(model).Where("user_id = ?", "bob").Count(&others)
		assert.Zero(t, mine)
		assert.Equal(t, int64(1), others)
	}
	var pulls int64
	env.db.Model(&models.GitHubPullRequest{}).Where("user_id = ?", "alice").Count(&pulls)
	assert.Zero(t, pulls)
}

// Picking a repo whose default branch changed starts the walk over on the new branch.
func TestGitHubService_ChangedDefaultBranchStartsTheHistoryOver(t *testing.T) {
	env, _ := newHistoryEnv(t, 2, 4, 0)
	require.NoError(t, env.srv.SyncUser("alice"))
	repos, _ := env.repo.GetRepos("alice")
	require.NotNil(t, repos[0].CommitsSyncedAt)

	repos[0].DefaultBranch = "old-main"
	require.NoError(t, env.repo.SaveRepo(repos[0]))
	_, err := env.srv.SetRepos("alice", []models.GitHubRepoSelection{{GitHubID: kanutimeRepo}})
	require.NoError(t, err)

	repos, _ = env.repo.GetRepos("alice")
	assert.Nil(t, repos[0].CommitsSyncedAt)
	assert.Empty(t, repos[0].CommitsETag)
	assert.Empty(t, repos[0].CommitsHistoryNext)
}
