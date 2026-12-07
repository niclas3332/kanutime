package services

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
)

// The project chart fetches every day in parallel. Aliased resolves aliases into the
// filter it is given, which writes to the filter's maps, so one filter shared by all
// days crashed the server with "concurrent map writes". Every day needs its own.
func TestActivityService_ProjectChartGivesEveryDayItsOwnFilter(t *testing.T) {
	config.Set(config.Empty())
	user := &models.User{ID: "alice", Location: "UTC"}

	var mu sync.Mutex
	var recorded []*models.Filters

	summaryMock := new(mocks.SummaryServiceMock)
	summaryMock.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, false).
		Run(func(args mock.Arguments) {
			mu.Lock()
			defer mu.Unlock()
			recorded = append(recorded, args.Get(4).(*models.Filters))
		}).
		Return(models.NewEmptySummary(), nil)

	branding := mocks.NewStaticBrandingServiceMock(&models.Branding{
		ActivityColorMinDark: "#242B3A", ActivityColorMaxDark: "#047857",
		ActivityColorMinLight: "#DCE3E1", ActivityColorMaxLight: "#047857",
	})

	sut := NewActivityService(summaryMock, branding)
	_, err := sut.GetChart(user, ChartOptions{Interval: models.IntervalPast12Months, Project: "wakapi", SkipCache: true})
	require.NoError(t, err)

	require.NotEmpty(t, recorded)
	distinct := map[*models.Filters]bool{}
	for _, filters := range recorded {
		require.NotNil(t, filters)
		distinct[filters] = true
		assert.Equal(t, models.OrFilter{"wakapi"}, filters.Project)
		assert.True(t, filters.SelectFilteredOnly)
	}
	assert.Len(t, distinct, len(recorded), "every day must get its own filter")
}

func TestActivityLevels_NoActivityStaysAtZero(t *testing.T) {
	levels := activityLevels([]time.Duration{0, 0, 0})
	assert.Equal(t, []int{0, 0, 0}, levels)
}

func TestActivityLevels_EmptyDaysNeverGetAShade(t *testing.T) {
	levels := activityLevels([]time.Duration{0, time.Hour, 0, 8 * time.Hour})
	assert.Equal(t, 0, levels[0])
	assert.Equal(t, 0, levels[2])
	assert.Greater(t, levels[1], 0)
	assert.Greater(t, levels[3], 0)
}

// A single very long day used to flatten the whole chart, because the scale was linear
// against the maximum. Ranking against the days actually worked keeps ordinary days legible.
func TestActivityLevels_OutlierDoesNotFlattenOrdinaryDays(t *testing.T) {
	totals := []time.Duration{
		30 * time.Minute,
		time.Hour,
		2 * time.Hour,
		3 * time.Hour,
		4 * time.Hour,
		6 * time.Hour,
		8 * time.Hour,
		16*time.Hour + 30*time.Minute, // the outlier
	}

	levels := activityLevels(totals)

	// The 8 hour day sits in the top band despite the 16:30 outlier existing.
	assert.Equal(t, activityLevelCount, levels[6])
	assert.Equal(t, activityLevelCount, levels[7])
	// And the shortest day is still visibly the lightest active shade.
	assert.Equal(t, 1, levels[0])
}

func TestActivityLevels_AreMonotonic(t *testing.T) {
	totals := []time.Duration{
		10 * time.Minute, 20 * time.Minute, time.Hour, 90 * time.Minute,
		2 * time.Hour, 5 * time.Hour, 9 * time.Hour, 12 * time.Hour,
	}

	levels := activityLevels(totals)

	for i := 1; i < len(levels); i++ {
		assert.GreaterOrEqual(t, levels[i], levels[i-1], "a longer day must never be lighter than a shorter one")
	}
	assert.LessOrEqual(t, levels[len(levels)-1], activityLevelCount)
}

func TestActivityLevels_SingleActiveDayIsFullyShaded(t *testing.T) {
	levels := activityLevels([]time.Duration{0, 45 * time.Minute, 0})
	assert.Equal(t, 1, levels[1])
}
