package migrations

import (
	"log/slog"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"gorm.io/gorm"
)

// The unique key of ai_stats_daily gained the agent column. AutoMigrate creates the new
// idx_ai_stats_daily_agent_key from the model, but never removes or changes an existing
// index, so the old five-column key has to be dropped here. Left in place, it would
// reject the same model run by two agents on one day.

const oldAIStatsDailyKey = "idx_ai_stats_daily_key"

func replaceAIStatsDailyKey(db *gorm.DB) error {
	if !db.Migrator().HasTable(&models.AIStatsDaily{}) {
		return nil
	}
	if !db.Migrator().HasIndex(&models.AIStatsDaily{}, oldAIStatsDailyKey) {
		return nil
	}
	slog.Info("dropping index as part of migration", "index", oldAIStatsDailyKey, "migration", "20261207-replace_ai_stats_daily_key")
	return db.Migrator().DropIndex(&models.AIStatsDaily{}, oldAIStatsDailyKey)
}

func init() {
	registerPreMigration(migrationFunc{
		name: "20261207-replace_ai_stats_daily_key",
		f: func(db *gorm.DB, cfg *config.Config) error {
			return replaceAIStatsDailyKey(db)
		},
	})
}
