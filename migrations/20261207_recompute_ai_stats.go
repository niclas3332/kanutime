package migrations

import (
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/repositories"
	"github.com/muety/wakapi/services"
)

// Recomputes ai_stats_daily and ai_sessions_daily once with the corrected model
// resolution (2026-12-07): before, the editor column was taken as the model, which since
// upstream's 20260820 migration holds the agent ("claude") instead. Only the two derived
// tables are written; heartbeats are read, never changed.
//
// No delete beforehand: AggregateRange walks every day from the user's first heartbeat
// and ReplaceDay swaps each day in one transaction, so stale rows go and the overview
// never shows an empty table while this runs.

const recomputeAIStatsName = "20261207-recompute_ai_stats"

func recomputeAIStats(db *gorm.DB) error {
	if hasRun(recomputeAIStatsName, db) {
		return nil
	}

	// The first backfill builds the tables with the current code anyway; running both
	// would read the whole history twice.
	if !hasRun("20260819-backfill_ai_stats", db) {
		setHasRun(recomputeAIStatsName, db)
		return nil
	}

	userRepo := repositories.NewUserRepository(db)
	heartbeatRepo := repositories.NewHeartbeatRepository(db)
	languageMappingRepo := repositories.NewLanguageMappingRepository(db)
	aiStatsRepo := repositories.NewAIStatsRepository(db)
	keyValueRepo := repositories.NewKeyValueRepository(db)

	keyValueService := services.NewKeyValueService(keyValueRepo)
	languageMappingService := services.NewLanguageMappingService(languageMappingRepo)
	heartbeatService := services.NewHeartbeatService(heartbeatRepo, languageMappingService)
	aiStatsService := services.NewAIStatsService(aiStatsRepo, heartbeatService, keyValueService)

	users, err := userRepo.GetAll()
	if err != nil {
		return err
	}

	started := time.Now()
	slog.Info("recomputing ai statistics, this runs in the background and may take a while", "num_users", len(users))

	failed := 0
	for _, user := range users {
		if err := backfillUser(aiStatsService, heartbeatService, user); err != nil {
			// One user's history must not stop the rest.
			failed++
			config.Log().Error("failed to recompute ai statistics for user", "userID", user.ID, "error", err)
		}
	}

	slog.Info("finished recomputing ai statistics", "time_elapsed", time.Since(started), "failed_users", failed)
	// The nightly job only continues from the last stored day, so a failed user would
	// keep the old rows for good. Staying pending makes the next start try again;
	// recomputing a user twice is harmless because ReplaceDay replaces each day.
	if failed == 0 {
		setHasRun(recomputeAIStatsName, db)
	}
	return nil
}

func init() {
	registerPostMigration(migrationFunc{
		name:       recomputeAIStatsName,
		background: true,
		f: func(db *gorm.DB, cfg *config.Config) error {
			return recomputeAIStats(db)
		},
	})
}
