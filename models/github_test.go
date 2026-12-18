package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var ghBase = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func at(minutes int) time.Time {
	return ghBase.Add(time.Duration(minutes) * time.Minute)
}

func TestGitHubRepo_EffectiveProject(t *testing.T) {
	repo := &GitHubRepo{FullName: "niclas3332/kanutime"}
	assert.Equal(t, "kanutime", repo.EffectiveProject())

	repo.Project = "wakapi"
	assert.Equal(t, "wakapi", repo.EffectiveProject())
}

func TestSecondsInWindow_ClipsToTheWindowAndProject(t *testing.T) {
	spans := []ProjectSpan{
		{Project: "kanu", Start: at(0), End: at(60)},
		{Project: "Kanu", Start: at(90), End: at(120)},
		{Project: "boat", Start: at(0), End: at(120)},
	}

	assert.Equal(t, 30*60.0, SecondsInWindow(spans, "kanu", at(30), at(60)))
	assert.Equal(t, 90*60.0, SecondsInWindow(spans, "KANU", at(0), at(180)), "case-insensitive")
	assert.Equal(t, 0.0, SecondsInWindow(spans, "kanu", at(60), at(90)))
	assert.Equal(t, (60+30+120)*60.0, SecondsInWindow(spans, "", at(0), at(180)), "empty project counts all")
}

// Each commit gets the project time since the previous commit of the same project;
// commits of another project do not cut the window.
func TestTimePerCommit_WindowsRunFromThePreviousCommitOfTheProject(t *testing.T) {
	spans := []ProjectSpan{
		{Project: "kanu", Start: at(0), End: at(60)},
		{Project: "kanu", Start: at(70), End: at(100)},
		{Project: "boat", Start: at(0), End: at(100)},
	}
	commits := []*GitHubCommit{
		{Sha: "b", RepoID: 1, CommittedAt: CustomTime(at(100))},
		{Sha: "a", RepoID: 1, CommittedAt: CustomTime(at(50))},
		{Sha: "x", RepoID: 2, CommittedAt: CustomTime(at(80))},
	}
	projectOf := func(c *GitHubCommit) string {
		if c.RepoID == 1 {
			return "kanu"
		}
		return "boat"
	}
	previous := map[string]time.Time{"kanu": at(-10)}

	result := TimePerCommit(commits, projectOf, previous, spans, 24*time.Hour)

	if assert.Len(t, result, 3) {
		assert.Equal(t, "a", result[0].Commit.Sha)
		assert.Equal(t, 50*60.0, result[0].Seconds)
		assert.False(t, result[0].Capped)

		assert.Equal(t, "x", result[1].Commit.Sha)
		assert.Equal(t, 80*60.0, result[1].Seconds, "no earlier boat commit: the window starts maxWindow back")
		assert.True(t, result[1].Capped)

		assert.Equal(t, "b", result[2].Commit.Sha)
		assert.Equal(t, (10+30)*60.0, result[2].Seconds, "from commit a at 50 to 100")
		assert.False(t, result[2].Capped)
	}
}

func TestTimePerCommit_WindowIsCapped(t *testing.T) {
	spans := []ProjectSpan{{Project: "kanu", Start: at(-600), End: at(0)}}
	commits := []*GitHubCommit{{Sha: "a", CommittedAt: CustomTime(at(0))}}
	previous := map[string]time.Time{"kanu": at(-24 * 60)}

	result := TimePerCommit(commits, func(*GitHubCommit) string { return "kanu" }, previous, spans, 2*time.Hour)

	assert.Equal(t, 120*60.0, result[0].Seconds)
	assert.True(t, result[0].Capped)
}
