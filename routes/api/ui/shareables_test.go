package ui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/repositories"
	"github.com/muety/wakapi/services"
)

// shareFixture wires the shareable handlers to a real sqlite-backed service, so token
// hashing, regeneration and deletion run through the same code as in production. The
// data side (summaries, AI stats) is mocked.
type shareFixture struct {
	srvc     *services.ShareableService
	users    *mocks.UserServiceMock
	summary  *mocks.SummaryServiceMock
	ai       *mocks.AIStatsServiceMock
	owner    *ShareablesHandler
	public   *PublicShareablesHandler
	router   *chi.Mux
	alice    *models.User
	bob      *models.User
	aliceSum *models.Summary
}

func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "shareables_test.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}, &models.Shareable{}))
	require.NoError(t, db.Create(&models.User{ID: "alice"}).Error)
	require.NoError(t, db.Create(&models.User{ID: "bob"}).Error)

	f := &shareFixture{
		srvc:    services.NewShareableService(repositories.NewShareableRepository(db)),
		users:   new(mocks.UserServiceMock),
		summary: new(mocks.SummaryServiceMock),
		ai:      new(mocks.AIStatsServiceMock),
		alice:   testUser(),
		bob:     &models.User{ID: "bob", Location: "UTC"},
		aliceSum: &models.Summary{
			UserID: "alice",
			Projects: models.SummaryItems{
				{Type: models.SummaryProject, Key: "secret-client-project", Total: 7200},
				{Type: models.SummaryProject, Key: "kanu", Total: 3600},
			},
			Languages: models.SummaryItems{
				{Type: models.SummaryLanguage, Key: "Go", Total: 9000},
				{Type: models.SummaryLanguage, Key: "TypeScript", Total: 1800},
			},
		},
	}
	f.users.On("GetUserById", "alice").Return(f.alice, nil)
	f.users.On("GetUserById", "bob").Return(f.bob, nil)
	f.summary.On("Aliased", mock.Anything, mock.Anything, f.alice, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(f.aliceSum, nil)
	f.ai.On("Retrieve", f.alice, mock.Anything, mock.Anything).Return([]*models.AIStatsDaily{
		{UserID: "alice", Project: "kanu", Agent: "claude-code", Model: "opus", ModelVersion: "5.5", AILinesAdded: 300, HumanLinesAdded: 100, PromptCount: 12, AIInputTokens: 1_000_000, AICachedInputTokens: 2_000_000, AIOutputTokens: 500_000},
	}, []*models.AISessionDaily{{UserID: "alice", Project: "kanu", SessionID: "s1"}}, nil)
	f.ai.On("Prices").Return(models.AIPriceTable{"opus": {"5.5": {Input: 15, CachedInput: 1.5, Output: 75}}})
	f.ai.On("EarliestCachedTokenDay", f.alice).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)
	heartbeats := new(mocks.HeartbeatServiceMock)
	heartbeats.On("GetFirstByUser", mock.Anything).Return(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil)

	renderer := NewShareRenderer(f.summary, f.ai, heartbeats, mocks.NewStaticBrandingServiceMock(&models.Branding{InstanceName: "KanuTime", BadgeLabel: "kanutime", BadgeColor: "ffc53d"}))
	f.owner = NewShareablesHandler(f.srvc, f.users, renderer)
	f.public = NewPublicShareablesHandler(f.srvc, f.users, renderer)
	f.router = chi.NewRouter()
	f.public.RegisterRoutes(f.router)
	return f
}

// create makes a shareable for alice through the owner api and returns its public path.
func (f *shareFixture) create(t *testing.T, body string) (shareableTokenResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	f.owner.Create(rec, jsonRequest(http.MethodPost, "/api/ui/shareables", body, f.alice))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	resp := decode[shareableTokenResponse](t, rec)
	return resp, resp.Path
}

// get fetches a public url without any session, the way a readme or a browser does.
func (f *shareFixture) get(path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestShareables_CreateShowsTheTokenOnce(t *testing.T) {
	f := newShareFixture(t)
	created, path := f.create(t, `{"kind":"languages","config":{"interval":"last_30_days"}}`)

	assert.True(t, models.IsShareableTokenFormat(created.Token))
	assert.Equal(t, "/s/"+created.Token+".svg", path)
	assert.True(t, created.Item.Enabled)

	rec := httptest.NewRecorder()
	f.owner.List(rec, newRequest("/api/ui/shareables", f.alice))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), created.Token)
	assert.NotContains(t, rec.Body.String(), models.HashShareableToken(created.Token))
	list := decode[shareablesResponse](t, rec)
	require.Len(t, list.Items, 1)
	assert.Equal(t, models.ShareableLanguages, list.Items[0].Kind)
}

