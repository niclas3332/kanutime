package mocks

import (
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/models"
)

type GoalServiceMock struct {
	mock.Mock
}

func (m *GoalServiceMock) GetByUser(userId string) ([]*models.Goal, error) {
	args := m.Called(userId)
	return args.Get(0).([]*models.Goal), args.Error(1)
}

func (m *GoalServiceMock) GetById(id uint) (*models.Goal, error) {
	args := m.Called(id)
	goal, _ := args.Get(0).(*models.Goal)
	return goal, args.Error(1)
}

func (m *GoalServiceMock) Create(goal *models.Goal) (*models.Goal, error) {
	args := m.Called(goal)
	return args.Get(0).(*models.Goal), args.Error(1)
}

func (m *GoalServiceMock) Update(goal *models.Goal) (*models.Goal, error) {
	args := m.Called(goal)
	return args.Get(0).(*models.Goal), args.Error(1)
}

func (m *GoalServiceMock) Delete(goal *models.Goal) error {
	return m.Called(goal).Error(0)
}
