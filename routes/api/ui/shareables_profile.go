package ui

import (
	"bytes"
	"encoding/json"
	"html/template"
	"math"
	"time"

	"github.com/muety/wakapi/models"
)

// shareJSON is the JSON endpoint of a shareable. Lists and AI figures are only present
// when the user picked them for this shareable.
type shareJSON struct {
	Range               string        `json:"range"`
	RangeLabel          string        `json:"range_label"`
	From                time.Time     `json:"from"`
	To                  time.Time     `json:"to"`
	TotalSeconds        float64       `json:"total_seconds"`
	Total               string        `json:"total"`
	DailyAverageSeconds float64       `json:"daily_average_seconds"`
	Languages           *[]shareEntry `json:"languages,omitempty"`
	Projects            *[]shareEntry `json:"projects,omitempty"`
	AI                  *shareAI      `json:"ai,omitempty"`
}

func (r *ShareRenderer) renderJSON(user *models.User, kind string, cfg models.ShareableConfig) ([]byte, error) {
	if kind == models.ShareableShields {
		data, err := r.badgeData(user, cfg)
		if err != nil {
			return nil, err
		}
		return json.Marshal(data)
	}

	stats, err := r.loadStats(user, cfg)
	if err != nil {
		return nil, err
	}
	ai, err := r.loadAI(user, cfg, stats.From, stats.To)
	if err != nil {
		return nil, err
	}
	out := shareJSON{
		Range:               cfg.Interval,
		RangeLabel:          shareRangeLabel(cfg.Lang, cfg.Interval, stats.From, stats.To),
		From:                stats.From,
		To:                  stats.To,
		TotalSeconds:        stats.TotalSeconds,
		Total:               shareDuration(stats.TotalSeconds),
		DailyAverageSeconds: stats.DailyAverageSeconds,
		AI:                  ai,
	}
	if cfg.ShowLanguages {
		out.Languages = &stats.Languages
	}
	if cfg.ShowProjects {
		out.Projects = &stats.Projects
	}
	return json.Marshal(out)
}

type profileTile struct {
	Label, Value string
}

type profileList struct {
	Title   string
	Entries []profileEntry
	Empty   string
}

type profileEntry struct {
	Name, Value string
	Percent     float64
}

type profileView struct {
	Lang         string
	Title        string
	Subtitle     string
	InstanceName string
	Tiles        []profileTile
	Lists        []profileList
	AITitle      string
	AITiles      []profileTile
	AINote       string
	Activity     template.HTML
	// ActivityMinWidth keeps the activity card readable on a phone (it scrolls instead
	// of shrinking below this), but never stretches a short card beyond its own width.
	ActivityMinWidth int
	SharedWith       string
	Generated        string
}

