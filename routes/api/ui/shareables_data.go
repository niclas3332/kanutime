package ui

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/duke-git/lancet/v2/datetime"
	"github.com/jellydator/ttlcache/v3"

	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
)

// shareCacheTTL is how long a rendered shareable is reused. Public cards are fetched
// by every visitor of a readme, and the numbers behind them move slowly.
const shareCacheTTL = 15 * time.Minute

// ShareRenderer builds what a shareable shows. The public /s/ routes and the owner's
// preview both use it, so the preview is exactly what the world sees.
type ShareRenderer struct {
	summarySrvc   services.ISummaryService
	aiStatsSrvc   services.IAIStatsService
	heartbeatSrvc services.IHeartbeatService
	brandingSrvc  services.IBrandingService
	cache         *ttlcache.Cache[string, *shareOutput]
}

type shareOutput struct {
	Body        []byte
	ContentType string
}

func NewShareRenderer(summaryService services.ISummaryService, aiStatsService services.IAIStatsService, heartbeatService services.IHeartbeatService, brandingService services.IBrandingService) *ShareRenderer {
	cache := ttlcache.New[string, *shareOutput](
		ttlcache.WithTTL[string, *shareOutput](shareCacheTTL),
		ttlcache.WithDisableTouchOnHit[string, *shareOutput](),
	)
	go cache.Start()
	return &ShareRenderer{
		summarySrvc:   summaryService,
		aiStatsSrvc:   aiStatsService,
		heartbeatSrvc: heartbeatService,
		brandingSrvc:  brandingService,
		cache:         cache,
	}
}

// render produces the output of one shareable kind. The cache key holds everything the
// output depends on, so a changed config never serves an old rendering.
func (r *ShareRenderer) render(user *models.User, kind string, cfg models.ShareableConfig, theme string) (*shareOutput, error) {
	cfgJSON, _ := json.Marshal(cfg)
	key := fmt.Sprintf("%s|%s|%s|%s|%d", user.ID, kind, cfgJSON, theme, r.brandingSrvc.Revision())
	if item := r.cache.Get(key); item != nil {
		return item.Value(), nil
	}

	var (
		out *shareOutput
		err error
	)
	switch models.ShareableFormatOf(kind) {
	case models.ShareableFormatSVG:
		var body []byte
		body, err = r.renderSVG(user, kind, cfg, theme)
		out = &shareOutput{Body: body, ContentType: "image/svg+xml; charset=utf-8"}
	case models.ShareableFormatJSON:
		var body []byte
		body, err = r.renderJSON(user, kind, cfg)
		out = &shareOutput{Body: body, ContentType: "application/json; charset=utf-8"}
	case models.ShareableFormatHTML:
		var body []byte
		body, err = r.renderProfile(user, cfg)
		out = &shareOutput{Body: body, ContentType: "text/html; charset=utf-8"}
	default:
		err = fmt.Errorf("unknown shareable kind %q", kind)
	}
	if err != nil {
		return nil, err
	}
	r.cache.Set(key, out, ttlcache.DefaultTTL)
	return out, nil
}

// shareEntry is one row of a ranked list: a language or a project.
type shareEntry struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
	Percent float64 `json:"percent"`
}

type shareStats struct {
	Interval            string
	From                time.Time
	To                  time.Time
	TotalSeconds        float64
	DailyAverageSeconds float64
	Languages           []shareEntry
	Projects            []shareEntry
}

// shareFilters narrows a shareable's data to the projects and languages the user
// picked. Built fresh for every summary call: Aliased writes into the filter.
func shareFilters(cfg models.ShareableConfig) *models.Filters {
	if len(cfg.Projects) == 0 && len(cfg.Languages) == 0 {
		return nil
	}
	filters := &models.Filters{}
	if len(cfg.Projects) > 0 {
		filters.WithMultiple(models.SummaryProject, cfg.Projects)
	}
	if len(cfg.Languages) > 0 {
		filters.WithMultiple(models.SummaryLanguage, cfg.Languages)
	}
	return filters
}

func (r *ShareRenderer) resolveRange(user *models.User, interval string) (time.Time, time.Time, error) {
	err, from, to := helpers.ResolveIntervalRawTZ(interval, user.TZ(), user.StartOfWeekDay())
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	// "All time" starts at the unix era. For the average and the shown dates the range
	// starts with the first tracked day instead.
	if first, err := r.heartbeatSrvc.GetFirstByUser(user); err == nil && !first.IsZero() {
		firstDay := datetime.BeginOfDay(first.In(user.TZ()))
		if firstDay.After(from) && firstDay.Before(to) {
			from = firstDay
		}
	}
	return from, to, nil
}

