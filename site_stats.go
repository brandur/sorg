package main

import (
	"cmp"
	"compress/gzip"
	"context"
	"fmt"
	"html/template"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/newsletter"
	"github.com/brandur/sorg/internal/stats"
)

// statsLogDelay is how long after a day ends its logs are assumed to have
// all arrived. CloudFront usually delivers logs within an hour. The slowest in
// 2026 took two and a half, and a summary is never redone once it's written.
const statsLogDelay = 4 * time.Hour

// statsDescription describes /stats in search, where it's indexed by this alone
// because the rest of the page is mostly numbers that change every day, which
// would have to be indexed again each time.
const statsDescription = "Who visits this site: humans, feed readers, bots, and AI crawlers. " +
	"Analytics with page views, unique visitors, most read writing, referrers, feed subscribers, " +
	"and a map of where readers connect from. Counted from CloudFront logs, with no tracking scripts."

// statsMissingDays returns the days in the last numDays, oldest first, whose
// logs should all have arrived by now but that have no summary in dir yet.
func statsMissingDays(dir string, now time.Time, numDays int) []string {
	today := now.UTC().Truncate(24 * time.Hour)

	var dates []string
	for i := numDays; i >= 1; i-- {
		day := today.AddDate(0, 0, -i)
		if now.Before(day.Add(24*time.Hour + statsLogDelay)) {
			continue
		}
		date := day.Format(time.DateOnly)
		if _, err := os.Stat(path.Join(dir, date+".json")); err == nil {
			continue
		}
		dates = append(dates, date)
	}
	return dates
}

// statsLogFilePatterns returns patterns matching the names of the logs that
// statsSummarize reads for dates.
func statsLogFilePatterns(dates []string) []string {
	var patterns []string
	for _, date := range dates {
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			continue
		}
		patterns = append(patterns, "*."+date+"-*.gz", "*."+day.AddDate(0, 0, 1).Format(time.DateOnly)+"-00.*.gz")
	}
	return patterns
}

// statsSummarize summarizes each of dates from the CloudFront logs in
// logsDir into dir. A day's lines are in the logs named for its hours, but a few can
// land in the first log of the next day, so that's read too.
func statsSummarize(log *builder.Logger, dir, logsDir string, dates []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("error creating stats directory: %w", err)
	}

	for _, date := range dates {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return fmt.Errorf("error parsing date %q: %w", date, err)
		}

		patterns := statsLogFilePatterns([]string{date})
		logs, err := filepath.Glob(filepath.Join(logsDir, patterns[0]))
		if err != nil {
			return fmt.Errorf("error finding logs: %w", err)
		}
		nextLogs, err := filepath.Glob(filepath.Join(logsDir, patterns[1]))
		if err != nil {
			return fmt.Errorf("error finding logs: %w", err)
		}
		if len(logs) == 0 {
			log.Infof("Stats: no logs for %s in %s; skipping", date, logsDir)
			continue
		}

		summarizer := stats.NewSummarizer(date)
		for _, logPath := range append(logs, nextLogs...) {
			if err := addStatsLog(summarizer, logPath); err != nil {
				return err
			}
		}

		target := path.Join(dir, date+".json")
		if err := stats.WriteDay(target, summarizer.Day()); err != nil {
			return err
		}
		log.Infof("Stats: summarized %d log(s) for %s to %s", len(logs)+len(nextLogs), date, target)
	}
	return nil
}

func addStatsLog(summarizer *stats.Summarizer, logPath string) error {
	f, err := os.Open(logPath)
	if err != nil {
		return fmt.Errorf("error opening log: %w", err)
	}
	defer f.Close()

	r, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("error decompressing log %q: %w", logPath, err)
	}
	defer r.Close()

	if err := summarizer.AddLog(r); err != nil {
		return fmt.Errorf("error reading log %q: %w", logPath, err)
	}
	return nil
}

