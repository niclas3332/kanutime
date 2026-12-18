package ui

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/i18n"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
)

// fakeImporter stands in for WakaTime. The import runs until the test closes stream.
type fakeImporter struct {
	stream  chan *models.Heartbeat
	calls   atomic.Int32
	explode bool // panic instead of importing
}

func (f *fakeImporter) Validate(*models.User) error { return nil }

func (f *fakeImporter) Import(user *models.User, _, _ time.Time) (<-chan *models.Heartbeat, error) {
	return f.ImportAll(user)
}

func (f *fakeImporter) ImportAll(*models.User) (<-chan *models.Heartbeat, error) {
	f.calls.Add(1)
	if f.explode {
		panic("importer exploded")
	}
	return f.stream, nil
}

type importEnv struct {
	sut         *SettingsHandler
	importer    *fakeImporter
	users       *mocks.UserServiceMock
	summaries   *mocks.SummaryServiceMock
	aggregation *mocks.AggregationServiceMock
	// regenerated receives once per AggregateSummaries call.
	regenerated chan struct{}
}

func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	cfg := config.Empty()
	cfg.Env = "dev" // no waiting time between two imports
	cfg.App.ImportEnabled = true
	cfg.App.ImportBatchSize = 10

	importer := &fakeImporter{stream: make(chan *models.Heartbeat)}

	heartbeats := new(mocks.HeartbeatServiceMock)
	heartbeats.On("CountByUser", mock.Anything).Return(int64(0), nil)
	heartbeats.On("GetLatestByOriginAndUser", mock.Anything, mock.Anything).Return((*models.Heartbeat)(nil), nil)
	heartbeats.On("InsertBatch", mock.Anything).Return(nil)
	heartbeats.On("DeleteByUser", mock.Anything).Return(nil)
	durations := new(mocks.DurationServiceMock)
	durations.On("DeleteByUser", mock.Anything).Return(nil)
	keyValues := new(mocks.KeyValueServiceMock)
	keyValues.On("PutString", mock.Anything).Return(nil)

	regenerated := make(chan struct{}, 8)
	aggregation := new(mocks.AggregationServiceMock)
	aggregation.On("IsLocked", "alice").Return(false)
	aggregation.On("AggregateSummaries", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { regenerated <- struct{}{} }).
		Return(nil)
	summaries := new(mocks.SummaryServiceMock)
	summaries.On("DeleteByUser", "alice").Return(nil)
	users := new(mocks.UserServiceMock)

	sut := &SettingsHandler{
		config:          cfg,
		userSrvc:        users,
		heartbeatSrvc:   heartbeats,
		durationSrvc:    durations,
		summarySrvc:     summaries,
		aggregationSrvc: aggregation,
		keyValueSrvc:    keyValues,
		importerFor:     func(string, bool) wakatimeImporter { return importer },
	}
	return &importEnv{sut: sut, importer: importer, users: users, summaries: summaries, aggregation: aggregation, regenerated: regenerated}
}

// importUser is connected to WakaTime and has data already, so the import does not
// touch the has_data flag.
func importUser() *models.User {
	user := testUser()
	user.WakatimeApiKey = "waka-key"
	user.HasData = true
	return user
}

func germanRequest(r *http.Request) *http.Request {
	r.AddCookie(&http.Cookie{Name: i18n.CookieName, Value: "de"})
	return r
}

