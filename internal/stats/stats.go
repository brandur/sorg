// Package stats condenses CloudFront access logs into small daily summaries
// of who visited the site, which are kept in S3 and rendered as /stats.
//
// Raw logs aren't kept. A visitor is an IP address and user agent pair on a
// single UTC day, which is only held in memory while a day is summarized.
// Summaries contain nothing but counts, site paths, and short names like those
// of bots, browsers, and sites that link here. They hold more than /stats
// shows, since they're all that's left once raw logs expire.
package stats

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"net/netip"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Kinds of visitor. Every visitor on a day is exactly one of these.
const (
	// KindBot is a client that says it isn't a browser, like a search
	// crawler, an AI scraper, or curl.
	KindBot = "bot"

	// KindFeed is a feed reader, or an aggregator fetching feeds on behalf of
	// its subscribers, that says so in its user agent. Scripts polling a feed
	// with a generic HTTP library are counted as bots.
	KindFeed = "feed"

	// KindHuman is a browser that behaved like a real one. See isHuman.
	KindHuman = "human"

	// KindUnverified is a client with a browser's user agent that didn't
	// behave like a browser. Most of these are scrapers pretending to be
	// browsers, but some are people whose browser had the site's assets
	// cached, so humans are undercounted rather than overcounted.
	KindUnverified = "unverified"
)

// Kinds are all kinds of visitor, in the order they're shown.
var Kinds = []string{KindHuman, KindFeed, KindBot, KindUnverified}

// Version is the version of the summaries made by this package. Those from
// before there was a version have none, and only have a day's kinds, bots,
// feeds, and pages, with fewer bots and pages.
const Version = 2

const (
	// How many of each thing are kept per day. The rest are a long tail that
	// would bloat summaries.
	maxBotPages      = 250
	maxBots          = 200
	maxMissing       = 200
	maxPageBots      = 10
	maxPageReferrers = 10
	maxPages         = 1000
	maxReferrers     = 200

	// minVisitors is how many visitors have to send a referrer or ask for a
	// missing path for it to be kept. Clients can send anything as either, so
	// this drops junk, and anything that's particular to one person.
	minVisitors = 2

	// maxHumanPages is the most distinct pages a human is likely to read in
	// a day. A browser that reads more is crawling the site.
	maxHumanPages = 50
)

// Day is the summary of one UTC day's logs.
type Day struct {
	// Date is the day summarized, like "2026-12-24".
	Date string `json:"date"`

	// Version is the Version that made the summary.
	Version int `json:"version"`

	// Kinds are totals for each kind of visitor.
	Kinds map[string]*KindTotals `json:"kinds"`

	// Bots are the number of requests made by each named bot, for the most
	// active bots.
	Bots map[string]int `json:"bots"`

	// Feeds are totals for each feed.
	Feeds map[string]*FeedTotals `json:"feeds"`

	// Pages are page views by humans, for the most visited pages.
	Pages map[string]*PageTotals `json:"pages"`

	// BotPages are page views by bots and unverified browsers, for the pages
	// they viewed most.
	BotPages map[string]*BotPageTotals `json:"bot_pages"`

	// Browsers are humans by browser and major version, like "Chrome 150".
	Browsers map[string]int `json:"browsers"`

	// Cache are requests by what CloudFront's cache did with them, like
	// "Hit" or "Miss".
	Cache map[string]*CacheTotals `json:"cache"`

	// Devices are humans by "desktop", "phone", or "tablet". An iPad usually
	// says it's a Mac, so tablets are undercounted.
	Devices map[string]int `json:"devices"`

	// Locations are totals by CloudFront edge location, as the code of its
	// nearest airport, like "SEA".
	Locations map[string]*LocationTotals `json:"locations"`

	// Missing are the paths that got the most 404s.
	Missing map[string]*MissingTotals `json:"missing"`

	// PagesPerVisitor are humans by how many distinct pages they viewed, in
	// ranges like "3-5".
	PagesPerVisitor map[string]int `json:"pages_per_visitor"`

	// Referrers are page views by humans, by the hostname of the site that
	// linked to them, or ReferrerNone or ReferrerSelf.
	Referrers map[string]*PageViewTotals `json:"referrers"`

	// Systems are humans by operating system.
	Systems map[string]int `json:"systems"`

	// TTFB are percentiles of every request's time to first byte.
	TTFB TTFBPercentiles `json:"ttfb"`

	// Types are successful requests by file extension, like "jpg", or
	// TypePage, TypeAPI, or TypeOther.
	Types map[string]*TypeTotals `json:"types"`

	// Unverified are why unverified browsers weren't counted as human, as
	// every check they failed joined by "+", like "no_assets+old_http".
	Unverified map[string]*PageViewTotals `json:"unverified"`
}