func TestShareables_CreateRejectsInvalidInput(t *testing.T) {
	f := newShareFixture(t)
	for _, body := range []string{
		`{"kind":"secrets","config":{}}`,
		`{"kind":"badge","config":{"color":"red;x"}}`,
		`{"kind":"weekly","config":{"interval":"year"}}`,
		`{"kind":"badge","config":{},"user_id":"bob"}`,
	} {
		rec := httptest.NewRecorder()
		f.owner.Create(rec, jsonRequest(http.MethodPost, "/api/ui/shareables", body, f.alice))
		assert.Equal(t, http.StatusBadRequest, rec.Code, body)
	}
}

func TestShareables_SomeoneElsesShareableIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	created, _ := f.create(t, `{"kind":"badge","config":{}}`)
	id := uintToString(created.Item.ID)

	rec := httptest.NewRecorder()
	f.owner.Update(rec, withURLParam(jsonRequest(http.MethodPut, "/api/ui/shareables/"+id, `{"enabled":false,"config":{}}`, f.bob), "id", id))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	f.owner.Regenerate(rec, withURLParam(jsonRequest(http.MethodPost, "/api/ui/shareables/"+id+"/token", "", f.bob), "id", id))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = httptest.NewRecorder()
	f.owner.Delete(rec, withURLParam(jsonRequest(http.MethodDelete, "/api/ui/shareables/"+id, "", f.bob), "id", id))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	assert.Equal(t, http.StatusOK, f.get("/s/"+created.Token+".svg").Code, "still alive")
}

func TestPublicShareable_WrongTokenIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	f.create(t, `{"kind":"badge","config":{}}`)
	other, _ := models.NewShareableToken()

	for _, path := range []string{"/s/" + other + ".svg", "/s/nonsense.svg", "/s/" + other, "/s/..%2F.svg"} {
		rec := f.get(path)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"), path)
	}
}

func TestPublicShareable_WrongSuffixIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	created, _ := f.create(t, `{"kind":"badge","config":{}}`)

	assert.Equal(t, http.StatusOK, f.get("/s/"+created.Token+".svg").Code)
	assert.Equal(t, http.StatusNotFound, f.get("/s/"+created.Token+".json").Code)
	assert.Equal(t, http.StatusNotFound, f.get("/s/"+created.Token).Code)
}

func TestPublicShareable_DisabledIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	created, path := f.create(t, `{"kind":"projects","config":{}}`)
	require.Equal(t, http.StatusOK, f.get(path).Code)

	id := uintToString(created.Item.ID)
	rec := httptest.NewRecorder()
	f.owner.Update(rec, withURLParam(jsonRequest(http.MethodPut, "/api/ui/shareables/"+id, `{"enabled":false,"config":{}}`, f.alice), "id", id))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	assert.Equal(t, http.StatusNotFound, f.get(path).Code)
}

func TestPublicShareable_RegeneratedOldTokenIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	created, oldPath := f.create(t, `{"kind":"json","config":{}}`)
	require.Equal(t, http.StatusOK, f.get(oldPath).Code)

	id := uintToString(created.Item.ID)
	rec := httptest.NewRecorder()
	f.owner.Regenerate(rec, withURLParam(jsonRequest(http.MethodPost, "/api/ui/shareables/"+id+"/token", "", f.alice), "id", id))
	require.Equal(t, http.StatusOK, rec.Code)
	regenerated := decode[shareableTokenResponse](t, rec)

	assert.NotEqual(t, created.Token, regenerated.Token)
	assert.Equal(t, http.StatusNotFound, f.get(oldPath).Code)
	assert.Equal(t, http.StatusOK, f.get(regenerated.Path).Code)
}

func TestPublicShareable_DeletedIsNotFound(t *testing.T) {
	f := newShareFixture(t)
	created, path := f.create(t, `{"kind":"json","config":{}}`)

	id := uintToString(created.Item.ID)
	rec := httptest.NewRecorder()
	f.owner.Delete(rec, withURLParam(jsonRequest(http.MethodDelete, "/api/ui/shareables/"+id, "", f.alice), "id", id))
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Equal(t, http.StatusNotFound, f.get(path).Code)
}

