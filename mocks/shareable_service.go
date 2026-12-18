package mocks

import (
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/models"
)

type ShareableServiceMock struct {
	mock.Mock
}

func (m *ShareableServiceMock) GetByUser(userId string) ([]*models.Shareable, error) {
	args := m.Called(userId)
	return args.Get(0).([]*models.Shareable), args.Error(1)
}

func (m *ShareableServiceMock) GetById(id uint) (*models.Shareable, error) {
	args := m.Called(id)
	shareable, _ := args.Get(0).(*models.Shareable)
	return shareable, args.Error(1)
}

func (m *ShareableServiceMock) GetByToken(token string) (*models.Shareable, error) {
	args := m.Called(token)
	shareable, _ := args.Get(0).(*models.Shareable)
	return shareable, args.Error(1)
}

func (m *ShareableServiceMock) Create(shareable *models.Shareable) (*models.Shareable, string, error) {
	args := m.Called(shareable)
	created, _ := args.Get(0).(*models.Shareable)
	return created, args.String(1), args.Error(2)
}

func (m *ShareableServiceMock) Update(shareable *models.Shareable) (*models.Shareable, error) {
	args := m.Called(shareable)
	updated, _ := args.Get(0).(*models.Shareable)
	return updated, args.Error(1)
}

func (m *ShareableServiceMock) RegenerateToken(shareable *models.Shareable) (*models.Shareable, string, error) {
	args := m.Called(shareable)
	updated, _ := args.Get(0).(*models.Shareable)
	return updated, args.String(1), args.Error(2)
}

func (m *ShareableServiceMock) MarkUsed(shareable *models.Shareable, at time.Time) error {
	return m.Called(shareable, at).Error(0)
}

func (m *ShareableServiceMock) Delete(shareable *models.Shareable) error {
	return m.Called(shareable).Error(0)
}
