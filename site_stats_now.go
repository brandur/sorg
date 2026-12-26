package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/brandur/sorg/internal/stats"
)

const (
	// statsNowLogDelay is how long ago `stats-now` stops, because logs from
	// more recently may not have arrived. In December 2026 they were taking up
	// to about 6 minutes.
	statsNowLogDelay = 10 * time.Minute

	// statsNowRows is how many pages and referrers `stats-now` lists.
	statsNowRows = 10

	// statsNowBarWidth is the length of the longest bar in `stats-now`.
	statsNowBarWidth = 40
)

// statsPeriod is a few hours that `stats-now` counts visitors in.
type statsPeriod struct {
	Label      string
	Start, End time.Time
}

// statsNowPeriods returns the last hours as of now, then the same hours
// yesterday and a week ago to compare them to.
func statsNowPeriods(now time.Time, hours int) ([]statsPeriod, error) {
	if hours < 1 || hours > 24 {
		return nil, fmt.Errorf("hours must be from 1 to 24, but was %d", hours)
	}

	var (
		end     = now.UTC().Add(-statsNowLogDelay).Truncate(time.Minute)
		start   = end.Add(-time.Duration(hours) * time.Hour)
		daysAgo = func(label string, days int) statsPeriod {
			return statsPeriod{Label: label, Start: start.AddDate(0, 0, -days), End: end.AddDate(0, 0, -days)}
		}
	)
	return []statsPeriod{
		daysAgo("Now", 0),
		daysAgo("Yesterday", 1),
		daysAgo("A week ago", 7),
	}, nil
}

// statsPeriodLogHours returns the hours of the logs that cover periods, as
// they're written in logs' names, like "2026-12-24-05". It includes the hour
// after each period because a few lines can land in the next hour's log.
func statsPeriodLogHours(periods []statsPeriod) []string {
	seen := make(map[string]struct{})
	for _, period := range periods {
		for hour := period.Start.Truncate(time.Hour); !hour.After(period.End.Add(time.Hour)); hour = hour.Add(time.Hour) {
			seen[hour.Format("2006-01-02-15")] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// summarizeStatsPeriod summarizes a period from the logs in logsDir. It's nil
// if there aren't any logs for it.
func summarizeStatsPeriod(logsDir string, period statsPeriod) (*stats.Day, error) {
	var (
		numLogs    int
		summarizer = stats.NewPeriodSummarizer(period.Start, period.End)
	)
	for _, hour := range statsPeriodLogHours([]statsPeriod{period}) {
		logs, err := filepath.Glob(filepath.Join(logsDir, "*."+hour+".*.gz"))
		if err != nil {
			return nil, fmt.Errorf("error finding logs: %w", err)
		}
		for _, logPath := range logs {
			if err := addStatsLog(summarizer, logPath); err != nil {
				return nil, err
			}
		}
		numLogs += len(logs)
	}
	if numLogs == 0 {
		return nil, nil //nolint:nilnil
	}
	return summarizer.Day(), nil
}

// printStatsNow prints traffic in the first of periods, compared to the rest,
// with times in loc.
func printStatsNow(w io.Writer, logsDir string, periods []statsPeriod, loc *time.Location) error {
	days := make([]*stats.Day, len(periods))
	for i, period := range periods {
		var err error
		if days[i], err = summarizeStatsPeriod(logsDir, period); err != nil {
			return err
		}
	}

	var (
		now    = days[0]
		period = periods[0]
		sb     strings.Builder
	)
	if now == nil {
		return errors.New("no logs have arrived for the last few hours")
	}

	fmt.Fprintf(&sb, "%s to %s\n\n",
		period.Start.In(loc).Format("Mon Jan 2 15:04"), period.End.In(loc).Format("Mon Jan 2 15:04 MST"))

	fmt.Fprintf(&sb, "%-12s%8s%8s\n", "", "Humans", "Views")
	for i, day := range days {
		if day == nil {
			fmt.Fprintf(&sb, "%-12s%8s%8s\n", periods[i].Label, "-", "-")
			continue
		}
		humans := day.Kinds[stats.KindHuman]
		fmt.Fprintf(&sb, "%-12s%8s%8s\n", periods[i].Label, statsNumber(humans.Visitors), statsNumber(humans.PageViews))
	}

	var (
		numHours = int(period.End.Sub(period.Start) / time.Hour)
		hourly   = now.Kinds[stats.KindHuman].HourlyPageViews[:numHours]
		maxViews = max(1, slices.Max(hourly))
	)
	sb.WriteString("\nViews in the hour from\n")
	for i, views := range hourly {
		width := views * statsNowBarWidth / maxViews
		if views > 0 {
			width = max(1, width)
		}
		fmt.Fprintf(&sb, "%s%6s %s\n", period.Start.Add(time.Duration(i)*time.Hour).In(loc).Format("15:04"),
			statsNumber(views), strings.Repeat("█", width))
	}

	pages := slices.SortedFunc(maps.Keys(now.Pages), func(a, b string) int {
		return cmp.Or(cmp.Compare(now.Pages[b].Views, now.Pages[a].Views), strings.Compare(a, b))
	})
	pages = slices.DeleteFunc(pages, func(page string) bool { return !statsPathRE.MatchString(page) })
	sb.WriteString("\nViews  Top pages\n")
	for _, page := range pages[:min(len(pages), statsNowRows)] {
		fmt.Fprintf(&sb, "%5s  %s\n", statsNumber(now.Pages[page].Views), page)
	}

	if referrers := statsReferrers([]*stats.Day{now}); len(referrers) > 0 {
		sb.WriteString("\nHumans  Top referrers\n")
		for _, referrer := range referrers[:min(len(referrers), statsNowRows)] {
			fmt.Fprintf(&sb, "%6s  %s\n", statsNumber(referrer.Visitors), referrer.Name)
		}
	}

	if _, err := io.WriteString(w, sb.String()); err != nil {
		return fmt.Errorf("error printing stats: %w", err)
	}
	return nil
}
