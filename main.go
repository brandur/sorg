package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/imageresize"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Main
//
//
//
//////////////////////////////////////////////////////////////////////////////

func main() {
	rootCmd := &cobra.Command{
		Use:   "sorg",
		Short: "Sorg is a static site generator",
		Long: strings.TrimSpace(`
Sorg is a static site generator for Brandur's personal
homepage and some of its adjacent functions. See the product
in action at https://brandur.org.`),
	}

	buildCommand := &cobra.Command{
		Use:   "build",
		Short: "Run a single build loop",
		Long: strings.TrimSpace(`
Starts the build loop that watches for local changes and runs
when they're detected. A webserver is started on PORT (default
5002).`),
		Run: func(_ *cobra.Command, _ []string) {
			requireImageToolsInCI()
			initAssetsPublished()
			builder.Build(builderConfig(), build)

			// Not part of the build itself because it reads every page, which
			// the development loop shouldn't do after each change.
			if err := checkThirdParty(conf.TargetDir); err != nil {
				fmt.Fprintf(os.Stderr, "Pages must not load anything from other domains:\n\n%v\n\n"+
					"Serve it from this site instead. If a page above no longer exists, run `make clean`.\n", err)
				os.Exit(1)
			}
		},
	}
	rootCmd.AddCommand(buildCommand)

	loopCommand := &cobra.Command{
		Use:   "loop",
		Short: "Start build and serve loop",
		Long: strings.TrimSpace(`
Runs the build loop one time and places the result in TARGET_DIR
(default ./public/).`),
		Run: func(_ *cobra.Command, _ []string) {
			// The loop is for local development, so it shows drafts unless
			// told otherwise, reloads open pages after each rebuild, and
			// serves unminified CSS.
			if os.Getenv("DRAFTS") == "" {
				conf.Drafts = true
			}
			conf.LocalDev = true

			initAssetsPublished()
			if conf.PhotoBackfill {
				startAssetBackfill()
			}
			if conf.SearchIndexOnBuild {
				startSearchIndexOnBuild()
			}
			builder.BuildLoop(builderConfig(), build)
		},
	}
	rootCmd.AddCommand(loopCommand)

	var live bool
	var staging bool
	sendCommand := &cobra.Command{
		Use:   "send [source newsletter .md file]",
		Short: "Email a Nanoglyph or Passages newsletter",
		Long: strings.TrimSpace(`
Emails the Nanoglyph or Passages newsletter at the location given
as argument. Note that MAILGUN_API_KEY must be set in the
environment for this to work as it executes against the Mailgun
API.`),
		Args: cobra.ExactArgs(1),
		Run: func(_ *cobra.Command, args []string) {
			c := &builder.Context{
				Forced: true, // bypasses some cache checks that won't work with this minimal context
				Log:    getLog(),
			}
			sendNewsletter(c, args[0], live, staging)
		},
	}
	sendCommand.Flags().BoolVar(&live, "live", false,
		"Send to list (as opposed to dry run)")
	sendCommand.Flags().BoolVar(&staging, "staging", false,
		"Send to staging list (as opposed to dry run)")
	rootCmd.AddCommand(sendCommand)

	var dryRun bool
	searchIndexCommand := &cobra.Command{
		Use:   "search-index",
		Short: "Sync site content to Turbopuffer for search",
		Long: strings.TrimSpace(`
Reads the search documents produced by the last build (see
SEARCH_DOCUMENTS_DIR) and syncs them to a Turbopuffer namespace,
upserting new or changed documents and deleting removed ones.
Requires TURBOPUFFER_API_KEY with write access. Run a build first.`),
		Run: func(_ *cobra.Command, _ []string) {
			if err := searchIndex(dryRun); err != nil {
				fmt.Fprintf(os.Stderr, "Error indexing: %v\n", err)
				os.Exit(1)
			}
		},
	}
	searchIndexCommand.Flags().BoolVar(&dryRun, "dry-run", false,
		"Report what would change without writing anything")
	rootCmd.AddCommand(searchIndexCommand)

	var searchPort int
	searchServeCommand := &cobra.Command{
		Use:   "search-serve",
		Short: "Serve the search API locally",
		Long: strings.TrimSpace(`
Serves the search API (the same handler that runs in Lambda in
production) for local development. Run the site with
SEARCH_API_URL=http://localhost:5003/api to use it. Uses the read-only
TURBOPUFFER_READ_API_KEY, or falls back to TURBOPUFFER_API_KEY.`),
		Run: func(_ *cobra.Command, _ []string) {
			if err := searchServe(searchPort); err != nil {
				fmt.Fprintf(os.Stderr, "Error serving: %v\n", err)
				os.Exit(1)
			}
		},
	}
	searchServeCommand.Flags().IntVar(&searchPort, "port", 5003, "Port to listen on")
	rootCmd.AddCommand(searchServeCommand)

	var (
		statsDays        int
		statsLogPatterns bool
	)
	statsMissingCommand := &cobra.Command{
		Use:   "stats-missing",
		Short: "Print days whose stats need summarizing",
		Long: strings.TrimSpace(`
Prints each day in the last --days whose logs should all have arrived
but that has no summary in STATS_DIR yet, one per line. With
--log-patterns, prints patterns matching the names of the logs those
days need instead, so that only they're downloaded.`),
		Run: func(_ *cobra.Command, _ []string) {
			dates := statsMissingDays(conf.StatsDir, time.Now(), statsDays)
			if statsLogPatterns {
				dates = statsLogFilePatterns(dates)
			}
			for _, line := range dates {
				fmt.Println(line)
			}
		},
	}
	statsMissingCommand.Flags().IntVar(&statsDays, "days", 7, "How many days back to look")
	statsMissingCommand.Flags().BoolVar(&statsLogPatterns, "log-patterns", false,
		"Print patterns matching the logs to download instead of days")
	rootCmd.AddCommand(statsMissingCommand)

	var statsLogsDir string
	statsSummarizeCommand := &cobra.Command{
		Use:   "stats-summarize",
		Short: "Summarize CloudFront logs into STATS_DIR",
		Long: strings.TrimSpace(`
Summarizes the CloudFront standard logs in --logs-dir into a file in
STATS_DIR for each day that stats-missing prints. Days without logs
are skipped. Summaries are never rewritten, so delete one to redo it.`),
		Run: func(_ *cobra.Command, _ []string) {
			if err := statsSummarize(getLog(), conf.StatsDir, statsLogsDir, statsMissingDays(conf.StatsDir, time.Now(), statsDays)); err != nil {
				fmt.Fprintf(os.Stderr, "Error summarizing stats: %v\n", err)
				os.Exit(1)
			}
		},
	}
	statsSummarizeCommand.Flags().IntVar(&statsDays, "days", 7, "How many days back to look")
	statsSummarizeCommand.Flags().StringVar(&statsLogsDir, "logs-dir", "./tmp/logs", "Directory of downloaded logs")
	rootCmd.AddCommand(statsSummarizeCommand)

	var (
		statsNowHours    int
		statsNowLogHours bool
		statsNowLogsDir  string
		statsNowTime     string
	)
	statsNowCommand := &cobra.Command{
		Use:   "stats-now",
		Short: "Print traffic over the last few hours",
		Long: strings.TrimSpace(`
Prints humans and their page views over the last --hours, compared to
the same hours yesterday and a week ago, from the CloudFront standard
logs in --logs-dir. With --log-hours, prints the hours whose logs that
needs instead, as they're written in logs' names. Usually run through
"make stats-now", which downloads the logs.`),
		Run: func(_ *cobra.Command, _ []string) {
			if err := func() error {
				now, err := time.Parse(time.RFC3339, statsNowTime)
				if err != nil {
					return fmt.Errorf("error parsing --now: %w", err)
				}
				periods, err := statsNowPeriods(now, statsNowHours)
				if err != nil {
					return err
				}
				if statsNowLogHours {
					for _, hour := range statsPeriodLogHours(periods) {
						fmt.Println(hour)
					}
					return nil
				}
				return printStatsNow(os.Stdout, statsNowLogsDir, periods, time.Local) //nolint:gosmopolitan // only for the terminal it's run in
			}(); err != nil {
				fmt.Fprintf(os.Stderr, "Error getting current stats: %v\n", err)
				os.Exit(1)
			}
		},
	}
	statsNowCommand.Flags().IntVar(&statsNowHours, "hours", 6, "How many hours back to look, up to 24")
	statsNowCommand.Flags().BoolVar(&statsNowLogHours, "log-hours", false, "Print the hours to download logs for instead of stats")
	statsNowCommand.Flags().StringVar(&statsNowLogsDir, "logs-dir", "./tmp/logs", "Directory of downloaded logs")
	statsNowCommand.Flags().StringVar(&statsNowTime, "now", time.Now().Format(time.RFC3339), "Time to look back from")
	rootCmd.AddCommand(statsNowCommand)

	if err := decodeEnv(&conf); err != nil {
		fmt.Fprintf(os.Stderr, "Error decoding conf from env: %v", err)
		os.Exit(1)
	}

	imageresize.FindTools(conf.MagickBin, conf.MozJPEGBin, conf.PNGQuantBin)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error executing command: %v", err)
		os.Exit(1)
	}
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Variables
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Left as a global for now for the sake of convenience, but it's not used in
// very many places and can probably be refactored as a local if desired.
var conf Conf

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Types
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Conf contains configuration information for the command. It's extracted from
// environment variables.
type Conf struct {
	// AbsoluteURL is the absolute URL where the compiled site will be hosted.
	// It's used for things like Atom feeds and sending email.
	AbsoluteURL string `env:"ABSOLUTE_URL,default=https://brandur.org"`

	// Concurrency is the number of build Goroutines that will be used to
	// perform build work items.
	Concurrency int `env:"CONCURRENCY,default=30"`

	// Drafts is whether drafts of articles and fragments should be compiled
	// along with their published versions. It defaults to on for `sorg loop`
	// and off for `sorg build`.
	//
	// Activating drafts also prompts the creation of a robots.txt to make sure
	// that drafts aren't inadvertently accessed by web crawlers.
	Drafts bool `env:"DRAFTS,default=false"`

	// LocalFonts starts using locally downloaded versions of Google Fonts.
	// This is not ideal for real deployment because you won't be able to
	// leverage Google's CDN and the caching that goes with it, and may not get
	// the font format for requesting browsers, but good for airplane rides
	// where you otherwise wouldn't have the fonts.
	LocalFonts bool `env:"LOCAL_FONTS,default=false"`

	// MailgunAPIKey is a key for Mailgun used to send email. It's required
	// when using the `passages` command.
	MailgunAPIKey string `env:"MAILGUN_API_KEY"`

	// MagickBin is the location of the `magick` binary that ships with the
	// ImageMagick project (an image manipulation utility). It's only needed
	// to set if `magick` isn't on PATH.
	MagickBin string `env:"MAGICK_BIN"`

	// MozJPEGBin is the location of the `cjpeg` binary that ships with the
	// mozjpeg project (a JPG optimizer). If found, Sorg puts photos through an
	// optimization pass after resizing them. It's only needed to set if
	// MozJPEG isn't installed where Homebrew or its own packages put it.
	MozJPEGBin string `env:"MOZJPEG_BIN"`

	// NumAtomEntries is the number of entries to put in Atom feeds.
	NumAtomEntries int `env:"NUM_ATOM_ENTRIES,default=20"`

	// PhotoBackfill is whether `sorg loop` downloads resized photos and
	// videos that are missing locally from production in the background. Has
	// no effect on `sorg build`.
	PhotoBackfill bool `env:"PHOTO_BACKFILL,default=true"`

	// PhotosPublishedFile is a list of the photo files that production
	// already has, one per line relative to the photographs directory. CI
	// makes it by listing the production bucket right before building (see
	// `make photographs-list-published`). If unset, the list that CI uploads
	// to production is fetched instead. See docs/photographs.md.
	PhotosPublishedFile string `env:"PHOTOS_PUBLISHED_FILE"`

	// PNGQuantBin is the location of the `pngquant` binary (a PNG optimizer).
	// If found, PNGs are passed through an optimization pass after resizing
	// them. It's only needed to set if `pngquant` isn't on PATH.
	PNGQuantBin string `env:"PNGQUANT_BIN"`

	// Port is the port on which to serve HTTP when looping in development.
	Port int `env:"PORT,default=5002"`

	// SearchAPIURL is the URL of the search API that the search page calls.
	// In production it's served from the same origin by CloudFront, which
	// routes /api/* to a Lambda function URL. In development, run
	// `sorg search-serve` and point this at it (`make dev` does this).
	SearchAPIURL string `env:"SEARCH_API_URL,default=/api"`

	// SearchDocumentsDir is where the build writes search-documents.json for
	// `sorg search-index` to send to Turbopuffer.
	SearchDocumentsDir string `env:"SEARCH_DOCUMENTS_DIR,default=./tmp"`

	// StatsDir is a local copy of the daily summaries of CloudFront logs
	// that /stats is built from, one file per UTC day. They're kept in S3
	// and copied here by `make stats-sync` or `make stats-update`. Without
	// them, /stats says there are no stats yet.
	StatsDir string `env:"STATS_DIR,default=./tmp/stats"`

	// SearchIndexOnBuild makes `sorg loop` index search documents into
	// TURBOPUFFER_NAMESPACE after each build that changes them, so local
	// search stays current. It refuses to run against the production
	// namespace. `make dev` enables it with a development namespace. See
	// docs/search.md.
	SearchIndexOnBuild bool `env:"SEARCH_INDEX_ON_BUILD,default=false"`

	// TurbopufferAPIKey is an API key for Turbopuffer, which powers search.
	// It needs write access, and is required by the `search-index` command.
	TurbopufferAPIKey string `env:"TURBOPUFFER_API_KEY"`

	// TurbopufferReadAPIKey is a read-only Turbopuffer API key used by the
	// `search-serve` command, which falls back to TurbopufferAPIKey if it's
	// unset. The search Lambda reads the same variable.
	TurbopufferReadAPIKey string `env:"TURBOPUFFER_READ_API_KEY"`

	// TurbopufferNamespace is the namespace site content is indexed into and
	// searched from. The default is production's. `make dev` overrides it
	// with a development namespace so that local indexing never touches
	// production.
	TurbopufferNamespace string `env:"TURBOPUFFER_NAMESPACE,default=brandur-org-search-v1"`

	// TurbopufferRegion is the Turbopuffer region to use.
	TurbopufferRegion string `env:"TURBOPUFFER_REGION,default=aws-us-east-1"`

	// TargetDir is the target location where the site will be built to.
	TargetDir string `env:"TARGET_DIR,default=./public"`

	// Theme is the special edition that pages are dressed up in, which is
	// the name of a directory in views/themes. Only pages that it has a view
	// for change. "none" turns themes off. /shutter is in the shutter theme
	// regardless. See docs/themes.md.
	Theme string `env:"THEME,default=none"`

	// ThemeCharacter is who's in the Sequences & Shutter theme's art: "lady" or
	// "gentleman". See docs/themes.md.
	ThemeCharacter string `env:"THEME_CHARACTER,default=lady"`

	// Verbose is whether the program will print debug output as it's running.
	Verbose bool `env:"VERBOSE,default=false"`

	// VideosPublishedFile is like PhotosPublishedFile, but for videos, relative
	// to the videos directory (see `make videos-list-published`).
	VideosPublishedFile string `env:"VIDEOS_PUBLISHED_FILE"`

	// LocalDev is set by `sorg loop` (not the environment) for local
	// development. Pages reload after each rebuild and use unminified CSS.
	LocalDev bool
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private
//
//
//
//////////////////////////////////////////////////////////////////////////////

func getLog() *builder.Logger {
	if conf.Verbose {
		return &builder.Logger{Level: builder.LevelDebug}
	}
	return &builder.Logger{Level: builder.LevelInfo}
}

// isTerminal reports whether f is a terminal (or another character device),
// which is when log output gets color.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// requireImageToolsInCI exits if any image tool is missing in CI. Each photo
// is only resized once, by CI, so a missing optimizer would otherwise mean
// publishing photos that are permanently bigger than they need to be.
// Elsewhere the tools are optional until a photo needs resizing, because a
// development machine downloads published photos from production instead.
func requireImageToolsInCI() {
	if os.Getenv("CI") == "" {
		return
	}
	if missing := imageresize.MissingTools(); len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "error: CI builds need every image tool, but these weren't found: %s\n",
			strings.Join(missing, ", "))
		os.Exit(1)
	}
}

// builderConfig interprets Conf to produce a configuration for a build or
// build loop.
func builderConfig() *builder.Config {
	return &builder.Config{
		Concurrency: conf.Concurrency,
		Log:         getLog(),
		LogColor:    isTerminal(os.Stdout),
		Port:        conf.Port,
		SourceDir:   ".",
		TargetDir:   conf.TargetDir,
		LiveReload:  conf.LocalDev,
	}
}