const (
	// ReferrerNone is a page view that came with no referrer, like one from
	// a typed URL or an app.
	ReferrerNone = "none"

	// ReferrerSelf is a page view that came from another page on the site.
	ReferrerSelf = "self"

	// TypeAPI is a request to the search API.
	TypeAPI = "api"

	// TypeOther is a successful request with an odd extension.
	TypeOther = "other"

	// TypePage is a request for a page.
	TypePage = "page"
)

// Checks that a browser has to pass to be human. See isHuman.
const (
	checkNoAssets = "no_assets"
	checkNoPages  = "no_pages"
	checkOldHTTP  = "old_http"
	checkTooMany  = "too_many_pages"
)

// KindTotals are a day's totals for one kind of visitor.
type KindTotals struct {
	Bytes     int64 `json:"bytes"`
	PageViews int   `json:"page_views"`
	Requests  int   `json:"requests"`
	Visitors  int   `json:"visitors"`

	// HourlyPageViews and HourlyVisitors are for each hour of the day in
	// UTC. A visitor is counted in every hour they made a request.
	HourlyPageViews []int `json:"hourly_page_views,omitempty"`
	HourlyVisitors  []int `json:"hourly_visitors,omitempty"`

	// Statuses are requests by HTTP status. It's "000" when a client hung up
	// before getting a response.
	Statuses map[string]int `json:"statuses,omitempty"`
}

// BotPageTotals are a day's views of one page by visitors that aren't human
// or feed readers.
type BotPageTotals struct {
	// Bots are views by each named bot, for those that viewed it most.
	Bots map[string]int `json:"bots,omitempty"`

	// Unverified are views by unverified browsers.
	Unverified int `json:"unverified"`

	// Views are views by all bots, not including unverified browsers.
	Views int `json:"views"`
}

// CacheTotals are a day's totals for one CloudFront cache result.
type CacheTotals struct {
	Bytes    int64 `json:"bytes"`
	Requests int   `json:"requests"`

	// TTFB is a histogram of time to first byte. Each count is requests that
	// took no longer than the TTFBBounds at the same index, and longer than
	// the one before, with a last count for anything slower. Histograms can
	// be added together across days, which percentiles can't.
	TTFB []int `json:"ttfb"`
}

// TTFBBounds are the upper bounds of the counts in CacheTotals.TTFB, in
// milliseconds. Changing them needs a new Version.
var TTFBBounds = []int{1, 2, 5, 10, 20, 50, 100, 200, 300, 500, 1000, 2000, 5000}

// TTFBPercentiles are percentiles of time to first byte in milliseconds.
type TTFBPercentiles struct {
	P50 int `json:"p50"`
	P95 int `json:"p95"`
	P99 int `json:"p99"`
}

// LocationTotals are a day's totals for one CloudFront edge location.
type LocationTotals struct {
	// Humans are humans that made a request there. Someone can use more than
	// one location in a day.
	Humans int `json:"humans"`

	// Requests are requests by every kind of visitor.
	Requests int `json:"requests"`
}

// MissingTotals are a day's 404s for one path.
type MissingTotals struct {
	Humans   int `json:"humans"`
	Requests int `json:"requests"`
	Visitors int `json:"visitors"` // of every kind
}

// PageViewTotals are page views and the visitors that made them.
type PageViewTotals struct {
	Views    int `json:"views"`
	Visitors int `json:"visitors"`
}

// TypeTotals are a day's totals for one type of file.
type TypeTotals struct {
	Bytes    int64 `json:"bytes"`
	Requests int   `json:"requests"`
}

// FeedTotals are a day's totals for one feed.
type FeedTotals struct {
	// Fetches are successful requests for the feed by anyone.
	Fetches int `json:"fetches"`

	// Readers are feed readers that fetched the feed without saying how many
	// subscribers they're fetching it for. Each is counted as one
	// subscriber, though a self-hosted reader like Miniflux could have more.
	Readers int `json:"readers"`

	// Subscribers are the subscriber counts that aggregators like Feedly
	// report in their user agents, by aggregator.
	Subscribers map[string]int `json:"subscribers,omitempty"`
}

// EstimatedSubscribers is the number of subscribers to a feed, counting each
// reader that doesn't report a subscriber count as one.
func (f *FeedTotals) EstimatedSubscribers() int {
	n := f.Readers
	for _, subscribers := range f.Subscribers {
		n += subscribers
	}
	return n
}

// PageTotals are a day's page views of one page by humans.
type PageTotals struct {
	// Referrers are views by referrer, for the most common. They're keyed
	// like Day.Referrers.
	Referrers map[string]int `json:"referrers,omitempty"`

	Views    int `json:"views"`
	Visitors int `json:"visitors"`
}

