package main

import "strings"

// Kinds of bot, shown after their names.
const (
	statsBotAIAssistant = "AI assistant"
	statsBotAICrawler   = "AI crawler"
	statsBotApp         = "app"
	statsBotArchive     = "archive"
	statsBotFeed        = "feed reader"
	statsBotMonitor     = "monitoring"
	statsBotPreview     = "link preview"
	statsBotScript      = "script"
	statsBotSearch      = "search"
	statsBotSEO         = "SEO"
)

// statsBotKinds are the kinds of bots that are well known. The names of the
// rest could be anything, so they're shown without one. AI assistants fetch
// a page because someone asked about it, where AI crawlers collect pages for
// training or an index.
var statsBotKinds = map[string]string{
	"ChatGPT-User":    statsBotAIAssistant,
	"Claude-User":     statsBotAIAssistant,
	"DuckAssistBot":   statsBotAIAssistant,
	"MistralAI-User":  statsBotAIAssistant,
	"Perplexity-User": statsBotAIAssistant,
	"claude-code":     statsBotAIAssistant,

	"Amazonbot":          statsBotAICrawler,
	"Bytespider":         statsBotAICrawler,
	"CCBot":              statsBotAICrawler,
	"Claude-SearchBot":   statsBotAICrawler,
	"ClaudeBot":          statsBotAICrawler,
	"GPTBot":             statsBotAICrawler,
	"OAI-SearchBot":      statsBotAICrawler,
	"PerplexityBot":      statsBotAICrawler,
	"meta-externalagent": statsBotAICrawler,
	"meta-webindexer":    statsBotAICrawler,

	"com.apple.WebKit.Networking": statsBotApp,
	"NetworkingExtension":         statsBotApp,
	"Thunderbird":                 statsBotApp,

	"archive.org_bot": statsBotArchive,

	"feeeed":  statsBotFeed,
	"ReadYou": statsBotFeed,
	"Vienna":  statsBotFeed,

	"UptimeRobot": statsBotMonitor,

	"Facebot":             statsBotPreview,
	"Slackbot":            statsBotPreview,
	"Twitterbot":          statsBotPreview,
	"facebookexternalhit": statsBotPreview,

	"Go-http-client":  statsBotScript,
	"HeadlessChrome":  statsBotScript,
	"Java":            statsBotScript,
	"PHP":             statsBotScript,
	"axios":           statsBotScript,
	"curl":            statsBotScript,
	"hackney":         statsBotScript,
	"okhttp":          statsBotScript,
	"node":            statsBotScript,
	"python-httpx":    statsBotScript,
	"python-requests": statsBotScript,

	"Applebot":     statsBotSearch,
	"Baiduspider":  statsBotSearch,
	"DuckDuckBot":  statsBotSearch,
	"Googlebot":    statsBotSearch,
	"GoogleOther":  statsBotSearch,
	"PetalBot":     statsBotSearch,
	"Qwantbot":     statsBotSearch,
	"SeznamBot":    statsBotSearch,
	"YandexBot":    statsBotSearch,
	"bingbot":      statsBotSearch,
	"coccocbot":    statsBotSearch,
	"kagi-fetcher": statsBotSearch,

	"AhrefsBot":             statsBotSEO,
	"Barkrowler":            statsBotSEO,
	"DataForSeoBot":         statsBotSEO,
	"DotBot":                statsBotSEO,
	"MJ12bot":               statsBotSEO,
	"SERankingBacklinksBot": statsBotSEO,
	"SemrushBot":            statsBotSEO,
}

// statsBotNames are clearer names for bots whose own could confuse.
var statsBotNames = map[string]string{
	"Browser user agent": "Incomplete browser user agent",
	"Mozlila":            "“Mozlila” (misspelled Mozilla)",
	"claude-code":        "Claude Code",
}

// statsReferrerNames are names for sites that link here, by hostname. A name
// can have many, which are counted together.
var statsReferrerNames = map[string]string{
	"baidu.com":            "Baidu",
	"bing.com":             "Bing",
	"bsky.app":             "Bluesky",
	"chatgpt.com":          "ChatGPT",
	"claude.ai":            "Claude",
	"com.linkedin.android": "LinkedIn",
	"com.reddit.frontpage": "Reddit",
	"com.slack":            "Slack",
	"duckduckgo.com":       "DuckDuckGo",
	"gemini.google.com":    "Gemini",
	"github.com":           "GitHub",
	"go.bsky.app":          "Bluesky",
	"hckrnews.com":         "Hacker News",
	"kagi.com":             "Kagi",
	"linkedin.com":         "LinkedIn",
	"lnkd.in":              "LinkedIn",
	"lobste.rs":            "Lobsters",
	"m.baidu.com":          "Baidu",
	"news.ycombinator.com": "Hacker News",
	"perplexity.ai":        "Perplexity",
	"search.brave.com":     "Brave Search",
	"t.co":                 "Twitter",
	"twitter.com":          "Twitter",
	"x.com":                "Twitter",
	"yandex.ru":            "Yandex",
}

func statsReferrerName(host string) string {
	if name, ok := statsReferrerNames[host]; ok {
		return name
	}
	switch {
	case host == "reddit.com" || strings.HasSuffix(host, ".reddit.com"):
		return "Reddit"
	case strings.HasPrefix(host, "google."):
		return "Google"
	}
	return host
}
