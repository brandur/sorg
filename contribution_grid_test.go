package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildContributionGrid(t *testing.T) {
	t.Parallel()

	// A Wednesday afternoon. The grid runs from the Sunday 52 weeks before
	// this week's Sunday (Dec 20) to today, so 368 days in 53 weeks, the last
	// of which only goes to Wednesday.
	var (
		now   = time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
		start = "2025-12-21"
		today = "2026-12-23"
	)

	t.Run("Empty", func(t *testing.T) {
		t.Parallel()

		grid := buildContributionGrid(nil, now)

		for _, day := range gridDays(grid) {
			require.Equal(t, 0, day.Count)
			require.Equal(t, 0, day.Level)
		}
	})

	t.Run("Shape", func(t *testing.T) {
		t.Parallel()

		var (
			grid = buildContributionGrid(nil, now)
			days = gridDays(grid)
		)

		require.Len(t, grid.Weeks, 53)
		require.Len(t, days, 368)
		require.Equal(t, start, days[0].Date)
		require.Equal(t, today, days[len(days)-1].Date)

		// Every column starts on a Sunday, and days are consecutive.
		for i, day := range days {
			date, err := time.Parse("2006-01-02", day.Date)
			require.NoError(t, err)
			require.Equal(t, time.Weekday(i%7), date.Weekday(), "day %s", day.Date)

			if i > 0 {
				require.Equal(t, days[i-1].Date, date.AddDate(0, 0, -1).Format("2006-01-02"))
			}
		}

		// The days after today in the last week are left empty.
		for _, day := range grid.Weeks[52].Days[4:] {
			require.Equal(t, ContributionDay{}, day)
		}
	})

	t.Run("Counts", func(t *testing.T) {
		t.Parallel()

		noon := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
		grid := buildContributionGrid([]*Atom{
			{PublishedAt: noon},
			{PublishedAt: noon.Add(-1 * time.Hour)},
			{PublishedAt: noon.Add(-2 * time.Hour)},
			{PublishedAt: noon.AddDate(0, 0, 1)},
		}, now)

		counts := gridCounts(grid)
		require.Equal(t, 3, counts["2026-06-10"])
		require.Equal(t, 1, counts["2026-06-11"])
		require.Equal(t, 4, gridTotal(grid))
	})

	t.Run("Range", func(t *testing.T) {
		t.Parallel()

		at := func(year int, month time.Month, day int) *Atom {
			return &Atom{PublishedAt: time.Date(year, month, day, 12, 0, 0, 0, time.UTC)}
		}

		grid := buildContributionGrid([]*Atom{
			at(2024, 12, 1),  // years ago
			at(2025, 12, 20), // day before the grid starts
			at(2025, 12, 21), // first day
			at(2026, 12, 23), // today
			at(2026, 12, 24), // tomorrow
		}, now)

		counts := gridCounts(grid)
		require.Equal(t, 1, counts[start])
		require.Equal(t, 1, counts[today])
		require.Equal(t, 2, gridTotal(grid))
	})

	t.Run("Levels", func(t *testing.T) {
		t.Parallel()

		// Levels scale from 1 to 4 against the busiest day: 8 atoms here.
		var atoms []*Atom
		for day, count := range map[int]int{1: 1, 2: 2, 3: 4, 4: 6, 5: 8} {
			for range count {
				atoms = append(atoms, &Atom{PublishedAt: time.Date(2026, 6, day, 12, 0, 0, 0, time.UTC)})
			}
		}

		levels := make(map[string]int)
		for _, day := range gridDays(buildContributionGrid(atoms, now)) {
			levels[day.Date] = day.Level
		}

		require.Equal(t, 0, levels["2026-06-06"])
		require.Equal(t, 1, levels["2026-06-01"])
		require.Equal(t, 1, levels["2026-06-02"])
		require.Equal(t, 2, levels["2026-06-03"])
		require.Equal(t, 3, levels["2026-06-04"])
		require.Equal(t, 4, levels["2026-06-05"])
	})

	t.Run("DateInAtomsOwnTimeZone", func(t *testing.T) {
		t.Parallel()

		// 21:00 CST, which is already the next day in UTC. The atom counts on
		// the date it shows.
		var (
			cst     = time.FixedZone("", -6*60*60)
			evening = time.Date(2026, 6, 10, 21, 0, 0, 0, cst)
			counts  = gridCounts(buildContributionGrid([]*Atom{{PublishedAt: evening}}, now))
		)

		require.Equal(t, 1, counts["2026-06-10"])
		require.Equal(t, 0, counts["2026-06-11"])
	})

	t.Run("TodayInLatestAtomsTimeZone", func(t *testing.T) {
		t.Parallel()

		// It's 15:00 on Dec 23 in UTC, but already 05:00 on Dec 24 in UTC+14,
		// where the latest atom was published, so the grid goes to Dec 24. An
		// older atom from somewhere else makes no difference.
		var (
			kiribati = time.FixedZone("", 14*60*60)
			latest   = time.Date(2026, 12, 24, 4, 0, 0, 0, kiribati)
			older    = time.Date(2026, 12, 1, 12, 0, 0, 0, time.FixedZone("", -10*60*60))
			grid     = buildContributionGrid([]*Atom{{PublishedAt: older}, {PublishedAt: latest}}, now)
			days     = gridDays(grid)
		)

		require.Equal(t, "2026-12-24", days[len(days)-1].Date)
		require.Equal(t, 1, gridCounts(grid)["2026-12-24"])
	})
}

