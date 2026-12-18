package utils

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/models"
)

func TestMergeBlocks(t *testing.T) {
	at := func(minute int) models.CustomTime {
		return models.CustomTime(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute))
	}
	durations := models.Durations{
		// kanu: two durations 3 minutes apart join into one block
		{Time: at(0), Duration: 10 * time.Minute, Project: "kanu"},
		{Time: at(13), Duration: 5 * time.Minute, Project: "kanu"},
		// boat overlaps kanu's second duration: its own block, but the same session
		{Time: at(15), Duration: 10 * time.Minute, Project: "boat"},
		// 30 minutes of nothing: a new session and a new kanu block
		{Time: at(55), Duration: 5 * time.Minute, Project: "kanu"},
	}
	identity := func(_ uint8, key string) string { return key }

	blocks, sessions := MergeBlocks(durations, 10*time.Minute, identity)

	assert.Equal(t, 2, sessions)
	if assert.Len(t, blocks, 3) {
		assert.Equal(t, "kanu", blocks[0].Project)
		assert.Equal(t, at(0).T(), blocks[0].Start)
		assert.Equal(t, at(18).T(), blocks[0].End)
		assert.Equal(t, 15*time.Minute, blocks[0].Duration, "time between the durations is no work")
		assert.Equal(t, "boat", blocks[1].Project)
		assert.Equal(t, at(55).T(), blocks[2].Start)
	}
}

func TestMergeBlocks_AppliesProjectAliases(t *testing.T) {
	durations := models.Durations{
		{Time: models.CustomTime(time.Unix(0, 0)), Duration: time.Minute, Project: "kanu-old"},
		{Time: models.CustomTime(time.Unix(90, 0)), Duration: time.Minute, Project: "kanu"},
	}
	alias := func(_ uint8, key string) string {
		if key == "kanu-old" {
			return "kanu"
		}
		return key
	}

	blocks, _ := MergeBlocks(durations, 10*time.Minute, alias)

	assert.Len(t, blocks, 1)
}

// A session of one heartbeat has no worked time (owner's decision 2026-12-18: hidden).
// It is neither counted nor drawn, while a zero-length duration inside a real session
// stays where it is.
func TestMergeBlocks_HidesZeroLengthSessions(t *testing.T) {
	at := func(minute int) models.CustomTime {
		return models.CustomTime(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC).Add(time.Duration(minute) * time.Minute))
	}
	durations := models.Durations{
		{Time: at(0), Duration: 0, Project: "lone"}, // a single heartbeat: hidden
		{Time: at(30), Duration: 10 * time.Minute, Project: "kanu"},
		{Time: at(42), Duration: 0, Project: "boat"}, // one heartbeat inside a real session: stays
		{Time: at(90), Duration: 0, Project: "kanu"}, // hidden
		{Time: at(91), Duration: 0, Project: "boat"}, // same zero session: hidden
	}
	identity := func(_ uint8, key string) string { return key }

	blocks, sessions := MergeBlocks(durations, 10*time.Minute, identity)

	assert.Equal(t, 1, sessions)
	if assert.Len(t, blocks, 2) {
		assert.Equal(t, "kanu", blocks[0].Project)
		assert.Equal(t, "boat", blocks[1].Project)
		assert.Equal(t, at(42).T(), blocks[1].Start)
	}
}
