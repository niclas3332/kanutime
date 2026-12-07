package models

import (
	"sort"
	"strconv"
	"strings"
)

// AIPricesKey is the key_string_values entry the admin-editable price table lives under.
const AIPricesKey = "ai_model_prices"

// AIModelPrice is what one million tokens cost, in whatever currency the operator
// entered. Wakapi does not convert; it only multiplies.
type AIModelPrice struct {
	Input       float64 `json:"input"`
	CachedInput float64 `json:"cached_input"`
	Output      float64 `json:"output"`
}

// AIPriceTable maps model -> version -> price, mirroring how vendors publish them.
type AIPriceTable map[string]map[string]AIModelPrice

// AICost is a computed cost, split so the UI can show where it came from.
type AICost struct {
	Input       float64 `json:"input"`
	CachedInput float64 `json:"cached_input"`
	Output      float64 `json:"output"`
	Total       float64 `json:"total"`
	// Priced is false when no price is configured for the model, in which case the
	// figures are zero. Reporting that plainly beats implying the work was free.
	Priced bool `json:"priced"`
}

// Lookup finds the price for a model and version, following the same rules WakaTime
// documents at https://wakatime.com/faq#ai-model-cost:
//
//   - prices are per model and version;
//   - a version with a suffix the table does not list ("6-astra-high", the reasoning
//     effort) is priced as the longest listed version it starts with ("6-astra");
//   - if the version cannot be determined, the row WakaTime marks as the model's default
//     is used (aiDefaultVersions); if the table has no such row, the most recent
//     configured version;
//   - if no cached-input price is configured, the normal input price applies - no
//     discount is assumed on the operator's behalf.
func (t AIPriceTable) Lookup(model, version string) (AIModelPrice, bool) {
	versions, ok := t[strings.ToLower(model)]
	if !ok || len(versions) == 0 {
		return AIModelPrice{}, false
	}

	price, ok := versions[version]
	// Drop trailing "-" segments until a listed version matches: "6-astra-high" tries
	// "6-astra", then "6".
	for candidate := version; !ok; {
		cut := strings.LastIndex(candidate, "-")
		if cut <= 0 {
			break
		}
		candidate = candidate[:cut]
		price, ok = versions[candidate]
	}
	if !ok {
		price, ok = versions[aiDefaultVersions[strings.ToLower(model)]]
	}
	if !ok {
		price, ok = versions[newestVersion(versions)]
		if !ok {
			return AIModelPrice{}, false
		}
	}

	if price.CachedInput == 0 {
		price.CachedInput = price.Input
	}
	return price, true
}

// Cost prices a bundle of tokens.
func (t AIPriceTable) Cost(model, version string, inputTokens, cachedInputTokens, outputTokens int64) AICost {
	price, ok := t.Lookup(model, version)
	if !ok {
		return AICost{}
	}

	const perMillion = 1_000_000.0
	cost := AICost{
		Input:       float64(inputTokens) / perMillion * price.Input,
		CachedInput: float64(cachedInputTokens) / perMillion * price.CachedInput,
		Output:      float64(outputTokens) / perMillion * price.Output,
		Priced:      true,
	}
	cost.Total = cost.Input + cost.CachedInput + cost.Output
	return cost
}

// aiDefaultVersions are the rows https://wakatime.com/faq#ai-model-cost marks as
// "default" (read 2026-12-07). Sorting the version keys does not find them: "6-sol"
// sorts above "6.2-astra". Kept apart from the price table so an operator's stored
// table needs no new field; a default the operator removed falls back to the newest.
var aiDefaultVersions = map[string]string{
	"opus": "5.5", "sonnet": "5.5", "haiku": "5.5", "fable": "5.2", "mythos": "5.2",
	"gpt": "6.2-astra", "grok": "4.6", "gemini": "4-neon", "qwen": "3.8-27b",
	"amp": "opus-5.5", "cody": "sonnet-5.5", "copilot": "5.3-codex", "cursor": "grok-4.6",
	"opencode": "sonnet-4.6",
	"cline":    "sonnet-4.6", "continue": "sonnet-4.6", "goose": "sonnet-4.6", "kiro": "sonnet-4.6",
	"pi": "sonnet-4.6", "qoder": "sonnet-4.6", "roo": "sonnet-4.6", "roo code": "sonnet-4.6",
	"windsurf": "sonnet-4.6",
}

// newestVersion picks the highest version key, comparing numeric segments as numbers so
// "10" sorts above "9" rather than below it.
func newestVersion(versions map[string]AIModelPrice) string {
	keys := make([]string, 0, len(versions))
	for key := range versions {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return compareVersions(keys[i], keys[j]) > 0 })
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func compareVersions(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")

	for i := 0; i < len(partsA) || i < len(partsB); i++ {
		var segA, segB string
		if i < len(partsA) {
			segA = partsA[i]
		}
		if i < len(partsB) {
			segB = partsB[i]
		}

		numA, errA := strconv.Atoi(strings.SplitN(segA, "-", 2)[0])
		numB, errB := strconv.Atoi(strings.SplitN(segB, "-", 2)[0])
		if errA == nil && errB == nil && numA != numB {
			if numA > numB {
				return 1
			}
			return -1
		}
		if cmp := strings.Compare(segA, segB); cmp != 0 {
			return cmp
		}
	}
	return 0
}

