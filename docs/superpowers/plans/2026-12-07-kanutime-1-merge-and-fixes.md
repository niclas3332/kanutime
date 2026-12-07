# KanuTime Plan 1: Upstream merge and bug fixes — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put the fork on current upstream wakapi and fix the four known bugs (activity chart crash, missing chart row, wrong AI models, "no price").

**Architecture:** Merge `muety/wakapi` master into `master`, upstream wins for time/duration/summary/ingestion logic. AI aggregation resolves the model from `heartbeats.ai_model`, falling back to upstream's user-agent parser; the agent (editor) becomes its own dimension; the two derived AI tables are recomputed once by a post-migration.

**Tech Stack:** Go 1.27 (as required by upstream after the merge), GORM, testify, chi; React SPA in `frontend/` (only touched in Task 6).

**Spec:** `docs/superpowers/specs/2026-12-07-kanutime-design.md` (sections 6.2, 6.3)

This is plan 1 of 8 (one per spec phase 6.1). Plans 2–8 are written after this one is done, against the merged code.

## Global Constraints

- Edit source only with Read/Edit/Write; read a whole file before changing it. Bash only for running things (go, npm, git, mysql, curl).
- Never modify existing tests to make them pass. Tests the merge itself brings in from upstream are taken as they are.
- Dev DB: MySQL on localhost:3306, DB `wakatime`, user `root`, config `wakapi.yml` (gitignored). Never drop/rebuild it; only additive migrations. Raw `heartbeats` rows are never updated.
- New columns/tables only via GORM AutoMigrate; data migrations via `registerPostMigration` + `hasRun`/`setHasRun`; no dialect-specific SQL.
- Local server: `go run . -config wakapi.yml` → `http://127.0.0.1:3001`, health `GET /api/health` → 200. Port 3000 is blocked.
- No `npm run build` while a Vite dev server runs. The checked-in bundle in `static/assets/app/` is rebuilt with `npm --prefix frontend run build` only in Task 6, with no dev server running.
- Commit on `master`. Do not push until the owner says so (CI runs on every push).
- Never print secrets: filter any config/env output (`pass|pw|psw|secret|token|key|salt|dsn|url`, case-insensitive, and `://user:pw@`).

## Review Focus

1. **Heartbeat ingestion after the merge** — a plugin POST to `/api/users/current/heartbeats.bulk` must still return 201 and store `ai_model`, `ai_cached_input_tokens`; the fork's CSRF middleware must not touch it. Test in Task 1 (Bruno `Heartbeats/Create heartbeats.bru` + manual curl).
2. **SPA with session cookie after upstream's "API keys only on API endpoints" change** — `/api/ui/*` must keep working with the login cookie and must reject API-key-only access the same way upstream does for non-API routes. Test in Task 1.
3. **Project activity chart with aliases** — concurrent rendering must not crash and every day must use the alias-resolved filter. Test in Task 2.
4. **AI heartbeats without any model token** (agent-only user agent like `claude-code/2.1.337 claude-code-wakatime/4.1.0`) — must land under model `unknown`, never under the editor name, and never in the human row. Test in Task 4.
5. **Recompute migration on a big history** — must run in the background, be idempotent, and leave `heartbeats` untouched. Test in Task 5 (row count of `heartbeats` before/after).

---

### Task 1: Merge upstream

**Files:**
- Modify: whatever the merge touches; expected conflicts in `main.go`, `services/activity.go`, `services/summary.go`, `services/aggregation.go`, `routes/summary.go`, `routes/settings.go`, `models/heartbeat.go`, `helpers/summary.go`, `config/config.go`, `go.mod`, `go.sum`, `services/services.go`
- Test: existing Go tests, `testing/` Bruno collection

**Interfaces:**
- Produces: upstream's `utils.ParseUserAgent(ua string) (utils.ParsedUserAgent, error)` with field `AIModel string`; `models.Heartbeat.AIModel` (string column `ai_model`) and `AICachedInputTokens`; `jellydator/ttlcache` instead of `patrickmn/go-cache`.

- [ ] **Step 1: Back up the dev DB**

Run: `mysqldump -uroot -h127.0.0.1 --single-transaction --no-tablespaces wakatime | gzip > ~/wakapi-dev-backup-2026-12-07-premerge.sql.gz`
Expected: file > 10 MB, `gzip -dc … | tail -1` shows `-- Dump completed`.

- [ ] **Step 2: Add the remote and merge**

```bash
git remote add upstream https://github.com/muety/wakapi.git
git fetch upstream
git merge upstream/master
```
Expected: merge stops with conflicts.

- [ ] **Step 3: Resolve conflicts by these rules**

