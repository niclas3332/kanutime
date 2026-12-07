package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/models"
)

// The model comes from the ai_model column upstream fills at ingestion. Rows stored
// before that column existed carry the model only in the user agent, so the parser
// upstream uses at ingestion reads it from there. The editor is the agent that ran it.
func TestResolveAIModel(t *testing.T) {
	cases := []struct{ name, aiModel, editor, ua, model, version, agent string }{
		{"model column set", "Opus", "Claude", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 opus/5-5 claude-code/2.1.337 claude-code-wakatime/4.1.0", "opus", "5.5", "claude"},
		{"old row, model only in user agent", "", "Claude-code", "wakatime/v2.20.5 (darwin-25.3.0-arm64) go1.26.4 opus/4-8 claude-code/2.1.161 claude-code-wakatime/4.1.0", "opus", "4.8", "claude-code"},
		{"gpt variant", "Gpt", "Codex-vscode", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 gpt/6-sol-medium codex-vscode/0.172.0 claude-code/2.1.337 claude-code-wakatime/4.1.0", "gpt", "6-sol-medium", "codex-vscode"},
		{"dated version", "", "Claude-code", "wakatime/v2.20.5 (darwin) go1.26.4 haiku/4-5-20251001 claude-code/2.1.161", "haiku", "4.5", "claude-code"},
		{"no model anywhere", "", "Claude", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 claude-code/2.1.337 claude-code-wakatime/4.1.0", models.AIUnknownModel, "", "claude"},
		{"ide ai heartbeat", "", "Phpstorm", "wakatime/v2.28.4 (darwin) go1.27.3 PhpStorm/2026.2.1 PhpStorm-wakatime/16.0.0", models.AIUnknownModel, "", "phpstorm"},
		// Carried over from the old models test: no list of known names is involved.
		{"codex suffix kept", "", "Codex-cli", "wakatime/v2.20.5 (darwin) go1.26.4 gpt/5-3-codex codex-cli/1.0", "gpt", "5.3-codex", "codex-cli"},
		{"a model never seen before still parses", "Nebula", "Some-tool", "wakatime/v2.30.0 (darwin) go1.28.0 nebula/2-1 some-tool/1.0", "nebula", "2.1", "some-tool"},
		{"version missing from the agent", "Sonnet", "Claude", "wakatime/v2.20.5 (darwin) go1.26.4 claude-code/2.1.161", "sonnet", "", "claude"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := &models.Heartbeat{Category: models.AICategory, AIModel: c.aiModel, Editor: c.editor, UserAgent: c.ua}
			model, version, agent := resolveAIModel(h)
			assert.Equal(t, c.model, model)
			assert.Equal(t, c.version, version)
			assert.Equal(t, c.agent, agent)
		})
	}
}
