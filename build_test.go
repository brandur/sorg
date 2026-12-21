package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/joeshaw/envdecode"
	"github.com/stretchr/testify/require"
)

func init() {
	if err := envdecode.Decode(&conf); err != nil {
		fmt.Fprintf(os.Stderr, "Error decoding conf from env: %v", err)
		os.Exit(1)
	}
}

func TestExtCanonical(t *testing.T) {
	require.Equal(t, ".jpg", extCanonical("https://example.com/image.jpg"))
	require.Equal(t, ".jpg", extCanonical("https://example.com/image.JPG"))
	require.Equal(t, ".jpg", extCanonical("https://example.com/image.jpg?query"))
}

func TestHTMLToPlainText(t *testing.T) {
	require.Equal(t, "A more elegant way to sort using Go 1.22’s cmp.Or helper.",
		htmlToPlainText("A more elegant way to sort using Go 1.22&rsquo;s <code>cmp.Or</code> helper."))
	require.Equal(t, "Fish & chips, <b> and all.",
		htmlToPlainText("Fish &amp; chips, &lt;b&gt; and\n<em>all</em>."))
	require.Equal(t, "Plain text.", htmlToPlainText("Plain text."))
	require.Empty(t, htmlToPlainText(""))
}

func TestLexicographicBase32(t *testing.T) {
	// Should only incorporate lower case characters.
	require.Equal(t, lexicographicBase32, strings.ToLower(lexicographicBase32))

	// All characters in the encoding set should be lexicographically ordered.
	{
		// This can be replaced with `strings.Clone` come Go 1.20.
		b := make([]byte, len(lexicographicBase32))
		copy(b, lexicographicBase32)

		slices.Sort(b)
		require.Equal(t, lexicographicBase32, string(b))
	}
}

func TestPagePathKey(t *testing.T) {
	require.Equal(t, "about", pagePathKey("./pages/about.ace"))
	require.Equal(t, "about", pagePathKey("./pages-drafts/about.ace"))

	require.Equal(t, "deep/about", pagePathKey("./pages/deep/about.ace"))
	require.Equal(t, "deep/about", pagePathKey("./pages-drafts/deep/about.ace"))

	require.Equal(t, "really/deep/about", pagePathKey("./pages/really/deep/about.ace"))
	require.Equal(t, "really/deep/about", pagePathKey("./pages-drafts/really/deep/about.ace"))
}

func TestBuildContributionGrid(t *testing.T) {
	t.Parallel()

	t.Run("Empty", func(t *testing.T) {
		t.Parallel()
		grid := buildContributionGrid(nil)
		require.NotNil(t, grid)
		require.Greater(t, len(grid.Weeks), 50)
		require.NotEmpty(t, grid.MonthLabels)

		// All cells should have count 0.
		for _, week := range grid.Weeks {
			for _, day := range week.Days {
				require.Equal(t, 0, day.Count)
				require.Equal(t, 0, day.Level)
			}
		}
	})

	t.Run("SingleAtom", func(t *testing.T) {
		t.Parallel()
		atoms := []*Atom{
			{PublishedAt: time.Now().Add(-24 * time.Hour)},
		}
		grid := buildContributionGrid(atoms)

		total := 0
		for _, week := range grid.Weeks {
			for _, day := range week.Days {
				total += day.Count
			}
		}
		require.Equal(t, 1, total)
	})

	t.Run("MultipleAtomsSameDay", func(t *testing.T) {
		t.Parallel()
		// Use yesterday noon UTC to avoid timezone boundary issues.
		yesterday := time.Now().AddDate(0, 0, -1)
		noon := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 12, 0, 0, 0, time.UTC)
		atoms := []*Atom{
			{PublishedAt: noon},
			{PublishedAt: noon.Add(-1 * time.Hour)},
			{PublishedAt: noon.Add(-2 * time.Hour)},
		}
		grid := buildContributionGrid(atoms)

		dateStr := noon.Format("2006-01-02")
		var found bool
		for _, week := range grid.Weeks {
			for _, day := range week.Days {
				if day.Date == dateStr {
					require.Equal(t, 3, day.Count)
					require.Positive(t, day.Level)
					found = true
				}
			}
		}
		require.True(t, found, "expected cell for %s not found in grid", dateStr)
	})

	t.Run("DateInAtomsOwnTimeZone", func(t *testing.T) {
		t.Parallel()
		// 21:00 CST yesterday, which is already today in UTC. The atom counts
		// on yesterday, the date it shows, whatever the build machine's zone.
		cst := time.FixedZone("", -6*60*60)
		yesterday := time.Now().In(cst).AddDate(0, 0, -1)
		evening := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 21, 0, 0, 0, cst)
		grid := buildContributionGrid([]*Atom{{PublishedAt: evening}})

		counts := make(map[string]int)
		for _, week := range grid.Weeks {
			for _, day := range week.Days {
				counts[day.Date] += day.Count
			}
		}
		require.Equal(t, 1, counts[evening.Format("2006-01-02")])
		require.Equal(t, 0, counts[evening.UTC().Format("2006-01-02")])
	})

	t.Run("OldAtomsExcluded", func(t *testing.T) {
		t.Parallel()
		atoms := []*Atom{
			{PublishedAt: time.Now().AddDate(-2, 0, 0)},
		}
		grid := buildContributionGrid(atoms)

		total := 0
		for _, week := range grid.Weeks {
			for _, day := range week.Days {
				total += day.Count
			}
		}
		require.Equal(t, 0, total, "atoms older than 52 weeks should not appear")
	})

	t.Run("MonthLabelsPresent", func(t *testing.T) {
		t.Parallel()
		grid := buildContributionGrid(nil)
		require.GreaterOrEqual(t, len(grid.MonthLabels), 12)
		for _, m := range grid.MonthLabels {
			require.NotEmpty(t, m.Name)
			require.GreaterOrEqual(t, m.OffsetPct, 0.0)
			require.Less(t, m.OffsetPct, 100.0)
		}
	})
}

func TestTruncateString(t *testing.T) {
	require.Equal(t, "Short string unchanged.", truncateString("Short string unchanged.", 100))

	exactly100Length := strings.Repeat("s", 100)
	require.Equal(t, exactly100Length, truncateString(exactly100Length, 100))

	require.Equal(t,
		"This is a longer string that's going to need truncation and which will be truncated by ending it w …",
		truncateString("This is a longer string that's going to need truncation and which will be truncated by ending it with a space and an ellipsis.", 100),
	)

	// Multi-byte characters count as one and aren't cut in half.
	require.Equal(t, "Go’s cmp …", truncateString("Go’s cmp.Or helper", 10))

	// No double space when the cut falls just after one.
	require.Equal(t, "Go’s …", truncateString("Go’s cmp.Or helper", 7))
}

func TestWrapTables(t *testing.T) {
	require.Equal(t,
		`<p>a</p><div class="table_wrap"><table><tr><td>1</td></tr></table></div>`,
		wrapTables(`<p>a</p><table><tr><td>1</td></tr></table>`))

	// Tables with attributes, written as HTML, are left alone.
	require.Equal(t,
		`<table class="overflowing"><tr><td>1</td></tr></table>`,
		wrapTables(`<table class="overflowing"><tr><td>1</td></tr></table>`))

	require.Equal(t, "<p>no tables</p>", wrapTables("<p>no tables</p>"))
}
