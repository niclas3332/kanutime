package i18n

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func requestWith(acceptLanguage string, cookie string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if acceptLanguage != "" {
		r.Header.Set("Accept-Language", acceptLanguage)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: cookie})
	}
	return r
}

func TestFromRequest_DefaultsToEnglish(t *testing.T) {
	assert.Equal(t, EN, FromRequest(requestWith("", "")))
	assert.Equal(t, EN, FromRequest(requestWith("fr-FR,fr;q=0.9", "")))
	assert.Equal(t, EN, FromRequest(requestWith("*", "")))
}

func TestFromRequest_UsesTheBrowserLanguage(t *testing.T) {
	assert.Equal(t, DE, FromRequest(requestWith("de-DE", "")))
	assert.Equal(t, DE, FromRequest(requestWith("de", "")))
	assert.Equal(t, DE, FromRequest(requestWith("fr-FR,de;q=0.8,en;q=0.5", "")))
	assert.Equal(t, EN, FromRequest(requestWith("en-US,en;q=0.9,de;q=0.8", "")))
	assert.Equal(t, DE, FromRequest(requestWith("en;q=0.4, DE-at;q=0.9", "")))
}

// The language picked in the app's settings wins over the browser.
func TestFromRequest_TheChosenLanguageWins(t *testing.T) {
	assert.Equal(t, EN, FromRequest(requestWith("de-DE", "en")))
	assert.Equal(t, DE, FromRequest(requestWith("en-US", "de")))
	// An unknown value is ignored rather than trusted.
	assert.Equal(t, DE, FromRequest(requestWith("de-DE", "xx")))
}

func TestT_EnglishIsTheSourceText(t *testing.T) {
	assert.Equal(t, "Log in", T(EN, "Log in"))
	assert.Equal(t, "Some text nobody translated", T(DE, "Some text nobody translated"))
}

func TestT_TranslatesToGerman(t *testing.T) {
	assert.Equal(t, "Anmelden", T(DE, "Log in"))
}

func TestT_ReplacesPlaceholders(t *testing.T) {
	assert.Equal(t, "Sign up to KanuTime", T(EN, "Sign up to {name}", "name", "KanuTime"))
	assert.Equal(t, "Bei KanuTime registrieren", T(DE, "Sign up to {name}", "name", "KanuTime"))
}

func TestHTML_EscapesValuesButNotTheMessage(t *testing.T) {
	out := string(HTML(EN, `First time? See the <a href="setup">setup instructions</a>. Hello {name}`, "name", "<b>x</b>"))

	assert.Contains(t, out, `<a href="setup">`)
	assert.Contains(t, out, "&lt;b&gt;x&lt;/b&gt;")
}

func TestMessage_CapitalizesEnglishLikeBefore(t *testing.T) {
	assert.Equal(t, "Invalid credentials", Message(EN, "invalid credentials"))
	assert.Equal(t, "Ungültige Zugangsdaten", Message(DE, "invalid credentials"))
	assert.Equal(t, "Something unknown", Message(DE, "something unknown"))
}

// templateTextPattern finds the literal first argument of t / tHTML calls in templates.
var templateTextPattern = regexp.MustCompile(`\{\{-?\s*(?:t|tHTML)\s+\$?\.?Lang\s+(?:"((?:[^"\\]|\\.)*)"|` + "`([^`]*)`" + `)`)

// uiMessagePattern finds literal messages the ui api sends to the app.
var uiMessagePattern = regexp.MustCompile(`respond(?:Error|Message)\(w, r, [^,]+, "((?:[^"\\]|\\.)*)"\)`)

// Every text a server page shows has a German version. Without this check a new
// English sentence would silently show up untranslated on a German page.
func TestCatalogue_EveryTemplateTextHasAGermanVersion(t *testing.T) {
	files, err := filepath.Glob("../views/*.tpl.html")
	assert.NoError(t, err)
	assert.NotEmpty(t, files)

	found := 0
	var missing []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		assert.NoError(t, err)
		for _, match := range templateTextPattern.FindAllStringSubmatch(string(data), -1) {
			found++
			text := strings.ReplaceAll(match[1], `\"`, `"`)
			if match[2] != "" {
				text = match[2]
			}
			if _, ok := de[text]; !ok {
				missing = append(missing, filepath.Base(file)+": "+text)
			}
		}
	}
	sort.Strings(missing)
	assert.Greater(t, found, 50, "the pattern found suspiciously few texts")
	assert.Empty(t, missing, "texts without a German version")
}

func TestCatalogue_EveryUiApiMessageHasAGermanVersion(t *testing.T) {
	files, err := filepath.Glob("../routes/api/ui/*.go")
	assert.NoError(t, err)

	found := 0
	var missing []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		assert.NoError(t, err)
		for _, match := range uiMessagePattern.FindAllStringSubmatch(string(data), -1) {
			found++
			if _, ok := de[match[1]]; !ok {
				missing = append(missing, filepath.Base(file)+": "+match[1])
			}
		}
	}
	sort.Strings(missing)
	assert.Greater(t, found, 50, "the pattern found suspiciously few messages")
	assert.Empty(t, missing, "ui api messages without a German version")
}

// serverMessagePattern finds literal messages the server pages show after a form post
// or a redirect (the red and green boxes).
var serverMessagePattern = regexp.MustCompile(`(?:WithError|SetError\(r, w,|SetSuccess\(r, w,|WithRedirectErrorMessage)\(?\s*"((?:[^"\\]|\\.)*)"\)`)

func TestCatalogue_EveryServerPageMessageHasAGermanVersion(t *testing.T) {
	files, err := filepath.Glob("../routes/*.go")
	assert.NoError(t, err)

	found := 0
	var missing []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		assert.NoError(t, err)
		for _, match := range serverMessagePattern.FindAllStringSubmatch(string(data), -1) {
			found++
			if _, ok := de[match[1]]; !ok {
				missing = append(missing, filepath.Base(file)+": "+match[1])
			}
		}
	}
	sort.Strings(missing)
	assert.Greater(t, found, 20, "the pattern found suspiciously few messages")
	assert.Empty(t, missing, "server page messages without a German version")
}

// Placeholders in a German text must be the same as in the English source, or a value
// silently disappears from the page.
func TestCatalogue_PlaceholdersMatch(t *testing.T) {
	placeholder := regexp.MustCompile(`\{[a-z]+\}`)
	for source, translation := range de {
		expected := placeholder.FindAllString(source, -1)
		actual := placeholder.FindAllString(translation, -1)
		sort.Strings(expected)
		sort.Strings(actual)
		assert.Equal(t, expected, actual, "placeholders differ for %q", source)
	}
}
