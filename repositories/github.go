package repositories

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/muety/wakapi/models"
)

type GitHubRepository struct {
	BaseRepository
}

func NewGitHubRepository(db *gorm.DB) *GitHubRepository {
	return &GitHubRepository{BaseRepository: NewBaseRepository(db)}
}

// GetConnection returns nil without an error when the user has not connected GitHub.
func (r *GitHubRepository) GetConnection(userId string) (*models.GitHubConnection, error) {
	conn := &models.GitHubConnection{}
	if err := r.db.Where(&models.GitHubConnection{UserID: userId}).First(conn).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return conn, nil
}

func (r *GitHubRepository) GetConnections() ([]*models.GitHubConnection, error) {
	var conns []*models.GitHubConnection
	if err := r.db.Order("user_id asc").Find(&conns).Error; err != nil {
		return nil, err
	}
	return conns, nil
}

// SaveConnection inserts or replaces the user's connection.
func (r *GitHubRepository) SaveConnection(conn *models.GitHubConnection) error {
	return r.db.Save(conn).Error
}

// UpdateConnectionSyncState writes the sync's state of an existing connection (status,
// last error, last sync, pause). It never inserts: unlike Save it cannot bring back a
// connection deleted while the sync ran, and it leaves login and token alone.
func (r *GitHubRepository) UpdateConnectionSyncState(conn *models.GitHubConnection) error {
	return r.db.Model(&models.GitHubConnection{}).Where("user_id = ?", conn.UserID).Updates(map[string]interface{}{
		"status":       conn.Status,
		"last_error":   conn.LastError,
		"last_sync_at": conn.LastSyncAt,
		"paused_until": conn.PausedUntil,
	}).Error
}

// DeleteUserData removes the connection and everything synced for the user.
func (r *GitHubRepository) DeleteUserData(userId string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userId).Delete(&models.GitHubPullRequest{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userId).Delete(&models.GitHubCommit{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userId).Delete(&models.GitHubRepo{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ?", userId).Delete(&models.GitHubConnection{}).Error
	})
}

func (r *GitHubRepository) GetRepos(userId string) ([]*models.GitHubRepo, error) {
	var repos []*models.GitHubRepo
	if userId == "" {
		return repos, nil
	}
	if err := r.db.Where(&models.GitHubRepo{UserID: userId}).Order("full_name asc").Find(&repos).Error; err != nil {
		return nil, err
	}
	return repos, nil
}

func (r *GitHubRepository) InsertRepo(repo *models.GitHubRepo) error {
	return r.db.Create(repo).Error
}

func (r *GitHubRepository) SaveRepo(repo *models.GitHubRepo) error {
	return r.db.Save(repo).Error
}

// UpdateRepoSyncState writes the sync's state of an existing repo. Like
// UpdateConnectionSyncState it never inserts and leaves the columns the user sets
// (project, branch, name) alone.
func (r *GitHubRepository) UpdateRepoSyncState(repo *models.GitHubRepo) error {
	return r.db.Model(&models.GitHubRepo{}).Where("id = ? AND user_id = ?", repo.ID, repo.UserID).Updates(map[string]interface{}{
		"commits_etag":         repo.CommitsETag,
		"commits_synced_at":    repo.CommitsSyncedAt,
		"commits_history_next": repo.CommitsHistoryNext,
		"pulls_etag":           repo.PullsETag,
		"pulls_synced_at":      repo.PullsSyncedAt,
		"pulls_history_next":   repo.PullsHistoryNext,
		"last_sync_at":         repo.LastSyncAt,
		"last_error":           repo.LastError,
	}).Error
}

// DeleteRepo removes a repo with its commits and pull requests. Done by hand rather
// than by the foreign keys, which sqlite only enforces when told to.
func (r *GitHubRepository) DeleteRepo(id uint) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("repo_id = ?", id).Delete(&models.GitHubPullRequest{}).Error; err != nil {
			return err
		}
		if err := tx.Where("repo_id = ?", id).Delete(&models.GitHubCommit{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&models.GitHubRepo{}).Error
	})
}

