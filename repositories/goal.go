package repositories

import (
	"errors"

	"gorm.io/gorm"

	"github.com/muety/wakapi/models"
)

type GoalRepository struct {
	BaseRepository
}

func NewGoalRepository(db *gorm.DB) *GoalRepository {
	return &GoalRepository{BaseRepository: NewBaseRepository(db)}
}

func (r *GoalRepository) GetByUser(userId string) ([]*models.Goal, error) {
	var goals []*models.Goal
	if userId == "" {
		return goals, nil
	}
	if err := r.db.Where(&models.Goal{UserID: userId}).Order("id asc").Find(&goals).Error; err != nil {
		return nil, err
	}
	return goals, nil
}

func (r *GoalRepository) GetById(id uint) (*models.Goal, error) {
	goal := &models.Goal{}
	if err := r.db.Where(&models.Goal{ID: id}).First(goal).Error; err != nil {
		return nil, err
	}
	return goal, nil
}

func (r *GoalRepository) Insert(goal *models.Goal) (*models.Goal, error) {
	if !goal.IsValid() {
		return nil, errors.New("invalid goal")
	}
	if err := r.db.Create(goal).Error; err != nil {
		return nil, err
	}
	return goal, nil
}

func (r *GoalRepository) Update(goal *models.Goal) (*models.Goal, error) {
	if !goal.IsValid() {
		return nil, errors.New("invalid goal")
	}
	if err := r.db.Model(goal).Select("title", "period", "target_seconds", "direction", "scope_type", "scope_value", "weekdays").Updates(goal).Error; err != nil {
		return nil, err
	}
	return goal, nil
}

func (r *GoalRepository) Delete(id uint) error {
	return r.db.Where("id = ?", id).Delete(&models.Goal{}).Error
}
