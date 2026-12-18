package services

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/muety/artifex/v2"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/repositories"
	"github.com/muety/wakapi/utils"
)

const (
	githubSyncEvery = 15 * time.Minute
	// githubHistoryDays is how far back the first sync of a repo reaches.
	githubHistoryDays = 90
	// githubMaxCommitPages bounds one walk through a repo's commits (100 per page).
	githubMaxCommitPages = 30
	// githubStatsPerRun bounds the per-commit requests for line counts in one run;
	// the rest follows in the next runs.
	githubStatsPerRun   = 100
	githubTextMaxLength = 255
)

var (
	ErrGitHubDisabled        = errors.New("github integration is disabled: no valid secrets key configured")
	ErrGitHubNotConnected    = errors.New("github is not connected")
	ErrGitHubTokenUnreadable = errors.New("the stored github token cannot be decrypted, please connect again")
	ErrGitHubUnknownRepo     = errors.New("repository is not accessible with the connected token")
	ErrGitHubEmptyToken      = errors.New("token is empty")
)

// GitHubService connects users' GitHub accounts with a personal read-only token and
// polls commits and pull requests of the repos they picked.
type GitHubService struct {
	config       *config.Config
	repository   repositories.IGitHubRepository
	queueDefault *artifex.Dispatcher
	queueSync    *artifex.Dispatcher
	apiURL       string
	now          func() time.Time
	dispatch     func(func())
	locks        sync.Map
}

func NewGitHubService(repository repositories.IGitHubRepository) *GitHubService {
	srv := &GitHubService{
		config:       config.Get(),
		repository:   repository,
		queueDefault: config.GetDefaultQueue(),
		queueSync:    config.GetQueue(config.QueueGitHub),
		apiURL:       githubApiUrl,
		now:          time.Now,
	}
	srv.dispatch = func(job func()) {
		if err := srv.queueSync.Dispatch(job); err != nil {
			config.Log().Error("failed to dispatch github sync", "error", err)
		}
	}
	return srv
}

// Schedule polls every connected user every 15 minutes, the first time one minute
// after start.
func (srv *GitHubService) Schedule() {
	if srv.KeyStatus() != config.SecretsKeyOK {
		slog.Info("github integration disabled, no valid secrets_key configured")
		return
	}
	slog.Info("scheduling github sync")
	if _, err := srv.queueDefault.DispatchEvery(srv.SyncAll, githubSyncEvery); err != nil {
		config.Log().Error("failed to schedule github sync", "error", err)
	}
	if err := srv.queueDefault.DispatchIn(srv.SyncAll, time.Minute); err != nil {
		config.Log().Error("failed to dispatch initial github sync", "error", err)
	}
}

// KeyStatus is config.SecretsKeyOK when tokens can be stored.
func (srv *GitHubService) KeyStatus() string {
	return srv.config.Security.SecretsKeyStatus()
}

// SyncAll queues a sync for every connected user.
func (srv *GitHubService) SyncAll() {
	conns, err := srv.repository.GetConnections()
	if err != nil {
		config.Log().Error("failed to load github connections", "error", err)
		return
	}
	for _, conn := range conns {
		srv.RequestSync(conn.UserID)
	}
}

// RequestSync queues a sync of one user.
func (srv *GitHubService) RequestSync(userId string) {
	srv.dispatch(func() {
		if err := srv.SyncUser(userId); err != nil {
			if errors.Is(err, ErrGitHubTokenUnreadable) {
				slog.Debug("skipping github sync, token unreadable", "userID", userId)
				return
			}
			slog.Warn("github sync failed", "userID", userId, "error", err)
		}
	})
}

// GetConnection returns nil when the user has not connected GitHub. A token that the
// current key cannot open is reported as GitHubStatusTokenUnreadable.
func (srv *GitHubService) GetConnection(userId string) (*models.GitHubConnection, error) {
	conn, err := srv.repository.GetConnection(userId)
	if err != nil || conn == nil {
		return conn, err
	}
	if _, err := srv.openToken(conn); err != nil {
		conn.Status = models.GitHubStatusTokenUnreadable
	}
	return conn, nil
}

