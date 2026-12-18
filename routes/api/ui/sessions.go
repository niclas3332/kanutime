package ui

import (
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	su "github.com/muety/wakapi/routes/utils"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
)

const (
	sessionsDefaultPageSize = 50
	sessionsMaxPageSize     = 200
	longestSessionsLimit    = 5
	// contextSwitchWindow is how soon after the previous project a new one has to start
	// for the change to count as a context switch (spec 6.6).
	contextSwitchWindow = time.Hour
)

type SessionsHandler struct {
	durationSrvc     services.IDurationService
	aliasSrvc        services.IAliasService
	heartbeatSrvc    services.IHeartbeatService
	projectLabelSrvc services.IProjectLabelService
}

func NewSessionsHandler(
	durationService services.IDurationService,
	aliasService services.IAliasService,
	heartbeatService services.IHeartbeatService,
	projectLabelService services.IProjectLabelService,
) *SessionsHandler {
	return &SessionsHandler{
		durationSrvc:     durationService,
		aliasSrvc:        aliasService,
		heartbeatSrvc:    heartbeatService,
		projectLabelSrvc: projectLabelService,
	}
}

func (h *SessionsHandler) RegisterRoutes(router chi.Router) {
	router.Get("/sessions", h.Get)
}

type sessionShareDTO struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

type sessionDTO struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Seconds float64   `json:"seconds"`
	// Projects are sorted by time, the main project first.
	Projects []sessionShareDTO `json:"projects"`
	// Language and Branch are the ones with the most time; empty when none was sent.
	Language        string `json:"language"`
	Branch          string `json:"branch"`
	AILinesAdded    int    `json:"ai_lines_added"`
	HumanLinesAdded int    `json:"human_lines_added"`
	Prompts         int    `json:"prompts"`
}

type sessionDayDTO struct {
	Date string `json:"date"`
	// Sessions counts the sessions that started on this day; Seconds is the time worked
	// on it, so a session past midnight adds to both days.
	Sessions int     `json:"sessions"`
	Seconds  float64 `json:"seconds"`
	Switches int     `json:"switches"`
}

