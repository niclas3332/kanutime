package ui

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/narqo/go-badge"

	"github.com/muety/wakapi/models"
	shieldsv1 "github.com/muety/wakapi/models/compat/shields/v1"
	"github.com/muety/wakapi/utils"
)

// sharePalette is the KanuTime "Night Glow" look for embeddable cards. A card carries
// its own background, so it stays readable on light and dark readmes alike; the light
// theme exists for pages where a dark block would look out of place. Every text colour
// reaches WCAG AA (4.5:1) on the card background.
type sharePalette struct {
	Bg, Border, Text, Muted, Subtle, Accent, Violet, Track, Up, Down, HeatMin, HeatMax string
}

var sharePalettes = map[string]sharePalette{
	models.ShareableThemeDark: {
		Bg: "#17151f", Border: "#272435", Text: "#efedf7", Muted: "#b2aec4", Subtle: "#8f8aa4",
		Accent: "#ffc53d", Violet: "#a98bff", Track: "#272435", Up: "#7ee2a8", Down: "#ff8f8f",
		HeatMin: "#3a3324", HeatMax: "#ffc53d",
	},
	models.ShareableThemeLight: {
		Bg: "#ffffff", Border: "#dedbe8", Text: "#1b1a24", Muted: "#4b475c", Subtle: "#5f5b72",
		Accent: "#b87700", Violet: "#6e4ee0", Track: "#eeecf4", Up: "#17803d", Down: "#b42318",
		HeatMin: "#f6e3b4", HeatMax: "#b87700",
	},
}

const (
	shareFont     = `'Bricolage Grotesque','Segoe UI',Ubuntu,'Helvetica Neue',Arial,sans-serif`
	shareCardW    = 420.0
	sharePad      = 20.0
	shareHeaderH  = 64.0
	shareRowH     = 32.0
	shareMaxChars = 34
)

func paletteFor(theme string) sharePalette {
	if p, ok := sharePalettes[theme]; ok {
		return p
	}
	return sharePalettes[models.ShareableThemeDark]
}

func esc(s string) string {
	return html.EscapeString(s)
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max-1]) + "…"
}

// svgCard writes one card: frame, heading and the KanuTime mark. Content is added by
// the caller between open and close.
type svgCard struct {
	b    strings.Builder
	p    sharePalette
	w, h float64
}

func newSVGCard(p sharePalette, w, h float64, title, subtitle string) *svgCard {
	c := &svgCard{p: p, w: w, h: h}
	fmt.Fprintf(&c.b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-labelledby="kt-title kt-desc">`, w, h, w, h)
	fmt.Fprintf(&c.b, `<title id="kt-title">%s</title><desc id="kt-desc">%s</desc>`, esc(title), esc(subtitle))
	fmt.Fprintf(&c.b, `<style>text{font-family:%s;fill:%s}.h{font-size:15px;font-weight:700}.s{font-size:11px;fill:%s}.m{font-size:12px;fill:%s}.v{font-size:12px;font-variant-numeric:tabular-nums}.big{font-size:26px;font-weight:800;font-variant-numeric:tabular-nums}.tile{font-size:19px;font-weight:700;font-variant-numeric:tabular-nums}</style>`,
		shareFont, p.Text, p.Subtle, p.Muted)
	fmt.Fprintf(&c.b, `<rect x="0.5" y="0.5" width="%.1f" height="%.1f" rx="14" fill="%s" stroke="%s"/>`, w-1, h-1, p.Bg, p.Border)
	fmt.Fprintf(&c.b, `<text class="h" x="%.0f" y="32">%s</text>`, sharePad, esc(truncate(title, 40)))
	fmt.Fprintf(&c.b, `<text class="s" x="%.0f" y="50">%s</text>`, sharePad, esc(subtitle))
	c.mark(w-sharePad-20, 16)
	return c
}

// mark draws the KanuTime canoe, 20 px wide.
func (c *svgCard) mark(x, y float64) {
	fmt.Fprintf(&c.b, `<g transform="translate(%.1f %.1f) scale(0.36)" aria-hidden="true"><path d="M5 24h46l-8 12H13z" fill="#ffc53d"/><path d="M34 6l-9 28" stroke="#a98bff" stroke-width="5" stroke-linecap="round"/><path d="M6 46q6-5 11 0t11 0 11 0 11 0" fill="none" stroke="#4fc3ff" stroke-width="4" stroke-linecap="round"/></g>`, x, y)
}

func (c *svgCard) text(x, y float64, class, anchor, s string) {
	anchorAttr := ""
	if anchor != "" {
		anchorAttr = fmt.Sprintf(` text-anchor="%s"`, anchor)
	}
	fmt.Fprintf(&c.b, `<text class="%s" x="%.1f" y="%.1f"%s>%s</text>`, class, x, y, anchorAttr, esc(s))
}

func (c *svgCard) coloredText(x, y float64, class, anchor, color, s string) {
	fmt.Fprintf(&c.b, `<text class="%s" x="%.1f" y="%.1f" text-anchor="%s" style="fill:%s">%s</text>`, class, x, y, anchor, color, esc(s))
}

func (c *svgCard) bar(x, y, w, h float64, fill, title string) {
	if title != "" {
		fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" fill="%s"><title>%s</title></rect>`, x, y, math.Max(w, 0), h, math.Min(h/2, 3), fill, esc(title))
		return
	}
	fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f" fill="%s"/>`, x, y, math.Max(w, 0), h, math.Min(h/2, 3), fill)
}

