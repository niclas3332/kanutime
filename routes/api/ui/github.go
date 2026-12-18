package ui

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
)

const (
	// githubCommitWindowMax is how far back the time of one commit is counted when
	// the previous commit is older or missing.
	githubCommitWindowMax  = 30 * 24 * time.Hour
	githubMaxListedCommits = 200
	githubMaxUnlinked      = 10
)

type GitHubHandler struct {
	githubSrvc    services.IGitHubService
	durationSrvc  services.IDurationService
	aliasSrvc     services.IAliasService
	heartbeatSrvc services.IHeartbeatService
}

func NewGitHubHandler(githubService services.IGitHubService, durationService services.IDurationService, aliasService services.IAliasService, heartbeatService services.IHeartbeatService) *GitHubHandler {
	return &GitHubHandler{githubSrvc: githubService, durationSrvc: durationService, aliasSrvc: aliasService, heartbeatSrvc: heartbeatService}
}

func (h *GitHubHandler) RegisterRoutes(router chi.Router) {
	router.Get("/github", h.Get)
	router.Put("/github/token", h.Connect)
	router.Delete("/github", h.Disconnect)
	router.Get("/github/available", h.GetAvailable)
	router.Put("/github/repos", h.SetRepos)
	router.Post("/github/sync", h.Sync)
	router.Get("/github/stats", h.GetStats)
}

