package main

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/stats"
)

func TestStatsMissingDays(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2026-12-21.json"), []byte("{}"), 0o600))

	// Dec 23 ended 3 hours ago, so its logs may still be arriving.
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	require.Equal(t, []string{"2026-12-20", "2026-12-22"}, statsMissingDays(dir, now, 4))

	now = now.Add(time.Hour)
	require.Equal(t, []string{"2026-12-20", "2026-12-22", "2026-12-23"}, statsMissingDays(dir, now, 4))
}

func TestStatsLogFilePatterns(t *testing.T) {
	t.Parallel()

	require.Equal(t,
		[]string{"*.2026-12-31-*.gz", "*.2027-01-01-00.*.gz"},
		statsLogFilePatterns([]string{"2026-12-31"}))
}

func TestStatsSummarize(t *testing.T) {
	t.Parallel()

	var (
		dir     = t.TempDir()
		logsDir = t.TempDir()
	)

	writeLog := func(name, contents string) {
		t.Helper()
		f, err := os.Create(filepath.Join(logsDir, name))
		require.NoError(t, err)
		w := gzip.NewWriter(f)
		_, err = w.Write([]byte(contents))
		require.NoError(t, err)
		require.NoError(t, w.Close())
		require.NoError(t, f.Close())
	}

	line := func(date, reqPath string) string {
		return date + "\t12:00:00\tSEA\t100\t192.0.2.1\tGET\tx\t" + reqPath +
			"\t200\t-\tcurl/8.0\t-\t-\tHit\tid\tbrandur.org\thttps\t100\t0.001\t-\tTLSv1.3\tx\tHit\tHTTP/1.1\n"
	}

	// A day's last requests can land in the next day's first log, which
	// also has the next day's requests.
	writeLog("E2D97SPIHRBCUA.2026-12-23-05.abc.gz", line("2026-12-23", "/"))
	writeLog("E2D97SPIHRBCUA.2026-12-24-00.def.gz", line("2026-12-23", "/about")+line("2026-12-24", "/now"))
	writeLog("E2D97SPIHRBCUA.2026-12-24-01.ghi.gz", line("2026-12-24", "/now"))

	require.NoError(t, statsSummarize(getLog(), dir, logsDir, []string{"2026-12-22", "2026-12-23"}))

	// Dec 22 has no logs, so it's skipped rather than written empty.
	_, err := os.Stat(filepath.Join(dir, "2026-12-22.json"))
	require.ErrorIs(t, err, os.ErrNotExist)

	day, err := stats.ReadDay(filepath.Join(dir, "2026-12-23.json"))
	require.NoError(t, err)
	require.Equal(t, 2, day.Kinds[stats.KindBot].Requests)
}