// An import ends with a full regeneration of the summaries, so it may not start while
// another regeneration or a deletion of the user's data runs.
func TestWakatimeImport_ConflictsWhileTheDataIsBusy(t *testing.T) {
	env := newImportEnv(t)
	require.True(t, env.sut.lockAggregation("alice"))

	rec := httptest.NewRecorder()
	env.sut.ImportWakatime(rec, germanRequest(newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/import", `{}`, importUser())))

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "Es läuft schon ein Import, eine Neuberechnung oder eine Löschung. Bitte versuche es später noch einmal.", decode[errorResponse](t, rec).Error)
	assert.Never(t, func() bool { return env.importer.calls.Load() > 0 }, 100*time.Millisecond, 10*time.Millisecond, "no import may start")
}

// While an import runs, neither a regeneration nor a deletion of the data may start;
// once it is done, both are possible again.
func TestWakatimeImport_BlocksRegenerationAndDeletionUntilItIsDone(t *testing.T) {
	env := newImportEnv(t)
	user := importUser()

	rec := httptest.NewRecorder()
	env.sut.ImportWakatime(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/import", `{}`, user))
	require.Equal(t, http.StatusAccepted, rec.Code)
	require.Eventually(t, func() bool { return env.importer.calls.Load() == 1 }, time.Second, 5*time.Millisecond)

	rec = httptest.NewRecorder()
	env.sut.ClearData(rec, newJsonRequest(http.MethodPost, "/api/ui/data/clear", "", user))
	assert.Equal(t, http.StatusConflict, rec.Code, "no deletion while the import runs")

	rec = httptest.NewRecorder()
	env.sut.RegenerateSummaries(rec, newJsonRequest(http.MethodPost, "/api/ui/data/regenerate", "", user))
	assert.Equal(t, http.StatusConflict, rec.Code, "no regeneration while the import runs")

	close(env.importer.stream)
	select {
	case <-env.regenerated:
	case <-time.After(2 * time.Second):
		t.Fatal("the import did not regenerate the summaries")
	}
	assert.Eventually(t, func() bool {
		if env.sut.lockAggregation("alice") {
			env.sut.unlockAggregation("alice")
			return true
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "the lock is released after the import")
}

// The nightly aggregation holds the service lock. Deleting the summaries then would
// leave the user without any, because the aggregation refuses to run.
func TestSettings_RegenerationDeletesNothingWhileTheNightlyRunHoldsTheLock(t *testing.T) {
	aggregation := new(mocks.AggregationServiceMock)
	aggregation.On("IsLocked", "alice").Return(true)
	aggregation.On("AggregateSummaries", mock.Anything, mock.Anything).Return(services.ErrAggregationInProgress)
	summaries := new(mocks.SummaryServiceMock)
	summaries.On("DeleteByUser", "alice").Return(nil)
	sut := &SettingsHandler{config: config.Get(), aggregationSrvc: aggregation, summarySrvc: summaries}

	err := sut.regenerateSummaries(testUser())

	assert.Error(t, err)
	summaries.AssertNotCalled(t, "DeleteByUser", mock.Anything)
}

// The nightly run can take the lock between the check and the aggregation. The
// summaries are deleted by then, so the regeneration waits for the nightly run and
// builds them again instead of giving up.
func TestSettings_RegenerationTriesAgainWhenTheNightlyRunWinsTheRace(t *testing.T) {
	previous := aggregationRetryInterval
	aggregationRetryInterval = time.Millisecond
	t.Cleanup(func() { aggregationRetryInterval = previous })

	aggregation := new(mocks.AggregationServiceMock)
	aggregation.On("IsLocked", "alice").Return(false).Once()
	aggregation.On("IsLocked", "alice").Return(true).Twice()
	aggregation.On("IsLocked", "alice").Return(false)
	aggregation.On("AggregateSummaries", mock.Anything, mock.Anything).Return(services.ErrAggregationInProgress).Once()
	aggregation.On("AggregateSummaries", mock.Anything, mock.Anything).Return(nil).Once()
	summaries := new(mocks.SummaryServiceMock)
	summaries.On("DeleteByUser", "alice").Return(nil)
	sut := &SettingsHandler{config: config.Get(), aggregationSrvc: aggregation, summarySrvc: summaries}

	err := sut.regenerateSummaries(testUser())

	assert.NoError(t, err)
	aggregation.AssertNumberOfCalls(t, "AggregateSummaries", 2)
	summaries.AssertNumberOfCalls(t, "DeleteByUser", 2)
}

// The import holds the user as loaded when it started, minutes earlier. Writing that
// copy back would undo changes made meanwhile (a new API key, password, time zone), so
// only the has_data flag is set.
func TestWakatimeImport_SetsOnlyTheHasDataFlag(t *testing.T) {
	env := newImportEnv(t)
	env.users.On("Update", mock.Anything).Return(testUser(), nil).Maybe()
	env.users.On("SetHasData", mock.Anything).Return(nil)
	user := importUser()
	user.HasData = false
	close(env.importer.stream)

	env.sut.runWakatimeImport(user, env.importer, "last_import_success_alice")

	env.users.AssertNotCalled(t, "Update", mock.Anything)
	env.users.AssertCalled(t, "SetHasData", user)
}

// lockIsFree tells whether a new job could take the user's data lock.
func (env *importEnv) lockIsFree() bool {
	if env.sut.lockAggregation("alice") {
		env.sut.unlockAggregation("alice")
		return true
	}
	return false
}

// A panic in a background job must neither take the server down nor keep the user's
// data locked until the next restart.
func TestSettings_PanickingRegenerationReleasesTheLock(t *testing.T) {
	env := newImportEnv(t)
	env.summaries.ExpectedCalls = nil
	env.summaries.On("DeleteByUser", "alice").Run(func(mock.Arguments) { panic("database exploded") }).Return(nil)

	rec := httptest.NewRecorder()
	env.sut.RegenerateSummaries(rec, newJsonRequest(http.MethodPost, "/api/ui/data/regenerate", "", importUser()))

	require.Equal(t, http.StatusAccepted, rec.Code)
	assert.Eventually(t, env.lockIsFree, 2*time.Second, 5*time.Millisecond)
}

func TestSettings_PanickingDataDeletionReleasesTheLock(t *testing.T) {
	env := newImportEnv(t)
	env.summaries.ExpectedCalls = nil
	env.summaries.On("DeleteByUser", "alice").Run(func(mock.Arguments) { panic("database exploded") }).Return(nil)

	rec := httptest.NewRecorder()
	env.sut.ClearData(rec, newJsonRequest(http.MethodPost, "/api/ui/data/clear", "", importUser()))

	require.Equal(t, http.StatusAccepted, rec.Code)
	assert.Eventually(t, env.lockIsFree, 2*time.Second, 5*time.Millisecond)
}

func TestWakatimeImport_PanickingImportReleasesTheLock(t *testing.T) {
	env := newImportEnv(t)
	env.importer.explode = true

	rec := httptest.NewRecorder()
	env.sut.ImportWakatime(rec, newJsonRequest(http.MethodPost, "/api/ui/integrations/wakatime/import", `{}`, importUser()))

	require.Equal(t, http.StatusAccepted, rec.Code)
	require.Eventually(t, func() bool { return env.importer.calls.Load() == 1 }, time.Second, 5*time.Millisecond)
	assert.Eventually(t, env.lockIsFree, 2*time.Second, 5*time.Millisecond)
}
