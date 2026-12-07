package routes

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// Server-rendered pages (landing, login, signup) name the instance the way the admin
// set it, not a hard-coded product name.
func TestTemplateFuncs_BrandFollowsTheBrandingService(t *testing.T) {
	SetBranding(mocks.NewStaticBrandingServiceMock(&models.Branding{InstanceName: "Acme Time"}))
	t.Cleanup(func() { SetBranding(nil) })

	brand := DefaultTemplateFuncs()["brand"].(func() models.Branding)

	assert.Equal(t, "Acme Time", brand().InstanceName)
}

// Before the service is wired (template tests load templates on their own) the
// configured name is used.
func TestTemplateFuncs_BrandFallsBackToTheConfig(t *testing.T) {
	cfg := config.Empty()
	cfg.Branding.InstanceName = "KanuTime"
	config.Set(cfg)
	SetBranding(nil)

	brand := DefaultTemplateFuncs()["brand"].(func() models.Branding)

	assert.Equal(t, "KanuTime", brand().InstanceName)
}
