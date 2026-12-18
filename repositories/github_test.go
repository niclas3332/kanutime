package repositories

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/suite"
	"gorm.io/gorm"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
)

type GitHubRepositoryTestSuite struct {
	suite.Suite
	db   *gorm.DB
	repo *GitHubRepository
	base time.Time
}

func TestGitHubRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(GitHubRepositoryTestSuite))
}

func (suite *GitHubRepositoryTestSuite) SetupTest() {
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(suite.T().TempDir(), "github_test.db")), &gorm.Config{})
	suite.Require().NoError(err)
	suite.Require().NoError(db.AutoMigrate(&models.User{}, &models.GitHubConnection{}, &models.GitHubRepo{}, &models.GitHubCommit{}, &models.GitHubPullRequest{}))
	suite.Require().NoError(db.Create(&models.User{ID: "alice"}).Error)
	suite.Require().NoError(db.Create(&models.User{ID: "bob"}).Error)

	suite.db = db
	suite.repo = NewGitHubRepository(db)
	suite.base = time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
}

func (suite *GitHubRepositoryTestSuite) addRepo(userID string, githubID int64) *models.GitHubRepo {
	repo := &models.GitHubRepo{UserID: userID, GitHubID: githubID, FullName: "o/r", DefaultBranch: "main", HistoryFrom: models.CustomTime(suite.base.AddDate(0, 0, -90))}
	suite.Require().NoError(suite.repo.InsertRepo(repo))
	return repo
}

func (suite *GitHubRepositoryTestSuite) commit(repo *models.GitHubRepo, sha string, hours int) *models.GitHubCommit {
	return &models.GitHubCommit{UserID: repo.UserID, RepoID: repo.ID, Sha: sha, Message: sha, CommittedAt: models.CustomTime(suite.base.Add(time.Duration(hours) * time.Hour))}
}

func (suite *GitHubRepositoryTestSuite) TestConnectionRoundTrip() {
	conn, err := suite.repo.GetConnection("alice")
	suite.NoError(err)
	suite.Nil(conn, "no connection yet is not an error")

	suite.NoError(suite.repo.SaveConnection(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "sealed", Status: models.GitHubStatusOK}))
	suite.NoError(suite.repo.SaveConnection(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "sealed-2", Status: models.GitHubStatusOK}))

	conn, err = suite.repo.GetConnection("alice")
	suite.NoError(err)
	suite.Equal("sealed-2", conn.TokenSealed)

	all, err := suite.repo.GetConnections()
	suite.NoError(err)
	suite.Len(all, 1)
}

// Commits arrive again on every sync with overlap; inserting one twice is a no-op.
func (suite *GitHubRepositoryTestSuite) TestInsertCommitsIgnoresDuplicates() {
	repo := suite.addRepo("alice", 1)
	suite.NoError(suite.repo.InsertCommits([]*models.GitHubCommit{suite.commit(repo, "a", 1), suite.commit(repo, "b", 2)}))
	suite.NoError(suite.repo.InsertCommits([]*models.GitHubCommit{suite.commit(repo, "b", 2), suite.commit(repo, "c", 3)}))

	known, err := suite.repo.GetKnownShas(repo.ID, []string{"a", "c", "x"})
	suite.NoError(err)
	suite.Equal(map[string]bool{"a": true, "c": true}, known)

	commits, err := suite.repo.GetCommitsWithin("alice", suite.base, suite.base.Add(24*time.Hour))
	suite.NoError(err)
	suite.Len(commits, 3)
}

func (suite *GitHubRepositoryTestSuite) TestCommitStats() {
	repo := suite.addRepo("alice", 1)
	suite.NoError(suite.repo.InsertCommits([]*models.GitHubCommit{suite.commit(repo, "a", 1), suite.commit(repo, "b", 2)}))

	missing, err := suite.repo.GetCommitsWithoutStats(repo.ID, 10)
	suite.NoError(err)
	suite.Len(missing, 2)

	suite.NoError(suite.repo.UpdateCommitStats(missing[0].ID, 10, 2))
	missing, err = suite.repo.GetCommitsWithoutStats(repo.ID, 10)
	suite.NoError(err)
	suite.Len(missing, 1)
}

