package ui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
)

// maxShareablesPerUser keeps one account from filling the table.
const maxShareablesPerUser = 50

// ShareablesHandler is the owner's side of shareables: list, create, change, regenerate
// and delete them, preview them, and the "Public API" switch.
type ShareablesHandler struct {
	shareableSrvc services.IShareableService
	userSrvc      services.IUserService
	renderer      *ShareRenderer
}

func NewShareablesHandler(shareableService services.IShareableService, userService services.IUserService, renderer *ShareRenderer) *ShareablesHandler {
	return &ShareablesHandler{shareableSrvc: shareableService, userSrvc: userService, renderer: renderer}
}

func (h *ShareablesHandler) RegisterRoutes(router chi.Router) {
	router.Get("/shareables", h.List)
	router.Post("/shareables", h.Create)
	router.Get("/shareables/preview", h.Preview)
	router.Put("/shareables/public-api", h.UpdatePublicApi)
	router.Put("/shareables/{id}", h.Update)
	router.Post("/shareables/{id}/token", h.Regenerate)
	router.Delete("/shareables/{id}", h.Delete)
}

type shareableDTO struct {
	ID         uint                   `json:"id"`
	Kind       string                 `json:"kind"`
	Format     string                 `json:"format"`
	Enabled    bool                   `json:"enabled"`
	Config     models.ShareableConfig `json:"config"`
	CreatedAt  time.Time              `json:"created_at"`
	LastUsedAt *time.Time             `json:"last_used_at"`
}

func newShareableDTO(s *models.Shareable) shareableDTO {
	dto := shareableDTO{
		ID:        s.ID,
		Kind:      s.Kind,
		Format:    models.ShareableFormatOf(s.Kind),
		Enabled:   s.Enabled,
		Config:    s.GetConfig(),
		CreatedAt: s.CreatedAt.T(),
	}
	if s.LastUsedAt != nil {
		used := s.LastUsedAt.T()
		dto.LastUsedAt = &used
	}
	return dto
}

type shareablesResponse struct {
	PublicApi bool           `json:"public_api"`
	Items     []shareableDTO `json:"items"`
}

// shareableTokenResponse is the only place a token is ever shown: right after creation
// and after regeneration. Path is the public url below the instance's public url.
type shareableTokenResponse struct {
	Item  shareableDTO `json:"item"`
	Token string       `json:"token"`
	Path  string       `json:"path"`
}

func newShareableTokenResponse(s *models.Shareable, token string) shareableTokenResponse {
	path := "/s/" + token
	if format := models.ShareableFormatOf(s.Kind); format != models.ShareableFormatHTML {
		path += "." + format
	}
	return shareableTokenResponse{Item: newShareableDTO(s), Token: token, Path: path}
}

type shareableCreateRequest struct {
	Kind    string                 `json:"kind"`
	Enabled *bool                  `json:"enabled"`
	Config  models.ShareableConfig `json:"config"`
}

type shareableUpdateRequest struct {
	Enabled bool                   `json:"enabled"`
	Config  models.ShareableConfig `json:"config"`
}

func (h *ShareablesHandler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	shareables, err := h.shareableSrvc.GetByUser(user.ID)
	if err != nil {
		conf.Log().Request(r).Error("failed to load shareables", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load shareables")
		return
	}
	response := &shareablesResponse{PublicApi: user.PublicApiEnabled(), Items: make([]shareableDTO, 0, len(shareables))}
	for _, s := range shareables {
		response.Items = append(response.Items, newShareableDTO(s))
	}
	helpers.RespondJSON(w, r, http.StatusOK, response)
}

func (h *ShareablesHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var payload shareableCreateRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	payload.Config.Normalize(payload.Kind)
	if err := payload.Config.Validate(payload.Kind); err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	existing, err := h.shareableSrvc.GetByUser(user.ID)
	if err != nil {
		conf.Log().Request(r).Error("failed to load shareables", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to create shareable")
		return
	}
	if len(existing) >= maxShareablesPerUser {
		respondError(w, r, http.StatusBadRequest, "too many shareables, delete one first")
		return
	}

	shareable := &models.Shareable{UserID: user.ID, Kind: payload.Kind, Enabled: payload.Enabled == nil || *payload.Enabled}
	if err := shareable.SetConfig(payload.Config); err != nil {
		respondError(w, r, http.StatusBadRequest, "invalid config")
		return
	}
	created, token, err := h.shareableSrvc.Create(shareable)
	if err != nil {
		conf.Log().Request(r).Error("failed to create shareable", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to create shareable")
		return
	}
	helpers.RespondJSON(w, r, http.StatusCreated, newShareableTokenResponse(created, token))
}

// ownShareable loads the shareable named in the url, answering 404 for one of another user.
func (h *ShareablesHandler) ownShareable(w http.ResponseWriter, r *http.Request, user *models.User) (*models.Shareable, bool) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, "invalid shareable id")
		return nil, false
	}
	shareable, err := h.shareableSrvc.GetById(uint(id))
	if err != nil || shareable == nil || shareable.UserID != user.ID {
		respondError(w, r, http.StatusNotFound, "shareable not found")
		return nil, false
	}
	return shareable, true
}