// ReadDay reads a summary written by WriteDay.
func ReadDay(path string) (*Day, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("error reading stats: %w", err)
	}
	var day Day
	if err := json.Unmarshal(data, &day); err != nil {
		return nil, fmt.Errorf("error decoding stats %q: %w", path, err)
	}
	return &day, nil
}

// WriteDay writes a summary as JSON, whose keys are sorted so that summaries
// are stable.
func WriteDay(path string, day *Day) error {
	data, err := json.Marshal(day)
	if err != nil {
		return fmt.Errorf("error encoding stats: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("error writing stats: %w", err)
	}
	return nil
}

// Summarizer builds a Day from the logs that cover it.
type Summarizer struct {
	cache    map[string]*CacheTotals
	date     string
	start    time.Time   // zero to summarize all of date
	end      time.Time   // exclusive
	ttfb     map[int]int // requests by time to first byte in milliseconds
	types    map[string]*TypeTotals
	visitors map[visitorKey]*visitor
}

// NewSummarizer returns a Summarizer for the given UTC date, like
// "2026-12-24". Log lines from other dates are ignored, so logs that overlap
// the start or end of the day can be added whole.
func NewSummarizer(date string) *Summarizer {
	return &Summarizer{
		cache:    make(map[string]*CacheTotals),
		date:     date,
		ttfb:     make(map[int]int),
		types:    make(map[string]*TypeTotals),
		visitors: make(map[visitorKey]*visitor),
	}
}

// NewPeriodSummarizer returns a Summarizer for the lines from start up to but
// not including end, which can be at most 24 hours later. Its Day has the
// date of start, and its hourly totals are for each hour since start rather
// than hours of the day.
//
// Visitors are classified by what they did in the period alone, so a few are
// classified differently than they would be over a whole day.
func NewPeriodSummarizer(start, end time.Time) *Summarizer {
	s := NewSummarizer(start.UTC().Format(time.DateOnly))
	s.start, s.end = start, end
	return s
}

type visitorKey struct {
	ip        string
	userAgent string
}

type visitor struct {
	assets      int
	bytes       int64
	feedFetches map[string]int
	hours       [24]hourTotals
	locations   map[string]int // requests by edge location
	missing     map[string]int // requests by path
	modern      bool           // made a request over HTTP/2 or HTTP/3
	pages       map[string]int
	referrers   map[pageReferrer]int // page views
	requests    int
	statuses    map[string]int
	subscribers map[string]int // by feed
	userAgent   string
}

type hourTotals struct {
	pageViews int
	requests  int
}

type pageReferrer struct {
	page     string
	referrer string
}

// The standard log fields used, by name. Their positions are read from each
// log's "#Fields:" header, falling back to CloudFront's standard order.
var fieldDefaults = map[string]int{
	"date":                0,
	"sc-bytes":            3,
	"c-ip":                4,
	"cs-uri-stem":         7,
	"sc-status":           8,
	"cs(User-Agent)":      10,
	"cs-protocol-version": 23,
}

// More standard log fields. A log that doesn't have these is still counted.
var optionalFieldDefaults = map[string]int{
	"time":               1,
	"x-edge-location":    2,
	"cs(Referer)":        9,
	"x-edge-result-type": 13,
	"time-to-first-byte": 27,
}

// AddLog reads one decompressed CloudFront standard log.
func (s *Summarizer) AddLog(r io.Reader) error {
	fields := maps.Clone(fieldDefaults)
	maxField := slices.Max(slices.Collect(maps.Values(fields)))
	optionalFields := maps.Clone(optionalFieldDefaults)

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if names, ok := strings.CutPrefix(line, "#Fields:"); ok {
			for name := range optionalFields {
				optionalFields[name] = -1
			}
			for i, name := range strings.Fields(names) {
				if _, ok := fields[name]; ok {
					fields[name] = i
				}
				if _, ok := optionalFields[name]; ok {
					optionalFields[name] = i
				}
			}
			maxField = slices.Max(slices.Collect(maps.Values(fields)))
			continue
		}
		if line == "" || line[0] == '#' {
			continue
		}

		values := strings.Split(line, "\t")
		if len(values) <= maxField {
			continue
		}
		optional := func(name string) string {
			if i := optionalFields[name]; i >= 0 && i < len(values) {
				return values[i]
			}
			return ""
		}
		hour, ok := s.hour(values[fields["date"]], optional("time"))
		if !ok {
			continue
		}

		var (
			bytes, _ = strconv.ParseInt(values[fields["sc-bytes"]], 10, 64)
			key      = visitorKey{ip: values[fields["c-ip"]], userAgent: values[fields["cs(User-Agent)"]]}
			reqPath  = values[fields["cs-uri-stem"]]
			status   = values[fields["sc-status"]]
		)

		v, ok := s.visitors[key]
		if !ok {
			v = &visitor{userAgent: decodeUserAgent(key.userAgent)}
			s.visitors[key] = v
		}
		v.requests++
		v.bytes += bytes
		if protocol := values[fields["cs-protocol-version"]]; protocol == "HTTP/2.0" || protocol == "HTTP/3.0" {
			v.modern = true
		}

		if statusRE.MatchString(status) {
			increment(&v.statuses, status)
		}
		if location := edgeLocationRE.FindString(optional("x-edge-location")); location != "" {
			increment(&v.locations, location)
		}
		if hour >= 0 {
			v.hours[hour].requests++
		}
		s.addDelivery(optional("x-edge-result-type"), optional("time-to-first-byte"), bytes)

		ok = status == "200" || status == "304" || status == "206"
		if ok {
			s.addType(reqPath, bytes)
		} else if status == "404" && missingPathRE.MatchString(reqPath) {
			increment(&v.missing, reqPath)
		}

		switch {
		case !ok:
		case isFeedPath(reqPath):
			increment(&v.feedFetches, reqPath)
			if n, ok := reportedSubscribers(v.userAgent); ok {
				if v.subscribers == nil {
					v.subscribers = make(map[string]int)
				}
				v.subscribers[reqPath] = max(v.subscribers[reqPath], n)
			}
		case isPagePath(reqPath):
			page := normalizePagePath(reqPath)
			increment(&v.pages, page)
			if referrer := referrerName(optional("cs(Referer)")); referrer != "" {
				increment(&v.referrers, pageReferrer{page: page, referrer: referrer})
			}
			if hour >= 0 {
				v.hours[hour].pageViews++
			}
		default:
			// Assets, and the search API, which only the site's JavaScript
			// calls.
			v.assets++
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading log: %w", err)
	}
	return nil
}

// Day returns the summary of everything added.
func (s *Summarizer) Day() *Day {
	day := &Day{
		Date:            s.date,
		Version:         Version,
		BotPages:        make(map[string]*BotPageTotals),
		Bots:            make(map[string]int),
		Browsers:        make(map[string]int),
		Cache:           s.cache,
		Devices:         make(map[string]int),
		Feeds:           make(map[string]*FeedTotals),
		Kinds:           make(map[string]*KindTotals, len(Kinds)),
		Locations:       make(map[string]*LocationTotals),
		Missing:         make(map[string]*MissingTotals),
		Pages:           make(map[string]*PageTotals),
		PagesPerVisitor: make(map[string]int),
		Referrers:       make(map[string]*PageViewTotals),
		Systems:         make(map[string]int),
		TTFB:            TTFBPercentiles{P50: s.ttfbPercentile(0.5), P95: s.ttfbPercentile(0.95), P99: s.ttfbPercentile(0.99)},
		Types:           s.types,
		Unverified:      make(map[string]*PageViewTotals),
	}
	for _, kind := range Kinds {
		day.Kinds[kind] = &KindTotals{HourlyPageViews: make([]int, 24), HourlyVisitors: make([]int, 24)}
	}

	for _, v := range s.visitors {
		kind := v.kind()

		totals := day.Kinds[kind]
		totals.Visitors++
		totals.Requests += v.requests
		totals.Bytes += v.bytes
		var pageViews int
		for _, views := range v.pages {
			pageViews += views
		}
		totals.PageViews += pageViews
		for hour, hourly := range v.hours {
			totals.HourlyPageViews[hour] += hourly.pageViews
			if hourly.requests > 0 {
				totals.HourlyVisitors[hour]++
			}
		}
		for status, requests := range v.statuses {
			add(&totals.Statuses, status, requests)
		}
		for location, requests := range v.locations {
			totals := entry(day.Locations, location)
			totals.Requests += requests
			if kind == KindHuman {
				totals.Humans++
			}
		}
		for missingPath, requests := range v.missing {
			totals := entry(day.Missing, missingPath)
			totals.Requests += requests
			totals.Visitors++
			if kind == KindHuman {
				totals.Humans++
			}
		}

		switch kind {
		case KindBot:
			name := agentName(v.userAgent)
			day.Bots[name] += v.requests
			for pagePath, views := range v.pages {
				page := entry(day.BotPages, pagePath)
				page.Views += views
				add(&page.Bots, name, views)
			}

		case KindHuman:
			day.addHuman(v)

		case KindUnverified:
			for pagePath, views := range v.pages {
				entry(day.BotPages, pagePath).Unverified += views
			}
			reason := entry(day.Unverified, strings.Join(v.failedChecks(), "+"))
			reason.Views += pageViews
			reason.Visitors++
		}

		for feedPath, fetches := range v.feedFetches {
			feed := day.Feeds[feedPath]
			if feed == nil {
				feed = &FeedTotals{}
				day.Feeds[feedPath] = feed
			}
			feed.Fetches += fetches

			if kind != KindFeed {
				continue
			}
			if subscribers, ok := v.subscribers[feedPath]; ok {
				if feed.Subscribers == nil {
					feed.Subscribers = make(map[string]int)
				}
				name := agentName(v.userAgent)
				feed.Subscribers[name] = max(feed.Subscribers[name], subscribers)
			} else {
				feed.Readers++
			}
		}
	}

	day.trim()
	return day
}

// hour returns which of the summary's hours a log line is in, or -1 if its
// time can't be read, and whether the line is in the summary at all.
func (s *Summarizer) hour(date, clock string) (int, bool) {
	if s.start.IsZero() {
		hour, err := strconv.Atoi(strings.SplitN(clock, ":", 2)[0])
		if err != nil || hour < 0 || hour >= 24 {
			hour = -1
		}
		return hour, date == s.date
	}

	t, err := time.Parse(time.DateTime, date+" "+clock)
	if err != nil || t.Before(s.start) || !t.Before(s.end) {
		return -1, false
	}
	hour := int(t.Sub(s.start) / time.Hour)
	if hour >= 24 {
		return -1, false
	}
	return hour, true
}

// addDelivery counts how CloudFront served a request.
func (s *Summarizer) addDelivery(result, ttfb string, bytes int64) {
	if !cacheResultRE.MatchString(result) {
		return
	}
	totals := s.cache[result]
	if totals == nil {
		totals = &CacheTotals{TTFB: make([]int, len(TTFBBounds)+1)}
		s.cache[result] = totals
	}
	totals.Bytes += bytes
	totals.Requests++

	if seconds, err := strconv.ParseFloat(ttfb, 64); err == nil && seconds >= 0 {
		ms := int(math.Round(seconds * 1000))
		s.ttfb[ms]++
		i, _ := slices.BinarySearch(TTFBBounds, ms)
		totals.TTFB[i]++
	}
}

func (s *Summarizer) addType(reqPath string, bytes int64) {
	var name string
	switch ext := strings.ToLower(strings.TrimPrefix(path.Ext(reqPath), ".")); {
	case strings.HasPrefix(reqPath, "/api/"):
		name = TypeAPI
	case isPagePath(reqPath):
		name = TypePage
	case extensionRE.MatchString(ext):
		name = ext
	default:
		name = TypeOther
	}
	totals := s.types[name]
	if totals == nil {
		totals = &TypeTotals{}
		s.types[name] = totals
	}
	totals.Bytes += bytes
	totals.Requests++
}

// ttfbPercentile is the time to first byte that a fraction of requests were
// no slower than.
func (s *Summarizer) ttfbPercentile(fraction float64) int {
	var total int
	for _, n := range s.ttfb {
		total += n
	}
	var seen int
	for _, ms := range slices.Sorted(maps.Keys(s.ttfb)) {
		seen += s.ttfb[ms]
		if float64(seen) >= fraction*float64(total) {
			return ms
		}
	}
	return 0
}

// addHuman adds what's only kept about humans.
func (d *Day) addHuman(v *visitor) {
	for pagePath, views := range v.pages {
		page := entry(d.Pages, pagePath)
		page.Views += views
		page.Visitors++
	}
	d.PagesPerVisitor[pagesRange(len(v.pages))]++

	referrers := make(map[string]int)
	for key, views := range v.referrers {
		add(&d.Pages[key.page].Referrers, key.referrer, views)
		referrers[key.referrer] += views
	}
	for referrer, views := range referrers {
		totals := entry(d.Referrers, referrer)
		totals.Views += views
		totals.Visitors++
	}

	d.Browsers[browserName(v.userAgent)]++
	d.Devices[deviceName(v.userAgent)]++
	d.Systems[systemName(v.userAgent)]++
}

// trim drops the long tail of everything, and values that too few visitors
// sent.
func (d *Day) trim() {
	mostFirst := func(a, b int) int { return cmp.Compare(b, a) }

	maps.DeleteFunc(d.Referrers, func(referrer string, totals *PageViewTotals) bool {
		return totals.Visitors < minVisitors && referrer != ReferrerNone && referrer != ReferrerSelf
	})
	d.Referrers = topN(d.Referrers, maxReferrers, func(a, b *PageViewTotals) int { return cmp.Compare(b.Views, a.Views) })
	for _, page := range d.Pages {
		maps.DeleteFunc(page.Referrers, func(referrer string, _ int) bool { return d.Referrers[referrer] == nil })
		page.Referrers = topN(page.Referrers, maxPageReferrers, mostFirst)
		if len(page.Referrers) == 0 {
			page.Referrers = nil
		}
	}

	maps.DeleteFunc(d.Missing, func(_ string, totals *MissingTotals) bool { return totals.Visitors < minVisitors })
	d.Missing = topN(d.Missing, maxMissing, func(a, b *MissingTotals) int {
		return cmp.Or(cmp.Compare(b.Humans, a.Humans), cmp.Compare(b.Requests, a.Requests))
	})

	d.BotPages = topN(d.BotPages, maxBotPages, func(a, b *BotPageTotals) int {
		return cmp.Compare(b.Views+b.Unverified, a.Views+a.Unverified)
	})
	for _, page := range d.BotPages {
		page.Bots = topN(page.Bots, maxPageBots, mostFirst)
	}

	d.Bots = topN(d.Bots, maxBots, mostFirst)
	d.Pages = topN(d.Pages, maxPages, func(a, b *PageTotals) int {
		return cmp.Or(cmp.Compare(b.Visitors, a.Visitors), cmp.Compare(b.Views, a.Views))
	})
}

// pagesRange is the range of Day.PagesPerVisitor that a number of pages is in.
func pagesRange(n int) string {
	switch {
	case n <= 2:
		return strconv.Itoa(n)
	case n <= 5:
		return "3-5"
	case n <= 10:
		return "6-10"
	default:
		return "11+"
	}
}

// kind classifies a visitor from everything it did during the day.
func (v *visitor) kind() string {
	browser := isBrowser(v.userAgent)
	switch {
	case browser && v.isHuman():
		return KindHuman
	case feedReaderRE.MatchString(v.userAgent):
		return KindFeed
	case !browser:
		return KindBot
	default:
		return KindUnverified
	}
}

// isHuman returns whether a browser behaved like one a person is using: it
// viewed a page, loaded something a page refers to (an asset, or the search
// API), connected over HTTP/2 or HTTP/3 like every current browser does, and
// didn't view more pages than a person would read in a day.
//
// Scrapers that send a browser's user agent rarely load assets or use HTTP/2,
// so this errs on the side of undercounting people. Someone whose browser had
// every asset of the pages they read cached isn't counted.
func (v *visitor) isHuman() bool {
	return len(v.failedChecks()) == 0
}

// failedChecks are the checks for being human that a browser failed.
func (v *visitor) failedChecks() []string {
	var failed []string
	if v.assets == 0 {
		failed = append(failed, checkNoAssets)
	}
	if len(v.pages) == 0 {
		failed = append(failed, checkNoPages)
	}
	if !v.modern {
		failed = append(failed, checkOldHTTP)
	}
	if len(v.pages) > maxHumanPages {
		failed = append(failed, checkTooMany)
	}
	return failed
}

var (
	browserRE = regexp.MustCompile(`^Mozilla/5\.0 \(.*\b(?:Chrome|Firefox|Safari|Edg|OPR)/\d`)

	// botRE matches clients that send a browser-like user agent but say what
	// they are in it, like "Mozilla/5.0 (compatible; Googlebot/2.1; ...)".
	botRE = regexp.MustCompile(`(?i)bot\b|bot/|crawl|spider|slurp|scrap|fetch|preview|headless|monitor|lighthouse|compatible;|python|curl|wget|http-?client|okhttp|axios|java/|gptbot|claude|perplexity|anthropic|facebookexternalhit|whatsapp|telegram|discord|mastodon|akkoma|misskey|pleroma|bluesky|embedly`)

	feedReaderRE = regexp.MustCompile(`(?i)feed|rss|reader|subscribers?\b|miniflux|netnewswire|newsboat|nextcloud-news|liferea|tt-rss|selfoss|readwise|reeder|yarr\b`)

	subscribersRE = regexp.MustCompile(`(?i)(\d+)\s+subscribers?\b`)

	// Names of feed aggregators to look for anywhere in a user agent, since
	// some like The Old Reader don't lead with theirs.
	aggregatorRE = regexp.MustCompile(`(?i)\b(feedly|inoreader|feedbin|newsblur|theoldreader|bazqux|feedspot|netvibes|flipboard|superfeedr|feedwrangler|newsify)\b`)

	aggregatorNames = map[string]string{
		"bazqux":       "BazQux",
		"feedbin":      "Feedbin",
		"feedly":       "Feedly",
		"feedspot":     "Feedspot",
		"feedwrangler": "Feed Wrangler",
		"flipboard":    "Flipboard",
		"inoreader":    "Inoreader",
		"netvibes":     "Netvibes",
		"newsblur":     "NewsBlur",
		"newsify":      "Newsify",
		"superfeedr":   "Superfeedr",
		"theoldreader": "The Old Reader",
	}

	// botNameRE finds a bot's name, like "Googlebot" or "AhrefsBot".
	botNameRE = regexp.MustCompile(`([A-Za-z][\w.-]*?(?:bot|Bot|BOT|crawler|Crawler|spider|Spider))\b`)

	// compatibleRE finds the name in "(compatible; meta-webindexer/1.1 ...",
	// which some crawlers put after a full browser user agent.
	compatibleRE = regexp.MustCompile(`\(compatible;\s*([A-Za-z][\w.-]*)`)

	productRE = regexp.MustCompile(`([A-Za-z][\w.-]*)/\S`)

	// browserProducts are the products in browsers' user agents, which aren't
	// useful names for a client pretending to be one.
	browserProducts = []string{
		"AppleWebKit", "Chrome", "CriOS", "Edg", "EdgiOS", "Firefox", "FxiOS", "Gecko",
		"Mobile", "Mozilla", "OPR", "Safari", "SamsungBrowser", "Version",
	}

	// agentNameRE is what a name has to look like to be kept. User agents
	// are sent by clients, so this keeps anything else out of the summaries,
	// which are public.
	agentNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,39}$`)

	// agentIDRE matches an ID at the end of a name, like the account in
	// "amazon-Quick-on-behalf-of-44c384ef", which is dropped so that names
	// don't identify anyone.
	agentIDRE = regexp.MustCompile(`[-_.:]?[0-9a-fA-F]{8,}$`)

	cacheResultRE  = regexp.MustCompile(`^[A-Za-z]{1,40}$`)
	edgeLocationRE = regexp.MustCompile(`^[A-Z]{3}`)
	extensionRE    = regexp.MustCompile(`^[a-z0-9]{1,11}$`)
	hostnameRE     = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)+$`)
	statusRE       = regexp.MustCompile(`^[0-9]{3}$`)

	// missingPathRE is what a missing path has to look like to be kept. It
	// leaves out anything encoded, and characters like "@".
	missingPathRE = regexp.MustCompile(`^/[A-Za-z0-9/._~-]{0,199}$`)

	// browserVersionREs find a browser's name and major version. Most
	// browsers also say they're Chrome or Safari, so those are looked for
	// last.
	browserVersionREs = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"Edge", regexp.MustCompile(`\bEdg(?:A|iOS)?/(\d{1,3})\b`)},
		{"Opera", regexp.MustCompile(`\bOPR/(\d{1,3})\b`)},
		{"Samsung Internet", regexp.MustCompile(`\bSamsungBrowser/(\d{1,3})\b`)},
		{"Firefox", regexp.MustCompile(`\b(?:Firefox|FxiOS)/(\d{1,3})\b`)},
		{"Chrome", regexp.MustCompile(`\b(?:Chrome|CriOS)/(\d{1,3})\b`)},
		{"Safari", regexp.MustCompile(`\bVersion/(\d{1,3})\b.* Safari/`)},
	}
)