func (suite *GitHubRepositoryTestSuite) TestCommitsWithinAndLatestBefore() {
	repo := suite.addRepo("alice", 1)
	other := suite.addRepo("bob", 1)
	suite.NoError(suite.repo.InsertCommits([]*models.GitHubCommit{
		suite.commit(repo, "before", -5),
		suite.commit(repo, "in", 5),
		suite.commit(repo, "after", 30),
		suite.commit(other, "bobs", 5),
	}))

	commits, err := suite.repo.GetCommitsWithin("alice", suite.base, suite.base.Add(24*time.Hour))
	suite.NoError(err)
	if suite.Len(commits, 1) {
		suite.Equal("in", commits[0].Sha)
	}

	latest, err := suite.repo.GetLatestCommitBefore(repo.ID, suite.base)
	suite.NoError(err)
	suite.Equal("before", latest.Sha)

	none, err := suite.repo.GetLatestCommitBefore(repo.ID, suite.base.Add(-24*time.Hour))
	suite.NoError(err)
	suite.Nil(none)
}

func (suite *GitHubRepositoryTestSuite) TestUpsertPullRequestsAndRange() {
	repo := suite.addRepo("alice", 1)
	t := func(hours int) *models.CustomTime {
		v := models.CustomTime(suite.base.Add(time.Duration(hours) * time.Hour))
		return &v
	}
	suite.NoError(suite.repo.UpsertPullRequests([]*models.GitHubPullRequest{
		{UserID: "alice", RepoID: repo.ID, Number: 1, Title: "old", State: "open", OpenedAt: *t(-200)},
		{UserID: "alice", RepoID: repo.ID, Number: 2, Title: "merged in range", State: "closed", OpenedAt: *t(-100), ClosedAt: t(5), MergedAt: t(5)},
		{UserID: "alice", RepoID: repo.ID, Number: 3, Title: "closed long ago", State: "closed", OpenedAt: *t(-300), ClosedAt: t(-250)},
	}))
	// PR 1 gets merged later: the upsert updates the row instead of adding one.
	suite.NoError(suite.repo.UpsertPullRequests([]*models.GitHubPullRequest{
		{UserID: "alice", RepoID: repo.ID, Number: 1, Title: "old, renamed", State: "closed", OpenedAt: *t(-200), ClosedAt: t(-150), MergedAt: t(-150)},
	}))

	pulls, err := suite.repo.GetPullRequestsWithin("alice", suite.base, suite.base.Add(24*time.Hour))
	suite.NoError(err)
	if suite.Len(pulls, 1) {
		suite.Equal(2, pulls[0].Number)
	}

	var count int64
	suite.db.Model(&models.GitHubPullRequest{}).Count(&count)
	suite.Equal(int64(3), count)
}

// Still open pull requests belong to every range after they were opened.
func (suite *GitHubRepositoryTestSuite) TestOpenPullRequestsAreInRange() {
	repo := suite.addRepo("alice", 1)
	suite.NoError(suite.repo.UpsertPullRequests([]*models.GitHubPullRequest{
		{UserID: "alice", RepoID: repo.ID, Number: 1, State: "open", OpenedAt: models.CustomTime(suite.base.Add(-48 * time.Hour))},
		{UserID: "alice", RepoID: repo.ID, Number: 2, State: "open", OpenedAt: models.CustomTime(suite.base.Add(48 * time.Hour))},
	}))

	pulls, err := suite.repo.GetPullRequestsWithin("alice", suite.base, suite.base.Add(24*time.Hour))
	suite.NoError(err)
	if suite.Len(pulls, 1) {
		suite.Equal(1, pulls[0].Number)
	}
}

