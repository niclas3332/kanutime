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

// Cursor, Windsurf or Copilot pick the model themselves and their plugins name none.
// WakaTime prices such work at the product's default rate; the price table lists the
// products for exactly that.
func TestBuildAggregates_UnknownModelIsPricedByItsProduct(t *testing.T) {
	stats := []*models.AIStatsDaily{
		{Model: models.AIUnknownModel, Agent: "cursor", AIInputTokens: 1_000_000},
		{Model: models.AIUnknownModel, Agent: "windsurf", AIInputTokens: 1_000_000},
	}
	response := &aiOverviewResponse{ByModel: []aiModelDTO{}, ByAgent: []aiAgentDTO{}, ByDay: []aiDayDTO{}, ByProject: []aiProjectDTO{}}

	buildAggregates(response, stats, nil, models.DefaultAIPrices())

	byAgent := map[string]aiAgentDTO{}
	for _, entry := range response.ByAgent {
		byAgent[entry.Agent] = entry
	}
	assert.True(t, byAgent["cursor"].Cost.Priced)
	assert.InDelta(t, 2.00, byAgent["cursor"].Cost.Total, 0.0001, "cursor's default is grok 4.6 at $2 input")
	assert.InDelta(t, 3.00, byAgent["windsurf"].Cost.Total, 0.0001, "windsurf's default is sonnet 4.6 at $3 input")
	assert.Equal(t, int64(0), response.Totals.UnpricedTokens)
}

// Project cards show prompts and sessions per project. A session that touched two
// projects counts once for each of them.
func TestBuildAggregates_PromptsAndSessionsPerProject(t *testing.T) {
	stats := []*models.AIStatsDaily{
		{Project: "kanu", Model: "opus", Agent: "claude", PromptCount: 3},
		{Project: "kanu", Model: "opus", Agent: "claude", PromptCount: 2},
		{Project: "boat", Model: "gpt", Agent: "codex-cli", PromptCount: 1},
	}
	sessions := []*models.AISessionDaily{
		{SessionID: "s1", Project: "kanu", Model: "opus", Agent: "claude"},
		{SessionID: "s1", Project: "boat", Model: "opus", Agent: "claude"},
		{SessionID: "s2", Project: "kanu", Model: "opus", Agent: "claude"},
		{SessionID: "s2", Project: "kanu", Model: "opus", Agent: "claude"},
	}
	response := &aiOverviewResponse{ByModel: []aiModelDTO{}, ByAgent: []aiAgentDTO{}, ByDay: []aiDayDTO{}, ByProject: []aiProjectDTO{}}

	buildAggregates(response, stats, sessions, models.DefaultAIPrices())

	byProject := map[string]aiProjectDTO{}
	for _, entry := range response.ByProject {
		byProject[entry.Project] = entry
	}
	assert.Equal(t, 5, byProject["kanu"].PromptCount)
	assert.Equal(t, 2, byProject["kanu"].SessionCount)
	assert.Equal(t, 1, byProject["boat"].SessionCount)
	assert.Equal(t, 2, response.Totals.SessionCount, "the total still counts s1 once")
}
