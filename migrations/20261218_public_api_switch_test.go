package migrations

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
)

func newPublicApiTestDb(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "wakapi_test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.KeyStringValue{}))
	return db
}

func publicApiDisabled(t *testing.T, db *gorm.DB, id string) bool {
	t.Helper()
	var user models.User
	require.NoError(t, db.Where("id = ?", id).First(&user).Error)
	return user.PublicApiDisabled
}

// Existing users who share something keep their public endpoints working; those who
// share nothing get the switch off, like every new user.
func TestPublicApiSwitch_KeepsSharingUsersOpen(t *testing.T) {
	db := newPublicApiTestDb(t)
	users := []*models.User{
		{ID: "everything", ShareDataMaxDays: -1, ShareProjects: true},
		{ID: "range-only", ShareDataMaxDays: 30},
		{ID: "chart-only", ShareActivityChart: true},
		{ID: "languages-flag", ShareLanguages: true},
		{ID: "nothing"},
	}
	for _, u := range users {
		require.NoError(t, db.Create(u).Error)
	}

	require.NoError(t, migratePublicApiSwitch(db))

	assert.False(t, publicApiDisabled(t, db, "everything"))
	assert.False(t, publicApiDisabled(t, db, "range-only"))
	assert.False(t, publicApiDisabled(t, db, "chart-only"))
	assert.False(t, publicApiDisabled(t, db, "languages-flag"))
	assert.True(t, publicApiDisabled(t, db, "nothing"))
}

// The migration runs once. A user who later opens the public api keeps it open.
func TestPublicApiSwitch_RunsOnlyOnce(t *testing.T) {
	db := newPublicApiTestDb(t)
	require.NoError(t, db.Create(&models.User{ID: "nothing"}).Error)

	require.NoError(t, migratePublicApiSwitch(db))
	require.True(t, publicApiDisabled(t, db, "nothing"))

	require.NoError(t, db.Model(&models.User{}).Where("id = ?", "nothing").Update("public_api_disabled", false).Error)
	require.NoError(t, migratePublicApiSwitch(db))

	assert.False(t, publicApiDisabled(t, db, "nothing"))
}
