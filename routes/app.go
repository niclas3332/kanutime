package routes

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/services"
)

const (
	// appShellPath is the location of the built SPA entry document inside the static fs.
	appShellPath = "assets/app/index.html"
	// appShellMarker is replaced with the server-injected head block. It must be the
	// first child of <head> in frontend/index.html.
	appShellMarker = "<!--wakapi:head-->"
	// appAssetBase is where the SPA's hashed chunks live, relative to the deployment base path.
	appAssetBase = "/assets/app/"
	// appMountPrefix is where the SPA lives. It becomes "" at the final cutover, when the
	// legacy handlers and templates are deleted and the app claims the real paths outright.
	appMountPrefix = "/app"
)

// legacyPagePaths are the urls the server-rendered UI used to answer.
//
// They now redirect into the app. The old handlers and templates are still in the
// repository and are simply not registered any more - re-enabling them is one line per
// handler in main.go - so this is a routing change, not a removal.
//
// Keeping the redirect here rather than editing every caller is deliberate: login,
// signup, the landing page, the password reset and every Stripe return build their
// target as basePath + "/summary" or "/settings" in a dozen places. Pointing those at
// the app individually would mean finding all of them and missing one; letting the old
// path redirect means none of them can be wrong.
var legacyPagePaths = []string{
	"/summary",
	"/projects",
	"/settings",
	"/leaderboard",
}

var errShellMarkerMissing = errors.New("spa shell is missing the " + appShellMarker + " marker")

// appRoutes are the paths owned by the single-page app. Each is registered for the
// exact path and for everything below it, so client-side routes survive a reload.
// Deliberately an explicit list: a catch-all would turn every typo into a 200.
var appRoutes = []string{
	"/summary",
	"/projects",
	"/settings",
	"/insights",
	"/wrapped",
	"/ai",
	"/goals",
	"/calendar",
	"/sessions",
	"/github",
	"/shareables",
}

// appShell is the pre-split entry document: everything before the marker and
// everything after it, so a request only has to write three byte slices.
type appShell struct {
	head []byte
	tail []byte
}

type AppHandler struct {
	config       *conf.Config
	userSrvc     services.IUserService
	brandingSrvc services.IBrandingService
	static       fs.FS

	mu    sync.RWMutex
	shell *appShell
}

func NewAppHandler(userService services.IUserService, brandingService services.IBrandingService, static fs.FS) *AppHandler {
	h := &AppHandler{
		config:       conf.Get(),
		userSrvc:     userService,
		brandingSrvc: brandingService,
		static:       static,
	}
	// A missing build must not stop the server from booting - ServeShell reports it.
	if err := h.loadShell(); err != nil {
		conf.Log().Warn("spa shell not available, run 'npm run build:app'", "error", err)
	}
	return h
}

func (h *AppHandler) RegisterRoutes(router chi.Router) {
	authenticated := chi.NewRouter()
	authenticated.Use(middlewares.NewAuthenticateMiddleware(h.userSrvc).
		WithRedirectTarget(defaultErrorRedirectTarget()).
		WithRedirectErrorMessage("unauthorized").Handler,
	)
	authenticated.Get("/*", h.ServeShell)

	// While staged, everything lives below appMountPrefix so it cannot collide with the
	// legacy MVC routes. chi panics on a duplicate mount, which is the failure we want.
	staged := chi.NewRouter()
	for _, path := range appRoutes {
		staged.Mount(path, authenticated)
	}

	if h.config.App.LeaderboardEnabled {
		public := chi.NewRouter()
		auth := middlewares.NewAuthenticateMiddleware(h.userSrvc).
			WithRedirectTarget(defaultErrorRedirectTarget()).
			WithRedirectErrorMessage("unauthorized")
		if !h.config.App.LeaderboardRequireAuth {
			// isOptional matches r.URL.Path, which is mount-independent but also
			// base_path-independent (the reverse proxy strips base_path before us).
			auth = auth.WithOptionalFor(appMountPrefix + "/leaderboard")
		}
		public.Use(auth.Handler)
		public.Get("/*", h.ServeShell)
		staged.Mount("/leaderboard", public)
	}

	staged.Get("/", http.RedirectHandler(h.appBase()+"/summary", http.StatusFound).ServeHTTP)

	router.Mount(appMountPrefix, staged)

	h.registerLegacyRedirects(router)
}

// registerLegacyRedirects points the old server-rendered urls at the app.
//
// 302 rather than 301: a permanent redirect is cached by the browser until it is
// cleared, which would make going back to the old pages impossible to test. This
// becomes 301 at the final cutover.
func (h *AppHandler) registerLegacyRedirects(router chi.Router) {
	for _, path := range legacyPagePaths {
		// Both the path itself and anything below it, so a bookmarked sub-path lands in
		// the right place rather than on a 404.
		router.Get(path, h.RedirectToApp)
		router.Get(path+"/*", h.RedirectToApp)
	}
}

