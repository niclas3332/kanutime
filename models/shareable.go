package models

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Shareable kinds. Each one is a single public view of a user's data, reachable only
// through its own secret url.
const (
	ShareableProfile     = "profile"
	ShareableActivity    = "activity"
	ShareableLanguages   = "languages"
	ShareableProjects    = "projects"
	ShareableWeekly      = "weekly"
	ShareableAI          = "ai"
	ShareableJSON        = "json"
	ShareableBadge       = "badge"
	ShareableShields     = "shields"
	ShareableReadmeStats = "readme_stats"
)

// Formats decide the url suffix: /s/{token} for html, /s/{token}.svg, /s/{token}.json.
const (
	ShareableFormatHTML = "html"
	ShareableFormatSVG  = "svg"
	ShareableFormatJSON = "json"
)

const (
	ShareableThemeDark  = "dark"
	ShareableThemeLight = "light"
)

// AI figures a shareable may show. Cost is one of them on purpose: it is never public
// unless the user picks it for that one shareable.
const (
	ShareableAIShare    = "share"
	ShareableAILines    = "lines"
	ShareableAIPrompts  = "prompts"
	ShareableAISessions = "sessions"
	ShareableAITokens   = "tokens"
	ShareableAICost     = "cost"
)

const (
	shareableDefaultLimit = 5
	shareableMaxLimit     = 10
	shareableMaxEntries   = 50
	shareableTokenBytes   = 32
)

var shareableFormats = map[string]string{
	ShareableProfile:     ShareableFormatHTML,
	ShareableActivity:    ShareableFormatSVG,
	ShareableLanguages:   ShareableFormatSVG,
	ShareableProjects:    ShareableFormatSVG,
	ShareableWeekly:      ShareableFormatSVG,
	ShareableAI:          ShareableFormatSVG,
	ShareableJSON:        ShareableFormatJSON,
	ShareableBadge:       ShareableFormatSVG,
	ShareableShields:     ShareableFormatJSON,
	ShareableReadmeStats: ShareableFormatSVG,
}

var shareableAIFigures = []string{ShareableAIShare, ShareableAILines, ShareableAIPrompts, ShareableAISessions, ShareableAITokens, ShareableAICost}

// shareableIntervals are the ranges a shareable may use, named like the app's range picker.
var shareableIntervals = []string{"today", "yesterday", "week", "month", "year", "last_7_days", "last_30_days", "last_6_months", "last_12_months", "any"}

