package utils

import (
	"errors"

	"github.com/muety/wakapi/models"
)

func CheckFilterPermissions(filters *models.Filters, user *models.User) error {
	if filters.Project.Exists() && !user.ShareProjects {
		return errors.New("user did not opt in to share entity-specific data")
	}
	if filters.Language.Exists() && !user.ShareLanguages {
		return errors.New("user did not opt in to share entity-specific data")
	}
	if filters.Editor.Exists() && !user.ShareEditors {
		return errors.New("user did not opt in to share entity-specific data")
	}
	if filters.OS.Exists() && !user.ShareOSs {
		return errors.New("user did not opt in to share entity-specific data")
	}
	if filters.Machine.Exists() && !user.ShareMachines {
		return errors.New("user did not opt in to share entity-specific data")
	}
	if filters.Label.Exists() && !user.ShareLabels {
		return errors.New("user did not opt in to share entity-specific data")
	}
	// branches are only shared in combination with a project filter, see GetBadgeParams
	if filters.Branch.Exists() && !user.ShareProjects {
		return errors.New("user did not opt in to share entity-specific data")
	}
	// Entities are file paths. They reveal more than project names (directory layout,
	// file names, often the user's home directory), and no share flag ever exposes them:
	// the public stats endpoint has no file list and the summaries endpoint is owner-only.
	// So third parties must never filter by them, whatever the user shares - otherwise the
	// filtered total would tell whether a guessed path exists and how long it was edited.
	if filters.Entity.Exists() {
		return errors.New("user did not opt in to share entity-specific data")
	}
	// there is no opt-in flag for categories, so third parties must never filter by them
	if filters.Category.Exists() {
		return errors.New("user did not opt in to share entity-specific data")
	}
	return nil
}
