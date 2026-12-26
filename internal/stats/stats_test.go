package stats

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	testBrowserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36"
	testDate      = "2026-12-23"
)

// testHeader is the header of a CloudFront standard log.
const testHeader = "#Version: 1.0\n#Fields: date time x-edge-location sc-bytes c-ip cs-method cs(Host) cs-uri-stem sc-status cs(Referer) cs(User-Agent) cs-uri-query cs(Cookie) x-edge-result-type x-edge-request-id x-host-header cs-protocol cs-bytes time-taken x-forwarded-for ssl-protocol ssl-cipher x-edge-response-result-type cs-protocol-version fle-status fle-encrypted-fields c-port time-to-first-byte x-edge-detailed-result-type sc-content-type sc-content-len sc-range-start sc-range-end\n"

type testRequest struct {
	cache     string
	date      string
	ip        string
	location  string
	path      string
	protocol  string
	referrer  string
	status    string
	time      string
	ttfb      string
	userAgent string
}

// testLog renders requests as a CloudFront standard log, encoding user
// agents the way CloudFront does.
func testLog(requests ...testRequest) string {
	var sb strings.Builder
	sb.WriteString(testHeader)
	for _, r := range requests {
		values := make([]string, 33)
		for i := range values {
			values[i] = "-"
		}
		values[0] = cmpOr(r.date, testDate)
		values[1] = cmpOr(r.time, "12:00:00")
		values[2] = cmpOr(r.location, "SEA900-P1")
		values[3] = "1000"
		values[4] = cmpOr(r.ip, "192.0.2.1")
		values[7] = r.path
		values[8] = cmpOr(r.status, "200")
		values[9] = cmpOr(r.referrer, "-")
		values[10] = strings.ReplaceAll(cmpOr(r.userAgent, testBrowserUA), " ", "%20")
		values[13] = cmpOr(r.cache, "Hit")
		values[23] = cmpOr(r.protocol, "HTTP/2.0")
		values[27] = cmpOr(r.ttfb, "0.002")
		sb.WriteString(strings.Join(values, "\t") + "\n")
	}
	return sb.String()
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func summarize(t *testing.T, requests ...testRequest) *Day {
	t.Helper()
	s := NewSummarizer(testDate)
	require.NoError(t, s.AddLog(strings.NewReader(testLog(requests...))))
	return s.Day()
}

func visitors(day *Day) map[string]int {
	counts := make(map[string]int)
	for kind, totals := range day.Kinds {
		counts[kind] = totals.Visitors
	}
	return counts
}

func TestSummarizerKinds(t *testing.T) {
	t.Parallel()

	day := summarize(t,
		// A human: a page, then its stylesheet, over HTTP/2.
		testRequest{ip: "192.0.2.1", path: "/"},
		testRequest{ip: "192.0.2.1", path: "/assets/tailwind.min.css"},
		testRequest{ip: "192.0.2.1", path: "/fragments/shiki"},

		// The same user agent from another IP is another visitor, but it
		// didn't load anything a page uses.
		testRequest{ip: "192.0.2.2", path: "/"},

		// Loads assets, but over HTTP/1.1, which no current browser uses.
		testRequest{ip: "192.0.2.3", path: "/", protocol: "HTTP/1.1"},
		testRequest{ip: "192.0.2.3", path: "/assets/tailwind.min.css", protocol: "HTTP/1.1"},

		testRequest{ip: "192.0.2.4", path: "/", userAgent: "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"},
		testRequest{ip: "192.0.2.5", path: "/articles.atom", userAgent: "python-requests/2.32.5"},

		testRequest{ip: "192.0.2.6", path: "/articles.atom", userAgent: "Feedly/1.0 (+http://www.feedly.com/fetcher.html; 800 subscribers; )"},
		testRequest{ip: "192.0.2.6", path: "/articles.atom", userAgent: "Feedly/1.0 (+http://www.feedly.com/fetcher.html; 805 subscribers; )"},
		testRequest{ip: "192.0.2.7", path: "/articles.atom", userAgent: "NetNewsWire (RSS Reader; https://netnewswire.com/)"},
		testRequest{ip: "192.0.2.7", path: "/articles.atom", userAgent: "NetNewsWire (RSS Reader; https://netnewswire.com/)", status: "304"},

		// Another day's requests are ignored.
		testRequest{date: "2026-12-22", ip: "192.0.2.8", path: "/"},
	)

	require.Equal(t, map[string]int{
		KindBot:        2,
		KindFeed:       3,
		KindHuman:      1,
		KindUnverified: 2,
	}, visitors(day))

	require.Equal(t, &KindTotals{
		Bytes: 3000, PageViews: 2, Requests: 3, Visitors: 1,
		HourlyPageViews: hourly(12, 2), HourlyVisitors: hourly(12, 1),
		Statuses: map[string]int{"200": 3},
	}, day.Kinds[KindHuman])
	require.Equal(t, map[string]*PageTotals{
		"/":                {Referrers: map[string]int{ReferrerNone: 1}, Views: 1, Visitors: 1},
		"/fragments/shiki": {Referrers: map[string]int{ReferrerNone: 1}, Views: 1, Visitors: 1},
	}, day.Pages)
	require.Equal(t, map[string]int{"Googlebot": 1, "python-requests": 1}, day.Bots)

	// Scripts' fetches are counted, but they aren't readers. Feedly's
	// highest count of the day is kept.
	require.Equal(t, map[string]*FeedTotals{
		"/articles.atom": {Fetches: 5, Readers: 1, Subscribers: map[string]int{"Feedly": 805}},
	}, day.Feeds)
	require.Equal(t, 806, day.Feeds["/articles.atom"].EstimatedSubscribers())
}

func TestPeriodSummarizer(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 23, 22, 30, 0, 0, time.UTC)
	s := NewPeriodSummarizer(start, start.Add(3*time.Hour))
	require.NoError(t, s.AddLog(strings.NewReader(testLog(
		testRequest{time: "22:29:59", path: "/before"},
		testRequest{time: "22:30:00", path: "/first"},
		testRequest{time: "23:29:59", path: "/first"},
		testRequest{time: "23:30:00", path: "/assets/tailwind.min.css"},
		testRequest{date: "2026-12-24", time: "01:29:59", path: "/last"},
		testRequest{date: "2026-12-24", time: "01:30:00", path: "/after"},
		testRequest{time: "-", path: "/no-time"},
	))))

	day := s.Day()
	require.Equal(t, testDate, day.Date)
	require.Equal(t, 1, day.Kinds[KindHuman].Visitors)
	require.Equal(t, 3, day.Kinds[KindHuman].PageViews)
	require.Equal(t, []int{2, 0, 1, 0}, day.Kinds[KindHuman].HourlyPageViews[:4])
	require.Equal(t, []int{1, 1, 1, 0}, day.Kinds[KindHuman].HourlyVisitors[:4])
}

