package mocks

import (
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/models"
)

type GitHubServiceMock struct {
	mock.Mock
}

func (m *GitHubServiceMock) Schedule() {
	m.Called()
}

func (m *GitHubServiceMock) KeyStatus() string {
	return m.Called().String(0)
}

func (m *GitHubServiceMock) GetConnection(userId string) (*models.GitHubConnection, error) {
	args := m.Called(userId)
	conn, _ := args.Get(0).(*models.GitHubConnection)
	return conn, args.Error(1)
}

func (m *GitHubServiceMock) Connect(userId, token string) (*models.GitHubConnection, error) {
	args := m.Called(userId, token)
	conn, _ := args.Get(0).(*models.GitHubConnection)
	return conn, args.Error(1)
}

func (m *GitHubServiceMock) Disconnect(userId string) error {
	return m.Called(userId).Error(0)
}

func (m *GitHubServiceMock) ListAvailableRepos(userId string) ([]*models.GitHubRemoteRepo, error) {
	args := m.Called(userId)
	repos, _ := args.Get(0).([]*models.GitHubRemoteRepo)
	return repos, args.Error(1)
}

func (m *GitHubServiceMock) GetRepos(userId string) ([]*models.GitHubRepo, error) {
	args := m.Called(userId)
	repos, _ := args.Get(0).([]*models.GitHubRepo)
	return repos, args.Error(1)
}

func (m *GitHubServiceMock) SetRepos(userId string, selections []models.GitHubRepoSelection) ([]*models.GitHubRepo, error) {
	args := m.Called(userId, selections)
	repos, _ := args.Get(0).([]*models.GitHubRepo)
	return repos, args.Error(1)
}

func (m *GitHubServiceMock) RequestSync(userId string) {
	m.Called(userId)
}

func (m *GitHubServiceMock) SyncUser(userId string) error {
	return m.Called(userId).Error(0)
}

func (m *GitHubServiceMock) GetCommitsWithin(userId string, from, to time.Time) ([]*models.GitHubCommit, error) {
	args := m.Called(userId, from, to)
	commits, _ := args.Get(0).([]*models.GitHubCommit)
	return commits, args.Error(1)
}

func (m *GitHubServiceMock) GetLatestCommitBefore(repoId uint, t time.Time) (*models.GitHubCommit, error) {
	args := m.Called(repoId, t)
	commit, _ := args.Get(0).(*models.GitHubCommit)
	return commit, args.Error(1)
}

func (m *GitHubServiceMock) GetPullRequestsWithin(userId string, from, to time.Time) ([]*models.GitHubPullRequest, error) {
	args := m.Called(userId, from, to)
	pulls, _ := args.Get(0).([]*models.GitHubPullRequest)
	return pulls, args.Error(1)
}
