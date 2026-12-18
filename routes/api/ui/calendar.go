package ui

import (
	"net/http"
	"time"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
)

// calendarMaxDays bounds one calendar request: a month grid shows at most six weeks.
const calendarMaxDays = 42

type CalendarHandler struct {
	goalSrvc      services.IGoalService
	summarySrvc   services.ISummaryService
	heartbeatSrvc services.IHeartbeatService
}

func NewCalendarHandler(goalService services.IGoalService, summaryService services.ISummaryService, heartbeatService services.IHeartbeatService) *CalendarHandler {
	return &CalendarHandler{goalSrvc: goalService, summarySrvc: summaryService, heartbeatSrvc: heartbeatService}
}

func (h *CalendarHandler) RegisterRoutes(router chi.Router) {
	router.Get("/calendar", h.Get)
}

// calendarGoalDTO is how one daily goal went on one day.
type calendarGoalDTO struct {
	ID      uint             `json:"id"`
	Seconds float64          `json:"seconds"`
	State   models.GoalState `json:"state"`
}

type calendarDayDTO struct {
	// Date is midnight of the day in the user's time zone.
	Date     time.Time        `json:"date"`
	Seconds  float64          `json:"seconds"`
	Projects []summaryItemDTO `json:"projects"`
	// Goals holds the daily goals that apply on this day; empty on days the goals
	// do not apply and on days before the first heartbeat.
	Goals []calendarGoalDTO `json:"goals"`
}

type calendarResponse struct {
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	FirstData time.Time `json:"first_data"`
	// TotalSeconds is one summary over the whole range, the same figure the dashboard
	// shows for it. It can differ slightly from the sum of the days, because a
	// duration that crosses midnight is cut differently.
	TotalSeconds float64 `json:"total_seconds"`
	// Goals are the user's daily goals, the ones the days refer to by id.
	Goals []*models.Goal `json:"goals"`
	// Days runs from the first day of the range up to today at the latest; the
	// calendar never reports days that have not happened yet.
	Days []calendarDayDTO `json:"days"`
}

// Get returns one entry per day of the range (at most six weeks) with the time
// coded, the projects of that day and how every daily goal went - the month grid
// of the calendar in one request instead of one per day.
func (h *CalendarHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	params, err := helpers.ParseSummaryParams(r)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if !params.To.After(params.From) || params.To.After(params.From.AddDate(0, 0, calendarMaxDays)) {
		respondError(w, r, http.StatusBadRequest, "the range must cover 1 to 42 days")
		return
	}

	goals, err := h.goalSrvc.GetByUser(user.ID)
	if err != nil {
		conf.Log().Request(r).Error("failed to load goals for calendar", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load goals")
		return
	}
	daily := make([]*models.Goal, 0, len(goals))
	for _, goal := range goals {
		if goal.Period == models.GoalPeriodDay {
			daily = append(daily, goal)
		}
	}

	firstData, err := h.heartbeatSrvc.GetFirstByUser(user)
	if err != nil {
		conf.Log().Request(r).Error("failed to load first heartbeat for calendar", "userID", user.ID, "error", err)
		respondError(w, r, http.StatusInternalServerError, "failed to load calendar")
		return
	}

	tz := user.TZ()
	now := time.Now().In(tz)
	today := utils.BeginOfToday(tz)
	firstDay := datetime.BeginOfDay(firstData.In(tz))
	if firstData.IsZero() {
		firstDay = today
	}

	to := params.To
	if to.After(now) {
		to = now
	}

	response := &calendarResponse{
		From:      params.From,
		To:        params.To,
		FirstData: firstData,
		Goals:     daily,
		Days:      []calendarDayDTO{},
	}

	if to.After(params.From) {
		total, err := h.summarySrvc.Aliased(params.From, to, user, h.summarySrvc.Retrieve, nil, nil, false)
		if err != nil {
			conf.Log().Request(r).Error("failed to load range summary for calendar", "userID", user.ID, "error", err)
			respondError(w, r, http.StatusInternalServerError, "failed to load calendar")
			return
		}
		for _, project := range total.Projects {
			response.TotalSeconds += secondsFromSummaryItem(project.Total)
		}
	}

	for _, interval := range utils.SplitRangeByDays(params.From, to) {
		summary, err := h.summarySrvc.Aliased(interval[0], interval[1], user, h.summarySrvc.Retrieve, nil, nil, false)
		if err != nil {
			conf.Log().Request(r).Error("failed to load summaries for calendar", "userID", user.ID, "error", err)
			respondError(w, r, http.StatusInternalServerError, "failed to load calendar")
			return
		}

		date := datetime.BeginOfDay(interval[0])
		day := calendarDayDTO{
			Date:     date,
			Projects: newSummaryItems(summary.Projects),
			Goals:    []calendarGoalDTO{},
		}
		for _, project := range day.Projects {
			day.Seconds += project.Seconds
		}
		if !date.Before(firstDay) {
			running := date.Equal(today)
			for _, goal := range daily {
				seconds := secondsInScope(summary, goal)
				if state := goal.StateOn(date.Weekday(), seconds, running); state != models.GoalOff {
					day.Goals = append(day.Goals, calendarGoalDTO{ID: goal.ID, Seconds: seconds, State: state})
				}
			}
		}
		response.Days = append(response.Days, day)
	}

	helpers.RespondJSON(w, r, http.StatusOK, response)
}
