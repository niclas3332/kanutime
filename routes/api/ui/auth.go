package ui

import (
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/services"
)

// NewAuthMiddleware authenticates requests to the ui api. It accepts what the web pages
// accept (session cookie, oidc, trusted header) and not the api key: the key lives in
// plain text in every editor config, and this api can change the password or delete the
// account.
func NewAuthMiddleware(userService services.IUserService) *middlewares.AuthenticateMiddleware {
	return middlewares.NewWebAuthenticateMiddleware(userService)
}
