package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
)

// filterTestHeartbeats are six minutes on one project, one heartbeat per minute: three on master, three on dev.
func filterTestHeartbeats(user *models.User) []*models.Heartbeat {
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	heartbeat := func(minute int, branch, entity string) *models.Heartbeat {
		return &models.Heartbeat{
			UserID:   user.ID,
			User:     user,
			Project:  "kanu",
			Language: "Go",
			Branch:   branch,
			Entity:   entity,
			Time:     models.CustomTime(start.Add(time.Duration(minute) * time.Minute)),
		}
	}
	return []*models.Heartbeat{
		heartbeat(0, "master", "/src/a.go"), // master 0:00 - 2:00
		heartbeat(1, "master", "/src/b.go"),
		heartbeat(2, "dev", "/src/b.go"), // dev 2:00 - 5:00
		heartbeat(3, "dev", "/src/b.go"),
		heartbeat(4, "dev", "/src/b.go"),
		heartbeat(5, "master", "/src/a.go"), // master 5:00 - 6:00
		heartbeat(6, "master", "/src/a.go"),
	}
}

func heartbeatStream(heartbeats []*models.Heartbeat) chan *models.Heartbeat {
	c := make(chan *models.Heartbeat)
	go func() {
		defer close(c)
		for _, h := range heartbeats {
			c <- h
		}
	}()
	return c
}

// newWiredSummaryHandler builds the summary endpoint on the real summary and duration
// services. Only storage and the user's settings are mocked, so the request runs
// through the same filtering as in production.
func newWiredSummaryHandler(user *models.User) *SummaryHandler {
	heartbeats := filterTestHeartbeats(user)

	heartbeatMock := new(mocks.HeartbeatServiceMock)
	// one stream for the filtered summary, one for the unfiltered one (filter options)
	heartbeatMock.On("StreamAllWithinExcludingHeartbeats", mock.Anything, mock.Anything, user, mock.Anything).Return(heartbeatStream(heartbeats), nil).Once()
	heartbeatMock.On("StreamAllWithinExcludingHeartbeats", mock.Anything, mock.Anything, user, mock.Anything).Return(heartbeatStream(heartbeats), nil).Once()
	heartbeatMock.On("GetEntitySetByUser", models.SummaryProject, user.ID).Return([]string{"kanu"}, nil)
	heartbeatMock.On("GetFirstByUser", user).Return(heartbeats[0].Time.T(), nil)

	durationRepoMock := new(mocks.DurationRepositoryMock)
	durationRepoMock.On("GetAllWithinByFilters", mock.Anything, mock.Anything, user, mock.Anything).Return([]*models.Duration{}, nil)
	languageMappingMock := new(mocks.LanguageMappingServiceMock)
	languageMappingMock.On("ResolveByUser", user.ID).Return(map[string]string{}, nil)

	summaryRepoMock := new(mocks.SummaryRepositoryMock)
	summaryRepoMock.On("GetByUserWithin", user, mock.Anything, mock.Anything).Return([]*models.Summary{}, nil)

	aliasMock := new(mocks.AliasServiceMock)
	aliasMock.On("InitializeUser", user.ID).Return(nil)
	aliasMock.On("GetByUserAndKeyAndType", user.ID, mock.Anything, mock.Anything).Return([]*models.Alias{}, nil)
	for _, key := range []string{"kanu", "Go", "master", "dev", "/src/a.go", "/src/b.go", models.UnknownSummaryKey} {
		aliasMock.On("GetAliasOrDefault", user.ID, mock.Anything, key).Return(key, nil)
	}
	labelMock := new(mocks.ProjectLabelServiceMock)
	labelMock.On("GetByUser", user.ID).Return([]*models.ProjectLabel{}, nil)

	durationSrvc := services.NewDurationService(durationRepoMock, heartbeatMock, new(mocks.UserServiceMock), languageMappingMock)
	summarySrvc := services.NewSummaryService(summaryRepoMock, heartbeatMock, durationSrvc, aliasMock, labelMock)
	return NewSummaryHandler(summarySrvc, durationSrvc, aliasMock, heartbeatMock)
}

func secondsOf(items []summaryItemDTO, key string) float64 {
	for _, item := range items {
		if item.Key == key {
			return item.Seconds
		}
	}
	return 0
}

// A branch filter on a project returns only that branch's time. It used to return
// the time of all branches, because the live path ignored the branch filter.
func TestSummary_BranchFilterOnAProjectCountsOnlyThatBranch(t *testing.T) {
	user := testUser()
	sut := newWiredSummaryHandler(user)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/summary?interval=any&project=kanu&branch=master", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[summaryResponse](t, rec)
	assert.Equal(t, 180.0, secondsOf(resp.Summary.Projects, "kanu"))
	assert.Equal(t, 180.0, secondsOf(resp.Summary.Branches, "master"))
	assert.Zero(t, secondsOf(resp.Summary.Branches, "dev"))
	// the filter options still come from the unfiltered summary
	assert.Equal(t, []string{"kanu"}, resp.AvailableFilters.Projects)
}

// Without a branch filter, the project's time spans all branches, as before.
func TestSummary_ProjectFilterCountsAllBranches(t *testing.T) {
	user := testUser()
	sut := newWiredSummaryHandler(user)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/summary?interval=any&project=kanu", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[summaryResponse](t, rec)
	assert.Equal(t, 360.0, secondsOf(resp.Summary.Projects, "kanu"))
	assert.Equal(t, 180.0, secondsOf(resp.Summary.Branches, "master"))
	assert.Equal(t, 180.0, secondsOf(resp.Summary.Branches, "dev"))
}

// A file filter on a project returns only that file's time.
func TestSummary_EntityFilterOnAProjectCountsOnlyThatFile(t *testing.T) {
	user := testUser()
	sut := newWiredSummaryHandler(user)

	rec := httptest.NewRecorder()
	sut.Get(rec, newRequest("/api/ui/summary?interval=any&project=kanu&entity=%2Fsrc%2Fa.go", user))

	assert.Equal(t, http.StatusOK, rec.Code)
	resp := decode[summaryResponse](t, rec)
	// /src/a.go: 0:00 - 1:00 and 5:00 - 6:00
	assert.Equal(t, 120.0, secondsOf(resp.Summary.Projects, "kanu"))
	assert.Equal(t, 120.0, secondsOf(resp.Summary.Entities, "/src/a.go"))
	assert.Zero(t, secondsOf(resp.Summary.Entities, "/src/b.go"))
}
