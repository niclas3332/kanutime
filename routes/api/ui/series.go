package ui

import (
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/alitto/pond/v2"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/utils"
)

const (
	seriesBucketDay   = "day"
	seriesBucketWeek  = "week"
	seriesBucketMonth = "month"

	// A sparkline stays readable up to about 31 points: ranges up to a month are shown
	// per day, up to 31 weeks per week, everything longer per calendar month.
	seriesMaxDailyDays  = 31
	seriesMaxWeeklyDays = 31 * 7
)

type seriesProjectDTO struct {
	Project string `json:"project"`
	// Seconds holds one value per bucket, in the order of seriesResponse.Buckets.
	Seconds []float64 `json:"seconds"`
}

type seriesResponse struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	// Bucket is "day", "week" (seven days counted from the start of the range) or
	// "month" (calendar months; the first and last can be partial).
	Bucket string `json:"bucket"`
	// Buckets are the start times of the buckets.
	Buckets  []time.Time        `json:"buckets"`
	Projects []seriesProjectDTO `json:"projects"`
}

// GetSeries returns the coded time per project over the requested range, summed into
// at most a few dozen buckets - the data behind the project sparklines and the project
// timeline. Filters apply, so ?project= gives the series of one project.
//
// It reads one summary per day, the same way the insights screen does, because only
// per-day summaries are stored.
func (h *SummaryHandler) GetSeries(w http.ResponseWriter, r *http.Request) {
	user, ok := requirePrincipal(w, r)
	if !ok {
		return
	}

	params, err := helpers.ParseSummaryParams(r)
	if err != nil {
		respondError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	from, to := params.From.In(user.TZ()), params.To.In(user.TZ())
	// "All time" resolves to the unix epoch; a user's all time starts on the day of their
	// first heartbeat.
	first, err := h.heartbeatSrvc.GetFirstByUser(user)
	if err == nil && !first.IsZero() && first.After(from) {
		first = first.In(user.TZ())
		from = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, user.TZ())
	}
	from, to, ok = boundRange(user, from, to, err == nil && first.IsZero())
	if !ok {
		respondRangeTooLong(w, r)
		return
	}

	days := utils.SplitRangeByDays(from, to)
	summaries := make([]*models.Summary, len(days))

	pool := pond.NewPool(utils.HalfCPUs())
	var mutex sync.Mutex
	var firstErr error
	for i, day := range days {
		i, day := i, day
		// Every call gets its own filters: the summary service writes into them.
		filters := helpers.ParseSummaryFilters(r)
		pool.Submit(func() {
			summary, err := h.summarySrvc.Aliased(day[0], day[1], user, h.summarySrvc.Retrieve, filters, nil, false)
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			summaries[i] = summary
		})
	}
	pool.StopAndWait()

	if firstErr != nil {
		conf.Log().Request(r).Error("failed to load series", "userID", user.ID, "error", firstErr)
		respondError(w, r, http.StatusInternalServerError, "failed to load the time series")
		return
	}

	response := &seriesResponse{From: from, To: to, Bucket: seriesBucketFor(len(days)), Buckets: []time.Time{}, Projects: []seriesProjectDTO{}}

	// bucketOf maps every day to its bucket index.
	bucketOf := make([]int, len(days))
	for i, day := range days {
		start := day[0]
		newBucket := i == 0
		switch response.Bucket {
		case seriesBucketDay:
			newBucket = true
		case seriesBucketWeek:
			newBucket = newBucket || i%7 == 0
		case seriesBucketMonth:
			newBucket = newBucket || start.Month() != days[i-1][0].Month() || start.Year() != days[i-1][0].Year()
		}
		if newBucket {
			response.Buckets = append(response.Buckets, start)
		}
		bucketOf[i] = len(response.Buckets) - 1
	}

	series := map[string][]float64{}
	totals := map[string]float64{}
	for i, summary := range summaries {
		if summary == nil {
			continue
		}
		for _, item := range summary.Projects {
			seconds := secondsFromSummaryItem(item.Total)
			if seconds <= 0 {
				continue
			}
			if _, ok := series[item.Key]; !ok {
				series[item.Key] = make([]float64, len(response.Buckets))
			}
			series[item.Key][bucketOf[i]] += seconds
			totals[item.Key] += seconds
		}
	}

	for project, values := range series {
		response.Projects = append(response.Projects, seriesProjectDTO{Project: project, Seconds: values})
	}
	sort.Slice(response.Projects, func(i, j int) bool {
		a, b := response.Projects[i].Project, response.Projects[j].Project
		if totals[a] != totals[b] {
			return totals[a] > totals[b]
		}
		return a < b
	})

	helpers.RespondJSON(w, r, http.StatusOK, response)
}

func seriesBucketFor(days int) string {
	switch {
	case days <= seriesMaxDailyDays:
		return seriesBucketDay
	case days <= seriesMaxWeeklyDays:
		return seriesBucketWeek
	default:
		return seriesBucketMonth
	}
}