func (r *ShareRenderer) loadStats(user *models.User, cfg models.ShareableConfig) (*shareStats, error) {
	from, to, err := r.resolveRange(user, cfg.Interval)
	if err != nil {
		return nil, err
	}
	summary, err := r.summarySrvc.Aliased(from, to, user, r.summarySrvc.Retrieve, shareFilters(cfg), nil, false)
	if err != nil {
		return nil, err
	}

	total := summary.TotalTime().Seconds()
	days := math.Max(1, math.Ceil(to.Sub(from).Hours()/24-0.01))
	return &shareStats{
		Interval:            cfg.Interval,
		From:                from,
		To:                  to,
		TotalSeconds:        total,
		DailyAverageSeconds: total / days,
		Languages:           shareEntries(summary.Languages, cfg.Limit),
		Projects:            shareEntries(summary.Projects, cfg.Limit),
	}, nil
}

// shareEntries ranks summary items and keeps the top limit. Percentages refer to all
// items, so the shown rows can add up to less than 100.
func shareEntries(items models.SummaryItems, limit int) []shareEntry {
	var sum float64
	entries := make([]shareEntry, 0, len(items))
	for _, item := range items {
		seconds := secondsFromSummaryItem(item.Total)
		if seconds <= 0 {
			continue
		}
		sum += seconds
		entries = append(entries, shareEntry{Name: item.Key, Seconds: seconds})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Seconds > entries[j].Seconds })
	if len(entries) > limit {
		entries = entries[:limit]
	}
	for i := range entries {
		entries[i].Percent = entries[i].Seconds / sum * 100
	}
	return entries
}

// shareAI holds only the AI figures the user picked for the shareable. Unpicked
// figures stay nil and are left out of the JSON - cost included.
type shareAI struct {
	Share          *float64 `json:"share,omitempty"`
	AILines        *int     `json:"ai_lines,omitempty"`
	HumanLines     *int     `json:"human_lines,omitempty"`
	Prompts        *int     `json:"prompts,omitempty"`
	Sessions       *int     `json:"sessions,omitempty"`
	Tokens         *int64   `json:"tokens,omitempty"`
	CostUSD        *float64 `json:"cost_usd,omitempty"`
	CostIncomplete *bool    `json:"cost_incomplete,omitempty"`
}

func (r *ShareRenderer) loadAI(user *models.User, cfg models.ShareableConfig, from, to time.Time) (*shareAI, error) {
	if len(cfg.AIFigures) == 0 {
		return nil, nil
	}
	stats, sessions, err := r.aiStatsSrvc.Retrieve(user, from, to)
	if err != nil {
		return nil, err
	}
	// AI rows know their project but not their language, so only the project
	// selection narrows them.
	if len(cfg.Projects) > 0 {
		keep := map[string]bool{}
		for _, p := range cfg.Projects {
			keep[strings.ToLower(p)] = true
		}
		filteredStats := make([]*models.AIStatsDaily, 0, len(stats))
		for _, row := range stats {
			if keep[strings.ToLower(row.Project)] {
				filteredStats = append(filteredStats, row)
			}
		}
		filteredSessions := make([]*models.AISessionDaily, 0, len(sessions))
		for _, session := range sessions {
			if keep[strings.ToLower(session.Project)] {
				filteredSessions = append(filteredSessions, session)
			}
		}
		stats, sessions = filteredStats, filteredSessions
	}

	aggregate := &aiOverviewResponse{ByModel: []aiModelDTO{}, ByAgent: []aiAgentDTO{}, ByDay: []aiDayDTO{}, ByProject: []aiProjectDTO{}}
	buildAggregates(aggregate, stats, sessions, r.aiStatsSrvc.Prices())
	totals := aggregate.Totals

	ai := &shareAI{}
	if cfg.ShowsAI(models.ShareableAIShare) {
		share := 0.0
		if added := totals.Lines.AIAdded + totals.Lines.HumanAdded; added > 0 {
			share = float64(totals.Lines.AIAdded) / float64(added)
		}
		ai.Share = &share
	}
	if cfg.ShowsAI(models.ShareableAILines) {
		aiLines, humanLines := totals.Lines.AIAdded, totals.Lines.HumanAdded
		ai.AILines, ai.HumanLines = &aiLines, &humanLines
	}
	if cfg.ShowsAI(models.ShareableAIPrompts) {
		prompts := totals.PromptCount
		ai.Prompts = &prompts
	}
	if cfg.ShowsAI(models.ShareableAISessions) {
		count := totals.SessionCount
		ai.Sessions = &count
	}
	if cfg.ShowsAI(models.ShareableAITokens) {
		tokens := totals.Tokens.Total
		ai.Tokens = &tokens
	}
	if cfg.ShowsAI(models.ShareableAICost) {
		cost := totals.Cost.Total
		// The figure is too low when tokens had no price, or when the range reaches
		// back before cache tokens were recorded. A card must not hide that.
		incomplete := totals.UnpricedTokens > 0
		if totals.Tokens.Total > 0 {
			since, err := r.aiStatsSrvc.EarliestCachedTokenDay(user)
			if err == nil && (since.IsZero() || since.After(from)) {
				incomplete = true
			}
		}
		ai.CostUSD, ai.CostIncomplete = &cost, &incomplete
	}
	return ai, nil
}

