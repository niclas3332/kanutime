package ui

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
)

const (
	// shareRateLimit is per client ip. A readme card is fetched through GitHub's image
	// proxy, which caches, so real use stays far below this.
	shareRateLimit       = 120
	shareRateLimitWindow = time.Minute

	// shareCSP allows inline styles and nothing else: no scripts, no requests. The
	// svg and html outputs are self-contained.
	shareCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data:"
)

// PublicShareablesHandler serves /s/{token}, /s/{token}.svg and /s/{token}.json to
// anyone who has the url. It has no session and no other way in: the token alone picks
// the shareable, and the shareable alone decides what is shown.
type PublicShareablesHandler struct {
	shareableSrvc services.IShareableService
	userSrvc      services.IUserService
	renderer      *ShareRenderer
}

func NewPublicShareablesHandler(shareableService services.IShareableService, userService services.IUserService, renderer *ShareRenderer) *PublicShareablesHandler {
	return &PublicShareablesHandler{shareableSrvc: shareableService, userSrvc: userService, renderer: renderer}
}

func (h *PublicShareablesHandler) RegisterRoutes(router chi.Router) {
	router.
		With(httprate.LimitBy(shareRateLimit, shareRateLimitWindow, func(r *http.Request) (string, error) {
			return httprate.CanonicalizeIP(middleware.GetClientIP(r.Context())), nil
		})).
		Get("/s/{tokenWithExt}", h.Get)
}

func (h *PublicShareablesHandler) Get(w http.ResponseWriter, r *http.Request) {
	// chi cannot split a parameter at a dot in a route that has one itself, see
	// routes/api/activity.go.
	token, format := splitShareToken(chi.URLParam(r, "tokenWithExt"))

	shareable, err := h.shareableSrvc.GetByToken(token)
	if err != nil || shareable == nil || !shareable.Enabled || models.ShareableFormatOf(shareable.Kind) != format {
		shareNotFound(w)
		return
	}
	user, err := h.userSrvc.GetUserById(shareable.UserID)
	if err != nil || user == nil {
		shareNotFound(w)
		return
	}

	cfg := shareable.GetConfig()
	theme := cfg.Theme
	if t := r.URL.Query().Get("theme"); t == models.ShareableThemeDark || t == models.ShareableThemeLight {
		theme = t
	}
	out, err := h.renderer.render(user, shareable.Kind, cfg, theme)
	if err != nil {
		conf.Log().Request(r).Error("failed to render shareable", "shareableID", shareable.ID, "error", err)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if err := h.shareableSrvc.MarkUsed(shareable, time.Now()); err != nil {
		conf.Log().Request(r).Warn("failed to record shareable use", "shareableID", shareable.ID, "error", err)
	}

	setShareHeaders(w, out, format)
	w.WriteHeader(http.StatusOK)
	w.Write(out.Body)
}

// splitShareToken separates "abc.svg" into the token and the format the suffix asks for.
func splitShareToken(tokenWithExt string) (string, string) {
	switch {
	case strings.HasSuffix(tokenWithExt, ".svg"):
		return strings.TrimSuffix(tokenWithExt, ".svg"), models.ShareableFormatSVG
	case strings.HasSuffix(tokenWithExt, ".json"):
		return strings.TrimSuffix(tokenWithExt, ".json"), models.ShareableFormatJSON
	}
	return tokenWithExt, models.ShareableFormatHTML
}

// shareNotFound is the one answer for every miss: unknown, malformed, disabled,
// regenerated or deleted token, wrong suffix. Nothing tells them apart.
func shareNotFound(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte("not found"))
}

func setShareHeaders(w http.ResponseWriter, out *shareOutput, format string) {
	h := w.Header()
	h.Set("Content-Type", out.ContentType)
	// Matches the server-side cache. Short enough that a regenerated or disabled url
	// disappears from image proxies soon.
	h.Set("Cache-Control", "public, max-age=900")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Referrer-Policy", "no-referrer")
	if format == models.ShareableFormatHTML {
		h.Set("Content-Security-Policy", shareCSP+"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	} else {
		h.Set("Content-Security-Policy", shareCSP)
	}
	if format == models.ShareableFormatJSON {
		// Public by design and without credentials, so any site may read it.
		h.Set("Access-Control-Allow-Origin", "*")
	}
}