func TestBuildContributionGridMonthLabels(t *testing.T) {
	t.Parallel()

	t.Run("Year", func(t *testing.T) {
		t.Parallel()

		// The same Wednesday as above.
		now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
		grid := buildContributionGrid(nil, now)

		// The grid starts on Dec 21, too late in the month to label it, so
		// labels start at January.
		names := make([]string, 0, len(grid.MonthLabels))
		for _, month := range grid.MonthLabels {
			names = append(names, month.Name)
		}
		require.Equal(t, []string{
			"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
		}, names)

		// Jan 1 is a Thursday, in the grid's second week, which starts in
		// December. So January is labeled from its third.
		require.Equal(t, 2, grid.MonthLabels[0].Offset)

		// Each label is over the first week that starts in its month.
		for _, month := range grid.MonthLabels {
			sunday, err := time.Parse("2006-01-02", grid.Weeks[month.Offset].Days[0].Date)
			require.NoError(t, err)
			require.Equal(t, month.Name, sunday.Format("Jan"))
			require.LessOrEqual(t, sunday.Day(), 7)
		}

		// Each segment is as wide as the gap to the next label, less a small
		// space, with the last running to the end of the grid.
		for i, month := range grid.MonthLabels {
			require.InDelta(t, float64(month.Offset)/53*100, month.OffsetPct, 1e-9)

			next := 100.0
			if i+1 < len(grid.MonthLabels) {
				next = grid.MonthLabels[i+1].OffsetPct
			}
			require.InDelta(t, next-month.OffsetPct-0.5, month.WidthPct, 1e-9)
		}
	})

	t.Run("MonthStartsMidweek", func(t *testing.T) {
		t.Parallel()

		lastLabel := func(now time.Time) ContributionMonth {
			labels := buildContributionGrid(nil, now).MonthLabels
			return labels[len(labels)-1]
		}

		// Jan 1 is a Friday, so the last week is mostly December's.
		require.Equal(t, "Dec", lastLabel(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)).Name)

		// January's label comes with its first Sunday.
		label := lastLabel(time.Date(2027, 1, 3, 12, 0, 0, 0, time.UTC))
		require.Equal(t, "Jan", label.Name)
		require.Equal(t, 52, label.Offset)
	})

	t.Run("GridStartsEarlyInMonth", func(t *testing.T) {
		t.Parallel()

		// Starting on Mar 2, early enough in the month to get a label, so
		// March is labeled at both ends of the grid.
		var (
			grid   = buildContributionGrid(nil, time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC))
			labels = grid.MonthLabels
		)

		require.Equal(t, "2025-03-02", gridDays(grid)[0].Date)
		require.Len(t, labels, 13)
		require.Equal(t, ContributionMonth{Name: "Mar", Offset: 0, OffsetPct: 0, WidthPct: labels[0].WidthPct}, labels[0])
		require.Equal(t, "Mar", labels[12].Name)
		require.Equal(t, 52, labels[12].Offset)
	})
}

// gridCounts is the number of atoms on each day in a grid, by date.
func gridCounts(grid *ContributionGrid) map[string]int {
	counts := make(map[string]int)
	for _, day := range gridDays(grid) {
		counts[day.Date] = day.Count
	}
	return counts
}

// gridDays is every day in a grid in order, leaving out the empty days after
// today at the end.
func gridDays(grid *ContributionGrid) []ContributionDay {
	var days []ContributionDay
	for _, week := range grid.Weeks {
		for _, day := range week.Days {
			if day.Date != "" {
				days = append(days, day)
			}
		}
	}
	return days
}

// gridTotal is the number of atoms in a grid.
func gridTotal(grid *ContributionGrid) int {
	total := 0
	for _, day := range gridDays(grid) {
		total += day.Count
	}
	return total
}
