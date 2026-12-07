package services

import (
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/repositories"
)

type GoalService struct {
	repository repositories.IGoalRepository
}

func NewGoalService(repository repositories.IGoalRepository) *GoalService {
	return &GoalService{repository: repository}
}

func (srv *GoalService) GetByUser(userId string) ([]*models.Goal, error) {
	return srv.repository.GetByUser(userId)
}

func (srv *GoalService) GetById(id uint) (*models.Goal, error) {
	return srv.repository.GetById(id)
}

func (srv *GoalService) Create(goal *models.Goal) (*models.Goal, error) {
	return srv.repository.Insert(goal)
}

func (srv *GoalService) Update(goal *models.Goal) (*models.Goal, error) {
	return srv.repository.Update(goal)
}

func (srv *GoalService) Delete(goal *models.Goal) error {
	return srv.repository.Delete(goal.ID)
}
