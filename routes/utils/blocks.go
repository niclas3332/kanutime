package utils

import (
	"sort"
	"time"

	"github.com/muety/wakapi/models"
)

// Block is uninterrupted work on one project: durations of that project whose gaps
// stay below the heartbeat timeout. Duration is the time actually worked, which can
// be less than End - Start.
type Block struct {
	Project  string
	Start    time.Time
	End      time.Time
	Duration time.Duration
}

// MergeBlocks joins durations into blocks per project and counts sessions. A session
// is a run of durations of any project with gaps below the timeout - the same rule
// the server applies when it joins heartbeats into durations. Unlike the hourly
// breakdown this has no size limit: a day of AI agent work produces thousands of
// short durations but only a few dozen blocks.
//
// A session without worked time (a single heartbeat) is left out: it is not counted and
// its blocks are dropped, the same as MergeSessions does.
func MergeBlocks(durations models.Durations, timeout time.Duration, resolve models.AliasResolver) ([]Block, int) {
	sorted := make([]*models.Duration, len(durations))
	copy(sorted, durations)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Time.T().Before(sorted[j].Time.T()) })

	open := map[string]int{} // project -> index of its last block
	blocks := []Block{}
	sessions := 0
	started := false
	var sessionEnd time.Time
	var sessionWorked time.Duration
	sessionFirstBlock := 0 // index of the first block of the current session

	// closeSession counts the current session, or drops its blocks when it has no worked time.
	closeSession := func() {
		if !started {
			return
		}
		if sessionWorked > 0 {
			sessions++
			return
		}
		blocks = blocks[:sessionFirstBlock]
		open = map[string]int{} // blocks never reach into the next session
	}

	for _, d := range sorted {
		start := d.Time.T()
		end := start.Add(d.Duration)
		project := resolve(models.SummaryProject, d.Project)

		if !started || start.Sub(sessionEnd) > timeout {
			closeSession()
			started = true
			sessionWorked = 0
			sessionFirstBlock = len(blocks)
		}
		if end.After(sessionEnd) {
			sessionEnd = end
		}
		sessionWorked += d.Duration

		if i, ok := open[project]; ok && start.Sub(blocks[i].End) <= timeout {
			if end.After(blocks[i].End) {
				blocks[i].End = end
			}
			blocks[i].Duration += d.Duration
			continue
		}
		open[project] = len(blocks)
		blocks = append(blocks, Block{Project: project, Start: start, End: end, Duration: d.Duration})
	}
	closeSession()

	return blocks, sessions
}
