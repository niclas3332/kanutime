package services

import (
	"strings"

	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/utils"
)

// resolveAIModel returns the model, its version and the agent behind an AI heartbeat.
//
// The model is the ai_model column, which upstream fills at ingestion. Rows stored before
// that column existed carry the model only in the user agent, so it is read from there
// with the same parser upstream uses at ingestion. A heartbeat that names no model at all
// (an IDE reporting its own AI usage, say) gets models.AIUnknownModel: still AI work,
// just without a price.
//
// The version is not stored anywhere, so it is read back out of the user agent token of
// that model: "opus/5-5" gives "5.5", "haiku/4-5-20251001" gives "4.5".
//
// The agent is the editor column, which upstream turned into the tool that ran the
// model ("Claude", "Codex-cli").
func resolveAIModel(h *models.Heartbeat) (model, version, agent string) {
	agent = strings.ToLower(strings.TrimSpace(h.Editor))

	model = strings.ToLower(strings.TrimSpace(h.AIModel))
	if model == "" {
		if parsed, err := utils.ParseUserAgent(h.UserAgent); err == nil {
			model = strings.ToLower(strings.TrimSpace(parsed.AIModel))
		}
	}
	if model == "" {
		return models.AIUnknownModel, "", agent
	}

	return model, versionFromUserAgent(h.UserAgent, model), agent
}

// versionFromUserAgent finds the "<name>/<version>" token belonging to the given name.
func versionFromUserAgent(userAgent, name string) string {
	for _, field := range strings.Fields(userAgent) {
		token, rest, found := strings.Cut(field, "/")
		if !found {
			continue
		}
		if strings.ToLower(token) == name {
			return models.NormalizeModelVersion(rest)
		}
	}
	return ""
}