func TestBuildStatsPage(t *testing.T) {
	t.Parallel()

	newDay := func(date string, humans int) *stats.Day {
		return &stats.Day{
			Date: date,
			Bots: map[string]int{"Googlebot": 30, "curl": 10},
			Feeds: map[string]*stats.FeedTotals{
				"/articles.atom": {Fetches: 100, Readers: 2, Subscribers: map[string]int{"Feedly": 10}},
				"/atoms.atom":    {Fetches: 5},
			},
			Kinds: map[string]*stats.KindTotals{
				stats.KindBot:   {PageViews: 7, Requests: 40, Visitors: 4},
				stats.KindHuman: {PageViews: humans * 2, Requests: humans * 5, Visitors: humans},
			},
			Pages: map[string]*stats.PageTotals{
				"/idempotency-keys": {Views: 3, Visitors: 2},
				"/":                 {Views: 2, Visitors: 1},
				"/<script>":         {Views: 9, Visitors: 9},
				"/atoms/gmnlkrk":    {Views: 1, Visitors: 1},
				"/now":              {Views: 1, Visitors: 1},
				"/now/2024-07-08":   {Views: 1, Visitors: 1},
				"/sequences/112":    {Views: 1, Visitors: 1},
			},
		}
	}
	titles := map[string]statsTitle{"/idempotency-keys": {
		Kind:      "article",
		Published: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
		Title:     "Idempotency Keys",
	}}

	page := buildStatsPage([]*stats.Day{newDay("2026-12-22", 10), newDay("2026-12-23", 21)}, titles)

	require.Equal(t, 2, page.NumDays)
	require.Equal(t, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), page.LastDate)
	require.Equal(t, statsSummaryRow{Avg7: 16, Avg30: 16, Avg365: 16, Label: "Humans", LastDay: 21, PageViews: 31, Requests: 78}, page.Summary[0])

	// Feeds nobody's subscribed to are left out.
	require.Equal(t, []statsFeedRow{{Aggregators: 10, Path: "/articles.atom", Readers: 2, Total: 12}}, page.Feeds)

	// Paths that don't look like a page are never shown.
	require.Equal(t, []statsPageRow{{Path: "/", Views: 4, Visitors: 2}, {Path: "/now", Views: 2, Visitors: 2}}, page.Pages)
	require.Equal(t, []statsPageRow{
		{Kind: "article", Path: "/idempotency-keys", Title: "Idempotency Keys", Views: 6, Visitors: 4},
	}, page.Writing[0].Rows)

	// The top pieces of writing get a chart, marked with when they were
	// published.
	require.Len(t, page.Writing[0].Charts, 1)
	require.Equal(t, "/idempotency-keys", page.Writing[0].Charts[0].Path)
	require.Equal(t, "2,2", page.Writing[0].Charts[0].Values)
	require.Equal(t, &statsTick{Flip: true, Label: "Published Dec 23", Pos: "100.00"}, page.Writing[0].Charts[0].Marker)

	require.Equal(t, []statsBotRow{
		{Kind: "search", Name: "Googlebot", Percent: "75%", Requests: 60},
		{Kind: "script", Name: "curl", Percent: "25%", Requests: 20},
	}, page.Bots)

	require.Len(t, page.Charts, 4)

	// Page views are summed across every kind of visitor.
	require.Equal(t, "by all visitors, a day", page.Charts[0].Unit)
	require.Equal(t, "27,49", page.Charts[0].Values)

	require.Equal(t, "unique visitors a day", page.Charts[2].Unit)
	require.Equal(t, "2026-12-22", page.Charts[1].Start)
	require.Equal(t, "10,21", page.Charts[1].Values)
	require.Equal(t, []string{"0", "15", "30"}, []string{
		page.Charts[1].YTicks[0].Label, page.Charts[1].YTicks[1].Label, page.Charts[1].YTicks[2].Label,
	})
}

func TestBuildStatsPageEmpty(t *testing.T) {
	t.Parallel()

	require.Equal(t, &statsPage{}, buildStatsPage(nil, nil))
}

func TestBuildStatsChartFillsMissingDays(t *testing.T) {
	t.Parallel()

	days := []*stats.Day{
		{Date: "2026-12-21", Kinds: map[string]*stats.KindTotals{stats.KindHuman: {Visitors: 3}}},
		{Date: "2026-12-23", Kinds: map[string]*stats.KindTotals{stats.KindHuman: {Visitors: 5}}},
	}
	chart := buildStatsChart("Humans", "", "viz-human", days, func(d *stats.Day) int { return statsKind(d, stats.KindHuman).Visitors })
	require.Equal(t, "3,0,5", chart.Values)
	require.Equal(t, "M0.0 50.0 L50.0 100.0 L100.0 16.7", chart.Line)
}

func TestStatsMarker(t *testing.T) {
	t.Parallel()

	days := []*stats.Day{{Date: "2026-12-21"}, {Date: "2026-12-23"}}
	require.Equal(t, &statsTick{Label: "Published Dec 22", Pos: "50.00"},
		statsMarker(days, time.Date(2026, 12, 22, 23, 0, 0, 0, time.UTC)))
	require.Nil(t, statsMarker(days, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)))
	require.Nil(t, statsMarker(days, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)))
	require.Nil(t, statsMarker(days, time.Time{}))
}

