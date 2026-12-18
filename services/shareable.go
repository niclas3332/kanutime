package services

import (
	"errors"
	"time"

	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/repositories"
)

// shareableUsedResolution is how often "last used" is written at most. A card in a
// popular readme is fetched constantly; one write per window is enough to tell the
// user whether a url is still in use.
const shareableUsedResolution = 10 * time.Minute

type ShareableService struct {
	repository repositories.IShareableRepository
}

func NewShareableService(repository repositories.IShareableRepository) *ShareableService {
	return &ShareableService{repository: repository}
}

func (srv *ShareableService) GetByUser(userId string) ([]*models.Shareable, error) {
	return srv.repository.GetByUser(userId)
}

func (srv *ShareableService) GetById(id uint) (*models.Shareable, error) {
	return srv.repository.GetById(id)
}

// GetByToken finds the shareable a public url points at. Malformed tokens are rejected
// before they reach the database.
func (srv *ShareableService) GetByToken(token string) (*models.Shareable, error) {
	if !models.IsShareableTokenFormat(token) {
		return nil, errors.New("invalid token")
	}
	return srv.repository.GetByTokenHash(models.HashShareableToken(token))
}

// Create stores a new shareable and returns its token. The token is not stored and
// cannot be shown again.
func (srv *ShareableService) Create(shareable *models.Shareable) (*models.Shareable, string, error) {
	token, err := models.NewShareableToken()
	if err != nil {
		return nil, "", err
	}
	shareable.TokenHash = models.HashShareableToken(token)
	created, err := srv.repository.Insert(shareable)
	if err != nil {
		return nil, "", err
	}
	return created, token, nil
}

func (srv *ShareableService) Update(shareable *models.Shareable) (*models.Shareable, error) {
	return srv.repository.Update(shareable)
}

// RegenerateToken replaces the token; the old url stops working at once.
func (srv *ShareableService) RegenerateToken(shareable *models.Shareable) (*models.Shareable, string, error) {
	token, err := models.NewShareableToken()
	if err != nil {
		return nil, "", err
	}
	shareable.TokenHash = models.HashShareableToken(token)
	updated, err := srv.repository.Update(shareable)
	if err != nil {
		return nil, "", err
	}
	return updated, token, nil
}

// MarkUsed records a public hit, at most once per shareableUsedResolution.
func (srv *ShareableService) MarkUsed(shareable *models.Shareable, at time.Time) error {
	if shareable.LastUsedAt != nil && at.Sub(shareable.LastUsedAt.T()) < shareableUsedResolution {
		return nil
	}
	if err := srv.repository.UpdateLastUsed(shareable.ID, at); err != nil {
		return err
	}
	used := models.CustomTime(at)
	shareable.LastUsedAt = &used
	return nil
}

func (srv *ShareableService) Delete(shareable *models.Shareable) error {
	return srv.repository.Delete(shareable.ID)
}