type shareDay struct {
	Date    time.Time
	Seconds float64
}

// dailyTotals reads one summary per day, in parallel like the activity chart does.
func (r *ShareRenderer) dailyTotals(user *models.User, cfg models.ShareableConfig, from, to time.Time) []shareDay {
	intervals := utils.SplitRangeByDays(from, to)
	days := make([]shareDay, len(intervals))

	pool := pond.NewPool(utils.HalfCPUs())
	var mu sync.Mutex
	for i, interval := range intervals {
		pool.Submit(func() {
			filters := shareFilters(cfg)
			if filters != nil {
				// Totals only: with one entity type the pre-aggregated summaries can
				// answer, instead of recomputing the day from durations.
				filters.WithSelectFilteredOnly()
			}
			var seconds float64
			if summary, err := r.summarySrvc.Aliased(interval[0], interval[1], user, r.summarySrvc.Retrieve, filters, nil, false); err == nil {
				seconds = summary.TotalTime().Seconds()
			}
			mu.Lock()
			days[i] = shareDay{Date: datetime.BeginOfDay(interval[0]), Seconds: seconds}
			mu.Unlock()
		})
	}
	pool.StopAndWait()
	return days
}

// shareLevels maps each day onto a shade from 0 (nothing) to 4, cut at the quartiles
// of the active days - the same rule as the activity chart (services.activityLevels),
// so one outlier day does not wash out the rest.
func shareLevels(days []shareDay) []int {
	active := make([]float64, 0, len(days))
	for _, d := range days {
		if d.Seconds > 0 {
			active = append(active, d.Seconds)
		}
	}
	levels := make([]int, len(days))
	if len(active) == 0 {
		return levels
	}
	sort.Float64s(active)
	quantile := func(q float64) float64 {
		pos := q * float64(len(active)-1)
		lower, upper := int(math.Floor(pos)), int(math.Ceil(pos))
		return active[lower] + (pos-float64(lower))*(active[upper]-active[lower])
	}
	cuts := []float64{quantile(0.25), quantile(0.5), quantile(0.75)}
	for i, d := range days {
		if d.Seconds <= 0 {
			continue
		}
		level := 1
		for _, cut := range cuts {
			if d.Seconds > cut {
				level++
			}
		}
		levels[i] = level
	}
	return levels
}

// Public texts. The cards and the profile page are seen by people without an account,
// so they carry their own language setting instead of following a browser.
var shareTexts = map[string]map[string]string{
	"en": {
		"coded":                "Coded",
		"dailyAverage":         "Daily average",
		"languages":            "Languages",
		"projects":             "Projects",
		"topLanguage":          "Top language",
		"topProject":           "Top project",
		"aiCoding":             "AI coding",
		"aiShare":              "AI share",
		"aiShareHint":          "of the added lines",
		"aiLines":              "AI lines",
		"humanLines":           "Human lines",
		"prompts":              "Prompts",
		"sessions":             "Sessions",
		"tokens":               "Tokens",
		"cost":                 "AI cost",
		"costIncomplete":       "cost incomplete: some tokens without price or cache data",
		"activity":             "Activity",
		"past12Months":         "past 12 months",
		"since":                "since",
		"less":                 "Less",
		"more":                 "More",
		"week":                 "Week in code",
		"vsPrevious":           "vs. previous period",
		"bestDay":              "Best day",
		"noData":               "No activity in this range",
		"codingStats":          "Coding stats",
		"profileTitle":         "Coding activity",
		"sharedWith":           "Shared with",
		"total":                "Total",
		"ai":                   "AI",
		"human":                "Human",
		"range.today":          "Today",
		"range.yesterday":      "Yesterday",
		"range.week":           "This week",
		"range.month":          "This month",
		"range.year":           "This year",
		"range.last_7_days":    "Past 7 days",
		"range.last_30_days":   "Past 30 days",
		"range.last_6_months":  "Past 6 months",
		"range.last_12_months": "Past 12 months",
		"range.any":            "All time",
	},
	"de": {
		"coded":                "Programmiert",
		"dailyAverage":         "Tagesschnitt",
		"languages":            "Sprachen",
		"projects":             "Projekte",
		"topLanguage":          "Top-Sprache",
		"topProject":           "Top-Projekt",
		"aiCoding":             "KI-Coding",
		"aiShare":              "KI-Anteil",
		"aiShareHint":          "der hinzugefügten Zeilen",
		"aiLines":              "KI-Zeilen",
		"humanLines":           "Eigene Zeilen",
		"prompts":              "Prompts",
		"sessions":             "Sitzungen",
		"tokens":               "Tokens",
		"cost":                 "KI-Kosten",
		"costIncomplete":       "Kosten unvollständig: Tokens ohne Preis oder Cache-Daten",
		"activity":             "Aktivität",
		"past12Months":         "letzte 12 Monate",
		"since":                "seit",
		"less":                 "Weniger",
		"more":                 "Mehr",
		"week":                 "Woche im Code",
		"vsPrevious":           "zum Vorzeitraum",
		"bestDay":              "Bester Tag",
		"noData":               "Keine Aktivität in diesem Zeitraum",
		"codingStats":          "Coding-Statistik",
		"profileTitle":         "Coding-Aktivität",
		"sharedWith":           "Geteilt mit",
		"total":                "Gesamt",
		"ai":                   "KI",
		"human":                "Mensch",
		"range.today":          "Heute",
		"range.yesterday":      "Gestern",
		"range.week":           "Diese Woche",
		"range.month":          "Dieser Monat",
		"range.year":           "Dieses Jahr",
		"range.last_7_days":    "Letzte 7 Tage",
		"range.last_30_days":   "Letzte 30 Tage",
		"range.last_6_months":  "Letzte 6 Monate",
		"range.last_12_months": "Letzte 12 Monate",
		"range.any":            "Gesamte Zeit",
	},
}