func TestStatsNiceMax(t *testing.T) {
	t.Parallel()

	for n, expected := range map[int]int{0: 1, 1: 2, 7: 8, 10: 10, 11: 12, 13: 20, 21: 30, 1160: 1200, 9825: 10000, 10001: 12000} {
		require.Equal(t, expected, statsNiceMax(n), "n = %d", n)
	}
}

func TestStatsNumber(t *testing.T) {
	t.Parallel()

	for n, expected := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		require.Equal(t, expected, statsNumber(n))
	}
}

func TestStatsLocations(t *testing.T) {
	t.Parallel()

	locations := statsLocations([]*stats.Day{
		{Locations: map[string]*stats.LocationTotals{"FRA": {Humans: 1}, "SEA": {Humans: 3}, "SIN": {Requests: 9}}},
		{Locations: map[string]*stats.LocationTotals{"SEA": {Humans: 1}, "ZZZ": {Humans: 1}}},
	})
	require.Len(t, locations, 3)
	require.Equal(t, "Seattle", locations[0].City)
	require.Equal(t, 4, locations[0].Visitors)
	require.Equal(t, "67%", locations[0].Percent)
	require.Equal(t, "24.0", locations[0].R)
	require.Equal(t, "12.0", locations[1].R)

	// Somewhere unknown is listed by its code, but isn't on the map.
	require.Equal(t, statsLocation{City: "ZZZ", Code: "ZZZ", Percent: "17%", Visitors: 1}, locations[2])
}

func TestStatsDeliveries(t *testing.T) {
	t.Parallel()

	// Summaries from before this was kept.
	require.Nil(t, statsDeliveries([]*stats.Day{{Date: "2026-12-21"}}, []*stats.Day{{Date: "2026-12-21"}}))

	histogram := make([]int, len(stats.TTFBBounds)+1)
	histogram[0], histogram[3], histogram[4], histogram[len(histogram)-1] = 5, 1, 2, 2
	days := []*stats.Day{{Date: "2026-12-21"}, {
		Date: "2026-12-22",
		Cache: map[string]*stats.CacheTotals{
			"Error":      {Requests: 1},
			"Hit":        {Bytes: 5_000_000, Requests: 6, TTFB: histogram},
			"Miss":       {Requests: 2},
			"RefreshHit": {Requests: 1},
		},
		TTFB:  stats.TTFBPercentiles{P95: 250},
		Types: map[string]*stats.TypeTotals{"jpg": {Bytes: 3_000_000}, "png": {Bytes: 1_000_000}, "txt": {Bytes: 1000}},
	}}
	delivery := statsDeliveries(days, days)
	require.Len(t, delivery, 3)

	require.Equal(t, statsBar{Label: "Hit", Percent: "60%", Value: "6", Width: "100.0"}, delivery[0].Bars[0])
	require.Equal(t, "78", delivery[0].Chart.Values)
	require.Equal(t, "2026-12-22", delivery[0].Chart.Start)
	require.Equal(t, "80%", delivery[0].Chart.YTicks[2].Label)

	require.Equal(t, statsBar{Label: "0–10 ms", Percent: "60%", Value: "6", Width: "100.0"}, delivery[1].Bars[0])
	require.Equal(t, statsBar{Label: "10–50 ms", Percent: "20%", Value: "2", Width: "33.3"}, delivery[1].Bars[1])
	require.Equal(t, statsBar{Label: "Over 500 ms", Percent: "20%", Value: "2", Width: "33.3"}, delivery[1].Bars[5])
	require.Equal(t, "250", delivery[1].Chart.Values)

	require.Equal(t, statsBar{Label: "Images", Percent: "100%", Value: "4 MB", Width: "100.0"}, delivery[2].Bars[0])
	require.Equal(t, "5", delivery[2].Chart.Values)
}