func (h *ShareablesHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	shareable, ok := h.ownShareable(w, r, user)
	if !ok {
		return
	}
	var payload shareableUpdateRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	payload.Config.Normalize(shareable.Kind)
	if err := payload.Config.Validate(shareable.Kind); err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	shareable.Enabled = payload.Enabled
	if err := shareable.SetConfig(payload.Config); err != nil {
		respondError(w, r, http.StatusBadRequest, "invalid config")
		return
	}
	updated, err := h.shareableSrvc.Update(shareable)
	if err != nil {
		conf.Log().Request(r).Error("failed to update shareable", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to update shareable")
		return
	}
	helpers.RespondJSON(w, r, http.StatusOK, newShareableDTO(updated))
}

func (h *ShareablesHandler) Regenerate(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	shareable, ok := h.ownShareable(w, r, user)
	if !ok {
		return
	}
	updated, token, err := h.shareableSrvc.RegenerateToken(shareable)
	if err != nil {
		conf.Log().Request(r).Error("failed to regenerate shareable token", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to regenerate the url")
		return
	}
	helpers.RespondJSON(w, r, http.StatusOK, newShareableTokenResponse(updated, token))
}

func (h *ShareablesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	shareable, ok := h.ownShareable(w, r, user)
	if !ok {
		return
	}
	if err := h.shareableSrvc.Delete(shareable); err != nil {
		conf.Log().Request(r).Error("failed to delete shareable", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to delete shareable")
		return
	}
	respondMessage(w, r, http.StatusOK, "Shareable deleted.")
}

type publicApiRequest struct {
	Enabled bool `json:"enabled"`
}

type publicApiResponse struct {
	PublicApi bool   `json:"public_api"`
	Message   string `json:"message"`
}

// UpdatePublicApi flips the "Public API" switch, which decides whether the
// username-based public endpoints answer anyone but the user.
func (h *ShareablesHandler) UpdatePublicApi(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var payload publicApiRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	user.PublicApiDisabled = !payload.Enabled
	if _, err := h.userSrvc.Update(user); err != nil {
		conf.Log().Request(r).Error("failed to update public api switch", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to save the public api setting")
		return
	}
	message := "Public API is off."
	if payload.Enabled {
		message = "Public API is on."
	}
	helpers.RespondJSON(w, r, http.StatusOK, &publicApiResponse{PublicApi: user.PublicApiEnabled(), Message: message})
}

// Preview renders a draft config exactly as the public url would, for the owner only.
func (h *ShareablesHandler) Preview(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	var cfg models.ShareableConfig
	if raw := r.URL.Query().Get("config"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			respondError(w, r, http.StatusBadRequest, "invalid config")
			return
		}
	}
	cfg.Normalize(kind)
	if err := cfg.Validate(kind); err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	theme := cfg.Theme
	if t := r.URL.Query().Get("theme"); t == models.ShareableThemeDark || t == models.ShareableThemeLight {
		theme = t
	}

	out, err := h.renderer.render(user, kind, cfg, theme)
	if err != nil {
		conf.Log().Request(r).Error("failed to render shareable preview", "userID", user.ID, "kind", kind, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to render the preview")
		return
	}
	setShareHeaders(w, out, models.ShareableFormatOf(kind))
	// The preview may sit in the app's own iframe; the public page may not.
	w.Header().Set("Content-Security-Policy", shareCSP+"; frame-ancestors 'self'")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	w.Write(out.Body)
}
