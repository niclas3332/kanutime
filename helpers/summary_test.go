package helpers

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/muety/wakapi/models"
)

// The "entity" parameter filters by file. It used to land in the branch filter.
func TestParseSummaryFilters_EntityIsAFileFilter(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/summary?entity=%2Fsrc%2Fmain.go", nil)

	filters := ParseSummaryFilters(r)

	assert.Equal(t, models.OrFilter{"/src/main.go"}, filters.Entity)
	assert.False(t, filters.Branch.Exists())
}

func TestParseSummaryFilters_BranchAndEntityStaySeparate(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/summary?project=kanu&branch=master&entity=main.go", nil)

	filters := ParseSummaryFilters(r)

	assert.Equal(t, models.OrFilter{"kanu"}, filters.Project)
	assert.Equal(t, models.OrFilter{"master"}, filters.Branch)
	assert.Equal(t, models.OrFilter{"main.go"}, filters.Entity)
}