var (
	shareableColorPattern = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
	shareableTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// Shareable is one public view of a user's data. Only the sha-256 hash of its token is
// stored; the token itself is shown to the user once, on creation and on regeneration.
type Shareable struct {
	ID         uint        `json:"id" gorm:"primary_key"`
	User       *User       `json:"-" gorm:"not null; constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	UserID     string      `json:"-" gorm:"not null; index:idx_shareable_user"`
	Kind       string      `json:"kind" gorm:"type:varchar(32); not null"`
	TokenHash  string      `json:"-" gorm:"type:varchar(64); not null; uniqueIndex:idx_shareable_token"`
	Config     string      `json:"-" gorm:"type:text"`
	Enabled    bool        `json:"enabled" gorm:"not null; type:bool"`
	CreatedAt  CustomTime  `json:"created_at" gorm:"timeScale:3" swaggertype:"string" format:"date" example:"2006-01-02 15:04:05.000"`
	LastUsedAt *CustomTime `json:"last_used_at" gorm:"timeScale:3" swaggertype:"string" format:"date" example:"2006-01-02 15:04:05.000"`
}

// ShareableConfig is what a shareable shows. Not every field applies to every kind;
// the ones that do not are ignored when rendering.
type ShareableConfig struct {
	// Name is the owner's own label in the list. It is never shown publicly.
	Name string `json:"name"`
	// Title replaces the default heading of a card or page. Empty means the default,
	// which deliberately does not contain the username.
	Title    string `json:"title"`
	Interval string `json:"interval"`
	Theme    string `json:"theme"`
	Lang     string `json:"lang"`
	// Projects and Languages narrow all data of the shareable down to these. Empty
	// means everything.
	Projects  []string `json:"projects"`
	Languages []string `json:"languages"`
	// ShowProjects and ShowLanguages decide whether names of projects or languages
	// appear on kinds that are not about them (profile, weekly, json).
	ShowProjects  bool     `json:"show_projects"`
	ShowLanguages bool     `json:"show_languages"`
	ShowActivity  bool     `json:"show_activity"`
	Limit         int      `json:"limit"`
	AIFigures     []string `json:"ai_figures"`
	// Label and Color are for badges and the shields.io endpoint. Empty means the
	// instance's badge branding.
	Label string `json:"label"`
	Color string `json:"color"`
}

func IsShareableKind(kind string) bool {
	_, ok := shareableFormats[kind]
	return ok
}

// ShareableFormatOf returns the format a kind is served in, or "" for an unknown kind.
func ShareableFormatOf(kind string) string {
	return shareableFormats[kind]
}

// Normalize trims the config and fills in defaults, so a stored config always reads the same.
func (c *ShareableConfig) Normalize(kind string) {
	c.Name = strings.TrimSpace(c.Name)
	c.Title = strings.TrimSpace(c.Title)
	c.Label = strings.TrimSpace(c.Label)
	c.Color = strings.TrimPrefix(strings.TrimSpace(c.Color), "#")
	c.Interval = strings.TrimSpace(c.Interval)
	if c.Interval == "" {
		c.Interval = "last_30_days"
		if kind == ShareableWeekly {
			c.Interval = "last_7_days"
		}
	}
	if c.Theme == "" {
		c.Theme = ShareableThemeDark
	}
	if c.Lang == "" {
		c.Lang = "en"
	}
	if c.Limit == 0 {
		c.Limit = shareableDefaultLimit
	}
	c.Projects = uniqueTrimmed(c.Projects)
	c.Languages = uniqueTrimmed(c.Languages)

	figures := make([]string, 0, len(c.AIFigures))
	for _, f := range c.AIFigures {
		if slices.Contains(shareableAIFigures, f) && !slices.Contains(figures, f) {
			figures = append(figures, f)
		}
	}
	c.AIFigures = figures
}

func (c *ShareableConfig) Validate(kind string) error {
	if !IsShareableKind(kind) {
		return errors.New("unknown kind")
	}
	if !slices.Contains(shareableIntervals, c.Interval) {
		return errors.New("invalid range")
	}
	if kind == ShareableWeekly && c.Interval != "week" && c.Interval != "last_7_days" {
		return errors.New("a weekly card covers this week or the last 7 days")
	}
	if c.Theme != ShareableThemeDark && c.Theme != ShareableThemeLight {
		return errors.New("invalid theme")
	}
	if c.Lang != "en" && c.Lang != "de" {
		return errors.New("invalid language")
	}
	if c.Limit < 1 || c.Limit > shareableMaxLimit {
		return errors.New("invalid number of rows")
	}
	if len(c.Projects) > shareableMaxEntries || len(c.Languages) > shareableMaxEntries {
		return errors.New("too many projects or languages")
	}
	for _, v := range append(append([]string{}, c.Projects...), c.Languages...) {
		if len(v) > 255 {
			return errors.New("name too long")
		}
	}
	if kind == ShareableActivity && (len(c.Projects) > 1 || len(c.Languages) > 0) {
		return errors.New("an activity card covers everything or one project")
	}
	if len(c.Name) > 80 || len(c.Title) > 80 || len(c.Label) > 40 {
		return errors.New("text too long")
	}
	if c.Color != "" && !shareableColorPattern.MatchString(c.Color) {
		return errors.New("invalid color, use a hex value like ffc53d")
	}
	return nil
}

func (c *ShareableConfig) ShowsAI(figure string) bool {
	return slices.Contains(c.AIFigures, figure)
}

// GetConfig reads the stored config. A config that cannot be read falls back to the
// defaults, which show the least.
func (s *Shareable) GetConfig() ShareableConfig {
	var cfg ShareableConfig
	if s.Config != "" {
		if err := json.Unmarshal([]byte(s.Config), &cfg); err != nil {
			cfg = ShareableConfig{}
		}
	}
	cfg.Normalize(s.Kind)
	return cfg
}

func (s *Shareable) SetConfig(cfg ShareableConfig) error {
	cfg.Normalize(s.Kind)
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	s.Config = string(data)
	return nil
}

// NewShareableToken returns a random url-safe token with 256 bits of entropy.
func NewShareableToken() (string, error) {
	buf := make([]byte, shareableTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashShareableToken is the stored form of a token. A plain sha-256 is enough here:
// the token is random with 256 bits, so there is nothing to brute-force.
func HashShareableToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func IsShareableTokenFormat(token string) bool {
	return shareableTokenPattern.MatchString(token)
}

func uniqueTrimmed(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