- Time calculation, durations, summaries, aggregation, ingestion, caching: take upstream's version, then re-apply only the fork's additions on top (hooks for AI stats aggregation, branding, `/api/ui` wiring).
- `services/activity.go`: keep the fork's chart rendering (levels, scoped CSS, branding, project filter), switch the cache to upstream's `ttlcache` the same way upstream did in this file.
- `models/heartbeat.go`: upstream's `AIModel` and `AICachedInputTokens` fields win; drop any duplicate field the fork added under the same JSON name. Keep the fork's `gorm:"column:a_iprompt_length"` pin.
- Aggregation lock: upstream's mutex-protected lock is used by both the old settings route and the fork's `/api/ui` regenerate endpoint (`routes/api/ui/settings_data.go`) — one lock, not two.
- `go.mod`: upstream's versions; keep the fork's extra dependencies.
- Upstream's previous/next period navigation (#711) lives in the old server-rendered summary page; its SPA counterpart is built in plan 3 (range picker), not here.

- [ ] **Step 4: Build and run all Go tests**

Run: `go build ./... && go vet ./... && go test ./...`
Expected: all PASS.

- [ ] **Step 5: Run the fork's frontend typecheck**

Run: `npm --prefix frontend ci && npm --prefix frontend run typecheck`
Expected: no errors.

- [ ] **Step 6: Start against the dev DB and check migrations and ingestion**

Run: `go run . -config wakapi.yml`, wait for `GET /api/health` = 200.
Expected: no `ERROR` lines during migration; `SELECT COUNT(*) FROM heartbeats` unchanged vs. before the merge (301,069 + whatever arrived; compare with the number noted in Step 1).

