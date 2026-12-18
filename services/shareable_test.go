package services

import (
	"path/filepath"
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

func newShareableTestService(t *testing.T) (*ShareableService, *gorm.DB) {
	t.Helper()
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "wakapi_shareable_test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Shareable{}))
	require.NoError(t, db.Create(&models.User{ID: "alice"}).Error)
	return NewShareableService(repositories.NewShareableRepository(db)), db
}

func TestShareableService_TokenIsStoredHashed(t *testing.T) {
	sut, db := newShareableTestService(t)

	created, token, err := sut.Create(&models.Shareable{UserID: "alice", Kind: models.ShareableBadge, Enabled: true})
	require.NoError(t, err)
	require.True(t, models.IsShareableTokenFormat(token))

	var stored models.Shareable
	require.NoError(t, db.First(&stored, created.ID).Error)
	assert.Equal(t, models.HashShareableToken(token), stored.TokenHash)
	assert.NotContains(t, stored.TokenHash, token)
	assert.NotContains(t, stored.Config, token)

	found, err := sut.GetByToken(token)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
}

func TestShareableService_RegenerateInvalidatesTheOldToken(t *testing.T) {
	sut, _ := newShareableTestService(t)

	created, oldToken, err := sut.Create(&models.Shareable{UserID: "alice", Kind: models.ShareableBadge, Enabled: true})
	require.NoError(t, err)

	_, newToken, err := sut.RegenerateToken(created)
	require.NoError(t, err)
	assert.NotEqual(t, oldToken, newToken)

	_, err = sut.GetByToken(oldToken)
	assert.Error(t, err)
	found, err := sut.GetByToken(newToken)
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
}

func TestShareableService_UnknownOrMalformedTokenIsNotFound(t *testing.T) {
	sut, _ := newShareableTestService(t)

	_, err := sut.GetByToken("not-a-token")
	assert.Error(t, err)
	other, _ := models.NewShareableToken()
	_, err = sut.GetByToken(other)
	assert.Error(t, err)
}

func TestShareableService_UpdateKeepsTheToken(t *testing.T) {
	sut, _ := newShareableTestService(t)

	created, token, err := sut.Create(&models.Shareable{UserID: "alice", Kind: models.ShareableProjects, Enabled: true})
	require.NoError(t, err)

	created.Enabled = false
	require.NoError(t, created.SetConfig(models.ShareableConfig{Limit: 3}))
	_, err = sut.Update(created)
	require.NoError(t, err)

	found, err := sut.GetByToken(token)
	require.NoError(t, err)
	assert.False(t, found.Enabled)
	assert.Equal(t, 3, found.GetConfig().Limit)
}

func TestShareableService_MarkUsedIsThrottled(t *testing.T) {
	sut, db := newShareableTestService(t)
	created, _, err := sut.Create(&models.Shareable{UserID: "alice", Kind: models.ShareableBadge, Enabled: true})
	require.NoError(t, err)

	now := time.Now()
	require.NoError(t, sut.MarkUsed(created, now))
	require.NotNil(t, created.LastUsedAt)

	// a second hit a minute later does not write again
	require.NoError(t, sut.MarkUsed(created, now.Add(time.Minute)))
	var stored models.Shareable
	require.NoError(t, db.First(&stored, created.ID).Error)
	require.NotNil(t, stored.LastUsedAt)
	assert.WithinDuration(t, now, stored.LastUsedAt.T(), time.Second)

	require.NoError(t, sut.MarkUsed(created, now.Add(time.Hour)))
	require.NoError(t, db.First(&stored, created.ID).Error)
	assert.WithinDuration(t, now.Add(time.Hour), stored.LastUsedAt.T(), time.Second)
}

func TestShareableService_DeletedTokenIsGone(t *testing.T) {
	sut, _ := newShareableTestService(t)
	created, token, err := sut.Create(&models.Shareable{UserID: "alice", Kind: models.ShareableBadge, Enabled: true})
	require.NoError(t, err)

	require.NoError(t, sut.Delete(created))
	_, err = sut.GetByToken(token)
	assert.Error(t, err)

	list, err := sut.GetByUser("alice")
	require.NoError(t, err)
	assert.Empty(t, list)
}