type githubRepoDTO struct {
	ID            uint   `json:"id"`
	GitHubID      int64  `json:"github_id"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
	// Project is the override; EffectiveProject the project actually matched.
	Project          string     `json:"project"`
	EffectiveProject string     `json:"effective_project"`
	LastSyncAt       *time.Time `json:"last_sync_at"`
	LastError        string     `json:"last_error"`
}

func newGitHubRepoDTO(repo *models.GitHubRepo) githubRepoDTO {
	return githubRepoDTO{
		ID:               repo.ID,
		GitHubID:         repo.GitHubID,
		FullName:         repo.FullName,
		DefaultBranch:    repo.DefaultBranch,
		Private:          repo.Private,
		Project:          repo.Project,
		EffectiveProject: repo.EffectiveProject(),
		LastSyncAt:       timePtr(repo.LastSyncAt),
		LastError:        repo.LastError,
	}
}

// githubStateResponse is what Settings shows. It never carries the token.
type githubStateResponse struct {
	Enabled bool `json:"enabled"`
	// DisabledReason is "missing" or "invalid" (the secrets key) when not enabled.
	DisabledReason string          `json:"disabled_reason"`
	Connected      bool            `json:"connected"`
	Login          string          `json:"login"`
	Status         string          `json:"status"`
	LastSyncAt     *time.Time      `json:"last_sync_at"`
	LastError      string          `json:"last_error"`
	PausedUntil    *time.Time      `json:"paused_until"`
	Repos          []githubRepoDTO `json:"repos"`
}

func timePtr(t *models.CustomTime) *time.Time {
	if t == nil {
		return nil
	}
	v := t.T()
	return &v
}

func (h *GitHubHandler) state(user *models.User) (*githubStateResponse, error) {
	response := &githubStateResponse{Repos: []githubRepoDTO{}}
	if status := h.githubSrvc.KeyStatus(); status != conf.SecretsKeyOK {
		response.DisabledReason = status
		return response, nil
	}
	response.Enabled = true

	conn, err := h.githubSrvc.GetConnection(user.ID)
	if err != nil || conn == nil {
		return response, err
	}
	repos, err := h.githubSrvc.GetRepos(user.ID)
	if err != nil {
		return nil, err
	}
	response.Connected = true
	response.Login = conn.Login
	response.Status = conn.Status
	response.LastSyncAt = timePtr(conn.LastSyncAt)
	response.LastError = conn.LastError
	if conn.PausedUntil != nil && conn.PausedUntil.T().After(time.Now()) {
		response.PausedUntil = timePtr(conn.PausedUntil)
	}
	for _, repo := range repos {
		response.Repos = append(response.Repos, newGitHubRepoDTO(repo))
	}
	return response, nil
}

func (h *GitHubHandler) respondState(w http.ResponseWriter, r *http.Request, user *models.User) {
	response, err := h.state(user)
	if err != nil {
		conf.Log().Request(r).Error("failed to load github state", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load the GitHub connection")
		return
	}
	helpers.RespondJSON(w, r, http.StatusOK, response)
}

func (h *GitHubHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	h.respondState(w, r, user)
}

// respondGitHubError maps the service's errors to statuses the UI can explain.
func respondGitHubError(w http.ResponseWriter, r *http.Request, user *models.User, err error, action string) {
	var limited *services.GitHubRateLimitError
	switch {
	case errors.Is(err, services.ErrGitHubDisabled):
		respondError(w, r, http.StatusConflict, err.Error())
	case errors.Is(err, services.ErrGitHubUnauthorized),
		errors.Is(err, services.ErrGitHubEmptyToken),
		errors.Is(err, services.ErrGitHubUnknownRepo):
		respondError(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrGitHubNotConnected):
		respondError(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrGitHubTokenUnreadable):
		respondError(w, r, http.StatusConflict, err.Error())
	case errors.As(err, &limited):
		respondError(w, r, http.StatusTooManyRequests, err.Error())
	default:
		conf.Log().Request(r).Error("github request failed", "action", action, "userID", user.ID, "error", err)
		respondError(w, r, http.StatusBadGateway, "GitHub could not be reached")
	}
}

type githubTokenRequest struct {
	Token string `json:"token"`
}

func (h *GitHubHandler) Connect(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var payload githubTokenRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	if _, err := h.githubSrvc.Connect(user.ID, payload.Token); err != nil {
		respondGitHubError(w, r, user, err, "connect")
		return
	}
	h.respondState(w, r, user)
}

func (h *GitHubHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.githubSrvc.Disconnect(user.ID); err != nil {
		conf.Log().Request(r).Error("failed to disconnect github", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to disconnect GitHub")
		return
	}
	h.respondState(w, r, user)
}

type githubAvailableResponse struct {
	Repos []*models.GitHubRemoteRepo `json:"repos"`
}

// GetAvailable lists the repos the token can see, for the repo picker.
func (h *GitHubHandler) GetAvailable(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	repos, err := h.githubSrvc.ListAvailableRepos(user.ID)
	if err != nil {
		respondGitHubError(w, r, user, err, "list repos")
		return
	}
	if repos == nil {
		repos = []*models.GitHubRemoteRepo{}
	}
	helpers.RespondJSON(w, r, http.StatusOK, &githubAvailableResponse{Repos: repos})
}

type githubReposRequest struct {
	Repos []models.GitHubRepoSelection `json:"repos"`
}

func (h *GitHubHandler) SetRepos(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var payload githubReposRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	if payload.Repos == nil {
		payload.Repos = []models.GitHubRepoSelection{}
	}
	if _, err := h.githubSrvc.SetRepos(user.ID, payload.Repos); err != nil {
		respondGitHubError(w, r, user, err, "set repos")
		return
	}
	h.respondState(w, r, user)
}

// Sync queues a sync now instead of waiting for the next 15-minute run.
func (h *GitHubHandler) Sync(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	h.githubSrvc.RequestSync(user.ID)
	respondMessage(w, r, http.StatusAccepted, "Sync started.")
}

type githubTotalsDTO struct {
	Commits int `json:"commits"`
	// Additions and Deletions only cover CommitsWithLines; the line counts of the
	// rest have not been fetched yet.
	Additions          int      `json:"additions"`
	Deletions          int      `json:"deletions"`
	CommitsWithLines   int      `json:"commits_with_lines"`
	PullRequestsOpened int      `json:"pull_requests_opened"`
	PullRequestsMerged int      `json:"pull_requests_merged"`
	PullRequestsClosed int      `json:"pull_requests_closed"`
	PullRequestsOpen   int      `json:"pull_requests_open"`
	MedianMergeSeconds *float64 `json:"median_merge_seconds"`
	// CodedSeconds is all coding time in the range, LinkedSeconds the part on
	// projects that have a repo.
	CodedSeconds       float64  `json:"coded_seconds"`
	LinkedSeconds      float64  `json:"linked_seconds"`
	UncommittedSeconds float64  `json:"uncommitted_seconds"`
	SecondsPerCommit   *float64 `json:"seconds_per_commit"`
}

type githubDayDTO struct {
	Date          time.Time `json:"date"`
	Commits       int       `json:"commits"`
	Seconds       float64   `json:"seconds"`
	LinkedSeconds float64   `json:"linked_seconds"`
}

type githubCommitDTO struct {
	Sha         string    `json:"sha"`
	Repo        string    `json:"repo"`
	Project     string    `json:"project"`
	Message     string    `json:"message"`
	CommittedAt time.Time `json:"committed_at"`
	Additions   *int      `json:"additions"`
	Deletions   *int      `json:"deletions"`
	// Seconds is the coding time on the project since the previous commit, at most
	// 30 days back (Capped).
	Seconds float64 `json:"seconds"`
	Capped  bool    `json:"capped"`
}

type githubPullDTO struct {
	Repo         string     `json:"repo"`
	Number       int        `json:"number"`
	Title        string     `json:"title"`
	State        string     `json:"state"` // open, merged or closed
	Draft        bool       `json:"draft"`
	OpenedAt     time.Time  `json:"opened_at"`
	MergedAt     *time.Time `json:"merged_at"`
	ClosedAt     *time.Time `json:"closed_at"`
	MergeSeconds *float64   `json:"merge_seconds"`
}

type githubProjectTimeDTO struct {
	Project      string     `json:"project"`
	Seconds      float64    `json:"seconds"`
	LastCommitAt *time.Time `json:"last_commit_at,omitempty"`
}

type githubStatsResponse struct {
	Connected    bool                   `json:"connected"`
	RepoCount    int                    `json:"repo_count"`
	From         time.Time              `json:"from"`
	To           time.Time              `json:"to"`
	Totals       githubTotalsDTO        `json:"totals"`
	Daily        []githubDayDTO         `json:"daily"`
	Commits      []githubCommitDTO      `json:"commits"`
	PullRequests []githubPullDTO        `json:"pull_requests"`
	Uncommitted  []githubProjectTimeDTO `json:"uncommitted"`
	Unlinked     []githubProjectTimeDTO `json:"unlinked"`
}

// GetStats relates the synced commits and pull requests to the coding time of the
// range: per day, per commit, and what was coded after the last commit.
func (h *GitHubHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	params, err := helpers.ParseSummaryParams(r)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	from, to := params.From, params.To

	// The days start with the first heartbeat: "all time" resolves to the unix epoch, and
	// every day before the account existed would be one more pass over all spans and
	// commits. The queries keep from, so commits older than the first heartbeat still
	// count in the totals.
	dailyFrom, noData := from, false
	if h.heartbeatSrvc != nil {
		if first, err := h.heartbeatSrvc.GetFirstByUser(user); err == nil {
			noData = first.IsZero()
			if firstDay := datetime.BeginOfDay(first.In(user.TZ())); !noData && firstDay.After(from) {
				dailyFrom = firstDay
			}
		}
	}
	dailyFrom, to, ok = boundRange(user, dailyFrom, to, noData)
	if !ok {
		respondRangeTooLong(w, r)
		return
	}

	response := &githubStatsResponse{
		From:         from,
		To:           to,
		Daily:        []githubDayDTO{},
		Commits:      []githubCommitDTO{},
		PullRequests: []githubPullDTO{},
		Uncommitted:  []githubProjectTimeDTO{},
		Unlinked:     []githubProjectTimeDTO{},
	}

	fail := func(what string, err error) {
		conf.Log().Request(r).Error("failed to load github stats", "what", what, "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load GitHub statistics")
	}

	conn, err := h.githubSrvc.GetConnection(user.ID)
	if err != nil {
		fail("connection", err)
		return
	}
	if conn == nil {
		helpers.RespondJSON(w, r, http.StatusOK, response)
		return
	}
	response.Connected = true

	repos, err := h.githubSrvc.GetRepos(user.ID)
	if err != nil {
		fail("repos", err)
		return
	}
	// A project filter narrows everything to the repos of that project.
	projectFilter := r.URL.Query().Get("project")
	if projectFilter != "" {
		kept := repos[:0:0]
		for _, repo := range repos {
			if strings.EqualFold(repo.EffectiveProject(), projectFilter) {
				kept = append(kept, repo)
			}
		}
		repos = kept
	}
	response.RepoCount = len(repos)
	reposById := make(map[uint]*models.GitHubRepo, len(repos))
	linked := map[string]string{} // lower-cased project -> project as named by the repo
	for _, repo := range repos {
		reposById[repo.ID] = repo
		linked[strings.ToLower(repo.EffectiveProject())] = repo.EffectiveProject()
	}

	allCommits, err := h.githubSrvc.GetCommitsWithin(user.ID, from, to)
	if err != nil {
		fail("commits", err)
		return
	}
	commits := make([]*models.GitHubCommit, 0, len(allCommits))
	for _, commit := range allCommits {
		if reposById[commit.RepoID] != nil {
			commits = append(commits, commit)
		}
	}

	// The newest commit before the range, per project, starts the first window.
	previous := map[string]time.Time{}
	for _, repo := range repos {
		before, err := h.githubSrvc.GetLatestCommitBefore(repo.ID, from)
		if err != nil {
			fail("previous commit", err)
			return
		}
		key := strings.ToLower(repo.EffectiveProject())
		if before != nil && before.CommittedAt.T().After(previous[key]) {
			previous[key] = before.CommittedAt.T()
		}
	}

	pulls, err := h.githubSrvc.GetPullRequestsWithin(user.ID, from, to)
	if err != nil {
		fail("pull requests", err)
		return
	}

	spanFrom := from
	if len(commits) > 0 {
		spanFrom = from.Add(-githubCommitWindowMax)
	}
	durations, err := h.durationSrvc.Get(spanFrom, to, user, nil, nil, false)
	if err != nil {
		fail("durations", err)
		return
	}
	spans := h.projectSpans(user, durations, projectFilter)

	projectOf := func(c *models.GitHubCommit) string {
		return reposById[c.RepoID].EffectiveProject()
	}
	commitTimes := models.TimePerCommit(commits, projectOf, previous, spans, githubCommitWindowMax)

	fillCommitTotals(response, commitTimes, reposById)
	fillDaily(response, user, dailyFrom, to, spans, commits, linked)
	fillUncommitted(response, from, to, spans, commits, previous, linked, projectOf)
	fillUnlinked(response, from, to, spans, linked)
	fillPullRequests(response, pulls, reposById, from, to)

	helpers.RespondJSON(w, r, http.StatusOK, response)
}

// projectSpans turns durations into spans named by their aliased project, narrowed to
// one project when a filter is set.
func (h *GitHubHandler) projectSpans(user *models.User, durations models.Durations, projectFilter string) []models.ProjectSpan {
	aliases := map[string]string{}
	spans := make([]models.ProjectSpan, 0, len(durations))
	for _, d := range durations {
		project, ok := aliases[d.Project]
		if !ok {
			project, _ = h.aliasSrvc.GetAliasOrDefault(user.ID, models.SummaryProject, d.Project)
			if project == "" {
				project = d.Project
			}
			aliases[d.Project] = project
		}
		if projectFilter != "" && !strings.EqualFold(project, projectFilter) {
			continue
		}
		spans = append(spans, models.ProjectSpan{Project: project, Start: d.Time.T(), End: d.TimeEnd()})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start.Before(spans[j].Start) })
	return spans
}

func fillCommitTotals(response *githubStatsResponse, commitTimes []models.CommitTime, reposById map[uint]*models.GitHubRepo) {
	var seconds float64
	for i := len(commitTimes) - 1; i >= 0; i-- {
		ct := commitTimes[i]
		c := ct.Commit
		response.Totals.Commits++
		seconds += ct.Seconds
		if c.Additions != nil && c.Deletions != nil {
			response.Totals.CommitsWithLines++
			response.Totals.Additions += *c.Additions
			response.Totals.Deletions += *c.Deletions
		}
		if len(response.Commits) < githubMaxListedCommits {
			response.Commits = append(response.Commits, githubCommitDTO{
				Sha:         c.Sha,
				Repo:        reposById[c.RepoID].FullName,
				Project:     ct.Project,
				Message:     c.Message,
				CommittedAt: c.CommittedAt.T(),
				Additions:   c.Additions,
				Deletions:   c.Deletions,
				Seconds:     ct.Seconds,
				Capped:      ct.Capped,
			})
		}
	}
	if response.Totals.Commits > 0 {
		average := seconds / float64(response.Totals.Commits)
		response.Totals.SecondsPerCommit = &average
	}
}

// fillDaily splits the range into the user's days: commits, all coding time and the
// coding time on linked projects.
func fillDaily(response *githubStatsResponse, user *models.User, from, to time.Time, spans []models.ProjectSpan, commits []*models.GitHubCommit, linked map[string]string) {
	tz := user.TZ()
	for _, day := range utils.SplitRangeByDays(from.In(tz), to.In(tz)) {
		entry := githubDayDTO{Date: day[0]}
		for _, span := range spans {
			if !span.End.After(day[0]) || !span.Start.Before(day[1]) {
				continue
			}
			s := models.SecondsInWindow([]models.ProjectSpan{span}, "", day[0], day[1])
			entry.Seconds += s
			if _, ok := linked[strings.ToLower(span.Project)]; ok {
				entry.LinkedSeconds += s
			}
		}
		for _, commit := range commits {
			at := commit.CommittedAt.T()
			if !at.Before(day[0]) && at.Before(day[1]) {
				entry.Commits++
			}
		}
		response.Totals.CodedSeconds += entry.Seconds
		response.Totals.LinkedSeconds += entry.LinkedSeconds
		response.Daily = append(response.Daily, entry)
	}
}

// fillUncommitted measures, per linked project, the coding time in the range after
// its last commit: work that has not reached the default branch (yet).
func fillUncommitted(response *githubStatsResponse, from, to time.Time, spans []models.ProjectSpan, commits []*models.GitHubCommit, previous map[string]time.Time, linked map[string]string, projectOf func(*models.GitHubCommit) string) {
	last := map[string]time.Time{}
	for key, t := range previous {
		last[key] = t
	}
	for _, commit := range commits {
		key := strings.ToLower(projectOf(commit))
		if commit.CommittedAt.T().After(last[key]) {
			last[key] = commit.CommittedAt.T()
		}
	}
	for key, project := range linked {
		start := from
		if t, ok := last[key]; ok && t.After(start) {
			start = t
		}
		seconds := models.SecondsInWindow(spans, project, start, to)
		if seconds <= 0 {
			continue
		}
		entry := githubProjectTimeDTO{Project: project, Seconds: seconds}
		if t, ok := last[key]; ok {
			at := t
			entry.LastCommitAt = &at
		}
		response.Uncommitted = append(response.Uncommitted, entry)
		response.Totals.UncommittedSeconds += seconds
	}
	sort.Slice(response.Uncommitted, func(i, j int) bool { return response.Uncommitted[i].Seconds > response.Uncommitted[j].Seconds })
}

// fillUnlinked lists the projects coded in the range that no repo is linked to.
func fillUnlinked(response *githubStatsResponse, from, to time.Time, spans []models.ProjectSpan, linked map[string]string) {
	byProject := map[string]*githubProjectTimeDTO{}
	for _, span := range spans {
		key := strings.ToLower(span.Project)
		if _, ok := linked[key]; ok || span.Project == "" {
			continue
		}
		seconds := models.SecondsInWindow([]models.ProjectSpan{span}, "", from, to)
		if seconds <= 0 {
			continue
		}
		if byProject[key] == nil {
			byProject[key] = &githubProjectTimeDTO{Project: span.Project}
		}
		byProject[key].Seconds += seconds
	}
	for _, entry := range byProject {
		response.Unlinked = append(response.Unlinked, *entry)
	}
	sort.Slice(response.Unlinked, func(i, j int) bool { return response.Unlinked[i].Seconds > response.Unlinked[j].Seconds })
	if len(response.Unlinked) > githubMaxUnlinked {
		response.Unlinked = response.Unlinked[:githubMaxUnlinked]
	}
}

func fillPullRequests(response *githubStatsResponse, pulls []*models.GitHubPullRequest, reposById map[uint]*models.GitHubRepo, from, to time.Time) {
	in := func(t *models.CustomTime) bool {
		return t != nil && !t.T().Before(from) && t.T().Before(to)
	}
	var mergeTimes []float64
	for _, pull := range pulls {
		repo := reposById[pull.RepoID]
		if repo == nil {
			continue
		}
		opened := pull.OpenedAt
		dto := githubPullDTO{
			Repo:     repo.FullName,
			Number:   pull.Number,
			Title:    pull.Title,
			State:    pull.State,
			Draft:    pull.Draft,
			OpenedAt: opened.T(),
			MergedAt: timePtr(pull.MergedAt),
			ClosedAt: timePtr(pull.ClosedAt),
		}
		if in(&opened) {
			response.Totals.PullRequestsOpened++
		}
		if pull.State == "open" {
			response.Totals.PullRequestsOpen++
		}
		if pull.MergedAt != nil {
			dto.State = "merged"
			merge := pull.MergedAt.T().Sub(opened.T()).Seconds()
			dto.MergeSeconds = &merge
			if in(pull.MergedAt) {
				response.Totals.PullRequestsMerged++
				mergeTimes = append(mergeTimes, merge)
			}
		} else if in(pull.ClosedAt) {
			response.Totals.PullRequestsClosed++
		}
		response.PullRequests = append(response.PullRequests, dto)
	}
	if len(mergeTimes) > 0 {
		sort.Float64s(mergeTimes)
		median := mergeTimes[len(mergeTimes)/2]
		if len(mergeTimes)%2 == 0 {
			median = (mergeTimes[len(mergeTimes)/2-1] + mergeTimes[len(mergeTimes)/2]) / 2
		}
		response.Totals.MedianMergeSeconds = &median
	}
}
