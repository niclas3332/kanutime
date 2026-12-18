package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShareableConfig_NormalizeFillsDefaults(t *testing.T) {
	cfg := ShareableConfig{
		Projects:  []string{" kanu ", "kanu", "", "boat"},
		AIFigures: []string{"cost", "share", "bogus", "share"},
		Limit:     0,
	}
	cfg.Normalize(ShareableLanguages)

	assert.Equal(t, "last_30_days", cfg.Interval)
	assert.Equal(t, ShareableThemeDark, cfg.Theme)
	assert.Equal(t, "en", cfg.Lang)
	assert.Equal(t, 5, cfg.Limit)
	assert.Equal(t, []string{"kanu", "boat"}, cfg.Projects)
	assert.Equal(t, []string{ShareableAICost, ShareableAIShare}, cfg.AIFigures)
}

func TestShareableConfig_NormalizeWeeklyDefaultsToSevenDays(t *testing.T) {
	cfg := ShareableConfig{}
	cfg.Normalize(ShareableWeekly)
	assert.Equal(t, "last_7_days", cfg.Interval)
}

func TestShareableConfig_Validate(t *testing.T) {
	valid := func(kind string, mutate func(c *ShareableConfig)) error {
		cfg := ShareableConfig{}
		mutate(&cfg)
		cfg.Normalize(kind)
		return cfg.Validate(kind)
	}

	assert.NoError(t, valid(ShareableProfile, func(c *ShareableConfig) {}))
	assert.NoError(t, valid(ShareableBadge, func(c *ShareableConfig) { c.Color = "ffc53d"; c.Label = "coded" }))
	assert.Error(t, valid(ShareableBadge, func(c *ShareableConfig) { c.Color = "red;stroke" }))
	assert.Error(t, valid(ShareableLanguages, func(c *ShareableConfig) { c.Interval = "last_99_days" }))
	assert.Error(t, valid(ShareableLanguages, func(c *ShareableConfig) { c.Theme = "neon" }))
	assert.Error(t, valid(ShareableLanguages, func(c *ShareableConfig) { c.Lang = "fr" }))
	assert.Error(t, valid(ShareableLanguages, func(c *ShareableConfig) { c.Limit = 50 }))
	assert.Error(t, valid(ShareableWeekly, func(c *ShareableConfig) { c.Interval = "month" }))
	assert.NoError(t, valid(ShareableWeekly, func(c *ShareableConfig) { c.Interval = "week" }))
	assert.Error(t, valid(ShareableActivity, func(c *ShareableConfig) { c.Projects = []string{"a", "b"} }))
	assert.NoError(t, valid(ShareableActivity, func(c *ShareableConfig) { c.Projects = []string{"a"} }))
	assert.Error(t, valid(ShareableActivity, func(c *ShareableConfig) { c.Languages = []string{"Go"} }))
	assert.Error(t, valid("secrets", func(c *ShareableConfig) {}))
}

func TestShareableConfig_ShowsAI(t *testing.T) {
	cfg := ShareableConfig{AIFigures: []string{ShareableAIShare}}
	assert.True(t, cfg.ShowsAI(ShareableAIShare))
	assert.False(t, cfg.ShowsAI(ShareableAICost))
}

func TestShareableFormat(t *testing.T) {
	assert.Equal(t, ShareableFormatHTML, ShareableFormatOf(ShareableProfile))
	assert.Equal(t, ShareableFormatSVG, ShareableFormatOf(ShareableActivity))
	assert.Equal(t, ShareableFormatSVG, ShareableFormatOf(ShareableBadge))
	assert.Equal(t, ShareableFormatSVG, ShareableFormatOf(ShareableReadmeStats))
	assert.Equal(t, ShareableFormatJSON, ShareableFormatOf(ShareableJSON))
	assert.Equal(t, ShareableFormatJSON, ShareableFormatOf(ShareableShields))
	assert.Equal(t, "", ShareableFormatOf("bogus"))
}

func TestShareableToken(t *testing.T) {
	first, err := NewShareableToken()
	assert.NoError(t, err)
	second, err := NewShareableToken()
	assert.NoError(t, err)

	assert.NotEqual(t, first, second)
	assert.Len(t, first, 43)
	assert.True(t, IsShareableTokenFormat(first))
	assert.False(t, IsShareableTokenFormat("short"))
	assert.False(t, IsShareableTokenFormat(first[:42]+"/"))

	hash := HashShareableToken(first)
	assert.Len(t, hash, 64)
	assert.Equal(t, hash, HashShareableToken(first))
	assert.NotEqual(t, hash, HashShareableToken(second))
	assert.NotContains(t, hash, first)
}

func TestShareable_ConfigRoundTrip(t *testing.T) {
	s := &Shareable{Kind: ShareableProjects}
	assert.NoError(t, s.SetConfig(ShareableConfig{Projects: []string{"kanu"}, Limit: 3}))

	cfg := s.GetConfig()
	assert.Equal(t, []string{"kanu"}, cfg.Projects)
	assert.Equal(t, 3, cfg.Limit)
	assert.Equal(t, "last_30_days", cfg.Interval, "a stored config comes back normalized")
}

func TestUser_PublicApiEnabled(t *testing.T) {
	assert.True(t, (&User{}).PublicApiEnabled())
	assert.False(t, (&User{PublicApiDisabled: true}).PublicApiEnabled())
}
