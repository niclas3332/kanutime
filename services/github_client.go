package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/muety/wakapi/models"
)

const (
	githubApiUrl     = "https://api.github.com"
	githubApiVersion = "2022-11-28"
	githubUserAgent  = "KanuTime"
	// githubRateReserve is the part of the hourly request budget the sync leaves
	// untouched: the token is the user's, and other tools may share its budget.
	githubRateReserve = 100
	// githubSecondaryBackoff is how long to wait after a 403/429 that names no time.
	githubSecondaryBackoff = time.Minute
	githubRequestTimeout   = 20 * time.Second
	githubMaxListPages     = 10
)

var (
	ErrGitHubUnauthorized = errors.New("github rejected the token")
	ErrGitHubNotFound     = errors.New("github repository not found or not accessible with this token")
	ErrGitHubEmptyRepo    = errors.New("github repository is empty")
)

// GitHubRateLimitError means GitHub asked to stop until Until.
type GitHubRateLimitError struct {
	Until time.Time
}

func (e *GitHubRateLimitError) Error() string {
	return fmt.Sprintf("github rate limit reached, paused until %s", e.Until.Format(time.RFC3339))
}

var linkNextPattern = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// githubClient is a minimal client for the parts of GitHub's REST API the sync needs.
// One client is used for one user's token during one sync run; it remembers the rate
// limit headers of the last answer and stops before the budget runs dry.
type githubClient struct {
	baseURL   string
	token     string
	http      *http.Client
	remaining int
	reset     time.Time
	// ctx ends the requests of a sync that was stopped (see GitHubService.lockForChange);
	// nil means context.Background().
	ctx context.Context
}

func newGitHubClient(baseURL, token string) *githubClient {
	return &githubClient{
		baseURL:   strings.TrimSuffix(baseURL, "/"),
		token:     token,
		http:      &http.Client{Timeout: githubRequestTimeout},
		remaining: -1,
	}
}

type ghUser struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
}

type ghRepo struct {
	ID            int64     `json:"id"`
	FullName      string    `json:"full_name"`
	Private       bool      `json:"private"`
	Archived      bool      `json:"archived"`
	DefaultBranch string    `json:"default_branch"`
	PushedAt      time.Time `json:"pushed_at"`
}

type ghCommit struct {
	Sha    string `json:"sha"`
	Commit struct {
		Author struct {
			Date time.Time `json:"date"`
		} `json:"author"`
		Message string `json:"message"`
	} `json:"commit"`
	Parents []struct {
		Sha string `json:"sha"`
	} `json:"parents"`
	Stats *struct {
		Additions int `json:"additions"`
		Deletions int `json:"deletions"`
	} `json:"stats"`
}

