package models

import (
	"sort"
	"strings"
	"time"
)

const (
	// GitHubStatusOK is a connection whose last sync went through or that has not
	// synced yet.
	GitHubStatusOK = "ok"
	// GitHubStatusTokenInvalid means GitHub rejected the token (revoked or expired).
	GitHubStatusTokenInvalid = "token_invalid"
	// GitHubStatusTokenUnreadable means the stored token cannot be decrypted, because
	// the secrets key changed. Never stored: it is detected when the token is read.
	GitHubStatusTokenUnreadable = "token_unreadable"
)

// GitHubFullHistory as a repo's HistoryFrom means: read the whole history (owner's
// decision 2026-12-18). It is a day after the Unix epoch, because MySQL stores the
// column as TIMESTAMP, which starts there.
var GitHubFullHistory = time.Date(1970, 1, 2, 0, 0, 0, 0, time.UTC)

// GitHubConnection holds one user's GitHub token (encrypted with the secrets key) and
// the state of the background sync.
type GitHubConnection struct {
	User        *User       `json:"-" gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID      string      `json:"-" gorm:"primary_key"`
	Login       string      `json:"login" gorm:"type:varchar(64); not null"`
	TokenSealed string      `json:"-" gorm:"type:text; not null"`
	Status      string      `json:"status" gorm:"type:varchar(24); not null; default:ok"`
	LastError   string      `json:"last_error" gorm:"type:varchar(255)"`
	LastSyncAt  *CustomTime `json:"last_sync_at" gorm:"timeScale:3"`
	// PausedUntil is set when GitHub's rate limit is used up; no request is made before.
	PausedUntil *CustomTime `json:"paused_until" gorm:"timeScale:3"`
	CreatedAt   CustomTime  `json:"created_at" gorm:"timeScale:3"`
}

func (GitHubConnection) TableName() string {
	return "github_connections"
}

// GitHubRepo is a repository the user picked for tracking.
type GitHubRepo struct {
	ID            uint   `json:"id" gorm:"primary_key"`
	User          *User  `json:"-" gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID        string `json:"-" gorm:"not null; size:191; uniqueIndex:idx_github_repo_user_remote,priority:1"`
	GitHubID      int64  `json:"github_id" gorm:"column:github_id; not null; uniqueIndex:idx_github_repo_user_remote,priority:2"`
	FullName      string `json:"full_name" gorm:"type:varchar(255); not null"`
	DefaultBranch string `json:"default_branch" gorm:"type:varchar(255); not null"`
	Private       bool   `json:"private"`
	// Project overrides the coding project this repo belongs to. Empty means the
	// project with the repo's name.
	Project string `json:"project" gorm:"type:varchar(255)"`
	// HistoryFrom is how far back the sync reaches; fixed when the repo is added, so
	// the commit request url stays the same and its ETag keeps matching. New repos get
	// GitHubFullHistory.
	HistoryFrom CustomTime `json:"history_from" gorm:"timeScale:3; not null"`
	CommitsETag string     `json:"-" gorm:"column:commits_etag; type:varchar(255)"`
	// CommitsSyncedAt is the last time the commits were read; nil until the first page
	// of the first walk was read.
	CommitsSyncedAt *CustomTime `json:"-" gorm:"timeScale:3"`
	// CommitsHistoryNext and PullsHistoryNext are the pages where the walk back through
	// the history goes on in the next run; empty when the whole history was read.
	CommitsHistoryNext string      `json:"-" gorm:"type:text"`
	PullsETag          string      `json:"-" gorm:"column:pulls_etag; type:varchar(255)"`
	PullsSyncedAt      *CustomTime `json:"-" gorm:"timeScale:3"`
	PullsHistoryNext   string      `json:"-" gorm:"type:text"`
	LastSyncAt         *CustomTime `json:"last_sync_at" gorm:"timeScale:3"`
	LastError          string      `json:"last_error" gorm:"type:varchar(255)"`
	CreatedAt          CustomTime  `json:"-" gorm:"timeScale:3"`
}

func (GitHubRepo) TableName() string {
	return "github_repos"
}

// Name is the repository name without the owner.
func (r *GitHubRepo) Name() string {
	if i := strings.LastIndex(r.FullName, "/"); i >= 0 {
		return r.FullName[i+1:]
	}
	return r.FullName
}

// EffectiveProject is the coding project this repo is matched with.
func (r *GitHubRepo) EffectiveProject() string {
	if r.Project != "" {
		return r.Project
	}
	return r.Name()
}

