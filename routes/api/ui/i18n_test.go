package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/i18n"
)

// The app shows the api's messages as they are, so they come in the app's language.
func TestMessages_FollowTheLanguageOfTheApp(t *testing.T) {
	german := newRequest("/api/ui/goals", nil)
	german.AddCookie(&http.Cookie{Name: i18n.CookieName, Value: "de"})

	rec := httptest.NewRecorder()
	respondMessage(rec, german, http.StatusOK, "Goal deleted.")
	assert.Equal(t, "Ziel gelöscht.", decode[messageResponse](t, rec).Message)

	rec = httptest.NewRecorder()
	respondError(rec, german, http.StatusNotFound, "goal not found")
	assert.Equal(t, "Ziel nicht gefunden.", decode[errorResponse](t, rec).Error)
}

func TestMessages_StayEnglishWithoutAChoice(t *testing.T) {
	rec := httptest.NewRecorder()
	respondMessage(rec, newRequest("/api/ui/goals", nil), http.StatusOK, "Goal deleted.")

	assert.Equal(t, "Goal deleted.", decode[messageResponse](t, rec).Message)
}

// A message without a German entry (e.g. one with a value built in) stays readable.
func TestMessages_UnknownTextsStayEnglish(t *testing.T) {
	german := newRequest("/api/ui/goals", nil)
	german.Header.Set("Accept-Language", "de")

	rec := httptest.NewRecorder()
	respondError(rec, german, http.StatusBadRequest, "invalid request body: unexpected EOF")

	assert.Equal(t, "invalid request body: unexpected EOF", decode[errorResponse](t, rec).Error)
}