// readStatsDays reads every daily summary, oldest first.
func readStatsDays(paths []string) ([]*stats.Day, error) {
	days := make([]*stats.Day, 0, len(paths))
	for _, statsPath := range paths {
		day, err := stats.ReadDay(statsPath)
		if err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	slices.SortFunc(days, func(a, b *stats.Day) int { return strings.Compare(a.Date, b.Date) })
	return days, nil
}

//
// Rendering
//

const (
	statsChartDays         = 365
	statsNumAssistantPages = 15

	statsNumBots      = 15
	statsNumLocations = 15
	statsNumPages     = 10
	statsNumReferrers = 15
	statsNumWriting   = 15

	// statsNumSpikes is how many of the busiest days are explained.
	statsNumSpikes = 6

	// statsNumWritingCharts is how many of the top pieces of writing in each
	// table get a chart of their visitors.
	statsNumWritingCharts = 6

	// statsRecentChartDays is how far back charts of the last 30 days' most
	// read writing go.
	statsRecentChartDays = 90
)

// statsPage is everything shown on /stats.
type statsPage struct {
	// BotRatio is about how many bots visit for each human, over the last 30
	// days. It's zero if there isn't more than one.
	BotRatio int

	Assistants []statsPageRow // pages by how many times AI assistants fetched them
	Bots       []statsBotRow
	Charts     []*statsChart
	Delivery   []statsDelivery
	FirstDate  time.Time
	Feeds      []statsFeedRow
	FeedsTotal statsFeedRow
	LastDate   time.Time
	Locations  []statsLocation
	NumDays    int
	Pages      []statsPageRow // pages that aren't writing
	Referrers  []statsReferrerRow
	Summary    []statsSummaryRow
	Writing    []statsWritingTable
}

type statsSection struct {
	ID          string
	Description string // shown when pointing at its link
	Title       string
}

// Sections are the parts of the page to link to from its top.
func (p *statsPage) Sections() []statsSection {
	var sections []statsSection
	for _, section := range []struct {
		statsSection

		shown bool
	}{
		{statsSection{"visitors", "Humans, feed readers, and bots a day", "Visitors"}, true},
		{statsSection{"writing-30", "Most read articles and fragments", "Writing"}, true},
		{statsSection{"referrers", "Sites that readers come from", "Referrers"}, len(p.Referrers) > 0},
		{statsSection{"assistants", "What AI assistants read", "AI"}, len(p.Assistants) > 0},
		{statsSection{"feeds", "Subscribers to each Atom feed", "Feeds"}, true},
		{statsSection{"pages", "Top pages besides writing", "Pages"}, true},
		{statsSection{"bots", "Most active crawlers and scripts", "Bots"}, true},
		{statsSection{"locations", "Where in the world humans connect", "Map"}, len(p.Locations) > 0},
		{statsSection{"delivery", "Caching, speed, and data sent", "Delivery"}, len(p.Delivery) > 0},
		{statsSection{"method", "How visitors are counted", "Method"}, true},
	} {
		if section.shown {
			sections = append(sections, section.statsSection)
		}
	}
	return sections
}

type statsWritingTable struct {
	Charts      []*statsChart // the top few pieces' visitors over time
	ChartsRange string        // how far back Charts go, like "90 days"
	ID          string
	Rows        []statsPageRow
	Title       string
}

type statsSummaryRow struct {
	Avg7      int
	Avg30     int
	Avg365    int
	Label     string
	LastDay   int
	Requests  int // average requests a day over the last 30 days
	PageViews int // average page views a day over the last 30 days
}

type statsFeedRow struct {
	Aggregators int
	Path        string
	Readers     int
	Total       int
}

type statsPageRow struct {
	Kind     string
	Path     string
	Title    string
	Views    int
	Visitors int
}

// TitleHTML is a title with anything in backticks as code.
func (r statsPageRow) TitleHTML() template.HTML { return statsTitleHTML(r.Title) }

type statsReferrerRow struct {
	Name     string
	Views    int
	Visitors int
}

// statsSpike is an unusually busy day, and what was read the most on it.
type statsSpike struct {
	Date     time.Time
	Number   int
	Page     statsPageRow
	Source   string // where most of the page's readers came from, if anywhere
	Visitors int
	X, Y     string // percentages across and down the chart
}

// TopLocations are the locations listed in a table. All of them are on the
// map.
func (p *statsPage) TopLocations() []statsLocation {
	return p.Locations[:min(len(p.Locations), statsNumLocations)]
}

// statsLocation is a CloudFront edge location, which is a dot on the map if
// it's known where it is.
type statsLocation struct {
	City     string
	Code     string
	OnMap    bool
	Percent  string
	R, X, Y  string // the dot's radius and position on the map
	Visitors int
}

// statsDelivery is one aspect of how the site is served: how the last 30 days
// break down, and a number for it over time.
type statsDelivery struct {
	Bars  []statsBar
	Chart *statsChart
	Title string
}

type statsBar struct {
	Label   string
	Percent string
	Value   string
	Width   string // percentage of the longest bar
}

type statsBotRow struct {
	Kind     string
	Name     string
	Percent  string
	Requests int
}

// statsChart is a line chart of one kind of visitor over time. It's drawn
// as SVG in a 100 by 100 viewBox that's stretched to fill the page's width,
// so every position in it is a percentage, and its axis labels are HTML
// positioned by those percentages so that they aren't stretched with it.
type statsChart struct {
	Area   string // path of the area under the line
	Color  string // class that sets its series color
	Group  string // charts with the same group show the same day's tooltip
	Label  string
	Line   string     // path of the line
	Marker *statsTick // when a piece of writing was published, if it's on the chart
	Max    int        // value at the top of the chart
	Path   string     // page a piece of writing's chart is for
	Spikes []statsSpike
	Start  string // date of the first day
	Suffix string // unit that goes after every number, like "%"
	Unit   string // what's counted, like "unique visitors a day"
	Values string // every day's value, comma-separated, for tooltips
	XTicks []statsTick
	YTicks []statsTick
}

type statsTick struct {
	Flip  bool // put a marker's label on its left, since it's near the right edge
	Label string
	Pos   string // percentage across or down the chart
}

// LabelHTML is a chart's label with anything in backticks as code.
func (c *statsChart) LabelHTML() template.HTML { return statsTitleHTML(c.Label) }

var statsCodeRE = regexp.MustCompile("`([^`]+)`")

func statsTitleHTML(title string) template.HTML {
	return template.HTML(statsCodeRE.ReplaceAllString(template.HTMLEscapeString(title), "<code>$1</code>"))
}

func renderStats(ctx context.Context, c *builder.Context, articles []*Article, fragments []*Fragment,
	nanoglyphs, passages []*newsletter.Issue, contentChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/stats/index.tmpl.html"

	paths, err := filepath.Glob(path.Join(conf.StatsDir, "*.json"))
	if err != nil {
		return false, fmt.Errorf("error finding stats: %w", err)
	}

	statsChanged := c.ChangedAny(paths...)
	viewsChanged := viewChanged(c, sourceTmpl)
	if !statsChanged && !viewsChanged && !contentChanged && !c.FirstRun {
		return false, nil
	}

	days, err := readStatsDays(paths)
	if err != nil {
		return true, err
	}

	titles := statsTitles(articles, fragments, nanoglyphs, passages)
	locals := getLocals(map[string]any{
		"Stats": buildStatsPage(days, titles),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "stats"), locals)
}

// statsTitle is a piece of writing that a stats page path can be shown as.
type statsTitle struct {
	Kind      string
	Published time.Time
	Title     string
}

func statsTitles(articles []*Article, fragments []*Fragment,
	nanoglyphs, passages []*newsletter.Issue,
) map[string]statsTitle {
	titles := make(map[string]statsTitle)
	for _, a := range articles {
		if !a.Draft {
			titles["/"+a.Slug] = statsTitle{Kind: "article", Published: a.PublishedAt, Title: a.Title}
		}
	}
	for _, f := range fragments {
		if !f.Draft {
			titles["/fragments/"+f.Slug] = statsTitle{Kind: "fragment", Published: f.PublishedAt, Title: f.Title}
		}
	}
	for _, issues := range []struct {
		kind   string
		issues []*newsletter.Issue
	}{{"nanoglyph", nanoglyphs}, {"passage", passages}} {
		for _, issue := range issues.issues {
			if !issue.Draft {
				titles["/"+issues.kind+"s/"+issue.Slug] = statsTitle{Kind: issues.kind, Published: issue.PublishedAt, Title: issue.Title}
			}
		}
	}
	return titles
}

// statsPathRE is what a path has to look like to be listed. Paths in
// summaries are pages that the site served, but this is a second line of
// defense against anything odd showing up on a public page.
var statsPathRE = regexp.MustCompile(`^/[a-z0-9/._-]*$`)

func buildStatsPage(days []*stats.Day, titles map[string]statsTitle) *statsPage {
	page := &statsPage{NumDays: len(days)}
	if len(days) == 0 {
		return page
	}

	page.FirstDate, _ = time.Parse(time.DateOnly, days[0].Date)
	page.LastDate, _ = time.Parse(time.DateOnly, days[len(days)-1].Date)

	var (
		last    = days[len(days)-1]
		last7   = days[max(0, len(days)-7):]
		last30  = days[max(0, len(days)-30):]
		last365 = days[max(0, len(days)-365):]
		visitor = func(kind string) func(*stats.Day) int {
			return func(d *stats.Day) int { return statsKind(d, kind).Visitors }
		}
	)

	for _, kind := range stats.Kinds {
		page.Summary = append(page.Summary, statsSummaryRow{
			Avg7:      statsAverage(last7, visitor(kind)),
			Avg30:     statsAverage(last30, visitor(kind)),
			Avg365:    statsAverage(last365, visitor(kind)),
			Label:     statsKindLabels[kind],
			LastDay:   statsKind(last, kind).Visitors,
			PageViews: statsAverage(last30, func(d *stats.Day) int { return statsKind(d, kind).PageViews }),
			Requests:  statsAverage(last30, func(d *stats.Day) int { return statsKind(d, kind).Requests }),
		})
	}

	page.BotRatio = statsBotRatio(last30)

	chartDays := days[max(0, len(days)-statsChartDays):]
	const visitorsUnit = "unique visitors a day"
	page.Charts = []*statsChart{
		buildStatsChart("Page views", "by all visitors, a day", "viz-all", chartDays, func(d *stats.Day) int {
			var views int
			for _, kind := range stats.Kinds {
				views += statsKind(d, kind).PageViews
			}
			return views
		}),
		buildStatsChart("Humans", visitorsUnit, "viz-human", chartDays, visitor(stats.KindHuman)),
		buildStatsChart("Feed readers", visitorsUnit, "viz-feed", chartDays, visitor(stats.KindFeed)),
		buildStatsChart("Bots, including suspicious browsers", visitorsUnit, "viz-bot", chartDays, func(d *stats.Day) int {
			return statsKind(d, stats.KindBot).Visitors + statsKind(d, stats.KindUnverified).Visitors
		}),
	}

	for _, chart := range page.Charts {
		chart.Group = "all"
	}
	humans := page.Charts[1]
	humans.Spikes = statsSpikes(chartDays, humans.Max, titles)

	for _, feedPath := range slices.Sorted(maps.Keys(last.Feeds)) {
		feed := last.Feeds[feedPath]
		if !statsPathRE.MatchString(feedPath) || feed.EstimatedSubscribers() == 0 {
			continue
		}
		row := statsFeedRow{
			Aggregators: feed.EstimatedSubscribers() - feed.Readers,
			Path:        feedPath,
			Readers:     feed.Readers,
			Total:       feed.EstimatedSubscribers(),
		}
		page.Feeds = append(page.Feeds, row)
		page.FeedsTotal.Aggregators += row.Aggregators
		page.FeedsTotal.Readers += row.Readers
		page.FeedsTotal.Total += row.Total
	}
	slices.SortStableFunc(page.Feeds, func(a, b statsFeedRow) int { return cmp.Compare(b.Total, a.Total) })

	pages30 := statsPageRows(last30, titles)
	// Atoms, sequences, and past now pages are writing too, but have no title to
	// be listed by. Their indexes are kept, like other indexes are.
	other := slices.DeleteFunc(slices.Clone(pages30), func(row statsPageRow) bool {
		return row.Title != "" || slices.ContainsFunc([]string{"/atoms/", "/now/", "/sequences/"}, func(prefix string) bool {
			return strings.HasPrefix(row.Path, prefix)
		})
	})
	page.Pages = other[:min(len(other), statsNumPages)]
	// Recent writing's charts are shorter so that its launch has room.
	recentChartDays := days[max(0, len(days)-statsRecentChartDays):]
	page.Writing = []statsWritingTable{
		{ChartsRange: "90 days", ID: "writing-30", Rows: statsWriting(pages30), Title: "Most read writing, last 30 days"},
		{ChartsRange: "year", ID: "writing-all", Rows: statsWriting(statsPageRows(days, titles)), Title: "Most read writing, all time"},
	}
	for i, table := range page.Writing {
		chartDays := chartDays
		if i == 0 {
			chartDays = recentChartDays
		}
		for _, row := range table.Rows[:min(len(table.Rows), statsNumWritingCharts)] {
			chart := buildStatsChart(row.Title, "unique human visitors a day", "viz-human", chartDays, func(d *stats.Day) int {
				if totals := d.Pages[row.Path]; totals != nil {
					return totals.Visitors
				}
				return 0
			})
			chart.Path = row.Path
			chart.Marker = statsMarker(chartDays, titles[row.Path].Published)
			page.Writing[i].Charts = append(page.Writing[i].Charts, chart)
		}
	}

	bots := make(map[string]int)
	var botRequests int
	for _, day := range last30 {
		for name, requests := range day.Bots {
			bots[name] += requests
		}
		botRequests += statsKind(day, stats.KindBot).Requests
	}
	names := slices.SortedFunc(maps.Keys(bots), func(a, b string) int {
		return cmp.Or(cmp.Compare(bots[b], bots[a]), strings.Compare(a, b))
	})
	for _, name := range names[:min(len(names), statsNumBots)] {
		page.Bots = append(page.Bots, statsBotRow{
			Kind:     statsBotKinds[name],
			Name:     cmp.Or(statsBotNames[name], name),
			Percent:  statsPercent(bots[name], botRequests),
			Requests: bots[name],
		})
	}

	page.Assistants = statsAssistantPages(last30, titles)
	page.Locations = statsLocations(last30)
	page.Referrers = statsReferrers(last30)
	page.Delivery = statsDeliveries(chartDays, last30)

	return page
}

// statsAssistantPages are the pages that AI assistants fetched the most.
func statsAssistantPages(days []*stats.Day, titles map[string]statsTitle) []statsPageRow {
	views := make(map[string]int64)
	for _, day := range days {
		for pagePath, totals := range day.BotPages {
			if !statsPathRE.MatchString(pagePath) {
				continue
			}
			for name, n := range totals.Bots {
				if statsBotKinds[name] == statsBotAIAssistant {
					views[pagePath] += int64(n)
				}
			}
		}
	}
	paths := statsLargestFirst(views)
	rows := make([]statsPageRow, 0, statsNumAssistantPages)
	for _, pagePath := range paths[:min(len(paths), statsNumAssistantPages)] {
		title := titles[pagePath]
		rows = append(rows, statsPageRow{Kind: title.Kind, Path: pagePath, Title: title.Title, Views: int(views[pagePath])})
	}
	return rows
}

// statsReferrers totals humans by the site that sent them. Someone who came
// from two hostnames of one site on a day counts twice.
func statsReferrers(days []*stats.Day) []statsReferrerRow {
	rows := make(map[string]*statsReferrerRow)
	for _, day := range days {
		for host, totals := range day.Referrers {
			if host == stats.ReferrerNone || host == stats.ReferrerSelf {
				continue
			}
			name := statsReferrerName(host)
			if rows[name] == nil {
				rows[name] = &statsReferrerRow{Name: name}
			}
			rows[name].Views += totals.Views
			rows[name].Visitors += totals.Visitors
		}
	}
	sorted := slices.SortedFunc(maps.Values(rows), func(a, b *statsReferrerRow) int {
		return cmp.Or(cmp.Compare(b.Visitors, a.Visitors), cmp.Compare(b.Views, a.Views), strings.Compare(a.Name, b.Name))
	})
	result := make([]statsReferrerRow, 0, statsNumReferrers)
	for _, row := range sorted[:min(len(sorted), statsNumReferrers)] {
		result = append(result, *row)
	}
	return result
}

// statsSpikes finds the days with the most humans, at least a week apart and
// well above a typical day, in order of date.
func statsSpikes(days []*stats.Day, yMax int, titles map[string]statsTitle) []statsSpike {
	const (
		minDaysApart = 7
		minTimes     = 2 // how many times a typical day's visitors
	)
	humans := func(day *stats.Day) int { return statsKind(day, stats.KindHuman).Visitors }

	counts := make([]int, len(days))
	for i, day := range days {
		counts[i] = humans(day)
	}
	typical := statsMedian(counts)

	busiest := slices.SortedStableFunc(slices.Values(days), func(a, b *stats.Day) int { return cmp.Compare(humans(b), humans(a)) })
	dates := statsDates(days)

	var spikes []statsSpike
	for _, day := range busiest {
		if len(spikes) == statsNumSpikes || humans(day) < minTimes*typical {
			break
		}
		date, _ := time.Parse(time.DateOnly, day.Date)
		if slices.ContainsFunc(spikes, func(spike statsSpike) bool {
			return spike.Date.Sub(date).Abs() < minDaysApart*24*time.Hour
		}) {
			continue
		}
		rows := statsPageRows([]*stats.Day{day}, titles)
		if len(rows) == 0 {
			continue
		}
		spikes = append(spikes, statsSpike{
			Date:     date,
			Page:     rows[0],
			Source:   statsTopSource(day.Pages[rows[0].Path]),
			Visitors: humans(day),
			X:        fmt.Sprintf("%.2f", statsX(int(date.Sub(dates[0]).Hours()/24), len(dates))),
			Y:        fmt.Sprintf("%.2f", 100-100*float64(humans(day))/float64(yMax)),
		})
	}

	slices.SortFunc(spikes, func(a, b statsSpike) int { return a.Date.Compare(b.Date) })
	for i := range spikes {
		spikes[i].Number = i + 1
	}
	return spikes
}

// statsTopSource is the site that sent the most readers to a page, if it sent
// enough of them to have been what made it busy.
func statsTopSource(page *stats.PageTotals) string {
	views := make(map[string]int64)
	for host, n := range page.Referrers {
		if host != stats.ReferrerNone && host != stats.ReferrerSelf {
			views[statsReferrerName(host)] += int64(n)
		}
	}
	names := statsLargestFirst(views)
	if len(names) == 0 || views[names[0]]*10 < int64(page.Views) {
		return ""
	}
	return names[0]
}

func statsMedian(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[len(sorted)/2]
}

// statsLocations totals humans by edge location across days, most first.
func statsLocations(days []*stats.Day) []statsLocation {
	const maxRadius = 24

	var (
		total    int
		visitors = make(map[string]int)
	)
	for _, day := range days {
		for code, totals := range day.Locations {
			if totals.Humans > 0 {
				visitors[code] += totals.Humans
				total += totals.Humans
			}
		}
	}
	codes := slices.SortedFunc(maps.Keys(visitors), func(a, b string) int {
		return cmp.Or(cmp.Compare(visitors[b], visitors[a]), strings.Compare(a, b))
	})

	locations := make([]statsLocation, len(codes))
	for i, code := range codes {
		location := statsLocation{City: code, Code: code, Percent: statsPercent(visitors[code], total), Visitors: visitors[code]}
		if airport, ok := stats.LookupAirport(code); ok {
			x, y := airport.MapPosition()
			location.City = airport.City
			location.OnMap = true
			location.X = fmt.Sprintf("%.1f", x)
			location.Y = fmt.Sprintf("%.1f", y)
			// Scaled so that a dot's area is proportional to its visitors.
			location.R = fmt.Sprintf("%.1f", max(2, maxRadius*math.Sqrt(float64(visitors[code])/float64(visitors[codes[0]]))))
		}
		locations[i] = location
	}
	return locations
}

// statsDeliveries are how the site's been served, or nil if no summary says.
func statsDeliveries(chartDays, last30 []*stats.Day) []statsDelivery {
	hasDelivery := func(days []*stats.Day) []*stats.Day {
		var result []*stats.Day
		for _, day := range days {
			if len(day.Cache) > 0 {
				result = append(result, day)
			}
		}
		return result
	}
	chartDays, last30 = hasDelivery(chartDays), hasDelivery(last30)
	if len(last30) == 0 {
		return nil
	}

	var (
		cache = make(map[string]int64)
		ttfb  = make([]int64, len(stats.TTFBBounds)+1)
		types = make(map[string]int64)
	)
	for _, day := range last30 {
		for result, totals := range day.Cache {
			label := cmp.Or(statsCacheLabels[result], "Other")
			cache[label] += int64(totals.Requests)
			for i, n := range totals.TTFB[:min(len(totals.TTFB), len(ttfb))] {
				ttfb[i] += int64(n)
			}
		}
		for name, totals := range day.Types {
			types[cmp.Or(statsTypeLabels[name], "Other")] += totals.Bytes
		}
	}

	requests := func(n int64) string { return statsNumber(int(n)) }
	return []statsDelivery{
		{
			Bars: statsBars(cache, statsLargestFirst(cache), requests),
			Chart: buildStatsChart("Cache hit rate", "a day", "viz-all", chartDays, statsHitRate).
				withSuffix("%"),
			Title: "Cache results",
		},
		{
			Bars: statsTTFBBars(ttfb, requests),
			Chart: buildStatsChart("95th percentile", "a day", "viz-all", chartDays, func(d *stats.Day) int { return d.TTFB.P95 }).
				withSuffix(" ms"),
			Title: "Time to first byte",
		},
		{
			Bars: statsBars(types, statsLargestFirst(types), statsBytes),
			Chart: buildStatsChart("Data sent", "a day", "viz-all", chartDays, func(d *stats.Day) int {
				var bytes int64
				for _, totals := range d.Cache {
					bytes += totals.Bytes
				}
				return int(bytes / 1_000_000)
			}).withSuffix(" MB"),
			Title: "Data by file type",
		},
	}
}

var statsCacheLabels = map[string]string{
	"Error":      "Error",
	"Hit":        "Hit",
	"Miss":       "Miss",
	"Redirect":   "Redirect",
	"RefreshHit": "Hit, after a recheck",
}

var statsTypeLabels = map[string]string{
	"atom": "Feeds",
	"css":  "CSS and JavaScript", "js": "CSS and JavaScript",
	"avif": "Images", "gif": "Images", "ico": "Images", "jpeg": "Images",
	"jpg": "Images", "png": "Images", "svg": "Images", "webp": "Images",
	"m4v": "Videos", "mov": "Videos", "mp4": "Videos", "webm": "Videos",
	"otf": "Fonts", "ttf": "Fonts", "woff": "Fonts", "woff2": "Fonts",
	stats.TypeAPI:  "Search",
	stats.TypePage: "Pages",
}

// statsHitRate is the percentage of a day's requests for something that
// exists that were served without fetching it from S3 again.
func statsHitRate(day *stats.Day) int {
	requests := func(result string) int {
		if totals := day.Cache[result]; totals != nil {
			return totals.Requests
		}
		return 0
	}
	hits := requests("Hit") + requests("RefreshHit")
	total := hits + requests("Miss")
	if total == 0 {
		return 0
	}
	return int(math.Round(100 * float64(hits) / float64(total)))
}

// statsTTFBBars combines a histogram of times to first byte into fewer, more
// readable ranges.
func statsTTFBBars(histogram []int64, format func(int64) string) []statsBar {
	uppers := []int{10, 50, 100, 200, 500, 0} // 0 for no limit
	var (
		labels = make([]string, 0, len(uppers))
		lower  int
		start  int
		values = make(map[string]int64)
	)
	for _, upper := range uppers {
		var (
			end   = len(histogram)
			label = fmt.Sprintf("Over %d ms", lower)
		)
		if upper > 0 {
			end = slices.Index(stats.TTFBBounds, upper) + 1
			label = fmt.Sprintf("%d–%d ms", lower, upper)
		}
		for _, n := range histogram[start:end] {
			values[label] += n
		}
		labels = append(labels, label)
		lower, start = upper, end
	}
	return statsBars(values, labels, format)
}

func statsLargestFirst(values map[string]int64) []string {
	return slices.SortedFunc(maps.Keys(values), func(a, b string) int {
		return cmp.Or(cmp.Compare(values[b], values[a]), strings.Compare(a, b))
	})
}

func statsBars(values map[string]int64, labels []string, format func(int64) string) []statsBar {
	var largest, total int64
	for _, value := range values {
		largest = max(largest, value)
		total += value
	}
	bars := make([]statsBar, 0, len(labels))
	for _, label := range labels {
		value := values[label]
		bars = append(bars, statsBar{
			Label:   label,
			Percent: statsPercent(int(value), int(total)),
			Value:   format(value),
			Width:   fmt.Sprintf("%.1f", 100*float64(value)/float64(max(largest, 1))),
		})
	}
	return bars
}

func statsBytes(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1f GB", float64(n)/1_000_000_000)
	case n >= 1_000_000:
		return fmt.Sprintf("%.0f MB", float64(n)/1_000_000)
	default:
		return fmt.Sprintf("%.0f kB", float64(n)/1000)
	}
}

