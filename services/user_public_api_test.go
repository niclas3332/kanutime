package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// A new account starts with the "Public API" switch off: nothing about it is public
// until the user opens it.
func TestUserService_CreateOrGet_NewUserHasPublicApiOff(t *testing.T) {
	config.Set(config.Empty())
	repo := new(mocks.UserRepositoryMock)
	repo.On("InsertOrGet", mock.MatchedBy(func(u *models.User) bool { return u.ID == "newbie" })).
		Return(&models.User{ID: "newbie"}, true, nil)

	sut := NewUserService(new(mocks.KeyValueServiceMock), new(mocks.MailServiceMock), new(mocks.MockApiKeyService), repo)
	_, created, err := sut.CreateOrGet(&models.Signup{Username: "newbie", Password: "secret123"}, false)

	assert.NoError(t, err)
	assert.True(t, created)
	inserted := repo.Calls[0].Arguments.Get(0).(*models.User)
	assert.True(t, inserted.PublicApiDisabled)
	assert.False(t, inserted.PublicApiEnabled())
}
