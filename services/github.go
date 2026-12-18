package services

import (
	"context"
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
	// githubMaxCommitPages bounds the pages of a repo's commits (100 per page) one run
	// reads; a longer history goes on in the next runs.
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
	locks        sync.Map // user id -> *githubUserSync
}

// githubUserSync serialises everything that writes one user's GitHub rows: a sync,
// Connect, Disconnect and SetRepos. Without it a sync that loaded the rows before a
// disconnect would write them back afterwards. A user's change stops a running sync
// instead of waiting minutes for it.
type githubUserSync struct {
	mu sync.Mutex // held by a sync or a change

	ctl      sync.Mutex         // guards cancel and stopping
	cancel   context.CancelFunc // stops the running sync; nil when none runs
	stopping int                // changes waiting for mu; a sync starting meanwhile does not run
}

func (srv *GitHubService) userSync(userId string) *githubUserSync {
	state, _ := srv.locks.LoadOrStore(userId, &githubUserSync{})
	return state.(*githubUserSync)
}

// lockForChange stops a running sync of the user, waits until it has returned and
// keeps it from starting again until the returned unlock is called.
func (srv *GitHubService) lockForChange(userId string) (unlock func()) {
	state := srv.userSync(userId)
	state.ctl.Lock()
	state.stopping++
	if state.cancel != nil {
		state.cancel()
	}
	state.ctl.Unlock()

	state.mu.Lock()

	state.ctl.Lock()
	state.stopping--
	state.ctl.Unlock()
	return state.mu.Unlock
}