var statsKindLabels = map[string]string{
	stats.KindBot:        "Bots",
	stats.KindFeed:       "Feed readers",
	stats.KindHuman:      "Humans",
	stats.KindUnverified: "Suspicious browsers",
}

func statsKind(day *stats.Day, kind string) *stats.KindTotals {
	if totals, ok := day.Kinds[kind]; ok {
		return totals
	}
	return &stats.KindTotals{}
}

// statsBotRatio returns about how many bots, including suspicious browsers,
// visited for each human. Feed readers aren't on either side because they fetch
// for humans. It returns zero if there wasn't more than one.
func statsBotRatio(days []*stats.Day) int {
	var bots, humans int
	for _, day := range days {
		bots += statsKind(day, stats.KindBot).Visitors + statsKind(day, stats.KindUnverified).Visitors
		humans += statsKind(day, stats.KindHuman).Visitors
	}
	if humans == 0 {
		return 0
	}
	ratio := int(math.Round(float64(bots) / float64(humans)))
	if ratio < 2 {
		return 0
	}
	return ratio
}

func statsAverage(days []*stats.Day, value func(*stats.Day) int) int {
	if len(days) == 0 {
		return 0
	}
	var sum int
	for _, day := range days {
		sum += value(day)
	}
	return int(math.Round(float64(sum) / float64(len(days))))
}