Then POST one heartbeat with an AI user agent (`User-Agent: wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 opus/5-5 claude-code/2.1.337 claude-code-wakatime/4.1.0`, `category: "ai coding"`, `ai_cached_input_tokens: 123`) to `/api/users/current/heartbeats.bulk` using a **test** API key created for a local test user (never the owner's key).
Expected: 201; the stored row has `ai_model = 'Opus'`, `editor` = what upstream's parser yields (prod data shows `Claude` for this user agent), `ai_cached_input_tokens = 123`.

- [ ] **Step 7: Check the SPA API with cookie vs. API key**

`GET /api/ui/bootstrap` with only `Authorization: Basic <test key>` → expect the same status upstream returns for API-key access to non-API routes after "restrict api keys to api endpoints only" (read upstream's middleware test to know the expected value). With a session cookie of the test user → 200.

- [ ] **Step 8: Commit**

```bash
git add -A
git commit -m "chore: merge upstream muety/wakapi master"
```

---

### Task 2: Activity chart crash

**Files:**
- Modify: `services/activity.go` (`getChartPastYear`)
- Test: `services/activity_test.go`

**Interfaces:**
- Consumes: `mocks.SummaryServiceMock.Aliased(...)`, `mocks.BrandingServiceMock` (existing)

- [ ] **Step 1: Write the failing test**

```go
func TestActivityService_ProjectChartGivesEveryDayItsOwnFilter(t *testing.T) {
    // summary mock records the *models.Filters pointer of every Aliased call and
    // returns models.NewEmptySummary(); branding mock returns defaults.
    // GetChart(user, ChartOptions{Interval: models.IntervalPast12Months, Project: "wakapi", SkipCache: true})
    // assert: no error; len(recorded) == number of days in the chart;
    //         all recorded pointers are distinct;
    //         every recorded filter has Project == OrFilter{"wakapi"} and SelectFilteredOnly == true
}
```

- [ ] **Step 2: Run it under the race detector, verify it fails**

Run: `go test -race ./services -run TestActivityService_ProjectChartGivesEveryDayItsOwnFilter -v`
Expected: FAIL (shared pointer assertion, and/or `DATA RACE` report).

- [ ] **Step 3: Build the filter inside the submitted closure**

In `getChartPastYear`, create `models.NewFiltersWith(models.SummaryProject, opts.Project).WithSelectFilteredOnly()` per task instead of once before the loop; `nil` stays `nil` when no project is set.

- [ ] **Step 4: Run the test and the package with `-race`**

Run: `go test -race ./services -v`
Expected: PASS, no `DATA RACE`.

- [ ] **Step 5: Commit**

```bash
git add services/activity.go services/activity_test.go
git commit -m "fix: give every day of the activity chart its own filter (concurrent map write crash)"
```

---

### Task 3: Missing row in "Activity past 12 months"

**Files:**
- Modify: unknown until reproduced (candidates: `services/activity.go` grid math, `frontend/src/components/charts/Heatmap.tsx`, the SPA component that inlines the SVG)
- Test: `services/activity_test.go` or a frontend check, depending on the cause

Use superpowers:systematic-debugging. The owner reported "eine Reihe fehlt" on the dashboard's "Activity past 12 months".

- [ ] **Step 1: Reproduce**

Fetch `GET /api/activity/chart/niclas.svg?dark&noattr` from the local server (needs the owner's sharing setting or a session) and count `<rect>` per row: row index = `(y - 25) / 23`. Expected 7 distinct row indices. Then open the dashboard in the Playwright browser (the owner logs in himself on `localhost:3001/login`) and screenshot the card at 1440 and 375 px.

- [ ] **Step 2: Name the cause in one sentence and write a test that fails because of it**

E.g. if the server SVG is complete but the card crops it: assert in the component that the container height follows the SVG `viewBox`; if the server misses a weekday: a Go test that renders a chart whose range starts on each weekday and asserts 7 row indices.

- [ ] **Step 3: Fix, run the test, check both widths again in the browser**

Expected: all 7 rows (Mon–Sun) visible at 1440 and 375 px, for a week start of Monday and of Sunday (user setting `start_of_week`).

- [ ] **Step 4: Commit**

```bash
git commit -am "fix: show all seven weekday rows in the activity chart"
```

---

### Task 4: Resolve AI model, version and agent correctly

**Files:**
- Modify: `models/ai_stats.go` (remove `Heartbeat.AIModel()` method — the name now collides with upstream's `AIModel` field; add `Agent` to `AIStatsDaily`, `AISessionDaily`, `AIStatsKey`; add constant)
- Modify: `services/ai_stats.go` (`computeDay`)
- Create: `services/ai_model.go`
- Test: `services/ai_model_test.go`, existing `services/ai_stats_test.go` (must stay green unchanged except where it calls the removed method — none do)

**Interfaces:**
- Consumes: `utils.ParseUserAgent` (Task 1), `models.NormalizeModelVersion` (existing)
- Produces:
  - `const models.AIUnknownModel = "unknown"`
  - `AIStatsDaily.Agent string` `gorm:"size:64; uniqueIndex:idx_ai_stats_daily_key,priority:6"`
  - `AISessionDaily.Agent string` `gorm:"size:64"`
  - `AIStatsKey.Agent string`
  - `func resolveAIModel(h *models.Heartbeat) (model, version, agent string)` in `services/ai_model.go`

Rules for `resolveAIModel` (only called for `h.IsAI()`):
- `agent` = `strings.ToLower(h.Editor)`.
- `model` = `strings.ToLower(h.AIModel)` if set, else `strings.ToLower(utils.ParseUserAgent(h.UserAgent).AIModel)`, else `models.AIUnknownModel`.
- `version` = `versionFromUserAgent(h.UserAgent, model)` (move the existing helper from `models` to `services/ai_model.go` together with its behaviour; keep `NormalizeModelVersion` exported in `models`, the price editor uses the same normalisation); `""` for `unknown`.

- [ ] **Step 1: Write the failing table test**

```go
func TestResolveAIModel(t *testing.T) {
    cases := []struct{ name, aiModel, editor, ua, model, version, agent string }{
        {"model column set", "Opus", "Claude", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 opus/5-5 claude-code/2.1.337 claude-code-wakatime/4.1.0", "opus", "5.5", "claude"},
        {"old row, model only in user agent", "", "Claude-code", "wakatime/v2.20.5 (darwin-25.3.0-arm64) go1.26.4 opus/4-8 claude-code/2.1.161 claude-code-wakatime/4.1.0", "opus", "4.8", "claude-code"},
        {"gpt variant", "Gpt", "Codex-vscode", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 gpt/6-sol-medium codex-vscode/0.172.0 claude-code/2.1.337 claude-code-wakatime/4.1.0", "gpt", "6-sol-medium", "codex-vscode"},
        {"dated version", "", "Claude-code", "wakatime/v2.20.5 (darwin) go1.26.4 haiku/4-5-20251001 claude-code/2.1.161", "haiku", "4.5", "claude-code"},
        {"no model anywhere", "", "Claude", "wakatime/v2.28.4 (darwin-27.2.0-arm64) go1.27.3 claude-code/2.1.337 claude-code-wakatime/4.1.0", "unknown", "", "claude"},
        {"ide ai heartbeat", "", "Phpstorm", "wakatime/v2.28.4 (darwin) go1.27.3 PhpStorm/2026.2.1 PhpStorm-wakatime/16.0.0", "unknown", "", "phpstorm"},
    }
    // for each: h := &models.Heartbeat{Category: models.AICategory, AIModel: c.aiModel, Editor: c.editor, UserAgent: c.ua}
    // model, version, agent := resolveAIModel(h); assert all three equal
}
```

If upstream's parser returns a model for one of these user agents that differs from the table (check its own tests first), the parser wins and the case is corrected to upstream's answer — with a comment naming the upstream test.

- [ ] **Step 2: Add a computeDay test for the agent dimension**

```go
func TestAIStats_AgentsAreKeptApart(t *testing.T) {
    // two AI heartbeats, same day/project/model "Opus" (ai_model set), editors "Claude" and "Codex-cli"
    // assert: 2 rows, agents {"claude","codex-cli"}, both Model == "opus"
}
func TestAIStats_UnknownModelIsNotTheHumanRow(t *testing.T) {
    // one AI heartbeat without model token (editor "Claude"), one human heartbeat with HumanLineChanges
    // assert: AI row Model == models.AIUnknownModel; human row Model == "" and Agent == ""
}
```

- [ ] **Step 3: Run, verify both fail**

Run: `go test ./services -run 'TestResolveAIModel|TestAIStats_' -v`
Expected: FAIL (undefined `resolveAIModel`, no `Agent` field).

- [ ] **Step 4: Implement**

`resolveAIModel` as specified; `computeDay` uses it and puts `Agent` into the key, the row and the session; remove `Heartbeat.AIModel()` from `models/ai_stats.go`. Existing tests in `services/ai_stats_test.go` build heartbeats with `Editor: "Opus"` and no `AIModel`; with the new rules their model comes from the user agent (`opus/5` → `opus`, `5`), so they stay green unchanged.

- [ ] **Step 5: Run all service tests**

Run: `go test ./services ./models -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add models/ai_stats.go services/ai_model.go services/ai_model_test.go services/ai_stats.go services/ai_stats_test.go
git commit -m "fix: read the ai model from ai_model or the user agent, keep the agent apart"
```

---

### Task 5: Recompute the derived AI tables once

**Files:**
- Create: `migrations/20261207_recompute_ai_stats.go`
- Modify: `repositories/ai_stats.go` (add `DeleteAll() error`)
- Test: `repositories/ai_stats_test.go` if a repository test pattern exists for sqlite in-memory; otherwise verified in Step 3 against the dev DB

**Interfaces:**
- Consumes: `migrations.backfillUser(aiStatsService, heartbeatService, user)` (existing), `hasRun`/`setHasRun`
- Produces: post-migration `20261207-recompute_ai_stats`

Rules: `background: true`; skip if `hasRun`; skip (and only `setHasRun`) if `20260819-backfill_ai_stats` has not run yet — that one will build the tables with the new code anyway; otherwise `DeleteAll()` on `ai_stats_daily` and `ai_sessions_daily`, then `backfillUser` for every user, then `setHasRun`. A failure for one user is logged and does not stop the others (same as the existing backfill).

- [ ] **Step 1: Write the migration and `DeleteAll`**

- [ ] **Step 2: Build and run Go tests**

Run: `go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 3: Run against the dev DB and check the result**

Record `SELECT COUNT(*) FROM heartbeats`, start the server, wait for the log line `finished backfilling ai statistics`.
Expected:
- `heartbeats` count unchanged (apart from newly ingested rows).
- `SELECT DISTINCT model FROM ai_stats_daily` contains `opus`, `sonnet`, `haiku`, `gpt`, `grok`, `fable`, `unknown`, `''` — and **not** `claude`, `claude-code`, `codex-cli`, `phpstorm`.
- `SELECT agent, SUM(ai_input_tokens) FROM ai_stats_daily GROUP BY agent` sums equal `SELECT LOWER(editor), SUM(ai_input_tokens) FROM heartbeats WHERE category='ai coding' GROUP BY LOWER(editor)` (same date range, exact match).
- Restarting the server does not run it again (`key_string_values` has the key).

- [ ] **Step 4: Commit**

```bash
git add migrations/20261207_recompute_ai_stats.go repositories/ai_stats.go
git commit -m "fix: recompute ai statistics once with the corrected model resolution"
```

---

### Task 6: Unknown model and agents in the AI overview

**Files:**
- Modify: `routes/api/ui/ai.go` (`buildAggregates`, DTOs)
- Modify: `frontend/src/api/types.ts`, `frontend/src/pages/AiOverview.tsx`
- Rebuild: `static/assets/app/` via `npm --prefix frontend run build` (no dev server running)
- Test: `routes/api/ui/ui_test.go`

**Interfaces:**
- Produces: `aiModelDTO.Agent` is **not** added; instead `aiOverviewResponse.ByAgent []aiAgentDTO` with `Agent string`, `Lines aiLinesDTO`, `Tokens aiTokensDTO`, `Cost models.AICost`, `PromptCount int`, `SessionCount int`. `ByModel` keeps its shape; the `unknown` model appears there like any other model.

Rule: the human row is `row.Model == ""`; `models.AIUnknownModel` is an AI row and goes into `ByModel` and `ByAgent`.

- [ ] **Step 1: Write the failing test**

```go
func TestBuildAggregates_UnknownModelAndAgents(t *testing.T) {
    // rows: {Model:"opus",ModelVersion:"5.5",Agent:"claude",AIInputTokens:1_000_000}
    //       {Model:"unknown",Agent:"claude",AIInputTokens:500_000}
    //       {Model:"",Agent:"",HumanLinesAdded:10}
    // prices: models.DefaultAIPrices() (after Task 7 contains opus 5.5)
    // assert: ByModel has "opus" and "unknown"; unknown entry Cost.Priced == false;
    //         Totals.UnpricedTokens == 500_000;
    //         ByAgent has exactly one entry "claude" with Tokens.Input == 1_500_000
}
```

- [ ] **Step 2: Run, verify it fails** — `go test ./routes/api/ui -run TestBuildAggregates_UnknownModelAndAgents -v` → FAIL.

- [ ] **Step 3: Implement `ByAgent`; in `AiOverview.tsx`:**
  - show the model `unknown` as "Unknown model" with the hint "The plugin did not report which model ran";
  - add an "Agents" table next to the model table (same columns as the model table);
  - when `Totals.UnpricedTokens > 0`, show "X% of tokens have no price" above the cost figure; for admins (`bootstrap.user.is_admin`) the sentence links to Settings → Admin → AI prices.

- [ ] **Step 4: Run Go tests and the frontend typecheck, rebuild the bundle**

Run: `go test ./... && npm --prefix frontend run typecheck && npm --prefix frontend run build`
Expected: PASS; `git status` shows changed files under `static/assets/app/`.

- [ ] **Step 5: Commit**

```bash
git add routes/api/ui frontend/src static/assets/app
git commit -m "feat: show unknown models and a per-agent breakdown in the ai overview"
```

---

### Task 7: Current price table

**Files:**
- Modify: `models/ai_prices.go` (`DefaultAIPrices`, doc comment date)
- Test: `models/ai_prices_test.go`

- [ ] **Step 1: Read the current table** at https://wakatime.com/faq#ai-model-cost (web fetch). Note every model/version/input/cached/output row.

- [ ] **Step 2: Write the failing test** with the rows the dev DB actually uses, values copied from Step 1:

```go
func TestDefaultAIPrices_CoverModelsInUse(t *testing.T) {
    table := DefaultAIPrices()
    for _, mv := range [][2]string{{"opus","5.5"},{"sonnet","5.5"},{"haiku","5.5"},{"gpt","6-sol-medium"},{"fable","5"},{"grok","4.5"}} {
        price, ok := table.Lookup(mv[0], mv[1])
        assert.True(t, ok, mv)
        // assert.Equal(t, <input from FAQ>, price.Input) etc. for each row
    }
}
```
If the FAQ has no exact row for a version in use (e.g. `6-sol-medium`), the test asserts the fallback rule instead (newest version of the model) and the gap is listed in the commit message.

- [ ] **Step 3: Run, verify it fails; update `DefaultAIPrices`; run again → PASS**

Run: `go test ./models -v`

- [ ] **Step 4: Commit**

```bash
git add models/ai_prices.go models/ai_prices_test.go
git commit -m "chore: update default ai prices to the wakatime faq table of 2026-12-07"
```

---

### Task 8: End-to-end check

- [ ] **Step 1:** `go test -race ./... && npm --prefix frontend run typecheck` → all PASS.
- [ ] **Step 2:** Start the server against the dev DB. The owner logs in himself in the Playwright browser on `localhost:3001/login`. Check: dashboard and a project detail page load without server crash (project activity chart); "Activity past 12 months" shows 7 rows; AI overview lists Opus/Sonnet/Haiku/GPT/… with versions and prices, "Unknown model" without price and with its hint, the Agents table; no "no price" on any model that is in the price table.
- [ ] **Step 3:** Compare one week against SQL: AI overview total input tokens for 30.11.–06.12. = `SELECT SUM(ai_input_tokens) FROM heartbeats WHERE category='ai coding' AND time >= … AND time < …` (user time zone bounds).
- [ ] **Step 4:** Report to the owner and ask whether to push `master`.
