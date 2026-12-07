package ui

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

func withURLParam(r *http.Request, key, value string) *http.Request {
	ctx := chi.NewRouteContext()
	ctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, ctx))
}

func jsonRequest(method, target, body string, user *models.User) *http.Request {
	r := newRequest(target, user)
	r.Method = method
	r.Body = httptest.NewRequest(method, target, bytes.NewBufferString(body)).Body
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestGoals_RejectsAnInvalidGoal(t *testing.T) {
	goalMock := new(mocks.GoalServiceMock)
	sut := NewGoalsHandler(goalMock, nil, nil)

	rec := httptest.NewRecorder()
	sut.Create(rec, jsonRequest(http.MethodPost, "/api/ui/goals", `{"period":"month","target_seconds":3600,"direction":"at_least","weekdays":127}`, testUser()))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	goalMock.AssertNotCalled(t, "Create", mock.Anything)
}

func TestGoals_CreateBelongsToThePrincipal(t *testing.T) {
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("Create", mock.MatchedBy(func(g *models.Goal) bool { return g.UserID == "alice" && g.ID == 0 })).
		Return(&models.Goal{ID: 1}, nil)
	sut := NewGoalsHandler(goalMock, nil, nil)

	rec := httptest.NewRecorder()
	sut.Create(rec, jsonRequest(http.MethodPost, "/api/ui/goals", `{"period":"day","target_seconds":3600,"direction":"at_least","weekdays":127}`, testUser()))

	assert.Equal(t, http.StatusCreated, rec.Code)
	goalMock.AssertExpectations(t)
}

func TestGoals_CreateRejectsAnIdInTheBody(t *testing.T) {
	goalMock := new(mocks.GoalServiceMock)
	sut := NewGoalsHandler(goalMock, nil, nil)

	rec := httptest.NewRecorder()
	sut.Create(rec, jsonRequest(http.MethodPost, "/api/ui/goals", `{"id":99,"period":"day","target_seconds":3600,"direction":"at_least","weekdays":127}`, testUser()))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	goalMock.AssertNotCalled(t, "Create", mock.Anything)
}

func TestGoals_SomeoneElsesGoalIsNotFound(t *testing.T) {
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetById", uint(7)).Return(&models.Goal{ID: 7, UserID: "bob"}, nil)
	sut := NewGoalsHandler(goalMock, nil, nil)

	rec := httptest.NewRecorder()
	sut.Delete(rec, withURLParam(jsonRequest(http.MethodDelete, "/api/ui/goals/7", "", testUser()), "id", "7"))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	sut.Update(rec, withURLParam(jsonRequest(http.MethodPut, "/api/ui/goals/7", `{"period":"day","target_seconds":60,"direction":"at_least","weekdays":127}`, testUser()), "id", "7"))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	goalMock.AssertNotCalled(t, "Delete", mock.Anything)
	goalMock.AssertNotCalled(t, "Update", mock.Anything)
}

// Progress is read from one unfiltered summary per day; the scope picks the
// matching entry, so a project goal counts only that project.
func TestGoals_ProgressComesFromTheDailySummaries(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{
		{ID: 1, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 1800, Weekdays: models.GoalEveryDay},
		{ID: 2, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 1800, Weekdays: models.GoalEveryDay, ScopeType: models.GoalScopeProject, ScopeValue: "kanu"},
	}, nil)
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, (*models.Filters)(nil), (*time.Duration)(nil), false).
		Return(&models.Summary{Projects: models.SummaryItems{
			{Type: models.SummaryProject, Key: "kanu", Total: 1000},
			{Type: models.SummaryProject, Key: "boat", Total: 2000},
		}}, nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Now().AddDate(-1, 0, 0), nil)
	sut := NewGoalsHandler(goalMock, summaryMock, heartbeatMock)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/goals", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[goalsResponse](t, rec)
	if assert.Len(t, resp.Goals, 2) {
		assert.Equal(t, 3000.0, resp.Goals[0].Progress.CurrentSeconds)
		assert.True(t, resp.Goals[0].Progress.Reached)
		assert.Equal(t, 1000.0, resp.Goals[1].Progress.CurrentSeconds)
		assert.False(t, resp.Goals[1].Progress.Reached)
		assert.Len(t, resp.Goals[0].Progress.History, goalHistoryDays)
	}
}

// Days before the account tracked anything are not missed days.
func TestGoals_HistoryStartsWithTheFirstHeartbeat(t *testing.T) {
	user := testUser()
	goalMock := new(mocks.GoalServiceMock)
	goalMock.On("GetByUser", "alice").Return([]*models.Goal{
		{ID: 1, Period: models.GoalPeriodDay, Direction: models.GoalAtLeast, TargetSeconds: 60, Weekdays: models.GoalEveryDay},
	}, nil)
	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, (*models.Filters)(nil), (*time.Duration)(nil), false).
		Return(&models.Summary{}, nil)
	heartbeatMock := new(mocks.HeartbeatServiceMock)
	heartbeatMock.On("GetFirstByUser", user).Return(time.Now().In(user.TZ()).AddDate(0, 0, -2), nil)
	sut := NewGoalsHandler(goalMock, summaryMock, heartbeatMock)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/goals", user))

	resp := decode[goalsResponse](t, rec)
	if assert.Len(t, resp.Goals, 1) {
		assert.Len(t, resp.Goals[0].Progress.History, 3, "the first day, yesterday and today")
	}
}