func statsPercent(n, total int) string {
	if total == 0 {
		return "0%"
	}
	percent := 100 * float64(n) / float64(total)
	if percent < 1 {
		return "<1%"
	}
	return strconv.Itoa(int(math.Round(percent))) + "%"
}

// statsPageRows totals human page views across days, most visited first.
// Visitors are summed across days, so someone who visits a page on two days
// counts twice.
func statsPageRows(days []*stats.Day, titles map[string]statsTitle) []statsPageRow {
	rows := make(map[string]*statsPageRow)
	for _, day := range days {
		for pagePath, totals := range day.Pages {
			if !statsPathRE.MatchString(pagePath) {
				continue
			}
			row := rows[pagePath]
			if row == nil {
				title := titles[pagePath]
				row = &statsPageRow{Kind: title.Kind, Path: pagePath, Title: title.Title}
				rows[pagePath] = row
			}
			row.Views += totals.Views
			row.Visitors += totals.Visitors
		}
	}

	sorted := slices.SortedFunc(maps.Values(rows), func(a, b *statsPageRow) int {
		return cmp.Or(cmp.Compare(b.Visitors, a.Visitors), cmp.Compare(b.Views, a.Views), strings.Compare(a.Path, b.Path))
	})
	result := make([]statsPageRow, len(sorted))
	for i, row := range sorted {
		result[i] = *row
	}
	return result
}