func (c *svgCard) bytes() []byte {
	c.b.WriteString(`</svg>`)
	return []byte(c.b.String())
}

func cardTitle(cfg models.ShareableConfig, defaultKey string) string {
	if cfg.Title != "" {
		return cfg.Title
	}
	return shareText(cfg.Lang, defaultKey)
}

func (r *ShareRenderer) renderSVG(user *models.User, kind string, cfg models.ShareableConfig, theme string) ([]byte, error) {
	p := paletteFor(theme)
	switch kind {
	case models.ShareableBadge:
		return r.renderBadge(user, cfg)
	case models.ShareableActivity:
		body, _ := r.renderActivityCard(user, cfg, p)
		return body, nil
	case models.ShareableWeekly:
		return r.renderWeeklyCard(user, cfg, p)
	case models.ShareableAI:
		return r.renderAICard(user, cfg, p)
	}

	stats, err := r.loadStats(user, cfg)
	if err != nil {
		return nil, err
	}
	subtitle := shareRangeLabel(cfg.Lang, cfg.Interval, stats.From, stats.To)
	switch kind {
	case models.ShareableLanguages:
		return entryCard(p, cardTitle(cfg, "languages"), subtitle, stats.Languages, false, cfg.Lang, 0), nil
	case models.ShareableProjects:
		return entryCard(p, cardTitle(cfg, "projects"), subtitle, stats.Projects, true, cfg.Lang, 0), nil
	case models.ShareableReadmeStats:
		return readmeStatsCard(p, cfg, subtitle, stats), nil
	}
	return nil, fmt.Errorf("kind %q is not an svg", kind)
}

// entryCard is a ranked list: name and share on one line, a bar below. top shifts the
// list down for cards with a block above it.
func entryCard(p sharePalette, title, subtitle string, entries []shareEntry, withTime bool, lang string, top float64) []byte {
	rows := math.Max(float64(len(entries)), 1)
	h := shareHeaderH + top + rows*shareRowH + 14
	c := newSVGCard(p, shareCardW, h, title, subtitle)
	c.entries(entries, shareHeaderH+top, withTime, lang)
	return c.bytes()
}

func (c *svgCard) entries(entries []shareEntry, y0 float64, withTime bool, lang string) {
	if len(entries) == 0 {
		c.text(sharePad, y0+20, "m", "", shareText(lang, "noData"))
		return
	}
	width := c.w - 2*sharePad
	for i, e := range entries {
		y := y0 + float64(i)*shareRowH
		c.text(sharePad, y+13, "v", "", truncate(e.Name, shareMaxChars))
		value := sharePercent(lang, e.Percent)
		if withTime {
			value = shareDuration(e.Seconds) + " · " + value
		}
		c.text(c.w-sharePad, y+13, "v m", "end", value)
		c.bar(sharePad, y+19, width, 6, c.p.Track, "")
		c.bar(sharePad, y+19, width*e.Percent/100, 6, c.p.Accent, fmt.Sprintf("%s: %s", e.Name, shareDuration(e.Seconds)))
	}
}

