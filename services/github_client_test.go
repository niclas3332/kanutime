package services

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Recorded GitHub API responses (REST API version 2022-11-28), see testdata/github.
func githubFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "github", name))
	require.NoError(t, err)
	return data
}

func serveFixture(t *testing.T, w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-RateLimit-Remaining", "4999")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
	_, _ = w.Write(githubFixture(t, name))
}

func TestGitHubClient_SendsTokenAndReadsTheUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/user", r.URL.Path)
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		assert.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
		assert.Equal(t, githubApiVersion, r.Header.Get("X-GitHub-Api-Version"))
		assert.NotEmpty(t, r.Header.Get("User-Agent"))
		serveFixture(t, w, "user.json")
	}))
	defer server.Close()

	user, err := newGitHubClient(server.URL, "test-token").CurrentUser()

	require.NoError(t, err)
	assert.Equal(t, "octo-kanu", user.Login)
}

func TestGitHubClient_RejectedTokenIsUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest","status":"401"}`))
	}))
	defer server.Close()

	_, err := newGitHubClient(server.URL, "revoked").CurrentUser()

	assert.ErrorIs(t, err, ErrGitHubUnauthorized)
}

func TestGitHubClient_ListsTheUsersRepos(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/user/repos", r.URL.Path)
		serveFixture(t, w, "user_repos.json")
	}))
	defer server.Close()

	repos, err := newGitHubClient(server.URL, "t").UserRepos()

	require.NoError(t, err)
	if assert.Len(t, repos, 2) {
		assert.Equal(t, int64(1001), repos[0].GitHubID)
		assert.Equal(t, "octo-kanu/kanutime", repos[0].FullName)
		assert.Equal(t, "master", repos[0].DefaultBranch)
		assert.True(t, repos[1].Private)
	}
}

// The ETag of the first page goes out as If-None-Match; a 304 means nothing changed.
func TestGitHubClient_ConditionalRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `W/"abc"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `W/"abc"`)
		serveFixture(t, w, "commits_page2.json")
	}))
	defer server.Close()
	client := newGitHubClient(server.URL, "t")

	commits, page, err := client.ListCommits(server.URL+"/repos/o/r/commits", "")
	require.NoError(t, err)
	assert.False(t, page.NotModified)
	assert.Equal(t, `W/"abc"`, page.ETag)
	assert.Len(t, commits, 1)

	commits, page, err = client.ListCommits(server.URL+"/repos/o/r/commits", `W/"abc"`)
	require.NoError(t, err)
	assert.True(t, page.NotModified)
	assert.Empty(t, commits)
}

func TestGitHubClient_FollowsTheLinkHeader(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<`+server.URL+`/repositories/1001/commits?page=2>; rel="next", <`+server.URL+`/repositories/1001/commits?page=5>; rel="last"`)
		serveFixture(t, w, "commits_page1.json")
	}))
	defer server.Close()

	commits, page, err := newGitHubClient(server.URL, "t").ListCommits(server.URL+"/repos/o/r/commits", "")

	require.NoError(t, err)
	assert.Equal(t, server.URL+"/repositories/1001/commits?page=2", page.Next)
	if assert.Len(t, commits, 2) {
		assert.Equal(t, "feat: goals page\n\nLonger description of the change.", commits[0].Commit.Message)
		assert.Equal(t, time.Date(2026, 12, 3, 15, 30, 0, 0, time.UTC), commits[0].Commit.Author.Date.UTC())
		assert.Len(t, commits[1].Parents, 2)
	}
}

func TestGitHubClient_ReadsCommitStats(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/octo-kanu/kanutime/commits/c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3", r.URL.Path)
		serveFixture(t, w, "commit_c3.json")
	}))
	defer server.Close()

	additions, deletions, err := newGitHubClient(server.URL, "t").CommitStats("octo-kanu/kanutime", "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")

	require.NoError(t, err)
	assert.Equal(t, 140, additions)
	assert.Equal(t, 20, deletions)
}

func TestGitHubClient_PrimaryRateLimit(t *testing.T) {
	reset := time.Now().Add(42 * time.Minute).Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded for user ID 4242."}`))
	}))
	defer server.Close()

	_, err := newGitHubClient(server.URL, "t").CurrentUser()

	var limited *GitHubRateLimitError
	require.True(t, errors.As(err, &limited), "got %v", err)
	assert.True(t, limited.Until.Equal(reset), "until %v, want %v", limited.Until, reset)
}

func TestGitHubClient_SecondaryRateLimitWithRetryAfter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"You have exceeded a secondary rate limit."}`))
	}))
	defer server.Close()

	before := time.Now()
	_, err := newGitHubClient(server.URL, "t").CurrentUser()

	var limited *GitHubRateLimitError
	require.True(t, errors.As(err, &limited), "got %v", err)
	assert.WithinDuration(t, before.Add(120*time.Second), limited.Until, 5*time.Second)
}

// Once the remaining budget drops below the reserve, the client stops by itself and
// does not spend the rest - other tools of the same user share that budget.
func TestGitHubClient_KeepsAReserve(t *testing.T) {
	var calls atomic.Int32
	reset := time.Now().Add(10 * time.Minute)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(githubRateReserve-1))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		_, _ = w.Write(githubFixture(t, "user.json"))
	}))
	defer server.Close()
	client := newGitHubClient(server.URL, "t")

	_, err := client.CurrentUser()
	require.NoError(t, err)

	_, err = client.CurrentUser()
	var limited *GitHubRateLimitError
	require.True(t, errors.As(err, &limited), "got %v", err)
	assert.Equal(t, int32(1), calls.Load())
}

func TestGitHubClient_EmptyRepoAndMissingRepo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/empty/commits" {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"message":"Git Repository is empty."}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	defer server.Close()
	client := newGitHubClient(server.URL, "t")

	_, _, err := client.ListCommits(server.URL+"/repos/o/empty/commits", "")
	assert.ErrorIs(t, err, ErrGitHubEmptyRepo)

	_, _, err = client.ListCommits(server.URL+"/repos/o/gone/commits", "")
	assert.ErrorIs(t, err, ErrGitHubNotFound)
}
