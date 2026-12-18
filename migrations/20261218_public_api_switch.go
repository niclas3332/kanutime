package migrations

import (
	"gorm.io/gorm"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
)

const publicApiSwitchMigration = "20261218-public_api_switch"

// The "Public API" switch is off for new users. Existing users must not lose what they
// share today, so only those who share nothing at all get it switched off here; every
// other user keeps the column default, which means "on".
func init() {
	registerPostMigration(migrationFunc{
		name: publicApiSwitchMigration,
		f: func(db *gorm.DB, cfg *config.Config) error {
			return migratePublicApiSwitch(db)
		},
	})
}

func migratePublicApiSwitch(db *gorm.DB) error {
	if hasRun(publicApiSwitchMigration, db) {
		return nil
	}

	// Any sharing flag counts, even one that has no effect without a visible range:
	// keeping a user open is the safe side of "nothing breaks".
	err := db.Model(&models.User{}).
		Where("COALESCE(share_data_max_days, 0) = ?", 0).
		Where("COALESCE(share_editors, ?) = ?", false, false).
		Where("COALESCE(share_languages, ?) = ?", false, false).
		Where("COALESCE(share_projects, ?) = ?", false, false).
		Where("COALESCE(share_oss, ?) = ?", false, false).
		Where("COALESCE(share_machines, ?) = ?", false, false).
		Where("COALESCE(share_labels, ?) = ?", false, false).
		Where("COALESCE(share_activity_chart, ?) = ?", false, false).
		Update("public_api_disabled", true).Error
	if err != nil {
		return err
	}

	setHasRun(publicApiSwitchMigration, db)
	return nil
}