// readmeStatsCard is the KanuTime take on the github-readme-stats WakaTime card:
// total and daily average, then the languages with their time.
func readmeStatsCard(p sharePalette, cfg models.ShareableConfig, subtitle string, stats *shareStats) []byte {
	const kpiH = 58.0
	rows := math.Max(float64(len(stats.Languages)), 1)
	h := shareHeaderH + kpiH + rows*shareRowH + 14
	c := newSVGCard(p, shareCardW, h, cardTitle(cfg, "codingStats"), subtitle)
	half := (shareCardW - 2*sharePad) / 2
	c.text(sharePad, shareHeaderH+12, "s", "", shareText(cfg.Lang, "total"))
	c.text(sharePad, shareHeaderH+36, "tile", "", shareDuration(stats.TotalSeconds))
	c.text(sharePad+half, shareHeaderH+12, "s", "", shareText(cfg.Lang, "dailyAverage"))
	c.text(sharePad+half, shareHeaderH+36, "tile", "", shareDuration(stats.DailyAverageSeconds))
	c.entries(stats.Languages, shareHeaderH+kpiH, true, cfg.Lang)
	return c.bytes()
}

// renderBadge reuses the existing badge rendering (go-badge), with label and colour
// from the shareable or else the instance branding.
func (r *ShareRenderer) renderBadge(user *models.User, cfg models.ShareableConfig) ([]byte, error) {
	data, err := r.badgeData(user, cfg)
	if err != nil {
		return nil, err
	}
	color := data.Color
	if !strings.HasPrefix(color, "#") && badgeColorIsHex(color) {
		color = "#" + color
	}
	return badge.RenderBytes(data.Label, data.Message, badge.Color(color))
}

func badgeColorIsHex(color string) bool {
	if len(color) != 3 && len(color) != 6 {
		return false
	}
	for _, ch := range strings.ToLower(color) {
		if !strings.ContainsRune("0123456789abcdef", ch) {
			return false
		}
	}
	return true
}

