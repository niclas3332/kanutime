package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/duke-git/lancet/v2/datetime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// activityRenderer is a ShareRenderer whose user had the first heartbeat at first
// (or none, with a zero time or an error). Every day has some coding time.
func activityRenderer(first time.Time, firstErr error) *ShareRenderer {
	summary := new(mocks.SummaryServiceMock)
	summary.On("Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(&models.Summary{
		UserID:    "alice",
		Projects:  models.SummaryItems{{Type: models.SummaryProject, Key: "kanu", Total: 3600}},
		Languages: models.SummaryItems{{Type: models.SummaryLanguage, Key: "Go", Total: 3600}},
	}, nil)
	heartbeats := new(mocks.HeartbeatServiceMock)
	heartbeats.On("GetFirstByUser", mock.Anything).Return(first, firstErr)
	return NewShareRenderer(summary, new(mocks.AIStatsServiceMock), heartbeats, mocks.NewStaticBrandingServiceMock(&models.Branding{InstanceName: "KanuTime"}))
}

func activityCell(date time.Time) string {
	return "· " + shareDate("en", date) + "</title></rect>"
}

func activityMonthLabel(month time.Month) string {
	return ">" + shareMonths["en"][month-1] + "</text>"
}

// A user who started tracking last month sees the card start with that month, not
// with eleven empty months before it.
func TestActivityCard_StartsWithTheMonthOfTheFirstHeartbeat(t *testing.T) {
	now := time.Now().In(time.UTC)
	first := time.Date(now.Year(), now.Month()-1, 16, 9, 30, 0, 0, time.UTC)
	monthStart := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
	dayBefore := monthStart.AddDate(0, 0, -1)

	cfg := models.ShareableConfig{Lang: "en"}
	cfg.Normalize(models.ShareableActivity)
	body, _ := activityRenderer(first, nil).renderActivityCard(testUser(), cfg, paletteFor(models.ShareableThemeDark))
	svg := string(body)

	assert.Contains(t, svg, activityCell(monthStart), "the first day of the month is on the card")
	assert.NotContains(t, svg, activityCell(dayBefore), "nothing before that month")
	days := int(datetime.BeginOfDay(now).Sub(monthStart).Hours()/24) + 1
	assert.Equal(t, days, strings.Count(svg, `rx="2.5"`), "one cell per day from the 1st until today")

	assert.Contains(t, svg, activityMonthLabel(monthStart.Month()))
	assert.NotContains(t, svg, activityMonthLabel(dayBefore.Month()))
	assert.NotContains(t, svg, shareText("en", "past12Months"))
	assert.Contains(t, svg, "since "+shareMonths["en"][monthStart.Month()-1]+" "+monthStart.Format("2006"))

	// Few weeks make a narrow grid; the card keeps the width of the other cards.
	assert.True(t, strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" width="420" `), svg[:120])
}

func TestActivityCard_SinceInGerman(t *testing.T) {
	now := time.Now().In(time.UTC)
	first := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.UTC)

	cfg := models.ShareableConfig{Lang: "de"}
	cfg.Normalize(models.ShareableActivity)
	body, _ := activityRenderer(first, nil).renderActivityCard(testUser(), cfg, paletteFor(models.ShareableThemeDark))

	assert.Contains(t, string(body), "seit "+shareMonths["de"][now.Month()-1]+" "+now.Format("2006"))
	// Even a card with a single week names its month.
	assert.Contains(t, string(body), ">"+shareMonths["de"][now.Month()-1]+"</text>")
}

// Users who tracked before the card's window, and users without any heartbeat, keep
// the full twelve months.
func TestActivityCard_KeepsTwelveMonthsForOldOrNoData(t *testing.T) {
	now := time.Now().In(time.UTC)
	windowStart := datetime.BeginOfWeek(now.AddDate(0, -12, 0), time.Monday)
	days := int(datetime.BeginOfDay(now).Sub(windowStart).Hours()/24) + 1

	for name, r := range map[string]*ShareRenderer{
		"old":   activityRenderer(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil),
		"none":  activityRenderer(time.Time{}, nil),
		"error": activityRenderer(time.Time{}, errors.New("db down")),
	} {
		cfg := models.ShareableConfig{Lang: "en"}
		cfg.Normalize(models.ShareableActivity)
		body, _ := r.renderActivityCard(testUser(), cfg, paletteFor(models.ShareableThemeDark))
		svg := string(body)

		assert.Contains(t, svg, activityCell(windowStart), name)
		assert.Equal(t, days, strings.Count(svg, `rx="2.5"`), name)
		assert.Contains(t, svg, shareText("en", "past12Months"), name)
	}
}

// The profile page must not stretch a narrow activity card to the 600 px it uses as
// minimum for the full year.
func TestProfile_ActivityMinWidthFollowsTheCard(t *testing.T) {
	now := time.Now().In(time.UTC)
	cfg := models.ShareableConfig{Lang: "en", ShowActivity: true}
	cfg.Normalize(models.ShareableProfile)

	recent := time.Date(now.Year(), now.Month()-1, 16, 9, 30, 0, 0, time.UTC)
	body, err := activityRenderer(recent, nil).renderProfile(testUser(), cfg)
	require.NoError(t, err)
	assert.Contains(t, string(body), "--activity-min-width:420px")
	assert.NotContains(t, string(body), activityCell(time.Date(recent.Year(), recent.Month(), 0, 0, 0, 0, 0, time.UTC)))

	body, err = activityRenderer(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), nil).renderProfile(testUser(), cfg)
	require.NoError(t, err)
	assert.Contains(t, string(body), "--activity-min-width:600px")
}