// InsertCommits adds commits; a commit that is already stored is left as it is.
func (r *GitHubRepository) InsertCommits(commits []*models.GitHubCommit) error {
	if len(commits) == 0 {
		return nil
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "repo_id"}, {Name: "sha"}},
		DoNothing: true,
	}).Create(&commits).Error
}

func (r *GitHubRepository) GetKnownShas(repoId uint, shas []string) (map[string]bool, error) {
	known := make(map[string]bool, len(shas))
	if len(shas) == 0 {
		return known, nil
	}
	var found []string
	if err := r.db.Model(&models.GitHubCommit{}).Where("repo_id = ? AND sha IN ?", repoId, shas).Pluck("sha", &found).Error; err != nil {
		return nil, err
	}
	for _, sha := range found {
		known[sha] = true
	}
	return known, nil
}

// GetCommitsWithoutStats returns up to limit commits whose line counts are missing,
// newest first.
func (r *GitHubRepository) GetCommitsWithoutStats(repoId uint, limit int) ([]*models.GitHubCommit, error) {
	var commits []*models.GitHubCommit
	if err := r.db.Where("repo_id = ? AND additions IS NULL", repoId).Order("committed_at desc").Limit(limit).Find(&commits).Error; err != nil {
		return nil, err
	}
	return commits, nil
}

func (r *GitHubRepository) UpdateCommitStats(id uint, additions, deletions int) error {
	return r.db.Model(&models.GitHubCommit{}).Where("id = ?", id).
		Updates(map[string]interface{}{"additions": additions, "deletions": deletions}).Error
}

// UpsertPullRequests inserts pull requests or updates the stored ones of the same
// repo and number.
func (r *GitHubRepository) UpsertPullRequests(pulls []*models.GitHubPullRequest) error {
	if len(pulls) == 0 {
		return nil
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "repo_id"}, {Name: "number"}},
		DoUpdates: clause.AssignmentColumns([]string{"title", "state", "draft", "opened_at", "closed_at", "merged_at", "remote_updated_at"}),
	}).Create(&pulls).Error
}

// GetCommitsWithin returns the user's commits in [from, to), oldest first.
func (r *GitHubRepository) GetCommitsWithin(userId string, from, to time.Time) ([]*models.GitHubCommit, error) {
	var commits []*models.GitHubCommit
	if err := r.db.Where("user_id = ? AND committed_at >= ? AND committed_at < ?", userId, models.CustomTime(from), models.CustomTime(to)).
		Order("committed_at asc").Find(&commits).Error; err != nil {
		return nil, err
	}
	return commits, nil
}

// GetLatestCommitBefore returns nil without an error when the repo has no commit
// before t.
func (r *GitHubRepository) GetLatestCommitBefore(repoId uint, t time.Time) (*models.GitHubCommit, error) {
	var commits []*models.GitHubCommit
	if err := r.db.Where("repo_id = ? AND committed_at < ?", repoId, models.CustomTime(t)).
		Order("committed_at desc").Limit(1).Find(&commits).Error; err != nil {
		return nil, err
	}
	if len(commits) == 0 {
		return nil, nil
	}
	return commits[0], nil
}

// GetPullRequestsWithin returns the user's pull requests that were opened, closed or
// merged in [from, to), plus those opened before to that are still open.
func (r *GitHubRepository) GetPullRequestsWithin(userId string, from, to time.Time) ([]*models.GitHubPullRequest, error) {
	f, t := models.CustomTime(from), models.CustomTime(to)
	var pulls []*models.GitHubPullRequest
	if err := r.db.Where("user_id = ?", userId).
		Where(r.db.Where("opened_at >= ? AND opened_at < ?", f, t).
			Or("closed_at >= ? AND closed_at < ?", f, t).
			Or("merged_at >= ? AND merged_at < ?", f, t).
			Or("state = ? AND opened_at < ?", "open", t)).
		Order("opened_at desc").Find(&pulls).Error; err != nil {
		return nil, err
	}
	return pulls, nil
}