// GitHubCommit is a commit of the user on a tracked repo's default branch.
type GitHubCommit struct {
	ID     uint        `gorm:"primary_key"`
	User   *User       `gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID string      `gorm:"not null; size:191; index:idx_github_commit_user_time,priority:1"`
	Repo   *GitHubRepo `gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	RepoID uint        `gorm:"not null; uniqueIndex:idx_github_commit_repo_sha,priority:1"`
	Sha    string      `gorm:"type:varchar(40); not null; uniqueIndex:idx_github_commit_repo_sha,priority:2"`
	// Message is the first line of the commit message.
	Message string `gorm:"type:varchar(255)"`
	// CommittedAt is the author date: when the change was written. The committer date
	// moves on every rebase, which would pile the time of several commits onto one.
	CommittedAt CustomTime `gorm:"timeScale:3; not null; index:idx_github_commit_user_time,priority:2"`
	// Additions and Deletions are nil until the per-commit details have been fetched.
	Additions *int
	Deletions *int
}

func (GitHubCommit) TableName() string {
	return "github_commits"
}

// GitHubPullRequest is a pull request the user opened on a tracked repo.
type GitHubPullRequest struct {
	ID       uint        `gorm:"primary_key"`
	User     *User       `gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID   string      `gorm:"not null; size:191; index:idx_github_pull_user"`
	Repo     *GitHubRepo `gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	RepoID   uint        `gorm:"not null; uniqueIndex:idx_github_pull_repo_number,priority:1"`
	Number   int         `gorm:"not null; uniqueIndex:idx_github_pull_repo_number,priority:2"`
	Title    string      `gorm:"type:varchar(255)"`
	State    string      `gorm:"type:varchar(16)"`
	Draft    bool
	OpenedAt CustomTime  `gorm:"timeScale:3; not null"`
	ClosedAt *CustomTime `gorm:"timeScale:3"`
	MergedAt *CustomTime `gorm:"timeScale:3"`
	// RemoteUpdatedAt is GitHub's updated_at. Not named UpdatedAt, which GORM would
	// overwrite with the time of the write.
	RemoteUpdatedAt CustomTime `gorm:"timeScale:3"`
}

func (GitHubPullRequest) TableName() string {
	return "github_pull_requests"
}

// GitHubRemoteRepo is a repository as listed by GitHub for the repo picker.
type GitHubRemoteRepo struct {
	GitHubID      int64     `json:"github_id"`
	FullName      string    `json:"full_name"`
	DefaultBranch string    `json:"default_branch"`
	Private       bool      `json:"private"`
	Archived      bool      `json:"archived"`
	PushedAt      time.Time `json:"pushed_at"`
}

// GitHubRepoSelection is one picked repo with its optional project override.
type GitHubRepoSelection struct {
	GitHubID int64  `json:"github_id"`
	Project  string `json:"project"`
}

// ProjectSpan is a stretch of coding time on one project.
type ProjectSpan struct {
	Project string
	Start   time.Time
	End     time.Time
}

// SecondsInWindow sums the coding time of spans that falls into [from, to) and, if
// project is not empty, belongs to that project (case-insensitive).
func SecondsInWindow(spans []ProjectSpan, project string, from, to time.Time) float64 {
	var seconds float64
	for _, span := range spans {
		if project != "" && !strings.EqualFold(span.Project, project) {
			continue
		}
		start, end := span.Start, span.End
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		if end.After(start) {
			seconds += end.Sub(start).Seconds()
		}
	}
	return seconds
}

// CommitTime is how much coding time a commit took.
type CommitTime struct {
	Commit  *GitHubCommit
	Project string
	Seconds float64
	// Capped is true when the window was cut to maxWindow: the previous commit is
	// older, or there is none at all.
	Capped bool
}

// TimePerCommit measures every commit by the coding time on its project between the
// previous commit of that project and itself. previous holds, per project
// (lower-cased), the newest commit before the first one in commits. Windows reach
// back at most maxWindow.
func TimePerCommit(commits []*GitHubCommit, projectOf func(*GitHubCommit) string, previous map[string]time.Time, spans []ProjectSpan, maxWindow time.Duration) []CommitTime {
	sorted := make([]*GitHubCommit, len(commits))
	copy(sorted, commits)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CommittedAt.T().Before(sorted[j].CommittedAt.T()) })

	last := make(map[string]time.Time, len(previous))
	for project, t := range previous {
		last[strings.ToLower(project)] = t
	}

	out := make([]CommitTime, 0, len(sorted))
	for _, commit := range sorted {
		project := projectOf(commit)
		key := strings.ToLower(project)
		at := commit.CommittedAt.T()
		limit := at.Add(-maxWindow)
		from, ok := last[key]
		capped := !ok || from.Before(limit)
		if capped {
			from = limit
		}
		out = append(out, CommitTime{
			Commit:  commit,
			Project: project,
			Seconds: SecondsInWindow(spans, project, from, at),
			Capped:  capped,
		})
		last[key] = at
	}
	return out
}