// startSync takes the user's lock for a sync. It returns false when a sync or a change
// already holds it or a change is waiting for it.
func (srv *GitHubService) startSync(userId string) (context.Context, func(), bool) {
	state := srv.userSync(userId)
	if !state.mu.TryLock() {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.ctl.Lock()
	if state.stopping > 0 {
		state.ctl.Unlock()
		cancel()
		state.mu.Unlock()
		return nil, nil, false
	}
	state.cancel = cancel
	state.ctl.Unlock()

	return ctx, func() {
		state.ctl.Lock()
		state.cancel = nil
		state.ctl.Unlock()
		cancel()
		state.mu.Unlock()
	}, true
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

// RequestSync queues a sync of one user. The job recovers from a panic (upstream's
// utils.WithRecovery), which would otherwise stop the server.
func (srv *GitHubService) RequestSync(userId string) {
	srv.dispatch(func() {
		_ = utils.WithRecovery(func(...interface{}) {
			if err := srv.SyncUser(userId); err != nil {
				if errors.Is(err, ErrGitHubTokenUnreadable) {
					slog.Debug("skipping github sync, token unreadable", "userID", userId)
					return
				}
				if errors.Is(err, context.Canceled) {
					slog.Debug("github sync stopped for a change of the user's connection or repos", "userID", userId)
					return
				}
				slog.Warn("github sync failed", "userID", userId, "error", err)
			}
		})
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

	conn, err := srv.connect(userId, user.Login, sealed)
	if err != nil {
		return nil, err
	}
	srv.RequestSync(userId)
	return conn, nil
}

// connect stores the connection while no sync runs: connecting another account
// deletes the old data, which a running sync would write back.
func (srv *GitHubService) connect(userId, login, sealed string) (*models.GitHubConnection, error) {
	unlock := srv.lockForChange(userId)
	defer unlock()

	conn, err := srv.repository.GetConnection(userId)
	if err != nil {
		return nil, err
	}
	if conn != nil && !strings.EqualFold(conn.Login, login) {
		if err := srv.repository.DeleteUserData(userId); err != nil {
			return nil, err
		}
		conn = nil
	}
	if conn == nil {
		conn = &models.GitHubConnection{UserID: userId, CreatedAt: models.CustomTime(srv.now())}
	}
	conn.Login = login
	conn.TokenSealed = sealed
	conn.Status = models.GitHubStatusOK
	conn.LastError = ""
	conn.PausedUntil = nil
	if err := srv.repository.SaveConnection(conn); err != nil {
		return nil, err
	}
	return conn, nil
}

// Disconnect deletes the token and everything synced from GitHub for the user. A
// running sync is stopped first and has returned before anything is deleted.
func (srv *GitHubService) Disconnect(userId string) error {
	unlock := srv.lockForChange(userId)
	defer unlock()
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
// A running sync is stopped first, so it cannot write a removed repo back.
func (srv *GitHubService) SetRepos(userId string, selections []models.GitHubRepoSelection) ([]*models.GitHubRepo, error) {
	unlock := srv.lockForChange(userId)
	repos, err := srv.setRepos(userId, selections)
	unlock()
	if err != nil {
		return nil, err
	}
	srv.RequestSync(userId) // after unlock, or the queued sync finds the lock taken
	return repos, nil
}

func (srv *GitHubService) setRepos(userId string, selections []models.GitHubRepoSelection) ([]*models.GitHubRepo, error) {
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
				HistoryFrom: models.CustomTime(models.GitHubFullHistory),
			}
		}
		if repo.DefaultBranch != remote.DefaultBranch {
			// another branch is another list: read it from the start
			repo.CommitsETag = ""
			repo.CommitsSyncedAt = nil
			repo.CommitsHistoryNext = ""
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
// Connect, Disconnect and SetRepos stop it (context.Canceled); it then writes no state
// back. Its write-backs only update rows that still exist.
func (srv *GitHubService) SyncUser(userId string) error {
	ctx, done, ok := srv.startSync(userId)
	if !ok {
		return nil
	}
	defer done()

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
	client.ctx = ctx

	repos, err := srv.repository.GetRepos(userId)
	if err != nil {
		return err
	}
	var problems []string
	for _, repo := range repos {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := srv.syncRepo(client, conn.Login, repo)
		if ctx.Err() != nil {
			return ctx.Err() // stopped: the change that stopped it owns these rows now
		}
		now := models.CustomTime(srv.now())
		repo.LastSyncAt = &now
		repo.LastError = ""
		if err != nil && !isAccountError(err) {
			repo.LastError = truncate(err.Error(), githubTextMaxLength)
			problems = append(problems, repo.FullName+": "+err.Error())
		}
		if saveErr := srv.repository.UpdateRepoSyncState(repo); saveErr != nil {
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
	return srv.repository.UpdateConnectionSyncState(conn)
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

// syncCommits reads the user's commits on the default branch, newest first, in two
// walks that share one run's page budget.
//
// Once the first page was read, every run starts with the new commits: the url of the
// first page never changes (HistoryFrom is fixed), so its ETag answers "no change"
// with a free 304; otherwise the walk stops at the first page without a new commit.
//
// The history walk goes back through the whole history. When the page budget or the
// rate limit stops it, CommitsHistoryNext keeps the page to go on from in the next run.
// New commits only push the list down, so going on by page number repeats a few known
// commits at worst and skips none.
func (srv *GitHubService) syncCommits(client *githubClient, login string, repo *models.GitHubRepo) error {
	startedAt := models.CustomTime(srv.now())
	first := client.CommitsURL(repo.FullName, repo.DefaultBranch, login, repo.HistoryFrom.T())
	pages := 0

	if repo.CommitsSyncedAt == nil {
		if !client.Owns(repo.CommitsHistoryNext) {
			repo.CommitsHistoryNext = first // the first walk starts at the newest commit
		}
	} else {
		next := first
		newETag := ""
		for ; next != "" && pages < githubMaxCommitPages; pages++ {
			etag := ""
			if pages == 0 {
				etag = repo.CommitsETag
			}
			fresh, info, err := srv.readCommitsPage(client, repo, next, etag)
			if err != nil {
				return err
			}
			if info.NotModified {
				next = ""
				break
			}
			if pages == 0 {
				newETag = info.ETag
			}
			next = info.Next
			if fresh == 0 {
				next = ""
			}
		}
		if newETag != "" {
			repo.CommitsETag = newETag
		}
		if next != "" {
			// More new commits than one run reads: the history walk goes on below them.
			// It reads the known commits again on its way down, which only happens after
			// a long pause.
			repo.CommitsHistoryNext = next
		}
	}

	for repo.CommitsHistoryNext != "" && pages < githubMaxCommitPages {
		if !client.Owns(repo.CommitsHistoryNext) {
			repo.CommitsHistoryNext = first // stored for another api url: start over
		}
		_, info, err := srv.readCommitsPage(client, repo, repo.CommitsHistoryNext, "")
		if err != nil {
			return err // the walk goes on from this page next time
		}
		pages++
		if repo.CommitsSyncedAt == nil {
			repo.CommitsETag = info.ETag // the first page of the first walk
		}
		repo.CommitsSyncedAt = &startedAt
		repo.CommitsHistoryNext = info.Next
	}

	repo.CommitsSyncedAt = &startedAt
	return nil
}

// readCommitsPage stores the commits of one page that are not known yet and tells how
// many that were.
func (srv *GitHubService) readCommitsPage(client *githubClient, repo *models.GitHubRepo, pageURL, etag string) (int, *ghPage, error) {
	items, info, err := client.ListCommits(pageURL, etag)
	if err != nil || info.NotModified {
		return 0, info, err
	}

	shas := make([]string, 0, len(items))
	for _, item := range items {
		shas = append(shas, item.Sha)
	}
	known, err := srv.repository.GetKnownShas(repo.ID, shas)
	if err != nil {
		return 0, nil, err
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
		return 0, nil, err
	}
	return len(fresh), info, nil
}

// syncPulls reads the repo's pull requests by last update, newest first, and keeps
// the user's own, in two walks like syncCommits. The walk for updates stops at the
// last sync (with an hour of overlap). The history walk goes back to HistoryFrom
// across runs; a pull request updated meanwhile moves to the top, where the walk for
// updates finds it.
func (srv *GitHubService) syncPulls(client *githubClient, login string, repo *models.GitHubRepo) error {
	startedAt := models.CustomTime(srv.now())
	first := client.PullsURL(repo.FullName)
	pages := 0

	if repo.PullsSyncedAt == nil {
		if !client.Owns(repo.PullsHistoryNext) {
			repo.PullsHistoryNext = first // the first walk starts at the latest update
		}
	} else {
		stopBefore := repo.PullsSyncedAt.T().Add(-time.Hour)
		next := first
		newETag := ""
		for ; next != "" && pages < githubMaxListPages; pages++ {
			etag := ""
			if pages == 0 {
				etag = repo.PullsETag
			}
			reachedEnd, info, err := srv.readPullsPage(client, login, repo, next, etag, stopBefore)
			if err != nil {
				return err
			}
			if info.NotModified {
				next = ""
				break
			}
			if pages == 0 {
				newETag = info.ETag
			}
			next = info.Next
			if reachedEnd {
				next = ""
			}
		}
		if newETag != "" {
			repo.PullsETag = newETag
		}
		if next != "" {
			repo.PullsHistoryNext = next // more updates than one run reads: see syncCommits
		}
	}

	for repo.PullsHistoryNext != "" && pages < githubMaxListPages {
		if !client.Owns(repo.PullsHistoryNext) {
			repo.PullsHistoryNext = first
		}
		reachedEnd, info, err := srv.readPullsPage(client, login, repo, repo.PullsHistoryNext, "", repo.HistoryFrom.T())
		if err != nil {
			return err
		}
		pages++
		if repo.PullsSyncedAt == nil {
			repo.PullsETag = info.ETag // the first page of the first walk
		}
		repo.PullsSyncedAt = &startedAt
		repo.PullsHistoryNext = info.Next
		if reachedEnd {
			repo.PullsHistoryNext = ""
		}
	}

	repo.PullsSyncedAt = &startedAt
	return nil
}

// readPullsPage stores the user's pull requests of one page and tells whether the page
// reached one updated before stopBefore, where the walk ends.
func (srv *GitHubService) readPullsPage(client *githubClient, login string, repo *models.GitHubRepo, pageURL, etag string, stopBefore time.Time) (bool, *ghPage, error) {
	items, info, err := client.ListPulls(pageURL, etag)
	if err != nil || info.NotModified {
		return false, info, err
	}

	reachedEnd := false
	mine := make([]*models.GitHubPullRequest, 0, len(items))
	for _, item := range items {
		if item.UpdatedAt.Before(stopBefore) {
			reachedEnd = true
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
		return false, nil, err
	}
	return reachedEnd, info, nil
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
	// Update only: the user may have disconnected meanwhile.
	if saveErr := srv.repository.UpdateConnectionSyncState(conn); saveErr != nil {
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