var shareWeekdays = map[string][7]string{
	"en": {"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"},
	"de": {"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"},
}

var shareMonths = map[string][12]string{
	"en": {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"de": {"Jan", "Feb", "Mär", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
}

func shareText(lang, key string) string {
	if v, ok := shareTexts[lang][key]; ok {
		return v
	}
	return shareTexts["en"][key]
}

// shareDuration is the compact "4h 12m" form the app uses in tiles.
func shareDuration(seconds float64) string {
	totalMinutes := int(seconds / 60)
	hours, minutes := totalMinutes/60, totalMinutes%60
	switch {
	case hours == 0 && minutes == 0:
		return fmt.Sprintf("%ds", int(math.Round(seconds)))
	case hours == 0:
		return fmt.Sprintf("%dm", minutes)
	case minutes == 0:
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, minutes)
}

func shareDecimal(lang string, value float64, digits int) string {
	s := fmt.Sprintf("%.*f", digits, value)
	if lang == "de" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func sharePercent(lang string, value float64) string {
	if value > 0 && value < 1 {
		return "<1%"
	}
	return shareDecimal(lang, math.Round(value), 0) + "%"
}

// shareCount groups thousands; large numbers get a compact suffix.
func shareCount(lang string, value int64) string {
	abs := math.Abs(float64(value))
	switch {
	case abs >= 1e9:
		return shareDecimal(lang, float64(value)/1e9, 1) + "B"
	case abs >= 1e6:
		return shareDecimal(lang, float64(value)/1e6, 1) + "M"
	case abs >= 1e4:
		return shareDecimal(lang, float64(value)/1e3, 1) + "k"
	}
	s := fmt.Sprintf("%d", value)
	if len(s) > 3 && value >= 0 {
		sep := ","
		if lang == "de" {
			sep = "."
		}
		s = s[:len(s)-3] + sep + s[len(s)-3:]
	}
	return s
}

func shareCost(lang string, usd float64) string {
	if lang == "de" {
		return shareDecimal(lang, usd, 2) + " $"
	}
	return "$" + shareDecimal(lang, usd, 2)
}

func shareDate(lang string, t time.Time) string {
	if lang == "de" {
		return fmt.Sprintf("%d. %s %d", t.Day(), shareMonths["de"][t.Month()-1], t.Year())
	}
	return fmt.Sprintf("%s %d, %d", shareMonths["en"][t.Month()-1], t.Day(), t.Year())
}

// shareRangeLabel names the range and its dates, e.g. "Past 30 days · Nov 18 – Dec 18, 2026".
func shareRangeLabel(lang, interval string, from, to time.Time) string {
	label := shareText(lang, "range."+interval)
	// The end of a range is exclusive; the last day shown is the one before it,
	// unless the range runs until now.
	last := to
	if to.Equal(datetime.BeginOfDay(to)) {
		last = to.Add(-time.Second)
	}
	if datetime.BeginOfDay(from).Equal(datetime.BeginOfDay(last)) {
		return fmt.Sprintf("%s · %s", label, shareDate(lang, from))
	}
	return fmt.Sprintf("%s · %s – %s", label, shareDate(lang, from), shareDate(lang, last))
}
