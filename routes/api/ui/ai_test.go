package ui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/models"
)

// AI work whose heartbeats named no model is listed as its own model without a price,
// and counted as unpriced, so the cost figure does not look complete when it is not.
// The agent breakdown adds up the same rows by the tool that ran them.
func TestBuildAggregates_UnknownModelAndAgents(t *testing.T) {
	stats := []*models.AIStatsDaily{
		{Model: "opus", ModelVersion: "5.5", Agent: "claude", AIInputTokens: 1_000_000, PromptCount: 2},
		{Model: models.AIUnknownModel, Agent: "claude", AIInputTokens: 500_000},
		{Model: "gpt", ModelVersion: "6-astra-high", Agent: "codex-cli", AIInputTokens: 300},
		{HumanLinesAdded: 10},
	}
	sessions := []*models.AISessionDaily{
		{SessionID: "s1", Model: "opus", Agent: "claude"},
		{SessionID: "s2", Model: "gpt", Agent: "codex-cli"},
		{SessionID: "s3", Model: "opus", Agent: "claude"},
	}
	response := &aiOverviewResponse{ByModel: []aiModelDTO{}, ByAgent: []aiAgentDTO{}, ByDay: []aiDayDTO{}, ByProject: []aiProjectDTO{}}

	buildAggregates(response, stats, sessions, models.DefaultAIPrices())

	byModel := map[string]aiModelDTO{}
	for _, entry := range response.ByModel {
		byModel[entry.Model] = entry
	}
	require.Contains(t, byModel, "opus")
	require.Contains(t, byModel, models.AIUnknownModel)
	assert.False(t, byModel[models.AIUnknownModel].Cost.Priced)
	assert.Equal(t, int64(500_000), response.Totals.UnpricedTokens)

	byAgent := map[string]aiAgentDTO{}
	for _, entry := range response.ByAgent {
		byAgent[entry.Agent] = entry
	}
	require.Len(t, byAgent, 2, "the human row is no agent")
	assert.Equal(t, int64(1_500_000), byAgent["claude"].Tokens.Input)
	assert.Equal(t, 2, byAgent["claude"].PromptCount)
	assert.Equal(t, 2, byAgent["claude"].SessionCount)
	assert.Equal(t, 1, byAgent["codex-cli"].SessionCount)
	assert.Equal(t, "claude", response.ByAgent[0].Agent, "sorted by tokens, largest first")
}
