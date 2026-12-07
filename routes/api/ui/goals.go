package ui

import (
	"net/http"
	"strconv"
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
	// goalHistoryDays and goalHistoryWeeks are how far back a goal's success history
	// reaches, the current period included.
	goalHistoryDays  = 35
	goalHistoryWeeks = 8
)

type GoalsHandler struct {
	goalSrvc      services.IGoalService
	summarySrvc   services.ISummaryService
	heartbeatSrvc services.IHeartbeatService
}

func NewGoalsHandler(goalService services.IGoalService, summaryService services.ISummaryService, heartbeatService services.IHeartbeatService) *GoalsHandler {
	return &GoalsHandler{goalSrvc: goalService, summarySrvc: summaryService, heartbeatSrvc: heartbeatService}
}

func (h *GoalsHandler) RegisterRoutes(router chi.Router) {
	router.Get("/goals", h.Get)
	router.Post("/goals", h.Create)
	router.Put("/goals/{id}", h.Update)
	router.Delete("/goals/{id}", h.Delete)
}

type goalDTO struct {
	*models.Goal
	Progress models.GoalProgress `json:"progress"`
}

type goalsResponse struct {
	Goals []goalDTO `json:"goals"`
}

type goalRequest struct {
	Title         string `json:"title"`
	Period        string `json:"period"`
	TargetSeconds int    `json:"target_seconds"`
	Direction     string `json:"direction"`
	ScopeType     string `json:"scope_type"`
	ScopeValue    string `json:"scope_value"`
	Weekdays      int    `json:"weekdays"`
}

func (p goalRequest) apply(goal *models.Goal) {
	goal.Title = strings.TrimSpace(p.Title)
	goal.Period = p.Period
	goal.TargetSeconds = p.TargetSeconds
	goal.Direction = p.Direction
	goal.ScopeType = p.ScopeType
	goal.ScopeValue = strings.TrimSpace(p.ScopeValue)
	goal.Weekdays = p.Weekdays
	if goal.Period == models.GoalPeriodWeek {
		goal.Weekdays = models.GoalEveryDay
	}
}

// Get lists the user's goals with their progress, computed from one summary per day.
func (h *GoalsHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	goals, err := h.goalSrvc.GetByUser(user.ID)
	if err != nil {
		conf.Log().Request(r).Error("failed to load goals", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load goals")
		return
	}

	response := &goalsResponse{Goals: make([]goalDTO, 0, len(goals))}
	if len(goals) == 0 {
		helpers.RespondJSON(w, r, http.StatusOK, response)
		return
	}

	tz := user.TZ()
	today := utils.BeginOfToday(tz)
	dayFrom := today.AddDate(0, 0, -(goalHistoryDays - 1))
	weekFrom := datetime.BeginOfWeek(today, user.StartOfWeekDay()).AddDate(0, 0, -7*(goalHistoryWeeks-1))
	from := dayFrom
	if weekFrom.Before(from) {
		from = weekFrom
	}
	// Days before the account tracked anything are no missed days.
	firstData, err := h.heartbeatSrvc.GetFirstByUser(user)
	if err != nil {
		conf.Log().Request(r).Error("failed to load first heartbeat for goals", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load goal progress")
		return
	}
	firstDay := datetime.BeginOfDay(firstData.In(tz))
	if firstData.IsZero() {
		firstDay = today
	}
	if firstDay.After(from) {
		from = firstDay
	}

	summaries, err := h.dailySummaries(user, from, time.Now().In(tz))
	if err != nil {
		conf.Log().Request(r).Error("failed to load summaries for goals", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load goal progress")
		return
	}

	for _, goal := range goals {
		start := dayFrom
		if goal.Period == models.GoalPeriodWeek {
			start = weekFrom
		}
		if firstDay.After(start) {
			start = firstDay
		}
		days := make([]models.GoalDay, 0, len(summaries))
		for _, day := range summaries {
			if day.date.Before(start) {
				continue
			}
			days = append(days, models.GoalDay{Date: day.date, Seconds: secondsInScope(day.summary, goal)})
		}
		response.Goals = append(response.Goals, goalDTO{Goal: goal, Progress: models.EvaluateGoal(goal, days, user.StartOfWeekDay())})
	}

	helpers.RespondJSON(w, r, http.StatusOK, response)
}

type datedSummary struct {
	date    time.Time
	summary *models.Summary
}

func (h *GoalsHandler) dailySummaries(user *models.User, from, to time.Time) ([]datedSummary, error) {
	intervals := utils.SplitRangeByDays(from, to)
	out := make([]datedSummary, 0, len(intervals))
	for _, interval := range intervals {
		summary, err := h.summarySrvc.Aliased(interval[0], interval[1], user, h.summarySrvc.Retrieve, nil, nil, false)
		if err != nil {
			return nil, err
		}
		out = append(out, datedSummary{date: datetime.BeginOfDay(interval[0]), summary: summary})
	}
	return out, nil
}

// secondsInScope is the time of one day that counts for the goal. Without a scope it
// is everything coded; with one, the matching entry of that dimension.
func secondsInScope(summary *models.Summary, goal *models.Goal) float64 {
	items := summary.Projects
	switch goal.ScopeType {
	case models.GoalScopeLanguage:
		items = summary.Languages
	case models.GoalScopeLabel:
		items = summary.Labels
	case models.GoalScopeCategory:
		items = summary.Categories
	}

	var seconds float64
	for _, item := range items {
		if goal.ScopeType == "" || strings.EqualFold(item.Key, goal.ScopeValue) {
			seconds += secondsFromSummaryItem(item.Total)
		}
	}
	return seconds
}

func (h *GoalsHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	var payload goalRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	goal := &models.Goal{UserID: user.ID}
	payload.apply(goal)
	if !goal.IsValid() {
		respondError(w, r, http.StatusBadRequest, "invalid goal")
		return
	}

	created, err := h.goalSrvc.Create(goal)
	if err != nil {
		conf.Log().Request(r).Error("failed to create goal", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to create goal")
		return
	}
	helpers.RespondJSON(w, r, http.StatusCreated, created)
}

// ownGoal loads the goal named in the url, answering 404 for one of another user.
func (h *GoalsHandler) ownGoal(w http.ResponseWriter, r *http.Request, user *models.User) (*models.Goal, bool) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, "invalid goal id")
		return nil, false
	}
	goal, err := h.goalSrvc.GetById(uint(id))
	if err != nil || goal == nil || goal.UserID != user.ID {
		respondError(w, r, http.StatusNotFound, "goal not found")
		return nil, false
	}
	return goal, true
}

func (h *GoalsHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	goal, ok := h.ownGoal(w, r, user)
	if !ok {
		return
	}

	var payload goalRequest
	if !decodeBody(w, r, &payload) {
		return
	}
	payload.apply(goal)
	if !goal.IsValid() {
		respondError(w, r, http.StatusBadRequest, "invalid goal")
		return
	}

	updated, err := h.goalSrvc.Update(goal)
	if err != nil {
		conf.Log().Request(r).Error("failed to update goal", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to update goal")
		return
	}
	helpers.RespondJSON(w, r, http.StatusOK, updated)
}

func (h *GoalsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	goal, ok := h.ownGoal(w, r, user)
	if !ok {
		return
	}
	if err := h.goalSrvc.Delete(goal); err != nil {
		conf.Log().Request(r).Error("failed to delete goal", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to delete goal")
		return
	}
	respondMessage(w, r, http.StatusOK, "Goal deleted.")
}
