package templatefuncs

import (
	"strings"
	"testing"
	"time"

	assert "github.com/stretchr/testify/require"
)

func TestRenderWorkHistoryChart(t *testing.T) {
	entries := []workHistoryEntry{
		{Name: "Old Co", Detail: "B.Sc. Things", DetailLong: "Bachelor of Science, Things", Start: "2010-01", End: "2015-01", Color: "#111111"},
		{Name: "Bought Co", Start: "2015-01", End: "2017-07", Acquired: true, Color: "#222222", DarkColor: "#eeeeee"},
		{Name: "New Co", Start: "2017-07", Color: "#333333"},
	}

	// The axis runs from 2010 to January of the year after now, 2020.
	html := string(renderWorkHistoryChart(entries, time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.NotContains(t, html, "\n\n", "a blank line would end Markdown's raw HTML block")
	assert.Contains(t, html, `style="left: 0.00%; width: max(3px, 50.00%)"`)
	assert.Contains(t, html, `aria-label="Old Co, Bachelor of Science, Things, Jan 2010 – Jan 2015, 5 years"`)

	// Detail: short form in the label, long form in the popup.
	assert.Contains(t, html, `text-slate-600 dark:text-night-300">B.Sc. Things</div>`)
	assert.Contains(t, html, `font-medium">Bachelor of Science, Things</div>`)
	assert.Equal(t, 1, strings.Count(html, "B.Sc. Things"))
	assert.Contains(t, html, "Jan 2010 – Jan 2015")

	// Acquired: a wall where the bar ends, and a dark mode color.
	assert.Contains(t, html, `dark:text-night-100">Bought Co <span`)
	assert.Contains(t, html, "Jan 2015 – Jul 2017")
	assert.Contains(t, html, "2 years, 6 months")
	assert.Equal(t, 1, strings.Count(html, `left-full top-0 h-5 w-[3px]`), "one acquisition wall")
	assert.Contains(t, html, `style="--c: #222222; --cd: #eeeeee;"`)

	// Ongoing: runs to now and ends in an arrow.
	assert.Contains(t, html, "Jul 2017 – Present")
	assert.Contains(t, html, `style="left: 75.00%; width: max(3px, 15.00%)"`)
	assert.Equal(t, 1, strings.Count(html, `[clip-path:polygon(0_0,100%_50%,0_100%)]`), "one arrow")
	assert.Contains(t, html, "1 year, 6 months")

	// Popups on the right half of the chart anchor right, to stay on the page.
	assert.Equal(t, 1, strings.Count(html, `mb-2 left-0`))
	assert.Equal(t, 2, strings.Count(html, `mb-2 right-0`))

	// Gridlines and labels on multiples of five, excluding the axis's ends.
	assert.Equal(t, 1, strings.Count(html, "border-dashed"))
	assert.Contains(t, html, `style="left: 50.00%">2015</span>`)
	assert.NotContains(t, html, ">2010</span>")
	assert.NotContains(t, html, ">2020</span>")

	// Rebuilding later grows the ongoing bar and extends the axis.
	later := string(renderWorkHistoryChart(entries, time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.Contains(t, later, `style="left: 37.50%; width: max(3px, 57.50%)"`)
	assert.Contains(t, later, ">2025</span>")
}

func TestWorkHistoryChart(t *testing.T) {
	// Panics on a malformed month in the real data.
	html := string(workHistoryChart())
	assert.Contains(t, html, "Turbopuffer")
	assert.NotContains(t, html, "<a ", "companies aren't linked")
}

func TestFormatWorkDuration(t *testing.T) {
	month := func(s string) time.Time {
		m, err := time.Parse("2006-01-02", s)
		assert.NoError(t, err)
		return m
	}
	assert.Equal(t, "4 years, 7 months", formatWorkDuration(month("2002-09-01"), month("2007-04-01")))
	assert.Equal(t, "1 year", formatWorkDuration(month("2010-01-01"), month("2011-01-01")))
	assert.Equal(t, "1 month", formatWorkDuration(month("2010-01-01"), month("2010-02-01")))
	assert.Equal(t, "2 years, 1 month", formatWorkDuration(month("2010-01-01"), month("2012-02-01")))
	assert.Equal(t, "Less than a month", formatWorkDuration(month("2026-12-01"), month("2026-12-18")))
	assert.Equal(t, "1 month", formatWorkDuration(month("2026-11-01"), month("2026-12-18")))
}