func TestStatsSpikes(t *testing.T) {
	t.Parallel()

	days := make([]*stats.Day, 20)
	for i := range days {
		humans := 10
		switch i {
		case 4:
			humans = 50
		case 5:
			humans = 80
		case 15:
			humans = 40
		}
		days[i] = &stats.Day{
			Date:  time.Date(2026, 12, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
			Kinds: map[string]*stats.KindTotals{stats.KindHuman: {Visitors: humans}},
			Pages: map[string]*stats.PageTotals{"/a": {
				Referrers: map[string]int{"news.ycombinator.com": i, "hckrnews.com": i, stats.ReferrerNone: 10},
				Views:     50,
				Visitors:  40,
			}},
		}
	}
	days[15].Pages["/a"].Referrers = map[string]int{"example.com": 1, stats.ReferrerNone: 49}

	spikes := statsSpikes(days, 100, map[string]statsTitle{"/a": {Kind: "article", Title: "A"}})
	require.Len(t, spikes, 2)

	// Dec 5 is part of the same spike as Dec 6.
	require.Equal(t, 6, spikes[0].Date.Day())
	require.Equal(t, 1, spikes[0].Number)
	require.Equal(t, "A", spikes[0].Page.Title)
	require.Equal(t, "Hacker News", spikes[0].Source)
	require.Equal(t, "20.00", spikes[0].Y)

	// One reader isn't what made a day busy.
	require.Equal(t, 16, spikes[1].Date.Day())
	require.Empty(t, spikes[1].Source)
}

func TestStatsReferrers(t *testing.T) {
	t.Parallel()

	require.Equal(t, []statsReferrerRow{
		{Name: "Reddit", Views: 5, Visitors: 4},
		{Name: "example.com", Views: 1, Visitors: 1},
	}, statsReferrers([]*stats.Day{{Referrers: map[string]*stats.PageViewTotals{
		"example.com":      {Views: 1, Visitors: 1},
		"old.reddit.com":   {Views: 2, Visitors: 2},
		"reddit.com":       {Views: 3, Visitors: 2},
		stats.ReferrerNone: {Views: 9, Visitors: 9},
		stats.ReferrerSelf: {Views: 9, Visitors: 9},
	}}}))
}

func TestStatsAssistantPages(t *testing.T) {
	t.Parallel()

	require.Equal(t, []statsPageRow{
		{Kind: "article", Path: "/a", Title: "A", Views: 5},
		{Path: "/b", Views: 1},
	}, statsAssistantPages([]*stats.Day{{BotPages: map[string]*stats.BotPageTotals{
		"/a": {Bots: map[string]int{"ChatGPT-User": 3, "Claude-User": 2, "GPTBot": 9}},
		"/b": {Bots: map[string]int{"ChatGPT-User": 1}},
		"/c": {Bots: map[string]int{"Googlebot": 9}},
	}}}, map[string]statsTitle{"/a": {Kind: "article", Title: "A"}}))
}

func TestStatsTitleHTML(t *testing.T) {
	t.Parallel()

	require.Equal(t, "Go&#39;s <code>t.Parallel()</code> &lt;b&gt;", string(statsTitleHTML("Go's `t.Parallel()` <b>")))
}

func TestStatsBotRatio(t *testing.T) {
	t.Parallel()

	newDay := func(bots, unverified, humans int) *stats.Day {
		return &stats.Day{Kinds: map[string]*stats.KindTotals{
			stats.KindBot:        {Visitors: bots},
			stats.KindFeed:       {Visitors: 1000},
			stats.KindHuman:      {Visitors: humans},
			stats.KindUnverified: {Visitors: unverified},
		}}
	}

	// It's of all the days together, not an average of each day's ratio.
	require.Equal(t, 5, statsBotRatio([]*stats.Day{newDay(60, 40, 10), newDay(20, 30, 20)}))
	require.Equal(t, 0, statsBotRatio([]*stats.Day{newDay(10, 0, 10)}))
	require.Equal(t, 0, statsBotRatio([]*stats.Day{newDay(10, 0, 0)}))
	require.Equal(t, 0, statsBotRatio(nil))
}
