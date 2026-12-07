# KanuTime — design

Date: 2026-12-07 · Repo: `niclas3332/wakapi` (fork of `muety/wakapi`), branch `master`

## 1. Intent

The fork already has a React SPA (dashboard, projects, leaderboard, settings, insights, wrapped, AI overview) built on 19.08.2026 (see the earlier plan `~/.claude/plans/hier-hast-du-ein-parallel-pnueli.md`). The owner uses it as his self-hosted WakaTime replacement and wants it to become a **product of its own: KanuTime**.

What KanuTime has to do, in the owner's words: it must **inform**, not only look good. Opening it should tell you how much you coded, how that compares to before, what stood out, how AI was involved and what it cost, and how the coding time turned into commits.

Target: at least the feature range of wakatime.com's dashboard (activity overview, AI coding block, project cards with AI stats), plus things WakaTime does not have (sessions, calendar, goals, GitHub, shareables).

## 2. Goals

1. Merge the 126 upstream commits so the fork stands on current wakapi (new `ai_model` column, cache tokens, think-time exclusion, timezone-aligned summaries, perf fixes).
2. Fix the known bugs: activity chart crash, missing row in "Activity past 12 months", wrong AI models, "no price" everywhere in AI overview.
3. Rebrand to **KanuTime** (canoe logo) with the chosen dark design "Night Glow" (mockup H, approved).
4. Extend the dashboard (mockup H + v4, approved) and add the new pages Sessions, Calendar, Goals, GitHub, Shareables, plus a ⌘K search.
5. UI in English and German (owner's rule for all his projects); README stays English.
6. Finish the cutover started on 19.08. (SPA on the real paths, old templates removed).

## 3. Non-goals

- No change to how time is calculated. KanuTime uses upstream wakapi's duration logic. It does not try to reproduce WakaTime's numbers (WakaTime gets its data only through wakapi's relay and computes differently; known differences: 600 s vs. 15 min heartbeat timeout, upstream excludes AI think time).
- No WakaTime-only metrics that need data the plugins do not send to wakapi: "Human review %", "Human follow-up %", comparisons with other WakaTime users.
- No GitHub webhooks / GitHub App / OAuth in this round (approach A only, see 6.7).
- No renaming of Go module path, env vars (`WAKAPI_*`), config keys, binary name or DB tables. Keeps future upstream merges possible.
- No rebuild of the database. Existing data stays; only additive migrations.

## 4. Anti-goals (would make it a failure even if it works)

- Any existing wakapi function lost (multi-tenancy, all settings, API keys, badges, shields, compat API, import, relay, public leaderboard, `base_path` operation).
- A dashboard that looks nice but shows less than today's (mockup H) or wrong numbers.
- The "AI default look": rounded cards combined with `shadow-[inset_2px_0_0_0_var(--color-accent)]` accent bars. Removed everywhere.
- Text that is hard to read: every text colour must reach WCAG AA (4.5:1) on its background; large numbers at least 3:1.
- Silent data gaps: where data cannot be complete (cache tokens before the upstream update, prices missing for a model), the UI says so.

## 5. Constraints

- Go backend (chi, GORM), SPA in `frontend/` (Vite 8, React 19, react-router 8, TanStack Query 5, Tailwind 4), built bundle checked in under `static/assets/app/` (existing convention).
- Databases: sqlite, MySQL/MariaDB, Postgres, CockroachDB. New tables/columns only via GORM AutoMigrate; data migrations via `registerPostMigration` with `hasRun` gate; no dialect-specific SQL.
- CSP `default-src 'self' 'unsafe-inline' 'unsafe-eval'`: no external fonts/CDNs. Fonts (Bricolage Grotesque, OFL) are bundled.
- Dev DB is a copy of prod (MySQL 8.0.40 on localhost, DB `wakatime`, dumped 07.12.2026). Never dropped or rebuilt. Backups of both states exist in the session scratchpad.
- Local instance: `http://localhost:3001` (`go run . -config wakapi.yml`); port 3000 is blocked on the owner's Mac.
- Owner's working rules: edit files only with Read/Edit/Write (never sed/python); read whole files before changing them; no `npm run build` while a Vite dev server runs; never modify tests to make them pass; ask before new abstractions; commit to `master`.

## 6. The design

### 6.1 Phase order

1. Upstream merge
2. Bug fixes (crash, SVG row, AI model/price)
3. Brand + design system (KanuTime, Night Glow, i18n scaffold)
4. Dashboard extension
5. New pages: Sessions, Calendar, Goals, GitHub, Shareables, ⌘K
6. Existing pages restyled + extended (Projects, Insights, AI Overview, Wrapped, Leaderboard, Settings)
7. Cutover + cleanup (old plan phases 6 and 7)
8. Deploy to Unraid (separate go from the owner)

Each phase ends with: Go tests green, frontend typecheck green, numbers checked against SQL on the dev DB, pages checked in a browser at 375/768/1440 px, one commit on `master`.

### 6.2 Upstream merge

`git merge muety/master` into `master` (merge, not rebase — the fork's history is published). Expected conflict areas: `main.go`, `services/activity.go` (go-cache → ttlcache), `services/summary.go`, `services/aggregation.go`, `routes/summary.go`, `routes/settings.go` (aggregation lock race fixed upstream; the fork moved that logic to `routes/api/ui`), `models/heartbeat.go`, `helpers/summary.go`, `config/config.go`, `go.mod/go.sum`.

Rules for resolving:
- Upstream behaviour wins for time calculation, durations, summaries, aggregation, ingestion, caching.
- The fork's additions (SPA, `/api/ui`, AI stats, branding, CSRF) are adapted to upstream's new APIs.
- Upstream's aggregation-lock fix must also cover the fork's `/api/ui` regenerate endpoint.
- Upstream's "previous/next period" navigation (#711) has to be added to the SPA's range picker (parity).
- Upstream's breaking change "API keys only on API endpoints" must not break the SPA (it uses the session cookie) — verify.

### 6.3 Bug fixes

**Crash (`fatal error: concurrent map writes`).** `ActivityService.getChartPastYear` shares one `*models.Filters` across the worker-pool goroutines; `Filters.WithAliases` writes into its `aliasCount` map. Fix: build a fresh filter per goroutine. Add a test that renders a project chart with aliases under the race detector.

**Missing row in "Activity past 12 months".** Reported by the owner, not yet reproduced. To do: reproduce in the browser (dashboard and SVG endpoint `/api/activity/chart/{user}.svg`), find the cause, fix, and check with weeks starting Monday and Sunday.

**AI models.** Upstream now stores the model in `heartbeats.ai_model`, but only for heartbeats ingested after the upstream update (parsed from the user agent at ingestion, `utils.ParseUserAgent`). Upstream migration `20260820-fix_ai_model_as_editor` only rewrote `editor` for old AI rows; it did not fill `ai_model`. In the dev DB, e.g. 15,812 `Claude-code` rows (Jun–Sep 2026) have `ai_model = NULL`. The fork's AI aggregation still reads the model from `editor`. Fix:
- Model = `ai_model` when set, otherwise parsed from the stored `user_agent` during aggregation, using upstream's own parser (`opus/4-8` → model `opus`). Raw heartbeats stay untouched (no backfill of `heartbeats.ai_model`). *(Builder's call: keeps the "raw data untouched" rule and still prices history.)*
- Agent = `editor`; version = the `model/version` token of the user agent (`opus/5-5` → `5.5`, `gpt/6-sol-medium` → `6-sol-medium`).
- `ai_stats_daily` gets an `agent` column (AutoMigrate) and the unique index includes it. Because the stored rows are wrong, a new post-migration recomputes `ai_stats_daily`/`ai_sessions_daily` once (delete + backfill of only these two derived tables).
- Only when neither `ai_model` nor the user agent contains a model, the row counts as "unknown model" — never as a model named after the editor.

**"No price".** Two causes: wrong model names (above) and missing versions. Fix: update the default price table to the current WakaTime FAQ table (fetch it during implementation, includes Opus/Sonnet/Haiku 5.5, GPT 6 variants); lookup order model+version → model latest → "no price" with a visible hint and a link to the admin price editor. The UI shows which share of tokens had no price.

**Cache tokens.** Stored since the upstream update. For periods before the first heartbeat with `ai_cached_input_tokens IS NOT NULL` the UI shows "cache tokens not recorded before <date> — cost is too low".

### 6.4 Brand and design system

- Name **KanuTime**, canoe logo (yellow canoe, violet paddle, blue wave; SVG from the approved mockup). Delivered as the default values of the existing branding service (`models/branding.go`), so the admin can still override them. Favicon, page titles, SPA, server-rendered pages (landing, login, signup, password reset, imprint, setup) and the activity/badge SVG attribution all use it.
- Design "Night Glow" (mockup H): background `#100f18`, panels `#17151f`, lines `#272435`, text `#efedf7`, muted `#b2aec4`, subtle `#8f8aa4`, accent amber `#ffc53d`, secondary violet `#a98bff`, up `#7ee2a8`, down `#ff8f8f`. Font Bricolage Grotesque (bundled, tabular numbers for figures). Rounded panels (16 px) without accent bars or inset shadows; the active menu item is a filled background.
- Sidebar ~13 rem with icons, groups General / AI / Account.
- Project colours: one colour per project, stable over time (hash of the project name into a validated palette), used identically in every chart.
- Every text/background pair is checked for contrast as part of the phase.
- The server-rendered pages get the same tokens via the existing Tailwind build (`tailwind.config.js` + `app.dist.css`).

**i18n.** English and German. A small typed message catalogue in the SPA (`frontend/src/i18n/{en,de}.ts`) plus a hook; language from the user's browser, switchable in Settings. Server-rendered pages get the same two languages. This is a new pattern for the project; the owner's standing rule requires it.

### 6.5 Dashboard

Mockups (approved, copied into the repo): `docs/superpowers/specs/2026-12-07-kanutime-mockups/` — `dashboard-h.html` (panel "H — Night Glow, dense" is the approved one), `dashboard-v4.html` (the extra blocks), `name-logo.html` (option D is the canoe logo; the name there is a placeholder, the name is KanuTime).

Baseline is **mockup H plus everything the current SPA dashboard already has**: the five filters, project detail mode (branch and file charts), top-N per chart, hourly breakdown, data-retention hint, onboarding for empty data. Nothing of that is dropped; H defines the look and the extra blocks.

Everything from mockup H stays, plus v4:

1. Header: greeting, range picker with **all ten existing intervals and their hotkeys** (Today, Yesterday, This week, Last 7 days, This month, Last 30 days, Past 6 months, Past 12 months, This year, All time — as in `frontend/src/lib/interval.ts`), Custom, previous/next (upstream #711). The `wakapi_summary_interval` cookie and URL values keep working. Compared period shown in words.
2. KPI row: coded (big, with change vs. previous period), today vs. goal, daily average, most active day, active days + streak, AI cost — each with change and sparkline where it makes sense.
3. Time per day by project (stacked bars) + "What stood out" (generated sentences: busiest day, project of the period, gaps/streak, AI share, biggest increase/decrease).
4. Today as a 24 h timeline (sessions coloured by project, "now" marker).
5. AI Coding block: AI share ring, AI lines, human lines, tokens (input / cache / output), cost, prompts, sessions, cost per coded hour, agents. Each with change vs. previous period.
6. Project cards: time, change vs. previous period, share bar, AI share ring, AI/human changes, prompts, sessions, tokens, spend, main language, glow in project colour.
7. Projects / languages / editors / machines breakdowns.
8. Activity past 12 months (all 7 rows) + legend.
9. GitHub block (when the user has connected GitHub): commits, PRs opened/merged + time to merge, lines committed, coding time per commit, recent commits with the time they took, "coded but not committed".

"Previous period" *(builder's call)*:
- Rolling ranges (last 7/30 days, past 6/12 months, custom): the same length directly before.
- Calendar ranges that are still running (this week/month/year): the same elapsed part of the previous unit (this week Mon–Wed vs. last week Mon–Wed; this year until 07.12. vs. last year until 07.12.).
- Finished calendar ranges (yesterday): the unit before (the day before).
- Today: the same weekday last week, up to the same time of day.
- All time: no comparison.

### 6.6 New pages

- **Sessions.** One row per working session (start, end, length, project, language, branch, AI share, prompts). A session = consecutive durations with gaps below the user's heartbeat timeout. Longest sessions, sessions per day, context switches per day (project changes within one hour), heatmap hour × weekday.
- **Calendar.** Month grid with time per day (shaded like the heatmap), goal reached marker, click opens the day: timeline, projects, sessions, commits.
- **Goals.** User-defined goals: period (day/week), target (minutes), optional scope (project, language, label, category), direction (at least / at most — "at most" is the overwork guard), weekdays the goal applies to. Shows progress now, streak, success history as a calendar strip. Dashboard "Today" KPI uses the first daily goal. New table `goals` (AutoMigrate). Progress computed from summaries on request; no background job.
- **GitHub** (approach A). Settings: a fine-grained read-only token per user and a repo picker. The token is encrypted at rest (AES-GCM) with a new config key `security.secrets_key` / `WAKAPI_SECRETS_KEY` *(builder's call)*. Without that key the GitHub feature is off and Settings says why; it is never derived from `password_salt` (different purpose) or `cookie_key` (random per start when unset). If the key changes, stored tokens become unreadable and the user is asked to reconnect. A job in the existing job queue polls every 15 min: commits (author = the user's GitHub login), pushes are derived from commit timestamps on the default branch, PRs (opened, merged, closed, time to merge). Stored in new tables `github_repos`, `github_commits`, `github_pull_requests` (AutoMigrate). Project ↔ repo mapping by name, overridable per repo. Page: commits per day vs. coding time, time per commit (editor time on the mapped project between the previous and this commit), PR stats, "coded but not committed". Rate limits respected (conditional requests with ETag).
- **Shareables** (decided by the owner). One place for everything public. Each shareable is switched on and off on its own:
  - Kinds: public profile page, embeddable SVG cards (activity, languages, projects, weekly summary, AI share), JSON endpoint, existing badges, shields.io endpoints, readme-stats card.
  - Every enabled shareable gets **its own URL with a random secret token** (e.g. `/s/{token}.svg`). The URL returns only the data of that one shareable and nothing else. The token can be regenerated (old URL stops working) and the shareable can be deleted.
  - Each shareable stores its own settings: which data (e.g. which projects, languages), range, theme, and for AI cards which AI figures. Cost is never public unless the user selects it explicitly for that card.
  - **"Public API" master switch:** only when the user enables it, the existing public endpoints (`/api/compat/...` stats, badges by username, sharing permissions as today) work without a token. Off by default for new users; for existing users the current sharing permissions are kept as they are, so nothing breaks.
  - New table `shareables` (id, user_id, kind, token hash, config JSON, enabled, created/last used). Tokens stored hashed; shown once on creation and on regenerate.
  - Settings → Integrations links to this page; the badge/readme parts move here.
- **⌘K search.** Jump to pages, projects, languages; actions like "regenerate summaries" stay in Settings.

### 6.7 Existing pages

- **Projects:** list with sparkline, change vs. previous period, AI share, last active; detail page with timeline, branches, files (file name, path on hover), languages, sessions, commits.
- **Insights:** as today + "compare two periods" (side by side, with differences).
- **AI Overview:** fixed models/prices; cost per project and per agent; "no price" hint with link to the price editor.
- **Wrapped, Leaderboard, Settings:** restyled; Settings gets GitHub and language sections; all existing settings stay.

### 6.8 Cutover and cleanup

As planned on 19.08.: SPA served on the real paths (`/summary` → `/dashboard` stays reachable via redirect), `/app/*` → 301, old server-rendered page handlers and templates removed, unused vendor JS removed, `app.dist.css` rebuilt for the remaining templates. Bruno tests adjusted to the new behaviour (not weakened).

### 6.9 Deploy (separate step, owner's go required)

Image `ghcr.io/niclas3332/kanutime` built by a build-only GitHub Actions workflow on `workflow_dispatch`, then the Unraid template `my-wakapi.xml` switched from `ghcr.io/muety/wakapi` to it after a MySQL dump of `wakatime` on .150. Uses the owner's skills `github-build-pipeline` and `unraid-docker-template`.

## 7. Approaches considered

**Visual direction.** Seven mockups (Warm Paper, Terminal Night, Color Blocks, Night Glow, Thermal, Midnight Editorial, Control Room). The owner chose **H, Night Glow dense**: the dark mode of music.niclas.xyz with the information density of a control-room dashboard. Light themes were out (must be dark); F was "absolutely not mine"; G was too neutral.

**GitHub data.** A: per-user token + polling (chosen — simple, works without a public URL, isolated per user). B: GitHub App + webhooks (instant, but app registration, public URL and much more code). C: OAuth connect + polling (nicest login, but an OAuth app per instance). B/C can be added later on top of A's tables.

**Name.** Pulse, Tally, Stint, WakaWaka were proposed; the owner chose **KanuTime** ("Kanu" because he is German; waka is Māori for canoe).

## 8. Decided by the owner

- Design H; name KanuTime with the canoe logo; dark only.
- Dashboard keeps all H graphs and adds the v4 blocks.
- GitHub approach A, repos chosen per user (for him: `niclas3332`).
- Time calculation stays wakapi's; cache tokens before the upstream update are lost.
- Shareables: one switch per shareable, own secret URL per shareable with only the selected data; a separate "Public API" switch opens the full public API.

## 8a. Testing the GitHub integration

Automated tests use a fake GitHub API (`httptest` server with recorded responses), no real token. For a manual end-to-end test the owner creates a fine-grained, read-only token for `niclas3332` and enters it himself in Settings on `localhost:3001`. The token of the `gh` CLI is not used inside the app: it is a live credential with write access to all repos.

## 9. Left to the builder

- Exact component structure, chart implementation, query shapes, caching.
- Wording of generated insight sentences (EN + DE).
- Palette for project colours (must pass the contrast/CVD checks of the existing `lib/colors.ts`).
- Order of work inside a phase.