func TestSummarizerCrawlingBrowserIsUnverified(t *testing.T) {
	t.Parallel()

	requests := make([]testRequest, 0, maxHumanPages+2)
	requests = append(requests, testRequest{path: "/assets/tailwind.min.css"})
	for i := range maxHumanPages + 1 {
		requests = append(requests, testRequest{path: fmt.Sprintf("/page-%d", i)})
	}
	require.Equal(t, 1, visitors(summarize(t, requests...))[KindUnverified])

	require.Equal(t, 1, visitors(summarize(t, requests[:maxHumanPages+1]...))[KindHuman])
}

func TestSummarizerFailedRequestsArentEvidence(t *testing.T) {
	t.Parallel()

	// A browser that only got a 404 for an asset hasn't shown that it loads
	// a page's assets.
	day := summarize(t,
		testRequest{path: "/"},
		testRequest{path: "/wp-login.php", status: "404"},
	)
	require.Equal(t, 1, visitors(day)[KindUnverified])
}

func TestSummarizerFieldsFromHeader(t *testing.T) {
	t.Parallel()

	// Fields in an unusual order are found by their names in the header.
	s := NewSummarizer(testDate)
	require.NoError(t, s.AddLog(strings.NewReader(
		"#Fields: cs-uri-stem c-ip date cs(User-Agent) sc-status sc-bytes cs-protocol-version\n"+
			"/\t192.0.2.1\t"+testDate+"\tcurl/8.0\t200\t10\tHTTP/1.1\n",
	)))
	day := s.Day()
	require.Equal(t, &KindTotals{
		Bytes: 10, PageViews: 1, Requests: 1, Visitors: 1,
		HourlyPageViews: hourly(0, 0), HourlyVisitors: hourly(0, 0),
		Statuses: map[string]int{"200": 1},
	}, day.Kinds[KindBot])

	// Fields that a log doesn't have are left out.
	require.Empty(t, day.Cache)
	require.Empty(t, day.Locations)
	require.Equal(t, map[string]int{"curl": 1}, day.Bots)
}

