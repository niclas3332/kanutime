package view

import (
	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/i18n"
	"github.com/muety/wakapi/models"
)

type BasicViewModel interface {
	SetError(string)
	SetSuccess(string)
}

type Messages struct {
	Success string
	Error   string
	Warning string
}

type SharedViewModel struct {
	Messages
	LeaderboardEnabled bool
	InvitesEnabled     bool
	// Lang is the language the page is rendered in, see i18n.FromRequest.
	Lang i18n.Lang
}

type SharedLoggedInViewModel struct {
	SharedViewModel
	User *models.User
}

func NewSharedViewModel(c *conf.Config, messages *Messages) SharedViewModel {
	vm := SharedViewModel{
		LeaderboardEnabled: c.App.LeaderboardEnabled,
		InvitesEnabled:     c.Security.InviteCodes,
	}
	if messages != nil {
		vm.Messages = *messages
	}
	return vm
}

// WithLang sets the page language. It returns the model so a constructor call can stay
// one expression.
func (m SharedViewModel) WithLang(lang i18n.Lang) SharedViewModel {
	m.Lang = lang
	return m
}

func (m *Messages) SetError(message string) {
	m.Error = message
}

func (m *Messages) SetSuccess(message string) {
	m.Success = message
}

func (m *Messages) SetWarning(message string) {
	m.Warning = message
}

func (m SharedLoggedInViewModel) ApiKey() string {
	if m.User != nil {
		return m.User.ApiKey
	}
	return ""
}
