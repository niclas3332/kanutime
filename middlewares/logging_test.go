package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoggingMiddleware_LoggableURI(t *testing.T) {
	testCases := []struct {
		name        string
		uri         string
		logQuery    bool
		expectedURI string
	}{
		{
			name:        "redacts api key",
			uri:         "/api/summary?api_key=z5uig69cn9ut93n&project=wakapi",
			logQuery:    true,
			expectedURI: "/api/summary?api_key=REDACTED&project=wakapi",
		},
		{
			name:        "redacts oauth code",
			uri:         "/oauth/wakatime?code=abc123&state=s0m3",
			logQuery:    true,
			expectedURI: "/oauth/wakatime?code=REDACTED&state=s0m3",
		},
		{
			name:        "keeps innocuous query parameters",
			uri:         "/api/summary?page=2&page_size=10",
			logQuery:    true,
			expectedURI: "/api/summary?page=2&page_size=10",
		},
		{
			name:        "omits query string entirely if disabled",
			uri:         "/api/summary?api_key=z5uig69cn9ut93n&project=wakapi",
			logQuery:    false,
			expectedURI: "/api/summary",
		},
		{
			name:        "logs plain path if there is no query string",
			uri:         "/api/summary",
			logQuery:    true,
			expectedURI: "/api/summary",
		},
		{
			name:        "handles missing query value",
			uri:         "/api/summary?api_key",
			logQuery:    true,
			expectedURI: "/api/summary?api_key=REDACTED",
		},
		{
			name:        "masks the token of a shareable url",
			uri:         "/s/Ab3_x-9QzLmN0pR.svg?theme=dark&api_key=z5uig69cn9ut93n",
			logQuery:    true,
			expectedURI: "/s/****.svg?theme=dark&api_key=REDACTED",
		},
		{
			name:        "masks the token of a shareable page without extension",
			uri:         "/s/Ab3_x-9QzLmN0pR",
			logQuery:    false,
			expectedURI: "/s/****",
		},
		{
			name:        "keeps other paths that only start like a shareable",
			uri:         "/summary/s/abc",
			logQuery:    true,
			expectedURI: "/summary/s/abc",
		},
		{
			name:        "handles malformed query string",
			uri:         "/api/summary?%zz=1&api_key=z5uig69cn9ut93n",
			logQuery:    true,
			expectedURI: "/api/summary?%zz=1&api_key=REDACTED",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotURI string

			h := NewLoggingMiddleware(func(_ string, args ...interface{}) {
				for i := 0; i < len(args)-1; i += 2 {
					if args[i] == "uri" {
						gotURI = args[i+1].(string)
					}
				}
			}, nil, tc.logQuery)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, tc.uri, nil)
			h.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, tc.expectedURI, gotURI)
		})
	}
}

func TestLoggingMiddleware_SkipsExcludedPrefixes(t *testing.T) {
	var called bool

	h := NewLoggingMiddleware(func(_ string, _ ...interface{}) {
		called = true
	}, []string{"/assets"}, true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.False(t, called)
}

func TestRedactRawQuery(t *testing.T) {
	assert.Equal(t, "api_key=REDACTED", redactRawQuery("api_key=z5uig69cn9ut93n"))
	assert.Equal(t, "api_key=REDACTED&api_key=REDACTED", redactRawQuery("api_key=a&api_key=b"))
	assert.Equal(t, "a=1&api_key=REDACTED", redactRawQuery("a=1&api_key=z5uig69cn9ut93n"))
	assert.Equal(t, "apikey=z5uig69cn9ut93n", redactRawQuery("apikey=z5uig69cn9ut93n"))
	assert.Equal(t, "api_key=REDACTED", redactRawQuery("api_key"))
}

func TestRedactPath(t *testing.T) {
	assert.Equal(t, "/s/****.svg", redactPath("/s/Ab3_x-9QzLmN0pR.svg"))
	assert.Equal(t, "/s/****.json", redactPath("/s/Ab3_x-9QzLmN0pR.json"))
	assert.Equal(t, "/s/****", redactPath("/s/Ab3_x-9QzLmN0pR"))
	assert.Equal(t, "/s/****/x", redactPath("/s/Ab3_x-9QzLmN0pR/x"))
	assert.Equal(t, "/s", redactPath("/s"))
	assert.Equal(t, "/s/", redactPath("/s/"))
	assert.Equal(t, "/settings", redactPath("/settings"))
	assert.Equal(t, "/api/summary", redactPath("/api/summary"))
}
