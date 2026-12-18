package ui

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"golang.org/x/oauth2"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/i18n"
	v1 "github.com/muety/wakapi/models/compat/wakatime/v1"
	routeutils "github.com/muety/wakapi/routes/utils"
)

// The WakaTime OAuth 2 connection (muety/wakapi#94), ported from upstream's settings page
// (routes/settings.go, removed in this fork). Upstream rules kept as they are:
//   - only one connection at a time: OAuth (official WakaTime) or an API key (another
//     wakapi instance),
//   - disconnect revokes the token at WakaTime first; only a rejected token (400, 401,
//     403) or a successful revocation clears it locally,
//   - a check that WakaTime rejects (401, 403) clears the token, so the user reconnects.
//
// What differs: the app calls these routes with fetch, so "connect" answers with the
// authorize url instead of redirecting, and the callback reports its result to the app
// in the query string, because the app cannot read the session's flash messages.

// wakatimeOAuthCallbackPath is the path upstream registers, so an OAuth app that was set
// up for wakapi works unchanged.
const wakatimeOAuthCallbackPath = "/settings/oauth/wakatime/callback"

// Results of the callback, read by the app's integrations tab.
const (
	wakatimeOAuthConnected      = "connected"
	wakatimeOAuthNotConfigured  = "not_configured"
	wakatimeOAuthDenied         = "denied"
	wakatimeOAuthInvalidState   = "invalid_state"
	wakatimeOAuthConflict       = "conflict"
	wakatimeOAuthNoCode         = "no_code"
	wakatimeOAuthExchangeFailed = "exchange_failed"
	wakatimeOAuthError          = "error"
)

// wakatimeOAuthConfig is nil when the server has no WakaTime OAuth app configured.
func (h *SettingsHandler) wakatimeOAuthConfig() *oauth2.Config {
	if h.config.App.WakatimeClientId == "" || h.config.App.WakatimeClientSecret == "" {
		return nil
	}

	return &oauth2.Config{
		ClientID:     h.config.App.WakatimeClientId,
		ClientSecret: h.config.App.WakatimeClientSecret,
		Scopes:       conf.WakatimeOAuthScopes,
		Endpoint: oauth2.Endpoint{
			AuthURL:   conf.WakatimeOAuthAuthUrl,
			TokenURL:  conf.WakatimeOAuthTokenUrl,
			AuthStyle: oauth2.AuthStyleInParams, // wakatime expects client credentials in the POST body, see https://wakatime.com/developers#authentication
		},
		RedirectURL: h.config.Server.GetPublicUrl() + h.config.Server.BasePath + wakatimeOAuthCallbackPath,
	}
}

// RegisterWakatimeOAuthCallback registers the page WakaTime sends the browser back to.
// It lives on the root router, below the app's /settings mount; auth is the same
// login check the app's pages use.
func (h *SettingsHandler) RegisterWakatimeOAuthCallback(router chi.Router, auth func(http.Handler) http.Handler) {
	router.With(auth).Get(wakatimeOAuthCallbackPath, h.WakatimeOAuthCallback)
}

type wakatimeOAuthConnectResponse struct {
	Url string `json:"url"`
}

func (h *SettingsHandler) ConnectWakatimeOAuth(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	oauthConfig := h.wakatimeOAuthConfig()
	if oauthConfig == nil {
		respondError(w, r, http.StatusForbidden, "WakaTime OAuth is not configured on this server")
		return
	}
	if user.WakatimeApiKey != "" {
		respondError(w, r, http.StatusConflict, "you are connected via API key - disconnect it first")
		return
	}

	state := routeutils.SetNewWakatimeOauthState(r, w)
	helpers.RespondJSON(w, r, http.StatusOK, &wakatimeOAuthConnectResponse{Url: oauthConfig.AuthCodeURL(state)})
}

func (h *SettingsHandler) WakatimeOAuthCallback(w http.ResponseWriter, r *http.Request) {
	done := func(result string) {
		target := h.config.Server.BasePath + "/settings?" + url.Values{"tab": {"integrations"}, "wakatime": {result}}.Encode()
		http.Redirect(w, r, target, http.StatusFound)
	}

	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	oauthConfig := h.wakatimeOAuthConfig()
	if oauthConfig == nil {
		done(wakatimeOAuthNotConfigured)
		return
	}

	// authorization failed on wakatime's end, e.g. the user denied access
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		conf.Log().Request(r).Warn("wakatime oauth callback returned error", "error", errParam)
		done(wakatimeOAuthDenied)
		return
	}

	savedState := routeutils.GetWakatimeOauthState(r)
	state := r.URL.Query().Get("state")
	if state == "" || savedState != state {
		conf.Log().Request(r).Error("suspicious operation, got invalid state in wakatime oauth callback", "saved_state", savedState, "state", state)
		done(wakatimeOAuthInvalidState)
		return
	}
	routeutils.ClearWakatimeOauthState(r, w)

	if user.WakatimeApiKey != "" {
		done(wakatimeOAuthConflict)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		done(wakatimeOAuthNoCode)
		return
	}

	// the refresh token is stored but never used, see models.User.WakatimeRefreshToken
	token, err := oauthConfig.Exchange(r.Context(), code)
	if err != nil {
		conf.Log().Request(r).Error("failed to exchange wakatime oauth authorization code for access token", "error", err)
		done(wakatimeOAuthExchangeFailed)
		return
	}

	if _, err := h.userSrvc.SetWakatimeOAuthCredentials(user, token.AccessToken, token.RefreshToken); err != nil {
		conf.Log().Request(r).Error("failed to save wakatime oauth credentials", "userID", user.ID, "error", err)
		done(wakatimeOAuthError)
		return
	}

	slog.Info("connected user to wakatime via oauth 2", "userID", user.ID)
	done(wakatimeOAuthConnected)
}

