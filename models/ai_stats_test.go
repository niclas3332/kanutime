package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Model name and version resolution moved to services (resolveAIModel), because it needs
// upstream's user agent parser from utils. Its cases live in services/ai_model_test.go.

func TestNormalizeModelVersion(t *testing.T) {
	assert.Equal(t, "4.8", NormalizeModelVersion("4-8"))
	assert.Equal(t, "3.1-pro", NormalizeModelVersion("3-1-pro"))
	assert.Equal(t, "5.6-terra", NormalizeModelVersion("5-6-terra"))
	// A build date is not part of what anyone prices by.
	assert.Equal(t, "4.5", NormalizeModelVersion("4-5-20251001"))
	assert.Equal(t, "auto", NormalizeModelVersion("auto"))
	assert.Equal(t, "", NormalizeModelVersion(""))
}

// The category is the discriminator, so a normal editor is never mistaken for a model.
func TestHeartbeat_IsAIUsesCategoryNotEditor(t *testing.T) {
	assert.True(t, (&Heartbeat{Category: "ai coding", Editor: "Opus"}).IsAI())
	assert.True(t, (&Heartbeat{Category: "AI Coding"}).IsAI())
	assert.False(t, (&Heartbeat{Category: "coding", Editor: "PhpStorm"}).IsAI())
	// Even an editor that looks like a model name is not AI activity without the category.
	assert.False(t, (&Heartbeat{Category: "coding", Editor: "Opus"}).IsAI())
	assert.False(t, (&Heartbeat{}).IsAI())
}
