package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAIPrices_LookupByModelAndVersion(t *testing.T) {
	price, ok := DefaultAIPrices().Lookup("opus", "5")

	require.True(t, ok)
	assert.Equal(t, 5.00, price.Input)
	assert.Equal(t, 0.50, price.CachedInput)
	assert.Equal(t, 25.00, price.Output)
}

// An undeterminable version falls back to the model's most recent price rather than
// dropping the cost entirely.
func TestAIPrices_UnknownVersionUsesNewest(t *testing.T) {
	price, ok := DefaultAIPrices().Lookup("sonnet", "")

	require.True(t, ok)
	assert.Equal(t, 2.00, price.Input, "sonnet 5 is the newest configured version")
}

// Without a version WakaTime uses the row it marks as the model's default. Sorting the
// keys does not find it: "6-sol" sorts above "6.2-astra", which is 4x cheaper.
func TestAIPrices_UnknownVersionUsesWakaTimesDefaultRow(t *testing.T) {
	table := DefaultAIPrices()

	for model, defaultVersion := range map[string]string{
		"gpt":     "6.2-astra",
		"qwen":    "3.8-27b",
		"copilot": "5.3-codex",
		"opus":    "5.5",
		"fable":   "5.2",
		"gemini":  "4-neon",
		"grok":    "4.6",
	} {
		want, ok := table.Lookup(model, defaultVersion)
		require.True(t, ok, model)
		got, _ := table.Lookup(model, "")
		assert.Equal(t, want, got, model)
	}
}

// A default the operator deleted from the table must not leave the model unpriced.
func TestAIPrices_RemovedDefaultRowFallsBackToNewest(t *testing.T) {
	table := AIPriceTable{"gpt": {"5.4": {Input: 2.5}, "5.5": {Input: 5}}}

	price, ok := table.Lookup("gpt", "")

	require.True(t, ok)
	assert.Equal(t, 5.0, price.Input)
}

func TestAIPrices_NewestVersionComparesNumerically(t *testing.T) {
	table := AIPriceTable{"model": {
		"9":  {Input: 9},
		"10": {Input: 10},
		"2":  {Input: 2},
	}}

	price, ok := table.Lookup("model", "does-not-exist")

	require.True(t, ok)
	assert.Equal(t, 10.0, price.Input, "10 must sort above 9, not below it")
}

// No cached price configured means the normal input price applies. Assuming a discount
// on the operator's behalf would silently understate the cost.
func TestAIPrices_MissingCachedPriceFallsBackToInput(t *testing.T) {
	table := AIPriceTable{"model": {"1": {Input: 4, Output: 8}}}

	price, ok := table.Lookup("model", "1")

	require.True(t, ok)
	assert.Equal(t, 4.0, price.CachedInput)
}

func TestAIPrices_UnknownModelIsNotPriced(t *testing.T) {
	cost := DefaultAIPrices().Cost("phpstorm", "2026.2", 1_000_000, 0, 0)

	assert.False(t, cost.Priced)
	assert.Zero(t, cost.Total)
}

// The arithmetic is WakaTime's: tokens/1e6 * price, summed over the three kinds.
// Checked against a real week of data - 128.7M cached, 3.02M input, 0.54M output on
// opus - where WakaTime reported $93.13 for a mix that is 99.6% opus.
func TestAIPrices_CostMatchesPublishedFormula(t *testing.T) {
	cost := DefaultAIPrices().Cost("opus", "5", 3_020_000, 128_700_000, 540_000)

	assert.True(t, cost.Priced)
	assert.InDelta(t, 15.10, cost.Input, 0.01)
	assert.InDelta(t, 64.35, cost.CachedInput, 0.01)
	assert.InDelta(t, 13.50, cost.Output, 0.01)
	assert.InDelta(t, 92.95, cost.Total, 0.01)
}