func TestSummarizerKeepsTopPages(t *testing.T) {
	t.Parallel()

	requests := make([]testRequest, 0, 3*(maxPages+10))
	for i := range maxPages + 10 {
		ip := fmt.Sprintf("10.0.%d.%d", i/250, i%250)
		requests = append(requests,
			testRequest{ip: ip, path: "/assets/tailwind.min.css"},
			testRequest{ip: ip, path: fmt.Sprintf("/page-%03d", i)},
			testRequest{ip: ip, path: "/popular"},
		)
	}
	day := summarize(t, requests...)
	require.Len(t, day.Pages, maxPages)
	require.Equal(t, maxPages+10, day.Pages["/popular"].Visitors)
}

// hourly is an hourly count with n in one hour.
func hourly(hour, n int) []int {
	counts := make([]int, 24)
	counts[hour] = n
	return counts
}

func TestSummarizerDetails(t *testing.T) {
	t.Parallel()

	const (
		googlebotUA = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
		iPhoneUA    = "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"
	)
	day := summarize(t,
		// Two humans from Hacker News, and one of them from somewhere only
		// they came from.
		testRequest{ip: "192.0.2.1", path: "/a", referrer: "https://news.ycombinator.com/item?id=1", time: "06:59:59"},
		testRequest{ip: "192.0.2.1", path: "/b", referrer: "https://www.brandur.org/a", time: "07:00:00"},
		testRequest{ip: "192.0.2.1", path: "/a", referrer: "https://intranet.example.com/secret"},
		testRequest{ip: "192.0.2.1", path: "/photo.JPG", cache: "Miss", ttfb: "0.250"},
		testRequest{ip: "192.0.2.2", path: "/a", referrer: "https://news.ycombinator.com/", userAgent: iPhoneUA, location: "FRA60-P2"},
		testRequest{ip: "192.0.2.2", path: "/style.css", userAgent: iPhoneUA, location: "FRA60-P2"},

		// Paths asked for by one visitor or that look odd aren't kept.
		testRequest{ip: "192.0.2.1", path: "/gone.png", status: "404", cache: "Error"},
		testRequest{ip: "192.0.2.3", path: "/gone.png", status: "404", cache: "Error", userAgent: googlebotUA},
		testRequest{ip: "192.0.2.3", path: "/only-me", status: "404", cache: "Error", userAgent: googlebotUA},
		testRequest{ip: "192.0.2.1", path: "/me@example.com", status: "404", cache: "Error"},
		testRequest{ip: "192.0.2.3", path: "/me@example.com", status: "404", cache: "Error", userAgent: googlebotUA},

		testRequest{ip: "192.0.2.3", path: "/a", userAgent: googlebotUA},
		testRequest{ip: "192.0.2.4", path: "/a", protocol: "HTTP/1.1"},
	)

	require.Equal(t, Version, day.Version)
	require.Equal(t, map[string]*PageViewTotals{
		"news.ycombinator.com": {Views: 2, Visitors: 2},
		ReferrerSelf:           {Views: 1, Visitors: 1},
	}, day.Referrers)
	require.Equal(t, map[string]int{"news.ycombinator.com": 2}, day.Pages["/a"].Referrers)
	require.Equal(t, map[string]*BotPageTotals{
		"/a": {Bots: map[string]int{"Googlebot": 1}, Unverified: 1, Views: 1},
	}, day.BotPages)
	require.Equal(t, map[string]*PageViewTotals{"no_assets+old_http": {Views: 1, Visitors: 1}}, day.Unverified)
	require.Equal(t, map[string]*MissingTotals{"/gone.png": {Humans: 1, Requests: 2, Visitors: 2}}, day.Missing)

	require.Equal(t, map[string]int{"Chrome 150": 1, "Safari 19": 1}, day.Browsers)
	require.Equal(t, map[string]int{"desktop": 1, "phone": 1}, day.Devices)
	require.Equal(t, map[string]int{"macOS": 1, "iOS": 1}, day.Systems)
	require.Equal(t, map[string]int{"1": 1, "2": 1}, day.PagesPerVisitor)
	require.Equal(t, 1, day.Kinds[KindHuman].HourlyPageViews[6])
	require.Equal(t, 1, day.Kinds[KindHuman].HourlyPageViews[7])

	require.Equal(t, map[string]*LocationTotals{
		"FRA": {Humans: 1, Requests: 2},
		"SEA": {Humans: 1, Requests: 11},
	}, day.Locations)

	require.Equal(t, 1, day.Cache["Miss"].Requests)
	require.Equal(t, int64(1000), day.Cache["Miss"].Bytes)
	require.Equal(t, 1, day.Cache["Miss"].TTFB[slices.Index(TTFBBounds, 300)])
	require.Equal(t, TTFBPercentiles{P50: 2, P95: 250, P99: 250}, day.TTFB)
	require.Equal(t, map[string]*TypeTotals{
		TypePage: {Bytes: 6000, Requests: 6},
		"css":    {Bytes: 1000, Requests: 1},
		"jpg":    {Bytes: 1000, Requests: 1},
	}, day.Types)
}

