package mocks

import (
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/models"
)

type AIStatsServiceMock struct {
	mock.Mock
}

func (m *AIStatsServiceMock) Prices() models.AIPriceTable {
	return m.Called().Get(0).(models.AIPriceTable)
}

func (m *AIStatsServiceMock) SetPrices(prices models.AIPriceTable) error {
	return m.Called(prices).Error(0)
}

func (m *AIStatsServiceMock) ResetPrices() error {
	return m.Called().Error(0)
}

func (m *AIStatsServiceMock) HasStoredPrices() bool {
	return m.Called().Bool(0)
}

func (m *AIStatsServiceMock) AggregateDay(user *models.User, day time.Time) error {
	return m.Called(user, day).Error(0)
}

func (m *AIStatsServiceMock) AggregateRange(user *models.User, from, to time.Time) error {
	return m.Called(user, from, to).Error(0)
}

func (m *AIStatsServiceMock) AggregateSince(user *models.User) error {
	return m.Called(user).Error(0)
}

func (m *AIStatsServiceMock) Retrieve(user *models.User, from, to time.Time) ([]*models.AIStatsDaily, []*models.AISessionDaily, error) {
	args := m.Called(user, from, to)
	stats, _ := args.Get(0).([]*models.AIStatsDaily)
	sessions, _ := args.Get(1).([]*models.AISessionDaily)
	return stats, sessions, args.Error(2)
}

func (m *AIStatsServiceMock) EarliestCachedTokenDay(user *models.User) (time.Time, error) {
	args := m.Called(user)
	return args.Get(0).(time.Time), args.Error(1)
}

func (m *AIStatsServiceMock) DeleteByUser(userId string) error {
	return m.Called(userId).Error(0)
}
