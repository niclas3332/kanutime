package config

import (
	"testing"

	"github.com/jinzhu/configor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A fresh instance without any branding config is KanuTime: name, footer and the
// Night Glow colours of the activity chart. The logo stays empty, because the app
// draws its built-in canoe when no logo is configured.
func TestBranding_DefaultsAreKanuTime(t *testing.T) {
	var cfg struct {
		Branding brandingConfig
	}
	require.NoError(t, configor.New(&configor.Config{}).Load(&cfg))

	assert.Equal(t, "KanuTime", cfg.Branding.InstanceName)
	assert.Equal(t, "KanuTime · a wakapi fork", cfg.Branding.FooterText)
	assert.Equal(t, "7C5CFF", cfg.Branding.BadgeColor)
	assert.Equal(t, "242131", cfg.Branding.ActivityColorMinDark)
	assert.Equal(t, "FFC53D", cfg.Branding.ActivityColorMaxDark)
	assert.Empty(t, cfg.Branding.LogoUrl)
}