// RedirectToApp sends a legacy url to its counterpart in the app, keeping the query
// string so a shared link with a range or a filter still means the same thing.
func (h *AppHandler) RedirectToApp(w http.ResponseWriter, r *http.Request) {
	// r.URL.Path never contains base_path - the reverse proxy strips it before we see
	// it - so the app base has to supply it again.
	target := h.appBase() + r.URL.Path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// appBase is the url prefix the client-side router lives under.
func (h *AppHandler) appBase() string {
	return h.config.Server.BasePath + appMountPrefix
}

// ServeShell writes the SPA entry document with the deployment-specific head block
// injected. It is never cached, because that block depends on server config.
func (h *AppHandler) ServeShell(w http.ResponseWriter, r *http.Request) {
	if h.config.IsDev() {
		if err := h.loadShell(); err != nil {
			conf.Log().Request(r).Warn("failed to reload spa shell", "error", err)
		}
	}

	h.mu.RLock()
	shell := h.shell
	h.mu.RUnlock()

	if shell == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("wakapi frontend is not built - run 'npm run build:app'\n"))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, must-revalidate")
	w.WriteHeader(http.StatusOK)
	w.Write(shell.head)
	w.Write(h.headBlock())
	w.Write(shell.tail)
}

// headBlock is the markup injected in place of appShellMarker: a <base> tag that
// makes Vite's relative asset urls resolve under any base_path, plus the non
// user-specific server config the app needs synchronously at boot.
func (h *AppHandler) headBlock() []byte {
	var buf bytes.Buffer
	buf.WriteString(`<base href="`)
	buf.WriteString(h.config.Server.BasePath + appAssetBase)
	buf.WriteString(`">`)
	// Absolute, because <base> points into the app bundle, not at the shared assets.
	buf.WriteString(`<link rel="icon" type="image/svg+xml" href="` + h.config.Server.BasePath + `/assets/images/icon.svg">`)
	buf.WriteString(`<link rel="manifest" href="` + h.config.Server.BasePath + `/assets/site.webmanifest">`)

	payload, err := json.Marshal(h.serverConfig())
	if err != nil {
		conf.Log().Error("failed to marshal spa server config", "error", err)
		payload = []byte("{}")
	}
	buf.WriteString(`<script>window.__WAKAPI__=`)
	// encoding/json already escapes <, > and &, but the script context is
	// unforgiving enough to warrant belt and braces.
	buf.WriteString(scriptEscaper.Replace(string(payload)))
	buf.WriteString(`;</script>`)
	return buf.Bytes()
}

// scriptEscaper keeps a "</script>" inside any string value from ending the tag.
// encoding/json already escapes these, but the script context is unforgiving enough
// to warrant belt and braces.
var scriptEscaper = strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`)

type appServerConfig struct {
	BasePath            string            `json:"basePath"`
	AppBase             string            `json:"appBase"`
	Version             string            `json:"version"`
	PublicUrl           string            `json:"publicUrl"`
	DbType              string            `json:"dbType"`
	SupportContact      string            `json:"supportContact"`
	AvatarUrlTemplate   string            `json:"avatarUrlTemplate"`
	DataRetentionMonths int               `json:"dataRetentionMonths"`
	Branding            appServerBranding `json:"branding"`
	Features            appServerFeatures `json:"features"`
}

// appServerBranding is the subset of the instance branding the app itself renders.
// It ships in the shell rather than in a fetch so the header paints with the right
// name and logo on the first frame instead of flashing a placeholder.
type appServerBranding struct {
	InstanceName string `json:"instanceName"`
	LogoUrl      string `json:"logoUrl"`
	FooterText   string `json:"footerText"`
	FooterUrl    string `json:"footerUrl"`
}

type appServerFeatures struct {
	LeaderboardEnabled     bool `json:"leaderboardEnabled"`
	LeaderboardRequireAuth bool `json:"leaderboardRequireAuth"`
	InvitesEnabled         bool `json:"invitesEnabled"`
	SubscriptionsEnabled   bool `json:"subscriptionsEnabled"`
	ImportEnabled          bool `json:"importEnabled"`
	WebauthnEnabled        bool `json:"webauthnEnabled"`
	AllowSignup            bool `json:"allowSignup"`
}

func (h *AppHandler) serverConfig() *appServerConfig {
	c := h.config
	branding := h.brandingSrvc.Get()
	return &appServerConfig{
		BasePath:            c.Server.BasePath,
		AppBase:             h.appBase(),
		Version:             c.Version,
		PublicUrl:           c.Server.GetPublicUrl(),
		DbType:              strings.ToLower(c.Db.Type),
		SupportContact:      c.App.SupportContact,
		AvatarUrlTemplate:   c.App.AvatarURLTemplate,
		DataRetentionMonths: c.App.DataRetentionMonths,
		Branding: appServerBranding{
			InstanceName: branding.InstanceName,
			LogoUrl:      branding.LogoUrl,
			FooterText:   branding.FooterText,
			FooterUrl:    branding.FooterUrl,
		},
		Features: appServerFeatures{
			LeaderboardEnabled:     c.App.LeaderboardEnabled,
			LeaderboardRequireAuth: c.App.LeaderboardRequireAuth,
			InvitesEnabled:         c.Security.InviteCodes,
			SubscriptionsEnabled:   c.Subscriptions.Enabled,
			ImportEnabled:          c.App.ImportEnabled,
			WebauthnEnabled:        !c.Security.DisableWebAuthn,
			AllowSignup:            c.Security.AllowSignup,
		},
	}
}

func (h *AppHandler) loadShell() error {
	raw, err := fs.ReadFile(h.static, appShellPath)
	if err != nil {
		return err
	}

	head, tail, found := bytes.Cut(raw, []byte(appShellMarker))
	if !found {
		return errShellMarkerMissing
	}

	h.mu.Lock()
	h.shell = &appShell{head: head, tail: tail}
	h.mu.Unlock()
	return nil
}
