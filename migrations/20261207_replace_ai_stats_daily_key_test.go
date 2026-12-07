package migrations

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
)

// aiStatsDailyBeforeAgent is the table as it existed before the agent column: the unique
// key over user, date, project, model and version.
type aiStatsDailyBeforeAgent struct {
	ID           uint              `gorm:"primaryKey"`
	UserID       string            `gorm:"not null; size:191; uniqueIndex:idx_ai_stats_daily_key,priority:1"`
	Date         models.CustomTime `gorm:"not null; uniqueIndex:idx_ai_stats_daily_key,priority:2"`
	Project      string            `gorm:"size:191; uniqueIndex:idx_ai_stats_daily_key,priority:3"`
	Model        string            `gorm:"size:64; uniqueIndex:idx_ai_stats_daily_key,priority:4"`
	ModelVersion string            `gorm:"size:32; uniqueIndex:idx_ai_stats_daily_key,priority:5"`
}

func (aiStatsDailyBeforeAgent) TableName() string { return "ai_stats_daily" }

// AutoMigrate never changes an existing index. Without dropping the old five-column key,
// the same model run by two agents on one day would violate it.
func TestReplaceAIStatsDailyKey_AllowsTwoAgentsForOneModel(t *testing.T) {
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "wakapi_test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&aiStatsDailyBeforeAgent{}))

	day := models.CustomTime(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, db.Create(&aiStatsDailyBeforeAgent{UserID: "alice", Date: day, Project: "wakapi", Model: "opus", ModelVersion: "5.5"}).Error)

	require.NoError(t, replaceAIStatsDailyKey(db))
	require.NoError(t, db.AutoMigrate(&models.AIStatsDaily{}))

	assert.False(t, db.Migrator().HasIndex(&models.AIStatsDaily{}, "idx_ai_stats_daily_key"))
	assert.True(t, db.Migrator().HasIndex(&models.AIStatsDaily{}, "idx_ai_stats_daily_agent_key"))

	second := &models.AIStatsDaily{UserID: "alice", Date: day, Project: "wakapi", Model: "opus", ModelVersion: "5.5", Agent: "codex-cli"}
	assert.NoError(t, db.Create(second).Error)

	var count int64
	db.Model(&models.AIStatsDaily{}).Count(&count)
	assert.Equal(t, int64(2), count, "the existing row is kept")
}

// A fresh install has no table yet; the migration must not fail there.
func TestReplaceAIStatsDailyKey_NoTableIsFine(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "wakapi_test.db")), &gorm.Config{})
	require.NoError(t, err)
	assert.NoError(t, replaceAIStatsDailyKey(db))
}