// browserName is a browser's name and major version, like "Firefox 150".
func browserName(userAgent string) string {
	for _, browser := range browserVersionREs {
		if m := browser.re.FindStringSubmatch(userAgent); m != nil {
			return browser.name + " " + m[1]
		}
	}
	return "Other"
}

// deviceName is the type of device a browser says it's on.
func deviceName(userAgent string) string {
	switch {
	case strings.Contains(userAgent, "iPad"),
		strings.Contains(userAgent, "Android") && !strings.Contains(userAgent, "Mobile"):
		return "tablet"
	case strings.Contains(userAgent, "iPhone"), strings.Contains(userAgent, "Mobile"):
		return "phone"
	default:
		return "desktop"
	}
}

// systemName is the operating system a browser says it's on.
func systemName(userAgent string) string {
	for _, system := range []struct{ substr, name string }{
		{"iPhone", "iOS"},
		{"iPad", "iOS"},
		{"Android", "Android"},
		{"CrOS", "ChromeOS"},
		{"Macintosh", "macOS"},
		{"Windows", "Windows"},
		{"Linux", "Linux"},
	} {
		if strings.Contains(userAgent, system.substr) {
			return system.name
		}
	}
	return "Other"
}

// siteHosts are this site's own hostnames, not including "www.".
var siteHosts = []string{"brandur.org"}

