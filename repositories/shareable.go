package repositories

import (
	"time"

	"gorm.io/gorm"

	"github.com/muety/wakapi/models"
)

type ShareableRepository struct {
	BaseRepository
}

func NewShareableRepository(db *gorm.DB) *ShareableRepository {
	return &ShareableRepository{BaseRepository: NewBaseRepository(db)}
}

func (r *ShareableRepository) GetByUser(userId string) ([]*models.Shareable, error) {
	var shareables []*models.Shareable
	if userId == "" {
		return shareables, nil
	}
	if err := r.db.Where(&models.Shareable{UserID: userId}).Order("id asc").Find(&shareables).Error; err != nil {
		return nil, err
	}
	return shareables, nil
}

func (r *ShareableRepository) GetById(id uint) (*models.Shareable, error) {
	shareable := &models.Shareable{}
	if err := r.db.Where(&models.Shareable{ID: id}).First(shareable).Error; err != nil {
		return nil, err
	}
	return shareable, nil
}

func (r *ShareableRepository) GetByTokenHash(hash string) (*models.Shareable, error) {
	shareable := &models.Shareable{}
	if err := r.db.Where("token_hash = ?", hash).First(shareable).Error; err != nil {
		return nil, err
	}
	return shareable, nil
}

func (r *ShareableRepository) Insert(shareable *models.Shareable) (*models.Shareable, error) {
	if err := r.db.Create(shareable).Error; err != nil {
		return nil, err
	}
	return shareable, nil
}

// Update writes what the user can change, the token hash included: regenerating a
// token is an update of that one column.
func (r *ShareableRepository) Update(shareable *models.Shareable) (*models.Shareable, error) {
	if err := r.db.Model(shareable).Select("enabled", "config", "token_hash").Updates(shareable).Error; err != nil {
		return nil, err
	}
	return shareable, nil
}

func (r *ShareableRepository) UpdateLastUsed(id uint, at time.Time) error {
	return r.db.Model(&models.Shareable{}).Where("id = ?", id).Update("last_used_at", models.CustomTime(at)).Error
}

func (r *ShareableRepository) Delete(id uint) error {
	return r.db.Where("id = ?", id).Delete(&models.Shareable{}).Error
}