func (h *SettingsHandler) DisconnectWakatimeOAuth(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	if h.wakatimeOAuthConfig() == nil {
		respondError(w, r, http.StatusForbidden, "WakaTime OAuth is not configured on this server")
		return
	}
	if user.WakatimeAccessToken == "" {
		respondError(w, r, http.StatusBadRequest, "not connected to WakaTime via OAuth")
		return
	}

	// revoke at WakaTime's end before clearing locally, so a failed revocation can be
	// retried and does not leave an orphaned, still active token behind
	if err := h.revokeWakatimeToken(user.WakatimeAccessToken); err != nil {
		conf.Log().Request(r).Error("failed to revoke wakatime oauth token", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "could not revoke the WakaTime token - please try again later")
		return
	}

	if _, err := h.userSrvc.SetWakatimeOAuthCredentials(user, "", ""); err != nil {
		conf.Log().Request(r).Error("failed to clear wakatime oauth credentials", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, conf.ErrInternalServerError)
		return
	}

	slog.Info("disconnected user from wakatime via oauth 2", "userID", user.ID)
	respondMessage(w, r, http.StatusOK, "Disconnected from WakaTime.")
}

func (h *SettingsHandler) CheckWakatimeOAuth(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if user.WakatimeAccessToken == "" {
		respondError(w, r, http.StatusBadRequest, "not connected to WakaTime via OAuth")
		return
	}

	request, err := http.NewRequest(http.MethodGet, conf.WakatimeApiUrl+conf.WakatimeApiUserUrl, nil)
	if err != nil {
		conf.Log().Request(r).Error("failed to create wakatime user request", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "the WakaTime connection check failed for an unknown reason")
		return
	}
	request.Header.Set("Authorization", fmt.Sprintf("Bearer %s", user.WakatimeAccessToken))

	res, err := h.httpClient.Do(request)
	if err != nil {
		conf.Log().Request(r).Error("failed to check wakatime connection", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "the WakaTime connection check failed for an unknown reason")
		return
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		// the token seems to be outdated, so clear it to let the user connect again
		if _, err := h.userSrvc.SetWakatimeOAuthCredentials(user, "", ""); err != nil {
			conf.Log().Request(r).Error("failed to clear wakatime oauth credentials", "userID", user.ID, "error", err)
			respondError(w, r, http.StatusInternalServerError, conf.ErrInternalServerError)
			return
		}
		slog.Info("cleared outdated wakatime oauth credentials", "userID", user.ID)
		respondError(w, r, res.StatusCode, "WakaTime rejected the connection, perhaps the token was outdated. Please connect again.")
		return
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		conf.Log().Request(r).Error("wakatime connection check failed with unexpected status", "userID", user.ID, "status", res.StatusCode)
		respondError(w, r, res.StatusCode, "the WakaTime connection check failed for an unknown reason")
		return
	}

	// https://wakatime.com/developers#users
	var wakatimeUser v1.UserViewModel
	if err := json.NewDecoder(res.Body).Decode(&wakatimeUser); err != nil {
		conf.Log().Request(r).Error("failed to parse wakatime user response", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "the WakaTime connection check failed for an unknown reason")
		return
	}

	account := ""
	if wakatimeUser.Data != nil {
		account = wakatimeUser.Data.Email
	}
	if account == "" {
		account = user.ID // same fallback as upstream
	}
	helpers.RespondJSON(w, r, http.StatusOK, &messageResponse{
		Message: i18n.T(i18n.FromRequest(r), "The connection works. Signed in to WakaTime as {account}.", "account", account),
	})
}

func (h *SettingsHandler) revokeWakatimeToken(token string) error {
	form := url.Values{
		"client_id":     {h.config.App.WakatimeClientId},
		"client_secret": {h.config.App.WakatimeClientSecret},
		"token":         {token}, // revoking either the access or the refresh token invalidates both
	}

	request, err := http.NewRequest(http.MethodPost, conf.WakatimeOAuthRevokeUrl, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := h.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	// wakatime answers 200 even for an already revoked or expired token
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	// a rejected token is dead on their end; keeping it would leave the user stuck with it
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		conf.Log().Warn("wakatime rejected token revocation, considering token revoked", "status", res.StatusCode)
		return nil
	}
	// any other status is treated as temporary, so the user can retry
	return fmt.Errorf("wakatime token revocation failed with status %d", res.StatusCode)
}