type sessionsResponse struct {
	From                time.Time `json:"from"`
	To                  time.Time `json:"to"`
	TimeoutSeconds      float64   `json:"timeout_seconds"`
	SwitchWindowSeconds float64   `json:"switch_window_seconds"`

	// The totals, Longest, Days and Heatmap cover the whole range; only Items is paged.
	TotalSessions int     `json:"total_sessions"`
	TotalSeconds  float64 `json:"total_seconds"`
	TotalSwitches int     `json:"total_switches"`
	TotalPrompts  int     `json:"total_prompts"`
	// PromptsOutside are prompts of the range (after filters) that lie in no session,
	// e.g. an agent that only thought and never touched a file. Without it the prompts
	// here would quietly be fewer than on the AI page.
	PromptsOutside int `json:"prompts_outside"`

	// Items are the sessions newest first.
	Items    []sessionDTO `json:"items"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
	HasMore  bool         `json:"has_more"`

	Longest []sessionDTO `json:"longest"`
	// Days lists, oldest first, every day with time or a session; days without are left out.
	Days []sessionDayDTO `json:"days"`
	// Heatmap holds seconds worked per [weekday][hour] in the user's time zone; the
	// weekday index follows Go and JavaScript: 0 is Sunday.
	Heatmap [][]float64 `json:"heatmap"`
}

// Get answers the sessions page: the working sessions of a range with their projects,
// language, branch and AI activity, plus per-day figures and an hour-by-weekday heatmap.
//
// Durations are loaded unfiltered, because that is the cached path, and the filters are
// applied here by the names the dashboard shows (after aliases and with labels), so a
// link from a project page finds the project even when it was renamed by an alias.
func (h *SessionsHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	params, err := helpers.ParseSummaryParams(r)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	page := utils.ParsePageParamsWithDefault(r, 1, sessionsDefaultPageSize)
	if page.Page < 1 {
		page.Page = 1
	}
	if page.PageSize < 1 || page.PageSize > sessionsMaxPageSize {
		page.PageSize = sessionsDefaultPageSize
	}

	// A file filter is the exception: it needs durations split per file, which only the
	// live path computes (stored ones keep one file per stretch). File names have no
	// aliases, so filtering by them in the service loses nothing.
	var loadFilters *models.Filters
	if params.Filters != nil && params.Filters.Entity.Exists() {
		loadFilters = models.NewFilterWithMultiple(models.SummaryEntity, params.Filters.Entity)
	}

	durations, err := h.durationSrvc.Get(params.From, params.To, user, loadFilters, nil, false)
	if err != nil {
		conf.Log().Request(r).Error("failed to load durations for sessions", "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load sessions")
		return
	}

	activity, err := h.heartbeatSrvc.GetAIActivityWithin(params.From, params.To, user)
	if err != nil {
		conf.Log().Request(r).Error("failed to load ai activity for sessions", "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load sessions")
		return
	}

	resolve := h.memoizedAliasResolver(user)

	labels := map[string][]string{}
	if params.Filters != nil && params.Filters.Label.Exists() && h.projectLabelSrvc != nil {
		projectLabels, err := h.projectLabelSrvc.GetByUser(user.ID)
		if err != nil {
			conf.Log().Request(r).Error("failed to load project labels for sessions", "error", err)
			respondError(w, r, http.StatusInternalServerError, "failed to load sessions")
			return
		}
		for _, label := range projectLabels {
			labels[label.ProjectKey] = append(labels[label.ProjectKey], label.Label)
		}
	}

	filtered := make(models.Durations, 0, len(durations))
	for _, d := range durations {
		if su.MatchesFilters(d, params.Filters, resolve, labels) {
			filtered = append(filtered, d)
		}
	}

	filteredActivity := make([]*models.Heartbeat, 0, len(activity))
	for _, heartbeat := range activity {
		if user.ExcludeUnknownProjects && heartbeat.Project == "" {
			continue
		}
		asDuration := &models.Duration{
			Project:         heartbeat.Project,
			Language:        heartbeat.Language,
			Editor:          heartbeat.Editor,
			OperatingSystem: heartbeat.OperatingSystem,
			Machine:         heartbeat.Machine,
			Category:        heartbeat.Category,
			Branch:          heartbeat.Branch,
			Entity:          heartbeat.Entity,
		}
		if su.MatchesFilters(asDuration, params.Filters, resolve, labels) {
			filteredActivity = append(filteredActivity, heartbeat)
		}
	}

	timeout := user.HeartbeatsTimeout()
	tz := user.TZ()

	sessions := su.MergeSessions(filtered, timeout, resolve)
	promptsOutside := su.AttachAIActivity(sessions, filteredActivity, timeout)
	blocks, _ := su.MergeBlocks(filtered, timeout, resolve)
	switches := su.ContextSwitches(blocks, contextSwitchWindow, tz)

	response := &sessionsResponse{
		From:                params.From,
		To:                  params.To,
		TimeoutSeconds:      secondsFromDuration(timeout),
		SwitchWindowSeconds: secondsFromDuration(contextSwitchWindow),
		TotalSessions:       len(sessions),
		PromptsOutside:      promptsOutside,
		Page:                page.Page,
		PageSize:            page.PageSize,
		Items:               []sessionDTO{},
		Longest:             []sessionDTO{},
		Days:                []sessionDayDTO{},
		Heatmap:             make([][]float64, 7),
	}

	days := map[string]*sessionDayDTO{}
	day := func(key string) *sessionDayDTO {
		entry, ok := days[key]
		if !ok {
			entry = &sessionDayDTO{Date: key}
			days[key] = entry
		}
		return entry
	}
	for key, worked := range su.TimePerDay(filtered, tz) {
		if worked <= 0 {
			continue // only hidden sessions (single heartbeats) on that day
		}
		day(key).Seconds = secondsFromDuration(worked)
	}
	for key, count := range switches {
		day(key).Switches = count
		response.TotalSwitches += count
	}

	for _, session := range sessions {
		day(su.DayKey(session.Start, tz)).Sessions++
		response.TotalSeconds += secondsFromDuration(session.Duration)
		response.TotalPrompts += session.Prompts
	}

	for _, entry := range days {
		response.Days = append(response.Days, *entry)
	}
	sort.Slice(response.Days, func(i, j int) bool { return response.Days[i].Date < response.Days[j].Date })

	heatmap := su.HourWeekdayHeatmap(filtered, tz)
	for weekday := range heatmap {
		response.Heatmap[weekday] = make([]float64, 24)
		for hour, worked := range heatmap[weekday] {
			response.Heatmap[weekday][hour] = secondsFromDuration(worked)
		}
	}

	// Newest first for the list. The longest list sorts stably, so equal lengths stay in time order.
	newest := make([]*su.Session, len(sessions))
	for i, session := range sessions {
		newest[len(sessions)-1-i] = session
	}
	offset := (page.Page - 1) * page.PageSize
	for i := offset; i < len(newest) && i < offset+page.PageSize; i++ {
		response.Items = append(response.Items, newSessionDTO(newest[i]))
	}
	response.HasMore = offset+page.PageSize < len(newest)

	longest := make([]*su.Session, len(sessions))
	copy(longest, sessions)
	sort.SliceStable(longest, func(i, j int) bool { return longest[i].Duration > longest[j].Duration })
	for i := 0; i < len(longest) && i < longestSessionsLimit; i++ {
		response.Longest = append(response.Longest, newSessionDTO(longest[i]))
	}

	helpers.RespondJSON(w, r, http.StatusOK, response)
}

func newSessionDTO(session *su.Session) sessionDTO {
	projects := make([]sessionShareDTO, 0, len(session.Projects))
	for name, worked := range session.Projects {
		projects = append(projects, sessionShareDTO{Name: name, Seconds: secondsFromDuration(worked)})
	}
	sort.Slice(projects, func(i, j int) bool {
		if projects[i].Seconds != projects[j].Seconds {
			return projects[i].Seconds > projects[j].Seconds
		}
		return projects[i].Name < projects[j].Name
	})

	return sessionDTO{
		Start:           session.Start,
		End:             session.End,
		Seconds:         secondsFromDuration(session.Duration),
		Projects:        projects,
		Language:        su.MainKey(session.Languages),
		Branch:          su.MainKey(session.Branches),
		AILinesAdded:    session.AILinesAdded,
		HumanLinesAdded: session.HumanLinesAdded,
		Prompts:         session.Prompts,
	}
}

// memoizedAliasResolver resolves aliases once per distinct value. A year holds about a
// hundred thousand durations but only a few hundred distinct names, and every lookup
// matches the value against each of the user's alias patterns.
func (h *SessionsHandler) memoizedAliasResolver(user *models.User) models.AliasResolver {
	type key struct {
		summaryType uint8
		value       string
	}
	cache := map[key]string{}
	return func(summaryType uint8, value string) string {
		k := key{summaryType, value}
		if resolved, ok := cache[k]; ok {
			return resolved
		}
		resolved, _ := h.aliasSrvc.GetAliasOrDefault(user.ID, summaryType, value)
		cache[k] = resolved
		return resolved
	}
}
