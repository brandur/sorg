package main

import (
	"time"
)

// ContributionGrid holds a year of atoms by day, shown as a GitHub-style
// contribution grid on the atom index and archive.
type ContributionGrid struct {
	Weeks       []ContributionWeek
	MonthLabels []ContributionMonth
}

// ContributionWeek is a column in the contribution grid.
type ContributionWeek struct {
	Days [7]ContributionDay
}

// ContributionDay is a single day in the contribution grid.
type ContributionDay struct {
	Date  string
	Count int
	Level int // 0-4, for CSS intensity classes
}

// ContributionMonth labels a month, from the first week that starts in it.
type ContributionMonth struct {
	Name      string
	Offset    int // index of the first week that starts in the month
	OffsetPct float64
	WidthPct  float64 // width to next month (for border segments)
}

// buildContributionGrid builds a GitHub-style contribution grid from atoms
// covering the 52 weeks before now, plus the current week up to today.
//
// Each atom counts on the date in its own published_at offset, which is the
// date shown on the atom itself. So an atom published at 19:57 CST on Dec 20
// is on Dec 20, even though it's already Dec 21 in UTC. This doesn't depend on
// the time zone of the machine running the build (UTC in CI).
func buildContributionGrid(atoms []*Atom, now time.Time) *ContributionGrid {
	// The grid ends on today's date in the time zone of the latest atom, which
	// is a good guess as to where I am right now.
	var latest *Atom
	for _, a := range atoms {
		if latest == nil || a.PublishedAt.After(latest.PublishedAt) {
			latest = a
		}
	}
	now = now.UTC()
	if latest != nil {
		now = now.In(latest.PublishedAt.Location())
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	// Start from the Sunday 52 weeks ago.
	start := today.AddDate(0, 0, -int(today.Weekday())-52*7)

	// Count atoms per day.
	counts := make(map[string]int)
	for _, a := range atoms {
		counts[a.PublishedAt.Format("2006-01-02")]++
	}

	// Find max count for scaling levels.
	maxCount := 0
	for _, count := range counts {
		maxCount = max(maxCount, count)
	}

	// Build weeks.
	var (
		numDays  = int(today.Sub(start).Hours()/24) + 1
		numWeeks = (numDays + 6) / 7
		weeks    = make([]ContributionWeek, numWeeks)
	)

	for i := range numDays {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		count := counts[date]

		level := 0
		if count > 0 && maxCount > 0 {
			// Scale to 1-4.
			level = min((count*3)/maxCount+1, 4)
		}

		weeks[i/7].Days[i%7] = ContributionDay{
			Date:  date,
			Count: count,
			Level: level,
		}
	}

	// Build month labels. Each is over the first week that starts in its month,
	// rather than the one with its 1st, which can be mostly the month before's.
	var months []ContributionMonth
	for i := range numWeeks {
		sunday := start.AddDate(0, 0, i*7)
		if sunday.Day() <= 7 {
			months = append(months, ContributionMonth{
				Name:   sunday.Format("Jan"),
				Offset: i,
			})
		}
	}

	for i := range months {
		month := &months[i]
		month.OffsetPct = float64(month.Offset) / float64(numWeeks) * 100

		nextPct := 100.0
		if i+1 < len(months) {
			nextPct = float64(months[i+1].Offset) / float64(numWeeks) * 100
		}

		// Leave a small gap (0.5%) before the next segment.
		month.WidthPct = max(nextPct-month.OffsetPct-0.5, 0)
	}

	return &ContributionGrid{
		MonthLabels: months,
		Weeks:       weeks,
	}
}
