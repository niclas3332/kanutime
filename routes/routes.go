package routes

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/i18n"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
	"github.com/muety/wakapi/views"
)

var templates map[string]*template.Template

// brandingSrvc names the instance on server-rendered pages. nil until main wires it;
// the "brand" template func then falls back to the config.
var brandingSrvc services.IBrandingService

func SetBranding(service services.IBrandingService) {
	brandingSrvc = service
}

func Init() {
	loadTemplates()
}

func currentBranding() models.Branding {
	if brandingSrvc != nil {
		if b := brandingSrvc.Get(); b != nil {
			return *b
		}
	}
	return models.Branding{InstanceName: config.Get().Branding.InstanceName}
}

func DefaultTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"json":           utils.Json,
		"date":           helpers.FormatDateHuman,
		"datetime":       helpers.FormatDateTimeHuman,
		"datetimetz":     helpers.FormatDateTimeHumanTZ,
		"simpledate":     helpers.FormatDate,
		"simpledatetime": helpers.FormatDateTime,
		"duration":       helpers.FmtWakatimeDuration,
		"floordate":      datetime.BeginOfDay,
		"ceildate":       utils.CeilDate,
		"title":          strings.Title,
		"join":           strings.Join,
		"add":            add,
		"mulf64":         mulF64,
		"capitalize":     strutil.Capitalize,
		"lower":          strings.ToLower,
		"toRunes":        utils.ToRunes,
		"localTZOffset":  utils.LocalTZOffset,
		"entityTypes":    models.SummaryTypes,
		"strslice":       utils.SubSlice[string],
		"typeName":       typeName,
		"brand":          currentBranding,
		"t":              translate,
		"tHTML":          translateHTML,
		"msg":            i18n.Message,
		"isDev": func() bool {
			return config.Get().IsDev()
		},
		"getBasePath": func() string {
			return config.Get().Server.BasePath
		},
		"getPublicUrl": func() string {
			return config.Get().Server.PublicUrl
		},
		"getVersion": func() string {
			return config.Get().Version
		},
		"getDbType": func() string {
			return strings.ToLower(config.Get().Db.Type)
		},
		"getCacheBuster": func() string {
			cfg := config.Get()
			if v := config.Get().Version; v != "dev" {
				return v
			}
			return cfg.AppStartTimestamp()
		},
		"htmlSafe": func(html string) template.HTML {
			return template.HTML(html)
		},
		"urlSafe": func(s string) template.URL {
			return template.URL(s)
		},
		"cssSafe": func(s string) template.CSS {
			return template.CSS(s)
		},
		"avatarUrlTemplate": func() string {
			return config.Get().App.AvatarURLTemplate
		},
		"defaultWakatimeUrl": func() string {
			return config.WakatimeApiUrl
		},
	}
}

// translate is i18n.T for templates: {{ t .Lang "Hello {name}" "name" .User.ID }}.
// The values may be of any type, so numbers can be passed as they are.
func translate(lang i18n.Lang, text string, args ...any) string {
	return i18n.T(lang, text, stringArgs(args)...)
}

func translateHTML(lang i18n.Lang, text string, args ...any) template.HTML {
	return i18n.HTML(lang, text, stringArgs(args)...)
}

func stringArgs(args []any) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = fmt.Sprint(arg)
	}
	return out
}

func typeName(t uint8) string {
	if t == models.SummaryProject {
		return "project"
	}
	if t == models.SummaryLanguage {
		return "language"
	}
	if t == models.SummaryEditor {
		return "editor"
	}
	if t == models.SummaryOS {
		return "operating system"
	}
	if t == models.SummaryMachine {
		return "machine"
	}
	if t == models.SummaryLabel {
		return "label"
	}
	if t == models.SummaryBranch {
		return "branch"
	}
	if t == models.SummaryEntity {
		return "entity"
	}
	if t == models.SummaryCategory {
		return "category"
	}
	return "unknown"
}

func loadTemplates() {
	// Use local file system when in 'dev' environment, go embed file system otherwise
	templateFs := config.ChooseFS("views", views.TemplateFiles)
	if tpls, err := utils.LoadTemplates(templateFs, DefaultTemplateFuncs()); err == nil {
		templates = tpls
	} else {
		panic(err)
	}
}

func defaultErrorRedirectTarget() string {
	return config.Get().Server.BasePath + "/"
}

func add(i, j int) int {
	return i + j
}

func mulF64(i, j float64) float64 {
	return i * j
}