func (r *ShareRenderer) renderProfile(user *models.User, cfg models.ShareableConfig) ([]byte, error) {
	stats, err := r.loadStats(user, cfg)
	if err != nil {
		return nil, err
	}
	lang := cfg.Lang
	view := profileView{
		Lang:         lang,
		Title:        cardTitle(cfg, "profileTitle"),
		Subtitle:     shareRangeLabel(lang, cfg.Interval, stats.From, stats.To),
		InstanceName: r.brandingSrvc.Get().InstanceName,
		SharedWith:   shareText(lang, "sharedWith"),
		Generated:    shareDate(lang, time.Now().In(user.TZ())),
		Tiles: []profileTile{
			{shareText(lang, "coded"), shareDuration(stats.TotalSeconds)},
			{shareText(lang, "dailyAverage"), shareDuration(stats.DailyAverageSeconds)},
		},
	}
	if cfg.ShowLanguages && len(stats.Languages) > 0 {
		view.Tiles = append(view.Tiles, profileTile{shareText(lang, "topLanguage"), stats.Languages[0].Name})
	}
	if cfg.ShowProjects && len(stats.Projects) > 0 {
		view.Tiles = append(view.Tiles, profileTile{shareText(lang, "topProject"), stats.Projects[0].Name})
	}

	toList := func(titleKey string, entries []shareEntry) profileList {
		list := profileList{Title: shareText(lang, titleKey), Empty: shareText(lang, "noData")}
		for _, e := range entries {
			list.Entries = append(list.Entries, profileEntry{Name: e.Name, Value: shareDuration(e.Seconds) + " · " + sharePercent(lang, e.Percent), Percent: e.Percent})
		}
		return list
	}
	if cfg.ShowLanguages {
		view.Lists = append(view.Lists, toList("languages", stats.Languages))
	}
	if cfg.ShowProjects {
		view.Lists = append(view.Lists, toList("projects", stats.Projects))
	}

	ai, err := r.loadAI(user, cfg, stats.From, stats.To)
	if err != nil {
		return nil, err
	}
	if ai != nil {
		view.AITitle = shareText(lang, "aiCoding")
		for _, tile := range aiTiles(lang, ai) {
			view.AITiles = append(view.AITiles, profileTile{tile.label, tile.value})
		}
		if ai.CostIncomplete != nil && *ai.CostIncomplete {
			view.AINote = "* " + shareText(lang, "costIncomplete")
		}
	}

	if cfg.ShowActivity {
		activityCfg := cfg
		activityCfg.Title = ""
		// The card is our own output with every text escaped, so it can go in as markup.
		card, width := r.renderActivityCard(user, activityCfg, paletteFor(models.ShareableThemeDark))
		view.Activity = template.HTML(card)
		view.ActivityMinWidth = int(math.Min(width, 600))
	}

	var buf bytes.Buffer
	if err := profileTemplate.Execute(&buf, view); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// profileTemplate is the public profile page. Self-contained (no scripts, no external
// requests) and in the KanuTime Night Glow look, dark only like the app.
var profileTemplate = template.Must(template.New("profile").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>
*{box-sizing:border-box}
body{margin:0;background:#100f18;color:#efedf7;font-family:'Bricolage Grotesque','Segoe UI',Ubuntu,'Helvetica Neue',Arial,sans-serif;line-height:1.4}
.wrap{max-width:960px;margin:0 auto;padding:32px 20px 40px}
.brand{display:flex;align-items:center;gap:10px;color:#b2aec4;font-size:13px}
.brand svg{width:24px;height:24px}
h1{margin:18px 0 4px;font-size:30px;font-weight:800;letter-spacing:-.02em}
.sub{margin:0;color:#b2aec4;font-size:14px}
.tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:12px;margin-top:24px}
.panel{background:#17151f;border:1px solid #272435;border-radius:16px;padding:16px;min-width:0}
.label{color:#b2aec4;font-size:12px}
.value{margin-top:4px;font-size:24px;font-weight:800;font-variant-numeric:tabular-nums;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.lists{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:12px;margin-top:12px}
h2{margin:0 0 12px;font-size:14px;font-weight:700}
ul{list-style:none;margin:0;padding:0}
li{margin-bottom:12px}
.row{display:flex;justify-content:space-between;gap:12px;font-size:13px}
.name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.num{color:#b2aec4;font-variant-numeric:tabular-nums;white-space:nowrap}
.track{margin-top:5px;height:6px;border-radius:3px;background:#272435;overflow:hidden}
.fill{height:100%;border-radius:3px;background:#ffc53d}
.empty{color:#b2aec4;font-size:13px}
.section{margin-top:12px}
.note{margin:10px 0 0;color:#8f8aa4;font-size:12px}
/* rtl only for the scroll start: on a phone the grid opens at the newest weeks */
.activity{margin-top:12px;overflow-x:auto;direction:rtl}
.activity svg{display:block;min-width:var(--activity-min-width,600px);max-width:100%;height:auto;direction:ltr}
.aitiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(130px,1fr));gap:12px}
footer{margin-top:28px;color:#8f8aa4;font-size:12px}
</style>
</head>
<body>
<main class="wrap">
<div class="brand"><svg viewBox="0 0 56 56" aria-hidden="true"><path d="M5 24h46l-8 12H13z" fill="#ffc53d"/><path d="M34 6l-9 28" stroke="#a98bff" stroke-width="5" stroke-linecap="round"/><path d="M6 46q6-5 11 0t11 0 11 0 11 0" fill="none" stroke="#4fc3ff" stroke-width="4" stroke-linecap="round"/></svg>{{.InstanceName}}</div>
<h1>{{.Title}}</h1>
<p class="sub">{{.Subtitle}}</p>
<section class="tiles">
{{range .Tiles}}<div class="panel"><div class="label">{{.Label}}</div><div class="value" title="{{.Value}}">{{.Value}}</div></div>
{{end}}</section>
{{if .Lists}}<section class="lists">
{{range .Lists}}<div class="panel"><h2>{{.Title}}</h2>{{if .Entries}}<ul>
{{range .Entries}}<li><div class="row"><span class="name" title="{{.Name}}">{{.Name}}</span><span class="num">{{.Value}}</span></div><div class="track"><div class="fill" style="width:{{printf "%.1f" .Percent}}%"></div></div></li>
{{end}}</ul>{{else}}<p class="empty">{{.Empty}}</p>{{end}}</div>
{{end}}</section>{{end}}
{{if .AITiles}}<section class="panel section"><h2>{{.AITitle}}</h2><div class="aitiles">
{{range .AITiles}}<div><div class="label">{{.Label}}</div><div class="value">{{.Value}}</div></div>
{{end}}</div>{{if .AINote}}<p class="note">{{.AINote}}</p>{{end}}</section>{{end}}
{{if .Activity}}<section class="activity" style="--activity-min-width:{{.ActivityMinWidth}}px">{{.Activity}}</section>{{end}}
<footer>{{.SharedWith}} {{.InstanceName}} · {{.Generated}}</footer>
</main>
</body>
</html>
`))