// Connect checks the token with GitHub and stores it encrypted. Connecting the same
// GitHub account again (e.g. after the key changed) keeps the synced data; another
// account starts over.
func (srv *GitHubService) Connect(userId, token string) (*models.GitHubConnection, error) {
	if srv.KeyStatus() != config.SecretsKeyOK {
		return nil, ErrGitHubDisabled
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrGitHubEmptyToken
	}

	user, err := newGitHubClient(srv.apiURL, token).CurrentUser()
	if err != nil {
		return nil, err
	}
	sealed, err := utils.SealSecret(srv.config.Security.SecretsKeyBytes, token)
	if err != nil {
		return nil, err
	}

	conn, err := srv.repository.GetConnection(userId)
	if err != nil {
		return nil, err
	}
	if conn != nil && !strings.EqualFold(conn.Login, user.Login) {
		if err := srv.repository.DeleteUserData(userId); err != nil {
			return nil, err
		}
		conn = nil
	}
	if conn == nil {
		conn = &models.GitHubConnection{UserID: userId, CreatedAt: models.CustomTime(srv.now())}
	}
	conn.Login = user.Login
	conn.TokenSealed = sealed
	conn.Status = models.GitHubStatusOK
	conn.LastError = ""
	conn.PausedUntil = nil
	if err := srv.repository.SaveConnection(conn); err != nil {
		return nil, err
	}
	srv.RequestSync(userId)
	return conn, nil
}

// Disconnect deletes the token and everything synced from GitHub for the user.
func (srv *GitHubService) Disconnect(userId string) error {
	return srv.repository.DeleteUserData(userId)
}

// ListAvailableRepos asks GitHub which repos the user's token can see.
func (srv *GitHubService) ListAvailableRepos(userId string) ([]*models.GitHubRemoteRepo, error) {
	conn, client, err := srv.clientFor(userId)
	if err != nil {
		return nil, err
	}
	repos, err := client.UserRepos()
	if err != nil {
		srv.recordFailure(conn, err)
		return nil, err
	}
	return repos, nil
}

func (srv *GitHubService) GetRepos(userId string) ([]*models.GitHubRepo, error) {
	return srv.repository.GetRepos(userId)
}