// statsWriting picks out pieces of writing from page rows.
func statsWriting(rows []statsPageRow) []statsPageRow {
	var writing []statsPageRow
	for _, row := range rows {
		if row.Title == "" {
			continue
		}
		writing = append(writing, row)
		if len(writing) == statsNumWriting {
			break
		}
	}
	return writing
}

func buildStatsChart(label, unit, color string, days []*stats.Day, value func(*stats.Day) int) *statsChart {
	chart := &statsChart{Color: color, Label: label, Unit: unit}
	if len(days) == 0 {
		return chart
	}

	var (
		dates  = statsDates(days)
		values = statsValues(days, value)
	)
	yMax := statsNiceMax(slices.Max(values))

	var (
		xOf = func(i int) float64 { return statsX(i, len(dates)) }
		yOf = func(v int) float64 { return 100 - float64(v)/float64(yMax)*100 }
	)

	var line, valueList strings.Builder
	for i, v := range values {
		if i == 0 {
			line.WriteString("M")
		} else {
			line.WriteString(" L")
			valueList.WriteString(",")
		}
		fmt.Fprintf(&line, "%.1f %.1f", xOf(i), yOf(v))
		valueList.WriteString(strconv.Itoa(v))
	}
	chart.Area = fmt.Sprintf("%s L%.1f 100 L%.1f 100 Z", line.String(), xOf(len(values)-1), xOf(0))
	chart.Line = line.String()
	chart.Max = yMax
	chart.Start = dates[0].Format(time.DateOnly)
	chart.Values = valueList.String()

	for _, fraction := range []float64{0, 0.5, 1} {
		v := int(math.Round(float64(yMax) * fraction))
		chart.YTicks = append(chart.YTicks, statsTick{Label: statsNumber(v), Pos: fmt.Sprintf("%.2f", yOf(v))})
	}

	// A tick at the first of each month, labeled with its name, plus the year
	// in January. With few days, label the first day instead.
	for i, date := range dates {
		if date.Day() != 1 && i != 0 {
			continue
		}
		if i == 0 && date.Day() != 1 && len(dates) > 45 {
			continue
		}
		label := date.Format("Jan")
		if date.Month() == time.January || i == 0 {
			label = date.Format("Jan 2006")
		}
		chart.XTicks = append(chart.XTicks, statsTick{Label: label, Pos: fmt.Sprintf("%.2f", xOf(i))})
	}

	return chart
}

