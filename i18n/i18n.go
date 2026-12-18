// Package i18n translates the texts the server renders itself: the server-rendered
// pages (landing, login, sign-up, password reset, imprint, setup) and the messages the
// ui api sends to the app. The app has its own catalogue in frontend/src/i18n.
//
// The English text is the key, the way gettext works. A text without a German entry
// falls back to English, and messages built in Go code (flash messages, api responses)
// get translated where they are rendered, so the handlers that produce them stay as
// they are upstream.
package i18n

import (
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
)

type Lang string

const (
	EN Lang = "en"
	DE Lang = "de"
)

// CookieName holds the language chosen in the app's settings. The app keeps the choice
// in localStorage and mirrors it into this cookie so the server can see it.
const CookieName = "kanutime_language"

func parse(value string) (Lang, bool) {
	primary, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(value)), "-")
	switch Lang(primary) {
	case EN:
		return EN, true
	case DE:
		return DE, true
	}
	return "", false
}

// FromRequest picks the language: the choice made in the app first, then the browser's
// Accept-Language, then English.
func FromRequest(r *http.Request) Lang {
	if cookie, err := r.Cookie(CookieName); err == nil {
		if lang, ok := parse(cookie.Value); ok {
			return lang
		}
	}
	return fromAcceptLanguage(r.Header.Get("Accept-Language"))
}

func fromAcceptLanguage(header string) Lang {
	type weighted struct {
		tag string
		q   float64
	}
	var tags []weighted
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		if value, found := strings.CutPrefix(strings.TrimSpace(params), "q="); found {
			if parsed, err := strconv.ParseFloat(value, 64); err == nil {
				q = parsed
			}
		}
		tags = append(tags, weighted{tag: tag, q: q})
	}
	sort.SliceStable(tags, func(i, j int) bool { return tags[i].q > tags[j].q })
	for _, t := range tags {
		if lang, ok := parse(t.tag); ok && t.q > 0 {
			return lang
		}
	}
	return EN
}

func lookup(lang Lang, text string) (string, bool) {
	if lang == DE {
		if translation, ok := de[text]; ok {
			return translation, true
		}
	}
	return text, false
}

// T translates text and replaces {key} placeholders with the given key/value pairs.
func T(lang Lang, text string, args ...string) string {
	translation, _ := lookup(lang, text)
	return replace(translation, args, func(s string) string { return s })
}

// HTML is T for texts that contain markup, such as a sentence with a link in it. The
// markup comes from the catalogue, which is code; the values are escaped.
func HTML(lang Lang, text string, args ...string) template.HTML {
	translation, _ := lookup(lang, text)
	return template.HTML(replace(translation, args, template.HTMLEscapeString))
}

// Message translates a message produced in Go code. English messages are lower case in
// the code and are capitalised for display, as the pages always did; translations are
// shown as written.
func Message(lang Lang, text string) string {
	if translation, ok := lookup(lang, text); ok {
		return translation
	}
	return strutil.Capitalize(text)
}

func replace(text string, args []string, escape func(string) string) string {
	for i := 0; i+1 < len(args); i += 2 {
		text = strings.ReplaceAll(text, "{"+args[i]+"}", escape(args[i+1]))
	}
	return text
}