// SetRepos replaces the user's picked repos. Every picked repo must be visible to
// the token; repos no longer picked are removed with their commits and pull requests.
func (srv *GitHubService) SetRepos(userId string, selections []models.GitHubRepoSelection) ([]*models.GitHubRepo, error) {
	available, err := srv.ListAvailableRepos(userId)
	if err != nil {
		return nil, err
	}
	remotes := make(map[int64]*models.GitHubRemoteRepo, len(available))
	for _, remote := range available {
		remotes[remote.GitHubID] = remote
	}
	existing, err := srv.repository.GetRepos(userId)
	if err != nil {
		return nil, err
	}
	stored := make(map[int64]*models.GitHubRepo, len(existing))
	for _, repo := range existing {
		stored[repo.GitHubID] = repo
	}

	picked := make(map[int64]bool, len(selections))
	for _, selection := range selections {
		remote, ok := remotes[selection.GitHubID]
		if !ok {
			return nil, ErrGitHubUnknownRepo
		}
		picked[selection.GitHubID] = true

		repo := stored[selection.GitHubID]
		isNew := repo == nil
		if isNew {
			repo = &models.GitHubRepo{
				UserID:      userId,
				GitHubID:    remote.GitHubID,
				HistoryFrom: models.CustomTime(srv.now().AddDate(0, 0, -githubHistoryDays)),
			}
		}
		if repo.DefaultBranch != remote.DefaultBranch {
			repo.CommitsETag = "" // another branch is another list
		}
		repo.FullName = remote.FullName
		repo.DefaultBranch = remote.DefaultBranch
		repo.Private = remote.Private
		repo.Project = strings.TrimSpace(selection.Project)
		if strings.EqualFold(repo.Project, repo.Name()) {
			repo.Project = ""
		}
		if isNew {
			err = srv.repository.InsertRepo(repo)
		} else {
			err = srv.repository.SaveRepo(repo)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, repo := range existing {
		if !picked[repo.GitHubID] {
			if err := srv.repository.DeleteRepo(repo.ID); err != nil {
				return nil, err
			}
		}
	}

	srv.RequestSync(userId)
	return srv.repository.GetRepos(userId)
}

func (srv *GitHubService) GetCommitsWithin(userId string, from, to time.Time) ([]*models.GitHubCommit, error) {
	return srv.repository.GetCommitsWithin(userId, from, to)
}

func (srv *GitHubService) GetLatestCommitBefore(repoId uint, t time.Time) (*models.GitHubCommit, error) {
	return srv.repository.GetLatestCommitBefore(repoId, t)
}

func (srv *GitHubService) GetPullRequestsWithin(userId string, from, to time.Time) ([]*models.GitHubPullRequest, error) {
	return srv.repository.GetPullRequestsWithin(userId, from, to)
}

// SyncUser fetches new commits, pull requests and line counts for every picked repo
// of the user. It does nothing while the token is known to be invalid or the rate
// limit pause is running, and never runs twice at the same time for one user.
func (srv *GitHubService) SyncUser(userId string) error {
	lock, _ := srv.locks.LoadOrStore(userId, &sync.Mutex{})
	if !lock.(*sync.Mutex).TryLock() {
		return nil
	}
	defer lock.(*sync.Mutex).Unlock()

	if srv.KeyStatus() != config.SecretsKeyOK {
		return ErrGitHubDisabled
	}
	conn, err := srv.repository.GetConnection(userId)
	if err != nil || conn == nil {
		return err
	}
	if conn.Status == models.GitHubStatusTokenInvalid {
		return nil
	}
	if conn.PausedUntil != nil && time.Now().Before(conn.PausedUntil.T()) {
		return nil
	}
	token, err := srv.openToken(conn)
	if err != nil {
		return err
	}
	client := newGitHubClient(srv.apiURL, token)

	repos, err := srv.repository.GetRepos(userId)
	if err != nil {
		return err
	}
	var problems []string
	for _, repo := range repos {
		err := srv.syncRepo(client, conn.Login, repo)
		now := models.CustomTime(srv.now())
		repo.LastSyncAt = &now
		repo.LastError = ""
		if err != nil && !isAccountError(err) {
			repo.LastError = truncate(err.Error(), githubTextMaxLength)
			problems = append(problems, repo.FullName+": "+err.Error())
		}
		if saveErr := srv.repository.SaveRepo(repo); saveErr != nil {
			return saveErr
		}
		if isAccountError(err) {
			srv.recordFailure(conn, err)
			return err
		}
	}

	now := models.CustomTime(srv.now())
	conn.LastSyncAt = &now
	conn.PausedUntil = nil
	conn.LastError = truncate(strings.Join(problems, "; "), githubTextMaxLength)
	return srv.repository.SaveConnection(conn)
}

func (srv *GitHubService) syncRepo(client *githubClient, login string, repo *models.GitHubRepo) error {
	if err := srv.syncCommits(client, login, repo); err != nil {
		if errors.Is(err, ErrGitHubEmptyRepo) {
			return nil // nothing to sync yet; pull requests need commits too
		}
		return err
	}
	if err := srv.syncPulls(client, login, repo); err != nil {
		return err
	}
	return srv.fillCommitStats(client, repo)
}

// syncCommits walks the user's commits on the default branch, newest first. The url
// of the first page never changes (HistoryFrom is fixed), so its ETag answers "no
// change" with a free 304. Otherwise the walk stops at the first page without a new
// commit; the very first walk goes all the way back to HistoryFrom.
func (srv *GitHubService) syncCommits(client *githubClient, login string, repo *models.GitHubRepo) error {
	initial := repo.CommitsETag == ""
	next := client.CommitsURL(repo.FullName, repo.DefaultBranch, login, repo.HistoryFrom.T())
	newETag := ""
	for page := 0; next != "" && page < githubMaxCommitPages; page++ {
		etag := ""
		if page == 0 {
			etag = repo.CommitsETag
		}
		items, info, err := client.ListCommits(next, etag)
		if err != nil {
			return err
		}
		if info.NotModified {
			return nil
		}
		if page == 0 {
			newETag = info.ETag
		}

		shas := make([]string, 0, len(items))
		for _, item := range items {
			shas = append(shas, item.Sha)
		}
		known, err := srv.repository.GetKnownShas(repo.ID, shas)
		if err != nil {
			return err
		}
		fresh := make([]*models.GitHubCommit, 0, len(items))
		for _, item := range items {
			// Merge commits are bookkeeping, not work: they would split the time of the
			// commit before them.
			if known[item.Sha] || len(item.Parents) > 1 {
				continue
			}
			fresh = append(fresh, &models.GitHubCommit{
				UserID:      repo.UserID,
				RepoID:      repo.ID,
				Sha:         item.Sha,
				Message:     truncate(firstLine(item.Commit.Message), githubTextMaxLength),
				CommittedAt: models.CustomTime(item.Commit.Author.Date),
			})
		}
		if err := srv.repository.InsertCommits(fresh); err != nil {
			return err
		}
		if !initial && len(fresh) == 0 {
			break
		}
		next = info.Next
	}
	repo.CommitsETag = newETag
	return nil
}

// syncPulls walks the repo's pull requests by last update, newest first, and keeps
// the user's own. It stops at the last sync (with an hour of overlap) or, the first
// time, at HistoryFrom.
func (srv *GitHubService) syncPulls(client *githubClient, login string, repo *models.GitHubRepo) error {
	startedAt := models.CustomTime(srv.now())
	stopBefore := repo.HistoryFrom.T()
	if repo.PullsSyncedAt != nil {
		stopBefore = repo.PullsSyncedAt.T().Add(-time.Hour)
	}
	next := client.PullsURL(repo.FullName)
	newETag := ""
	for page := 0; next != "" && page < githubMaxListPages; page++ {
		etag := ""
		if page == 0 {
			etag = repo.PullsETag
		}
		items, info, err := client.ListPulls(next, etag)
		if err != nil {
			return err
		}
		if info.NotModified {
			repo.PullsSyncedAt = &startedAt
			return nil
		}
		if page == 0 {
			newETag = info.ETag
		}

		done := false
		mine := make([]*models.GitHubPullRequest, 0, len(items))
		for _, item := range items {
			if item.UpdatedAt.Before(stopBefore) {
				done = true
				break
			}
			if !strings.EqualFold(item.User.Login, login) {
				continue
			}
			mine = append(mine, &models.GitHubPullRequest{
				UserID:          repo.UserID,
				RepoID:          repo.ID,
				Number:          item.Number,
				Title:           truncate(item.Title, githubTextMaxLength),
				State:           item.State,
				Draft:           item.Draft,
				OpenedAt:        models.CustomTime(item.CreatedAt),
				ClosedAt:        customTimePtr(item.ClosedAt),
				MergedAt:        customTimePtr(item.MergedAt),
				RemoteUpdatedAt: models.CustomTime(item.UpdatedAt),
			})
		}
		if err := srv.repository.UpsertPullRequests(mine); err != nil {
			return err
		}
		if done {
			break
		}
		next = info.Next
	}
	repo.PullsETag = newETag
	repo.PullsSyncedAt = &startedAt
	return nil
}

// fillCommitStats fetches the line counts of commits that do not have them yet. The
// list endpoint does not include them, so this costs one request per commit.
func (srv *GitHubService) fillCommitStats(client *githubClient, repo *models.GitHubRepo) error {
	commits, err := srv.repository.GetCommitsWithoutStats(repo.ID, githubStatsPerRun)
	if err != nil {
		return err
	}
	for _, commit := range commits {
		additions, deletions, err := client.CommitStats(repo.FullName, commit.Sha)
		if errors.Is(err, ErrGitHubNotFound) {
			continue // force-pushed away; the line counts stay unknown
		}
		if err != nil {
			return err
		}
		if err := srv.repository.UpdateCommitStats(commit.ID, additions, deletions); err != nil {
			return err
		}
	}
	return nil
}

func (srv *GitHubService) openToken(conn *models.GitHubConnection) (string, error) {
	if srv.KeyStatus() != config.SecretsKeyOK {
		return "", ErrGitHubDisabled
	}
	token, err := utils.OpenSecret(srv.config.Security.SecretsKeyBytes, conn.TokenSealed)
	if err != nil {
		return "", ErrGitHubTokenUnreadable
	}
	return token, nil
}

func (srv *GitHubService) clientFor(userId string) (*models.GitHubConnection, *githubClient, error) {
	conn, err := srv.repository.GetConnection(userId)
	if err != nil {
		return nil, nil, err
	}
	if conn == nil {
		return nil, nil, ErrGitHubNotConnected
	}
	token, err := srv.openToken(conn)
	if err != nil {
		return nil, nil, err
	}
	return conn, newGitHubClient(srv.apiURL, token), nil
}

// recordFailure stores errors that concern the whole account: a rejected token stops
// the sync until the user reconnects, a rate limit pauses it.
func (srv *GitHubService) recordFailure(conn *models.GitHubConnection, err error) {
	var limited *GitHubRateLimitError
	switch {
	case errors.Is(err, ErrGitHubUnauthorized):
		conn.Status = models.GitHubStatusTokenInvalid
		conn.LastError = truncate(err.Error(), githubTextMaxLength)
	case errors.As(err, &limited):
		until := models.CustomTime(limited.Until)
		conn.PausedUntil = &until
		conn.LastError = truncate(err.Error(), githubTextMaxLength)
	default:
		return
	}
	if saveErr := srv.repository.SaveConnection(conn); saveErr != nil {
		config.Log().Error("failed to save github connection state", "userID", conn.UserID, "error", saveErr)
	}
}

func isAccountError(err error) bool {
	var limited *GitHubRateLimitError
	return errors.Is(err, ErrGitHubUnauthorized) || errors.As(err, &limited)
}

func firstLine(message string) string {
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		message = message[:i]
	}
	return strings.TrimSpace(message)
}

// truncate cuts s to at most max runes.
func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func customTimePtr(t *time.Time) *models.CustomTime {
	if t == nil {
		return nil
	}
	v := models.CustomTime(*t)
	return &v
}