// renderActivityCard returns the card and its width, which depends on the number of weeks.
func (r *ShareRenderer) renderActivityCard(user *models.User, cfg models.ShareableConfig, p sharePalette) ([]byte, float64) {
	const (
		cell    = 11.0
		gap     = 3.0
		gridTop = shareHeaderH + 22
		gridX   = sharePad + 24
	)
	tz := user.TZ()
	now := time.Now().In(tz)
	// Columns are weeks starting Monday, like the app's activity chart.
	from := datetime.BeginOfWeek(now.AddDate(0, -12, 0), time.Monday)
	// A user who started tracking within that window sees the card start with the month
	// of the first heartbeat instead of empty months. The first column then begins on
	// that month's first day; the cells before it in the same week are left out.
	trimmed := false
	if first, err := r.heartbeatSrvc.GetFirstByUser(user); err == nil && !first.IsZero() {
		first = first.In(tz)
		if monthStart := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, tz); monthStart.After(from) && monthStart.Before(now) {
			from, trimmed = monthStart, true
		}
	}
	lead := (int(from.Weekday()) + 6) % 7 // days between the column's Monday and from
	days := r.dailyTotals(user, cfg, from, now)
	levels := shareLevels(days)

	// The total comes from one summary over the whole range, like every other card. The
	// sum of the single days comes out a little higher (each day is summarised on its
	// own), and the card would disagree with the dashboard.
	var total float64
	filters := shareFilters(cfg)
	if filters != nil {
		filters.WithSelectFilteredOnly()
	}
	if summary, err := r.summarySrvc.Aliased(from, now, user, r.summarySrvc.Retrieve, filters, nil, false); err == nil {
		total = summary.TotalTime().Seconds()
	}
	cols := int(math.Ceil(float64(lead+len(days)) / 7))
	// A short range still gets the width of the other cards, so the header and the
	// legend have room.
	w := math.Max(gridX+float64(cols)*(cell+gap)+sharePad-gap, shareCardW)
	h := gridTop + 7*(cell+gap) + 34

	months := shareMonths[cfg.Lang]
	if months[0] == "" {
		months = shareMonths["en"]
	}

	title := cardTitle(cfg, "activity")
	period := shareText(cfg.Lang, "past12Months")
	if trimmed {
		period = shareText(cfg.Lang, "since") + " " + months[from.Month()-1] + " " + from.Format("2006")
	}
	subtitle := period + " · " + shareText(cfg.Lang, "coded") + " " + shareDuration(total)
	if len(cfg.Projects) == 1 {
		subtitle = cfg.Projects[0] + " · " + subtitle
	}
	c := newSVGCard(p, w, h, title, subtitle)

	weekdays := shareWeekdays[cfg.Lang]
	if len(weekdays[0]) == 0 {
		weekdays = shareWeekdays["en"]
	}
	for _, row := range []int{0, 2, 4} { // Mo, We, Fr
		c.text(sharePad, gridTop+float64(row)*(cell+gap)+cell-1, "s", "", weekdays[(row+1)%7])
	}

	lastMonth := -1
	for i, d := range days {
		col, row := (lead+i)/7, (lead+i)%7
		x := gridX + float64(col)*(cell+gap)
		y := gridTop + float64(row)*(cell+gap)
		// A month is named above the column of its first Monday; the first column also
		// names the month it starts in, even when it starts mid-week.
		if (row == 0 || i == 0) && int(d.Date.Month()) != lastMonth && (col < cols-1 || i == 0) {
			lastMonth = int(d.Date.Month())
			c.text(x, gridTop-7, "s", "", months[d.Date.Month()-1])
		}
		fill := p.Track
		if levels[i] > 0 {
			fill = utils.RGBAToHex(utils.FadeColors(utils.HexToRGBA(p.HeatMin), utils.HexToRGBA(p.HeatMax), float64(levels[i])/4))
		}
		fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="%.0f" height="%.0f" rx="2.5" fill="%s"><title>%s · %s</title></rect>`,
			x, y, cell, cell, fill, esc(shareDuration(d.Seconds)), esc(shareDate(cfg.Lang, d.Date)))
	}

	// legend: less ▢▢▢▢▢ more
	ly := h - 18
	lx := w - sharePad - 5*(cell+gap) - 36
	c.text(lx-6, ly+cell-1, "s", "end", shareText(cfg.Lang, "less"))
	for level := 0; level <= 4; level++ {
		fill := p.Track
		if level > 0 {
			fill = utils.RGBAToHex(utils.FadeColors(utils.HexToRGBA(p.HeatMin), utils.HexToRGBA(p.HeatMax), float64(level)/4))
		}
		c.bar(lx+float64(level)*(cell+gap), ly, cell, cell, fill, "")
	}
	c.text(lx+5*(cell+gap)+4, ly+cell-1, "s", "", shareText(cfg.Lang, "more"))
	return c.bytes(), w
}

// weeklyWindow is the week a weekly card shows and the period it is compared with:
// "week" is the running calendar week against the same elapsed part of the last one,
// "last_7_days" the last seven calendar days against the seven before.
func weeklyWindow(user *models.User, interval string) (from, to, prevFrom, prevTo time.Time) {
	tz := user.TZ()
	now := time.Now().In(tz)
	if interval == "week" {
		from = utils.BeginOfThisWeek(tz, user.StartOfWeekDay())
		return from, now, from.AddDate(0, 0, -7), now.AddDate(0, 0, -7)
	}
	from = utils.BeginOfToday(tz).AddDate(0, 0, -6)
	return from, now, from.AddDate(0, 0, -7), from
}

func (r *ShareRenderer) renderWeeklyCard(user *models.User, cfg models.ShareableConfig, p sharePalette) ([]byte, error) {
	from, to, prevFrom, prevTo := weeklyWindow(user, cfg.Interval)
	days := r.dailyTotals(user, cfg, from, to)
	for len(days) < 7 { // the running week still has days ahead
		days = append(days, shareDay{Date: from.AddDate(0, 0, len(days))})
	}

	var total, best float64
	bestDay := -1
	for i, d := range days {
		total += d.Seconds
		if d.Seconds > best {
			best, bestDay = d.Seconds, i
		}
	}
	previous, err := r.summarySrvc.Aliased(prevFrom, prevTo, user, r.summarySrvc.Retrieve, shareFilters(cfg), nil, false)
	if err != nil {
		return nil, err
	}
	prevTotal := previous.TotalTime().Seconds()

	var stats *shareStats
	if cfg.ShowLanguages || cfg.ShowProjects {
		summary, err := r.summarySrvc.Aliased(from, to, user, r.summarySrvc.Retrieve, shareFilters(cfg), nil, false)
		if err != nil {
			return nil, err
		}
		stats = &shareStats{Languages: shareEntries(summary.Languages, 1), Projects: shareEntries(summary.Projects, 1)}
	}

	const chartTop = shareHeaderH + 64
	const chartH = 64.0
	footer := 0.0
	if stats != nil {
		footer = 26
	}
	h := chartTop + chartH + 22 + footer + 14
	subtitle := shareRangeLabel(cfg.Lang, cfg.Interval, from, to)
	c := newSVGCard(p, shareCardW, h, cardTitle(cfg, "week"), subtitle)

	c.text(sharePad, shareHeaderH+8, "s", "", shareText(cfg.Lang, "coded"))
	c.text(sharePad, shareHeaderH+36, "big", "", shareDuration(total))
	if prevTotal > 0 {
		change := (total - prevTotal) / prevTotal * 100
		color, sign := p.Up, "▲ +"
		if change < 0 {
			color, sign = p.Down, "▼ −"
		}
		c.coloredText(sharePad, shareHeaderH+54, "v", "start", color, fmt.Sprintf("%s%s %s", sign, sharePercent(cfg.Lang, math.Abs(change)), shareText(cfg.Lang, "vsPrevious")))
	}
	right := shareCardW - sharePad
	c.text(right, shareHeaderH+8, "s", "end", shareText(cfg.Lang, "dailyAverage"))
	c.text(right, shareHeaderH+32, "tile", "end", shareDuration(total/7))

	slot := (shareCardW - 2*sharePad) / 7
	weekdays := shareWeekdays[cfg.Lang]
	for i, d := range days[:7] {
		x := sharePad + float64(i)*slot + 6
		bw := slot - 12
		height := 0.0
		if best > 0 {
			height = chartH * d.Seconds / best
		}
		c.bar(x, chartTop, bw, chartH, p.Track, "")
		fill := p.Accent
		if i != bestDay {
			fill = p.Accent + "b3" // the best day stands out at full strength
		}
		if height > 0 {
			c.bar(x, chartTop+chartH-height, bw, height, fill, fmt.Sprintf("%s · %s", shareDate(cfg.Lang, d.Date), shareDuration(d.Seconds)))
		}
		c.text(x+bw/2, chartTop+chartH+16, "s", "middle", weekdays[d.Date.Weekday()])
	}

	if stats != nil {
		var parts []string
		if cfg.ShowLanguages && len(stats.Languages) > 0 {
			parts = append(parts, shareText(cfg.Lang, "topLanguage")+": "+truncate(stats.Languages[0].Name, 20))
		}
		if cfg.ShowProjects && len(stats.Projects) > 0 {
			parts = append(parts, shareText(cfg.Lang, "topProject")+": "+truncate(stats.Projects[0].Name, 20))
		}
		c.text(sharePad, h-20, "m", "", strings.Join(parts, " · "))
	}
	return c.bytes(), nil
}

type aiTile struct{ label, value string }

func aiTiles(lang string, ai *shareAI) []aiTile {
	var tiles []aiTile
	if ai.Share != nil {
		tiles = append(tiles, aiTile{shareText(lang, "aiShare"), sharePercent(lang, *ai.Share*100)})
	}
	if ai.AILines != nil {
		tiles = append(tiles, aiTile{shareText(lang, "aiLines"), shareCount(lang, int64(*ai.AILines))})
		tiles = append(tiles, aiTile{shareText(lang, "humanLines"), shareCount(lang, int64(*ai.HumanLines))})
	}
	if ai.Prompts != nil {
		tiles = append(tiles, aiTile{shareText(lang, "prompts"), shareCount(lang, int64(*ai.Prompts))})
	}
	if ai.Sessions != nil {
		tiles = append(tiles, aiTile{shareText(lang, "sessions"), shareCount(lang, int64(*ai.Sessions))})
	}
	if ai.Tokens != nil {
		tiles = append(tiles, aiTile{shareText(lang, "tokens"), shareCount(lang, *ai.Tokens)})
	}
	if ai.CostUSD != nil {
		value := shareCost(lang, *ai.CostUSD)
		if ai.CostIncomplete != nil && *ai.CostIncomplete {
			value += "*"
		}
		tiles = append(tiles, aiTile{shareText(lang, "cost"), value})
	}
	return tiles
}

func (r *ShareRenderer) renderAICard(user *models.User, cfg models.ShareableConfig, p sharePalette) ([]byte, error) {
	from, to, err := r.resolveRange(user, cfg.Interval)
	if err != nil {
		return nil, err
	}
	if len(cfg.AIFigures) == 0 {
		cfg.AIFigures = []string{models.ShareableAIShare}
	}
	ai, err := r.loadAI(user, cfg, from, to)
	if err != nil {
		return nil, err
	}
	tiles := aiTiles(cfg.Lang, ai)

	const tileH = 52.0
	cols := 3
	rows := int(math.Ceil(float64(len(tiles)) / float64(cols)))
	extra := 0.0
	if ai.Share != nil {
		extra += 34
	}
	incomplete := ai.CostIncomplete != nil && *ai.CostIncomplete
	if incomplete {
		extra += 18
	}
	h := shareHeaderH + float64(rows)*tileH + extra + 14
	c := newSVGCard(p, shareCardW, h, cardTitle(cfg, "aiCoding"), shareRangeLabel(cfg.Lang, cfg.Interval, from, to))

	colW := (shareCardW - 2*sharePad) / float64(cols)
	for i, tile := range tiles {
		x := sharePad + float64(i%cols)*colW
		y := shareHeaderH + float64(i/cols)*tileH
		c.text(x, y+10, "s", "", tile.label)
		c.text(x, y+34, "tile", "", tile.value)
	}

	y := shareHeaderH + float64(rows)*tileH
	if ai.Share != nil {
		// AI against human lines, violet and amber like the app's AI block.
		width := shareCardW - 2*sharePad
		c.bar(sharePad, y+4, width, 8, p.Accent, fmt.Sprintf("%s: %s", shareText(cfg.Lang, "human"), sharePercent(cfg.Lang, (1-*ai.Share)*100)))
		if *ai.Share > 0 {
			c.bar(sharePad, y+4, width**ai.Share, 8, p.Violet, fmt.Sprintf("%s: %s", shareText(cfg.Lang, "ai"), sharePercent(cfg.Lang, *ai.Share*100)))
		}
		fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="8" height="8" rx="2" fill="%s"/>`, sharePad, y+20, p.Violet)
		c.text(sharePad+12, y+28, "s", "", shareText(cfg.Lang, "ai"))
		fmt.Fprintf(&c.b, `<rect x="%.1f" y="%.1f" width="8" height="8" rx="2" fill="%s"/>`, sharePad+44, y+20, p.Accent)
		c.text(sharePad+56, y+28, "s", "", shareText(cfg.Lang, "human")+" · "+shareText(cfg.Lang, "aiShareHint"))
		y += 34
	}
	if incomplete {
		c.text(sharePad, y+12, "s", "", "* "+shareText(cfg.Lang, "costIncomplete"))
	}
	return c.bytes(), nil
}

// badgeData is what the badge and the shields.io endpoint show: the total of the range,
// built by the existing badge code, with label and colour of the shareable on top.
func (r *ShareRenderer) badgeData(user *models.User, cfg models.ShareableConfig) (*shieldsv1.BadgeData, error) {
	from, to, err := r.resolveRange(user, cfg.Interval)
	if err != nil {
		return nil, err
	}
	summary, err := r.summarySrvc.Aliased(from, to, user, r.summarySrvc.Retrieve, shareFilters(cfg), nil, false)
	if err != nil {
		return nil, err
	}
	data := shieldsv1.NewBadgeDataFrom(summary, r.brandingSrvc.Get())
	if cfg.Label != "" {
		data.Label = cfg.Label
	}
	if cfg.Color != "" {
		data.Color = cfg.Color
	}
	data.Color = strings.TrimPrefix(data.Color, "#")
	return data, nil
}
