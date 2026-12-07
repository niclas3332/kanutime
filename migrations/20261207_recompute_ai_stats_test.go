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

func recomputeTestDb(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Empty()
	cfg.Db.Dialect = config.SQLDialectSqlite
	config.Set(cfg)

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "wakapi_test.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Heartbeat{}, &models.KeyStringValue{}, &models.AIStatsDaily{}, &models.AISessionDaily{}, &models.LanguageMapping{}))
	require.NoError(t, db.Create(&models.User{ID: "alice", Location: "UTC"}).Error)
	// The first-heartbeat lookup reads a view that a migration creates.
	runRegisteredMigration(t, db, cfg, "20250907-add_user_heartbeats_range_view")
	return db
}

func runRegisteredMigration(t *testing.T, db *gorm.DB, cfg *config.Config, name string) {
	t.Helper()
	for _, m := range append(append(migrationFuncs{}, preMigrations...), postMigrations...) {
		if m.name == name {
			require.NoError(t, m.f(db, cfg))
			return
		}
	}
	t.Fatalf("migration %s is not registered", name)
}

// Rows the old aggregation wrote name the agent as the model ("claude"). One recompute
// replaces them with the model from the heartbeat and keeps the agent apart. The raw
// heartbeats are read, never written.
func TestRecomputeAIStats_ReplacesRowsBuiltWithTheOldResolution(t *testing.T) {
	db := recomputeTestDb(t)
	setHasRun("20260819-backfill_ai_stats", db)

	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	heartbeat := &models.Heartbeat{
		UserID: "alice", Entity: "/tmp/main.go", Type: "file", Category: models.AICategory, Project: "wakapi",
		Editor: "Claude", AIModel: "Opus", AIInputTokens: 42,
		UserAgent: "wakatime/v2.28.4 (darwin) go1.27.3 opus/5-5 claude-code/2.1.337",
		Time:      models.CustomTime(day.Add(10 * time.Hour)), CreatedAt: models.CustomTime(day),
	}
	require.NoError(t, db.Create(heartbeat.Hashed()).Error)
	stale := &models.AIStatsDaily{UserID: "alice", Date: models.CustomTime(day), Project: "wakapi", Model: "claude", AIInputTokens: 42}
	require.NoError(t, db.Create(stale).Error)

	require.NoError(t, recomputeAIStats(db))

	var rows []models.AIStatsDaily
	require.NoError(t, db.Where("user_id = ?", "alice").Find(&rows).Error)
	require.Len(t, rows, 1)
	assert.Equal(t, "opus", rows[0].Model)
	assert.Equal(t, "5.5", rows[0].ModelVersion)
	assert.Equal(t, "claude", rows[0].Agent)
	assert.Equal(t, int64(42), rows[0].AIInputTokens)

	var stored models.Heartbeat
	require.NoError(t, db.First(&stored).Error)
	assert.Equal(t, "Claude", stored.Editor, "heartbeats stay untouched")

	assert.True(t, hasRun("20261207-recompute_ai_stats", db))
}

// A user whose recompute failed (lost connection, deadlock with the nightly job) would
// keep the old rows for good, because the nightly job only continues from the last
// stored day. So the migration stays pending and the next start tries again; the
// failure itself is never fatal.
func TestRecomputeAIStats_StaysPendingWhenAUserFailed(t *testing.T) {
	db := recomputeTestDb(t)
	setHasRun("20260819-backfill_ai_stats", db)
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	heartbeat := &models.Heartbeat{
		UserID: "alice", Entity: "/tmp/main.go", Type: "file", Category: models.AICategory, Project: "wakapi",
		Editor: "Claude", AIModel: "Opus", AIInputTokens: 42,
		Time: models.CustomTime(day.Add(10 * time.Hour)), CreatedAt: models.CustomTime(day),
	}
	require.NoError(t, db.Create(heartbeat.Hashed()).Error)
	require.NoError(t, db.Migrator().DropTable(&models.AIStatsDaily{}), "makes every write fail")

	require.NoError(t, recomputeAIStats(db))

	assert.False(t, hasRun("20261207-recompute_ai_stats", db))
}

// On an instance where the first backfill has not run yet, that backfill builds the
// tables with the current code anyway. Running both would read the history twice.
func TestRecomputeAIStats_SkipsWhenTheFirstBackfillIsStillPending(t *testing.T) {
	db := recomputeTestDb(t)
	stale := &models.AIStatsDaily{UserID: "alice", Date: models.CustomTime(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)), Project: "wakapi", Model: "claude"}
	require.NoError(t, db.Create(stale).Error)

	require.NoError(t, recomputeAIStats(db))

	var count int64
	db.Model(&models.AIStatsDaily{}).Count(&count)
	assert.Equal(t, int64(1), count, "nothing recomputed")
	assert.True(t, hasRun("20261207-recompute_ai_stats", db))
}