// referrerName is the hostname of a referrer without "www.", or ReferrerNone
// or ReferrerSelf. It's empty for one that isn't a public hostname. The rest
// of the URL is never kept since it could have something private in it.
func referrerName(referrer string) string {
	if referrer == "" || referrer == "-" {
		return ReferrerNone
	}
	u, err := url.Parse(referrer)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if slices.Contains(siteHosts, host) {
		return ReferrerSelf
	}
	if _, err := netip.ParseAddr(host); err == nil || len(host) > 100 || !hostnameRE.MatchString(host) {
		return ""
	}
	return host
}

// add adds n to a key of a map that's made when it's first needed.
func add[K comparable](m *map[K]int, key K, n int) {
	if *m == nil {
		*m = make(map[K]int)
	}
	(*m)[key] += n
}

func increment[K comparable](m *map[K]int, key K) { add(m, key, 1) }

// entry is the totals for a key, added to the map if they're not there yet.
func entry[V any](m map[string]*V, key string) *V {
	totals, ok := m[key]
	if !ok {
		totals = new(V)
		m[key] = totals
	}
	return totals
}

func isBrowser(userAgent string) bool {
	return browserRE.MatchString(userAgent) && !botRE.MatchString(userAgent)
}

// agentName is a short name for a bot or feed reader, like "Googlebot",
// "Feedly", or "curl".
func agentName(userAgent string) string {
	if userAgent == "" || userAgent == "-" {
		return "No user agent"
	}
	if m := aggregatorRE.FindStringSubmatch(userAgent); m != nil {
		return aggregatorNames[strings.ToLower(m[1])]
	}

	// The bot's own name, or what it says it's compatible with, or the first
	// product that isn't part of a browser's user agent. A product token
	// followed by no version, like "Zapier", is taken whole.
	name := browserUserAgentName
	if m := botNameRE.FindStringSubmatch(userAgent); m != nil {
		name = m[1]
	} else if m := compatibleRE.FindStringSubmatch(userAgent); m != nil && m[1] != "MSIE" {
		name = m[1]
	} else if product, ok := firstNonBrowserProduct(userAgent); ok {
		name = product
	} else if !strings.HasPrefix(userAgent, "Mozilla/") {
		name, _, _ = strings.Cut(userAgent, " ")
	}
	if trimmed := agentIDRE.ReplaceAllString(name, ""); trimmed != "" {
		name = trimmed
	}
	if !agentNameRE.MatchString(name) && name != browserUserAgentName {
		return "Other"
	}
	return name
}