func TestReferrerName(t *testing.T) {
	t.Parallel()

	for referrer, expected := range map[string]string{
		"-":                                ReferrerNone,
		"https://brandur.org/articles":     ReferrerSelf,
		"https://www.google.com/":          "google.com",
		"https://user:pass@example.com/?q": "example.com",
		"android-app://com.slack/":         "com.slack",
		"http://192.0.2.1/":                "",
		"http://localhost:5000/":           "",
		"https://<script>/":                "",
	} {
		require.Equal(t, expected, referrerName(referrer), "referrer: %q", referrer)
	}
}

func TestAgentName(t *testing.T) {
	t.Parallel()

	for userAgent, expected := range map[string]string{
		"":  "No user agent",
		"-": "No user agent",
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                                                                                                             "Googlebot",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36 (compatible; meta-webindexer/1.1 (+https://developers.fb.com))": "meta-webindexer",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/150.0.0.0 Safari/537.36":                                                                        "HeadlessChrome",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)": browserUserAgentName,
		"Mozilla/5.0":                           browserUserAgentName,
		"curl/8.7.1":                            "curl",
		"Zapier":                                "Zapier",
		"Feedbin feed-id:123 - 281 subscribers": "Feedbin",
		"Mozilla/5.0 (compatible; theoldreader.com; support@theoldreader.com; 34 subscribers)": "The Old Reader",
		"NewsBlur Feed Fetcher - 101 subscribers - https://www.newsblur.com/site/1":            "NewsBlur",
		"amazon-Quick-on-behalf-of-44c384ef":                                                   "amazon-Quick-on-behalf-of",
		"<script>alert(1)</script>":                                                            "Other",
	} {
		require.Equal(t, expected, agentName(userAgent), "user agent: %q", userAgent)
	}
}

func TestDecodeUserAgent(t *testing.T) {
	t.Parallel()

	require.Equal(t, "Mozilla/5.0 (X11)", decodeUserAgent("Mozilla/5.0%20(X11)"))
	require.Equal(t, "Mozilla/5.0 (X11)", decodeUserAgent("Mozilla/5.0%2520(X11)"))
	require.Equal(t, "100%", decodeUserAgent("100%"))
}

func TestNormalizePagePath(t *testing.T) {
	t.Parallel()

	for reqPath, expected := range map[string]string{
		"/":                 "/",
		"/index.html":       "/",
		"/about":            "/about",
		"/about/":           "/about",
		"/about.html":       "/about",
		"/atoms/index.html": "/atoms",
	} {
		require.Equal(t, expected, normalizePagePath(reqPath), "path: %q", reqPath)
	}
}

func TestReadWriteDay(t *testing.T) {
	t.Parallel()

	day := summarize(t,
		testRequest{path: "/"},
		testRequest{path: "/assets/tailwind.min.css"},
	)
	dayPath := filepath.Join(t.TempDir(), testDate+".json")
	require.NoError(t, WriteDay(dayPath, day))

	read, err := ReadDay(dayPath)
	require.NoError(t, err)
	require.Equal(t, day, read)
}