// Cache reads are the bulk of the tokens, so dropping them - which is what wakapi did
// before the column existed - understates the cost by more than an order of magnitude.
func TestAIPrices_IgnoringCachedTokensUnderstatesCost(t *testing.T) {
	table := DefaultAIPrices()

	withCache := table.Cost("opus", "5", 3_020_000, 128_700_000, 540_000)
	withoutCache := table.Cost("opus", "5", 3_020_000, 0, 540_000)

	assert.Greater(t, withCache.Total, withoutCache.Total*3)
}

// The versions the plugins report in the owner's data, priced with the values of
// https://wakatime.com/faq#ai-model-cost read on 2026-12-07.
func TestDefaultAIPrices_CoverModelsInUse(t *testing.T) {
	cases := []struct {
		model, version        string
		input, cached, output float64
	}{
		{"opus", "5.5", 4.00, 0.20, 20.00},
		{"opus", "5", 5.00, 0.50, 25.00},
		{"opus", "4.8", 5.00, 0.50, 25.00},
		{"sonnet", "5.5", 2.00, 0.10, 10.00},
		{"sonnet", "4.6", 3.00, 0.30, 15.00},
		{"haiku", "5.5", 0.10, 0.01, 0.50},
		{"haiku", "4.5", 1.00, 0.10, 5.00},
		{"fable", "5.2", 8.00, 0.20, 40.00},
		{"fable", "5", 10.00, 1.00, 50.00},
		{"gpt", "6.2-astra", 8.00, 0.40, 40.00},
		{"gpt", "6-astra", 10.00, 1.00, 50.00},
		{"gpt", "6.1-sol", 2.00, 0.10, 10.00},
		{"gpt", "6.1-terra", 1.00, 0.05, 5.00},
		{"gpt", "6-luna", 0.10, 0.01, 0.50},
		{"gpt", "5.6-sol", 4.00, 0.40, 20.00},
		{"grok", "4.7", 2.00, 0.50, 6.00},
		{"grok", "4.5", 2.00, 0.30, 6.00},
		{"gemini", "3.1-pro", 2.00, 0.20, 12.00},
	}

	table := DefaultAIPrices()
	for _, c := range cases {
		price, ok := table.Lookup(c.model, c.version)
		require.True(t, ok, "%s %s", c.model, c.version)
		assert.Equal(t, AIModelPrice{Input: c.input, CachedInput: c.cached, Output: c.output}, price, "%s %s", c.model, c.version)
	}
}

// Plugins add the reasoning effort or a mode to the version ("6-astra-high",
// "4.7-build-fast"). The price belongs to the version without it; falling back to the
// newest version instead would price GPT-6 Astra as GPT-6.2 Astra.
func TestAIPrices_VersionSuffixFallsBackToTheVersionItBelongsTo(t *testing.T) {
	table := DefaultAIPrices()

	for version, base := range map[string]string{
		"6-astra-high":     "6-astra",
		"6.2-astra-medium": "6.2-astra",
		"6.1-terra-high":   "6.1-terra",
		"6-sol-medium":     "6-sol",
		"6-luna-medium":    "6-luna",
		"5.6-sol-high":     "5.6-sol",
	} {
		require.Contains(t, table["gpt"], base, "base version must be in the table")
		got, ok := table.Lookup("gpt", version)
		require.True(t, ok, version)
		want, _ := table.Lookup("gpt", base)
		assert.Equal(t, want, got, version)
	}

	require.Contains(t, table["grok"], "4.7")
	got, _ := table.Lookup("grok", "4.7-build-fast")
	want, _ := table.Lookup("grok", "4.7")
	assert.Equal(t, want, got)
}

func TestAIPrices_SonnetWrappersShareTheSameRate(t *testing.T) {
	table := DefaultAIPrices()

	direct, ok := table.Lookup("sonnet", "4.6")
	require.True(t, ok)

	for _, wrapper := range []string{"cline", "windsurf", "roo code"} {
		price, ok := table.Lookup(wrapper, "4.6")
		require.True(t, ok, wrapper)
		assert.Equal(t, direct, price, wrapper)
	}
}