type ghPull struct {
	Number    int        `json:"number"`
	State     string     `json:"state"`
	Title     string     `json:"title"`
	Draft     bool       `json:"draft"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	MergedAt  *time.Time `json:"merged_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// ghPage describes one answer of a list endpoint.
type ghPage struct {
	NotModified bool
	ETag        string
	Next        string
}

func (c *githubClient) CurrentUser() (*ghUser, error) {
	var user ghUser
	if _, err := c.get(c.baseURL+"/user", "", &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// UserRepos lists the repositories the token can see, most recently pushed first.
func (c *githubClient) UserRepos() ([]*models.GitHubRemoteRepo, error) {
	out := []*models.GitHubRemoteRepo{}
	next := c.baseURL + "/user/repos?per_page=100&sort=pushed"
	for page := 0; next != "" && page < githubMaxListPages; page++ {
		var repos []ghRepo
		resp, err := c.get(next, "", &repos)
		if err != nil {
			return nil, err
		}
		for _, r := range repos {
			out = append(out, &models.GitHubRemoteRepo{
				GitHubID:      r.ID,
				FullName:      r.FullName,
				DefaultBranch: r.DefaultBranch,
				Private:       r.Private,
				Archived:      r.Archived,
				PushedAt:      r.PushedAt,
			})
		}
		next = resp.Next
	}
	return out, nil
}

// Owns tells whether a stored page url points at this client's api. Only such urls
// are followed with the user's token.
func (c *githubClient) Owns(pageURL string) bool {
	return pageURL != "" && strings.HasPrefix(pageURL, c.baseURL+"/")
}

// CommitsURL is the first page of a repo's commits on branch by author since since.
func (c *githubClient) CommitsURL(fullName, branch, author string, since time.Time) string {
	query := url.Values{}
	query.Set("sha", branch)
	query.Set("author", author)
	query.Set("since", since.UTC().Format(time.RFC3339))
	query.Set("per_page", "100")
	return c.baseURL + "/repos/" + fullName + "/commits?" + query.Encode()
}

func (c *githubClient) ListCommits(pageURL, etag string) ([]ghCommit, *ghPage, error) {
	var commits []ghCommit
	page, err := c.get(pageURL, etag, &commits)
	return commits, page, err
}

// CommitStats reads the lines added and removed by one commit.
func (c *githubClient) CommitStats(fullName, sha string) (int, int, error) {
	var commit ghCommit
	if _, err := c.get(c.baseURL+"/repos/"+fullName+"/commits/"+url.PathEscape(sha), "", &commit); err != nil {
		return 0, 0, err
	}
	if commit.Stats == nil {
		return 0, 0, errors.New("github returned a commit without stats")
	}
	return commit.Stats.Additions, commit.Stats.Deletions, nil
}

// PullsURL is the first page of a repo's pull requests, most recently updated first.
func (c *githubClient) PullsURL(fullName string) string {
	return c.baseURL + "/repos/" + fullName + "/pulls?state=all&sort=updated&direction=desc&per_page=100"
}

func (c *githubClient) ListPulls(pageURL, etag string) ([]ghPull, *ghPage, error) {
	var pulls []ghPull
	page, err := c.get(pageURL, etag, &pulls)
	return pulls, page, err
}

// get sends one GET request and decodes the JSON answer into out. With an etag the
// request is conditional; a 304 comes back as NotModified and leaves out untouched.
func (c *githubClient) get(target, etag string, out interface{}) (*ghPage, error) {
	if c.remaining >= 0 && c.remaining < githubRateReserve && time.Now().Before(c.reset) {
		return nil, &GitHubRateLimitError{Until: c.reset}
	}

	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-GitHub-Api-Version", githubApiVersion)
	req.Header.Set("User-Agent", githubUserAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	c.readRateLimit(res.Header)

	switch {
	case res.StatusCode == http.StatusNotModified:
		return &ghPage{NotModified: true, ETag: etag}, nil
	case res.StatusCode == http.StatusUnauthorized:
		return nil, ErrGitHubUnauthorized
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		if until, limited := c.rateLimitedUntil(res); limited {
			return nil, &GitHubRateLimitError{Until: until}
		}
		return nil, fmt.Errorf("github answered %d for %s", res.StatusCode, req.URL.Path)
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrGitHubNotFound
	case res.StatusCode == http.StatusConflict:
		return nil, ErrGitHubEmptyRepo
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("github answered %d for %s", res.StatusCode, req.URL.Path)
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return nil, fmt.Errorf("failed to decode github answer for %s: %w", req.URL.Path, err)
	}

	page := &ghPage{ETag: res.Header.Get("ETag")}
	if match := linkNextPattern.FindStringSubmatch(res.Header.Get("Link")); match != nil {
		page.Next = match[1]
	}
	return page, nil
}

func (c *githubClient) readRateLimit(header http.Header) {
	if remaining, err := strconv.Atoi(header.Get("X-RateLimit-Remaining")); err == nil {
		c.remaining = remaining
	}
	if reset, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		c.reset = time.Unix(reset, 0)
	}
}

// rateLimitedUntil tells whether a 403/429 is a rate limit and when to try again,
// following GitHub's rules: Retry-After first, then an exhausted primary limit,
// otherwise at least a minute for a secondary limit.
func (c *githubClient) rateLimitedUntil(res *http.Response) (time.Time, bool) {
	if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
		return time.Now().Add(time.Duration(seconds) * time.Second), true
	}
	if res.Header.Get("X-RateLimit-Remaining") == "0" && !c.reset.IsZero() {
		return c.reset, true
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return time.Now().Add(githubSecondaryBackoff), true
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if strings.Contains(strings.ToLower(string(body)), "rate limit") {
		return time.Now().Add(githubSecondaryBackoff), true
	}
	return time.Time{}, false
}