func (suite *GitHubRepositoryTestSuite) TestDeleteRepoAndUserData() {
	keep := suite.addRepo("alice", 1)
	drop := suite.addRepo("alice", 2)
	bobs := suite.addRepo("bob", 1)
	suite.NoError(suite.repo.InsertCommits([]*models.GitHubCommit{suite.commit(keep, "k", 1), suite.commit(drop, "d", 1), suite.commit(bobs, "b", 1)}))
	suite.NoError(suite.repo.UpsertPullRequests([]*models.GitHubPullRequest{{UserID: "alice", RepoID: drop.ID, Number: 1, OpenedAt: models.CustomTime(suite.base)}}))
	suite.NoError(suite.repo.SaveConnection(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "x"}))

	suite.NoError(suite.repo.DeleteRepo(drop.ID))
	repos, _ := suite.repo.GetRepos("alice")
	suite.Len(repos, 1)
	var commits, pulls int64
	suite.db.Model(&models.GitHubCommit{}).Where("repo_id = ?", drop.ID).Count(&commits)
	suite.db.Model(&models.GitHubPullRequest{}).Where("repo_id = ?", drop.ID).Count(&pulls)
	suite.Zero(commits)
	suite.Zero(pulls)

	suite.NoError(suite.repo.DeleteUserData("alice"))
	conn, _ := suite.repo.GetConnection("alice")
	suite.Nil(conn)
	repos, _ = suite.repo.GetRepos("alice")
	suite.Empty(repos)
	bobRepos, _ := suite.repo.GetRepos("bob")
	suite.Len(bobRepos, 1, "other users keep their data")
	suite.db.Model(&models.GitHubCommit{}).Where("user_id = ?", "bob").Count(&commits)
	suite.Equal(int64(1), commits)
}

// The sync writes its state back minutes after it loaded the rows. A repo or a
// connection deleted meanwhile must stay deleted.
func (suite *GitHubRepositoryTestSuite) TestSyncStateUpdatesDoNotCreateDeletedRows() {
	repo := suite.addRepo("alice", 1)
	conn := &models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "x", Status: models.GitHubStatusOK}
	suite.NoError(suite.repo.SaveConnection(conn))
	suite.NoError(suite.repo.DeleteUserData("alice"))

	now := models.CustomTime(suite.base)
	repo.LastSyncAt = &now
	conn.LastSyncAt = &now
	suite.NoError(suite.repo.UpdateRepoSyncState(repo))
	suite.NoError(suite.repo.UpdateConnectionSyncState(conn))

	repos, _ := suite.repo.GetRepos("alice")
	suite.Empty(repos)
	stored, _ := suite.repo.GetConnection("alice")
	suite.Nil(stored)
}

// Only the columns the sync owns are written; what the user set meanwhile (project,
// a new token) stays.
func (suite *GitHubRepositoryTestSuite) TestSyncStateUpdatesWriteOnlyTheSyncColumns() {
	repo := suite.addRepo("alice", 1)
	conn := &models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "old", Status: models.GitHubStatusOK}
	suite.NoError(suite.repo.SaveConnection(conn))

	// the user changes things while the sync holds its copies
	changedRepo := *repo
	changedRepo.Project = "renamed"
	suite.NoError(suite.repo.SaveRepo(&changedRepo))
	suite.NoError(suite.repo.SaveConnection(&models.GitHubConnection{UserID: "alice", Login: "octo", TokenSealed: "new", Status: models.GitHubStatusOK}))

	now := models.CustomTime(suite.base)
	repo.LastSyncAt = &now
	repo.LastError = "boom"
	repo.CommitsETag = "etag"
	repo.CommitsSyncedAt = &now
	conn.LastSyncAt = &now
	conn.LastError = "partly"
	conn.Status = models.GitHubStatusTokenInvalid
	suite.NoError(suite.repo.UpdateRepoSyncState(repo))
	suite.NoError(suite.repo.UpdateConnectionSyncState(conn))

	repos, _ := suite.repo.GetRepos("alice")
	if suite.Len(repos, 1) {
		suite.Equal("renamed", repos[0].Project)
		suite.Equal("boom", repos[0].LastError)
		suite.Equal("etag", repos[0].CommitsETag)
		suite.NotNil(repos[0].CommitsSyncedAt)
	}
	stored, _ := suite.repo.GetConnection("alice")
	suite.Equal("new", stored.TokenSealed)
	suite.Equal("partly", stored.LastError)
	suite.Equal(models.GitHubStatusTokenInvalid, stored.Status)
	suite.NotNil(stored.LastSyncAt)
}