// browserUserAgentName names a bot that sends a browser's user agent with
// nothing else to go by, like a headless browser would.
const browserUserAgentName = "Browser user agent"

func firstNonBrowserProduct(userAgent string) (string, bool) {
	for _, m := range productRE.FindAllStringSubmatch(userAgent, -1) {
		if !slices.Contains(browserProducts, m[1]) {
			return m[1], true
		}
	}
	return "", false
}

// decodeUserAgent undoes CloudFront's URL encoding of user agents, which is
// sometimes applied twice.
func decodeUserAgent(userAgent string) string {
	for range 2 {
		if !strings.Contains(userAgent, "%") {
			break
		}
		decoded, err := url.PathUnescape(userAgent)
		if err != nil {
			break
		}
		userAgent = decoded
	}
	return userAgent
}

func reportedSubscribers(userAgent string) (int, bool) {
	m := subscribersRE.FindStringSubmatch(userAgent)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

func isFeedPath(reqPath string) bool {
	return strings.HasSuffix(reqPath, ".atom")
}

// isPagePath returns whether a path is a page rather than an asset. Pages
// have no extension, except for an occasional explicit ".html".
func isPagePath(reqPath string) bool {
	if strings.HasPrefix(reqPath, "/api/") {
		return false
	}
	ext := path.Ext(reqPath)
	return ext == "" || ext == ".html"
}

// normalizePagePath makes paths for the same page the same, like
// "/about/" and "/about", or "/" and "/index.html".
func normalizePagePath(reqPath string) string {
	reqPath = strings.TrimSuffix(reqPath, "index.html")
	reqPath = strings.TrimSuffix(reqPath, ".html")
	if len(reqPath) > 1 {
		reqPath = strings.TrimRight(reqPath, "/")
	}
	if reqPath == "" {
		reqPath = "/"
	}
	return reqPath
}

// topN keeps the n entries of m that sort first by compare, breaking ties by
// key.
func topN[V any](m map[string]V, n int, compare func(a, b V) int) map[string]V {
	if len(m) <= n {
		return m
	}
	keys := slices.SortedFunc(maps.Keys(m), func(a, b string) int {
		return cmp.Or(compare(m[a], m[b]), strings.Compare(a, b))
	})
	top := make(map[string]V, n)
	for _, key := range keys[:n] {
		top[key] = m[key]
	}
	return top
}