// statsValues is a value for every calendar day, so that a day with no
// summary is a zero instead of being skipped over. Tooltips count days from
// the start.
func statsValues(days []*stats.Day, value func(*stats.Day) int) []int {
	var (
		dates  = statsDates(days)
		byDate = make(map[string]*stats.Day, len(days))
		values = make([]int, len(dates))
	)
	for _, day := range days {
		byDate[day.Date] = day
	}
	for i, date := range dates {
		if day := byDate[date.Format(time.DateOnly)]; day != nil {
			values[i] = value(day)
		}
	}
	return values
}

// withSuffix puts a unit after a chart's numbers.
func (c *statsChart) withSuffix(suffix string) *statsChart {
	c.Suffix = suffix
	for i := range c.YTicks {
		c.YTicks[i].Label += suffix
	}
	return c
}

// statsDates is every calendar day from the first of days to the last.
func statsDates(days []*stats.Day) []time.Time {
	first, _ := time.Parse(time.DateOnly, days[0].Date)
	last, _ := time.Parse(time.DateOnly, days[len(days)-1].Date)
	var dates []time.Time
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		dates = append(dates, date)
	}
	return dates
}

// statsMarker marks when a piece of writing was published, if that's on a
// chart of days.
func statsMarker(days []*stats.Day, published time.Time) *statsTick {
	if len(days) == 0 || published.IsZero() {
		return nil
	}
	var (
		dates = statsDates(days)
		day   = time.Date(published.Year(), published.Month(), published.Day(), 0, 0, 0, 0, time.UTC)
		i     = int(day.Sub(dates[0]).Hours() / 24)
	)
	if i < 0 || i >= len(dates) {
		return nil
	}
	x := statsX(i, len(dates))
	return &statsTick{Flip: x > 75, Label: "Published " + day.Format("Jan 2"), Pos: fmt.Sprintf("%.2f", x)}
}

// statsX is how far across a chart of numDays the ith day is, as a
// percentage.
func statsX(i, numDays int) float64 {
	if numDays == 1 {
		return 50
	}
	return float64(i) * 100 / float64(numDays-1)
}

// statsNiceMax rounds a chart's maximum up to a round number that isn't much
// bigger, so that the chart fills its height. It's even so that half of it,
// which is labeled too, is a whole number.
func statsNiceMax(n int) int {
	if n <= 0 {
		return 1
	}
	magnitude := 1
	for magnitude*10 <= n {
		magnitude *= 10
	}
	for _, tenths := range []int{10, 12, 15, 20, 25, 30, 40, 50, 60, 80, 100} {
		if rounded := tenths * magnitude / 10; n <= rounded && tenths*magnitude%20 == 0 {
			return rounded
		}
	}
	return 10 * magnitude
}

func statsNumber(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