// DefaultAIPrices is the price table wakapi starts with, taken from WakaTime's own
// published list (https://wakatime.com/faq#ai-model-cost, read 2026-12-07). It is only
// a starting point: an operator edits it under Settings -> Admin, and once stored the
// database wins so an edit is never overwritten on restart.
//
// Prices are per million tokens.
func DefaultAIPrices() AIPriceTable {
	// Several agent wrappers bill at the sonnet 4.6 rate; naming the rate once keeps
	// them from drifting apart when it changes.
	sonnetRate := AIModelPrice{Input: 3.00, CachedInput: 0.30, Output: 15.00}
	sonnet55 := AIModelPrice{Input: 2.00, CachedInput: 0.10, Output: 10.00}
	opus55 := AIModelPrice{Input: 4.00, CachedInput: 0.20, Output: 20.00}
	opus48 := AIModelPrice{Input: 5.00, CachedInput: 0.50, Output: 25.00}
	fable52 := AIModelPrice{Input: 8.00, CachedInput: 0.20, Output: 40.00}
	gpt56Sol := AIModelPrice{Input: 4.00, CachedInput: 0.40, Output: 20.00}
	gpt53Codex := AIModelPrice{Input: 1.75, CachedInput: 0.17, Output: 14.00}
	grok46 := AIModelPrice{Input: 2.00, CachedInput: 0.50, Output: 6.00}
	flashIntro := AIModelPrice{Input: 0.75, CachedInput: 0.07, Output: 3.75}

	table := AIPriceTable{
		"opus": {
			"5.5": opus55,
			"5":   opus48,
			"4.8": opus48,
		},
		"sonnet": {
			"5.5": sonnet55,
			"5":   {Input: 2.00, CachedInput: 0.20, Output: 10.00},
			"4.6": sonnetRate,
			"4.5": sonnetRate,
		},
		"haiku": {
			// WakaTime's rate for prompts up to 100,000 tokens.
			"5.5": {Input: 0.10, CachedInput: 0.01, Output: 0.50},
			"4.5": {Input: 1.00, CachedInput: 0.10, Output: 5.00},
		},
		"fable": {
			"5.2": fable52,
			"5.1": {Input: 10.00, CachedInput: 0.25, Output: 50.00},
			"5":   {Input: 10.00, CachedInput: 1.00, Output: 50.00},
		},
		"mythos": {
			"5.2": fable52,
		},
		"gpt": {
			// "short context" rates where WakaTime lists one.
			"6.2-astra": {Input: 8.00, CachedInput: 0.40, Output: 40.00},
			"6.2-sol":   {Input: 2.00, CachedInput: 0.10, Output: 10.00},
			"6.1-sol":   {Input: 2.00, CachedInput: 0.10, Output: 10.00},
			"6.1-terra": {Input: 1.00, CachedInput: 0.05, Output: 5.00},
			"6-astra":   {Input: 10.00, CachedInput: 1.00, Output: 50.00},
			"6-sol":     {Input: 2.00, CachedInput: 0.20, Output: 10.00},
			"6-luna":    {Input: 0.10, CachedInput: 0.01, Output: 0.50},
			"5.6":       gpt56Sol,
			"5.6-sol":   gpt56Sol,
			"5.6-terra": {Input: 2.00, CachedInput: 0.20, Output: 12.00},
			"5.6-luna":  {Input: 0.20, CachedInput: 0.02, Output: 1.20},
			"5.5":       {Input: 5.00, CachedInput: 0.50, Output: 30.00},
			"5.4":       {Input: 2.50, CachedInput: 0.25, Output: 15.00},
			"5.3-codex": gpt53Codex,
		},
		"grok": {
			"4.7": grok46,
			"4.6": grok46,
			"4.5": {Input: 2.00, CachedInput: 0.30, Output: 6.00},
		},
		"gemini": {
			"4-neon":     {Input: 3.00, CachedInput: 0.15, Output: 15.00},
			"4-argon":    {Input: 4.00, CachedInput: 0.20, Output: 20.00},
			"4-carbon":   {Input: 4.00, CachedInput: 0.20, Output: 20.00},
			"4-hydrogen": {Input: 1.50, CachedInput: 0.07, Output: 7.50},
			"3.8-flash":  flashIntro,
			"3.7-flash":  flashIntro,
			"3.6-flash":  flashIntro,
			"3.5-flash":  {Input: 1.50, CachedInput: 0.15, Output: 9.00},
			"3.1-pro":    {Input: 2.00, CachedInput: 0.20, Output: 12.00},
		},
		"qwen": {
			"3.8-27b":   {Input: 0.50, CachedInput: 0.10, Output: 3.00},
			"3.8-max":   {Input: 2.00, CachedInput: 0.25, Output: 6.00},
			"3.8-flash": {Input: 0.15, CachedInput: 0.02, Output: 0.47},
			"3.7-max":   {Input: 2.50, CachedInput: 0.50, Output: 7.50},
		},
		// Products that pick the model themselves. WakaTime prices them at the model
		// it names for each; the version keys are WakaTime's own.
		"amp": {
			"opus-5.5": opus55,
			"5.6-sol":  gpt56Sol,
			"opus-4.8": opus48,
		},
		"cody": {
			"sonnet-5.5": sonnet55,
			"sonnet-5":   {Input: 2.00, CachedInput: 0.20, Output: 10.00},
			"sonnet-4.6": sonnetRate,
		},
		"copilot": {
			"5.3-codex": gpt53Codex,
			"grok-4.6":  grok46,
		},
		"cursor": {
			"grok-4.6": grok46,
		},
		"opencode": {
			"sonnet-4.6":       sonnetRate,
			"gemini-3.7-flash": flashIntro,
			"grok-4.6":         grok46,
		},
	}

	// Products WakaTime prices at the sonnet 4.6 benchmark rate.
	for _, wrapper := range []string{
		"cline", "continue", "goose", "kiro", "pi", "qoder", "roo", "roo code", "windsurf",
	} {
		table[wrapper] = map[string]AIModelPrice{"sonnet-4.6": sonnetRate}
	}

	return table
}