func TestPublicShareable_CostOnlyWhenSelected(t *testing.T) {
	f := newShareFixture(t)

	_, withoutCost := f.create(t, `{"kind":"json","config":{"ai_figures":["share","tokens"]}}`)
	body := f.get(withoutCost).Body.String()
	assert.Contains(t, body, `"share"`)
	assert.NotContains(t, body, "cost")

	_, withCost := f.create(t, `{"kind":"json","config":{"ai_figures":["share","cost"]}}`)
	assert.Contains(t, f.get(withCost).Body.String(), `"cost_usd"`)

	_, cardWithout := f.create(t, `{"kind":"ai","config":{"ai_figures":["share","lines","prompts"]}}`)
	card := f.get(cardWithout).Body.String()
	assert.NotContains(t, card, "AI cost")
	assert.NotContains(t, card, "$")

	_, cardWith := f.create(t, `{"kind":"ai","config":{"ai_figures":["cost"]}}`)
	card = f.get(cardWith).Body.String()
	assert.Contains(t, card, "AI cost")
	assert.Contains(t, card, "$")
}

// A shareable shows its own data only: no project names unless picked, and nothing of
// the account (username, other users).
func TestPublicShareable_LeaksNothingElse(t *testing.T) {
	f := newShareFixture(t)

	_, jsonPath := f.create(t, `{"kind":"json","config":{"show_languages":true}}`)
	body := f.get(jsonPath).Body.String()
	assert.Contains(t, body, "TypeScript")
	assert.NotContains(t, body, "secret-client-project")
	assert.NotContains(t, body, "alice")
	assert.NotContains(t, body, `"ai"`)

	_, profilePath := f.create(t, `{"kind":"profile","config":{"show_languages":true}}`)
	rec := f.get(profilePath)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.NotContains(t, rec.Body.String(), "secret-client-project")
	assert.NotContains(t, rec.Body.String(), "alice")

	_, weeklyPath := f.create(t, `{"kind":"weekly","config":{}}`)
	assert.NotContains(t, f.get(weeklyPath).Body.String(), "secret-client-project")
}

func TestPublicShareable_HeadersAndNoSession(t *testing.T) {
	f := newShareFixture(t)
	_, path := f.create(t, `{"kind":"languages","config":{}}`)

	rec := f.get(path)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/svg+xml; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=900", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "default-src 'none'")
	assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
	assert.Empty(t, rec.Header().Get("Set-Cookie"))
	assert.True(t, strings.HasPrefix(rec.Body.String(), "<svg"))
}

func TestPublicShareable_ThemeOverride(t *testing.T) {
	f := newShareFixture(t)
	_, path := f.create(t, `{"kind":"languages","config":{"theme":"dark"}}`)

	assert.Contains(t, f.get(path).Body.String(), sharePalettes[models.ShareableThemeDark].Bg)
	assert.Contains(t, f.get(path+"?theme=light").Body.String(), sharePalettes[models.ShareableThemeLight].Bg)
	assert.Contains(t, f.get(path+"?theme=bogus").Body.String(), sharePalettes[models.ShareableThemeDark].Bg)
}

func TestShareables_PublicApiSwitch(t *testing.T) {
	f := newShareFixture(t)
	user := testUser()
	f.users.On("Update", mock.MatchedBy(func(u *models.User) bool { return u.ID == "alice" && u.PublicApiDisabled })).Return(user, nil)

	rec := httptest.NewRecorder()
	f.owner.UpdatePublicApi(rec, jsonRequest(http.MethodPut, "/api/ui/shareables/public-api", `{"enabled":false}`, user))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, user.PublicApiDisabled)
	f.users.AssertCalled(t, "Update", user)
	assert.Equal(t, false, decode[publicApiResponse](t, rec).PublicApi)
}

func TestShareables_PreviewRendersADraft(t *testing.T) {
	f := newShareFixture(t)

	preview := func(kind, config string) *httptest.ResponseRecorder {
		query := url.Values{"kind": {kind}, "config": {config}, "theme": {"light"}}
		rec := httptest.NewRecorder()
		f.owner.Preview(rec, newRequest("/api/ui/shareables/preview?"+query.Encode(), f.alice))
		return rec
	}

	rec := preview("projects", `{"limit":1}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "image/svg+xml; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Body.String(), "secret-client-project")
	assert.NotContains(t, rec.Body.String(), ">kanu<", "limit 1")

	assert.Equal(t, http.StatusBadRequest, preview("projects", `{"limit":99}`).Code)
	assert.Equal(t, http.StatusBadRequest, preview("secrets", `{}`).Code)
}

func uintToString(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}
