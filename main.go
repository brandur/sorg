package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/joeshaw/envdecode"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/brandur/modulir"
	"github.com/brandur/modulir/modules/mimage"
	"github.com/brandur/sorg/modules/scommon"
	"github.com/brandur/sorg/modules/ssearch"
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
			modulir.Build(getModulirConfig(), build)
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
			if conf.PhotoBackfill {
				startPhotoBackfill()
			}
			if conf.SearchIndexOnBuild {
				startSearchIndexOnBuild()
			}
			modulir.BuildLoop(getModulirConfig(), build)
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
			c := &modulir.Context{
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

	searchServeOpts := &searchServeOptions{}
	searchServeCommand := &cobra.Command{
		Use:   "search-serve",
		Short: "Serve the search API",
		Long: strings.TrimSpace(`
Serves the search API (the same handler that runs in Lambda). Run the site
with SEARCH_API_URL=http://localhost:5003/api to use it locally. Uses the
read-only TURBOPUFFER_READ_API_KEY, or falls back to TURBOPUFFER_API_KEY.

The defaults suit local development. In production it runs behind Caddy
and CloudFront with --allow-origin= --require-origin-secret, and
SEARCH_ORIGIN_SECRETS set. See docs/search.md.`),
		Run: func(_ *cobra.Command, _ []string) {
			searchServeOpts.OriginSecrets = ssearch.ParseOriginSecrets(conf.SearchOriginSecrets)
			if err := searchServe(searchServeOpts); err != nil {
				fmt.Fprintf(os.Stderr, "Error serving: %v\n", err)
				os.Exit(1)
			}
		},
	}
	searchServeCommand.Flags().StringVar(&searchServeOpts.Host, "host", "localhost", "Host to listen on")
	searchServeCommand.Flags().IntVar(&searchServeOpts.Port, "port", 5003, "Port to listen on")
	searchServeCommand.Flags().StringVar(&searchServeOpts.AllowOrigin, "allow-origin", "*",
		"Access-Control-Allow-Origin and Timing-Allow-Origin to send; empty to send neither")
	searchServeCommand.Flags().DurationVar(&searchServeOpts.KeepaliveInterval, "keepalive", 0,
		"Ping Turbopuffer this often to keep a connection to it open; 0 to disable")
	searchServeCommand.Flags().BoolVar(&searchServeOpts.RequireOriginSecret, "require-origin-secret", false,
		"Refuse to start unless SEARCH_ORIGIN_SECRETS is set")
	rootCmd.AddCommand(searchServeCommand)

	if err := envdecode.Decode(&conf); err != nil {
		fmt.Fprintf(os.Stderr, "Error decoding conf from env: %v", err)
		os.Exit(1)
	}

	mimage.MagickBin = conf.MagickBin
	mimage.MozJPEGBin = conf.MozJPEGBin
	mimage.PNGQuantBin = conf.PNGQuantBin
	mimage.TempDir = scommon.TempDir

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

	// BlackSwanDatabaseURL is a connection string for a database to connect to
	// in order to extract books, tweets, runs, etc.
	BlackSwanDatabaseURL string `env:"BLACK_SWAN_DATABASE_URL"`

	// Concurrency is the number of build Goroutines that will be used to
	// perform build work items.
	Concurrency int `env:"CONCURRENCY,default=30"`

	// Drafts is whether drafts of articles and fragments should be compiled
	// along with their published versions.
	//
	// Activating drafts also prompts the creation of a robots.txt to make sure
	// that drafts aren't inadvertently accessed by web crawlers.
	Drafts bool `env:"DRAFTS,default=false"`

	// EnableGoatCounter enables Goat Counter analytics, which is a less
	// invasive version of Google Analytics that collects less information,
	// does less user tracking, and is not an ad company. Currently I'm
	// experimenting with it as a possibility of a full alternative.
	EnableGoatCounter bool `env:"ENABLE_GOAT_COUNTER,default=false"`

	// GoogleAnalyticsID is the account identifier for Google Analytics to use.
	GoogleAnalyticsID string `env:"GOOGLE_ANALYTICS_ID"`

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
	// ImageMagick project (an image manipulation utility).
	MagickBin string `env:"MAGICK_BIN"`

	// MozJPEGBin is the location of the `cjpeg` binary that ships with the
	// mozjpeg project (a JPG optimizer). If configured, Sorg will put photos
	// through an optimization pass after resizing them.
	MozJPEGBin string `env:"MOZJPEG_BIN"`

	// NumAtomEntries is the number of entries to put in Atom feeds.
	NumAtomEntries int `env:"NUM_ATOM_ENTRIES,default=20"`

	// PhotoBackfill is whether `sorg loop` downloads resized photos that are
	// missing locally from production in the background. Has no effect on
	// `sorg build`.
	PhotoBackfill bool `env:"PHOTO_BACKFILL,default=true"`

	// PNGQuantBin is the location of the `pnqquant` binary (a PNG optimizer). If
	// configured, PNGs are passed through an optimization pass after resizing
	// them.
	PNGQuantBin string `env:"PNGQUANT_BIN"`

	// Port is the port on which to serve HTTP when looping in development.
	Port int `env:"PORT,default=5002"`

	// SearchAPIURL is the URL of the search API that the search page calls.
	// In production it's served from the same origin by CloudFront, which
	// routes /api/* to a Lambda function URL. In development, run
	// `sorg search-serve` and point this at it (`make dev` does this).
	SearchAPIURL string `env:"SEARCH_API_URL,default=/api"`

	// SearchOriginSecrets is a comma-separated list of secrets, one of which
	// requests to `sorg search-serve` must carry in X-Origin-Secret. CloudFront
	// adds it, so requests without it didn't come through CloudFront. Unset in
	// development. More than one allows rotation; see docs/search.md.
	SearchOriginSecrets string `env:"SEARCH_ORIGIN_SECRETS"`

	// SearchDocumentsDir is where the build writes search-documents.json for
	// `sorg search-index` to send to Turbopuffer.
	SearchDocumentsDir string `env:"SEARCH_DOCUMENTS_DIR,default=./tmp"`

	// SearchIndexOnBuild makes `sorg loop` index search documents into
	// TURBOPUFFER_NAMESPACE after each build that changes them, so local
	// search stays current. It refuses to run against the production
	// namespace. `make dev` enables it with a development namespace. See
	// docs/search.md.
	SearchIndexOnBuild bool `env:"SEARCH_INDEX_ON_BUILD,default=false"`

	// SorgEnv is the environment to run the app with. Use "development" to
	// activate development features.
	SorgEnv string `env:"SORG_ENV,default=production"`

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

	// Verbose is whether the program will print debug output as it's running.
	Verbose bool `env:"VERBOSE,default=false"`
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

const (
	sorgEnvDevelopment = "development"
)

func getLog() *logrus.Logger {
	log := logrus.New()

	if conf.Verbose {
		log.SetLevel(logrus.DebugLevel)
	} else {
		log.SetLevel(logrus.InfoLevel)
	}

	return log
}

// getModulirConfig interprets Conf to produce a configuration suitable to pass
// to a Modulir build loop.
func getModulirConfig() *modulir.Config {
	return &modulir.Config{
		Concurrency: conf.Concurrency,
		Log:         getLog(),
		LogColor:    term.IsTerminal(int(os.Stdout.Fd())), //nolint:gosec
		Port:        conf.Port,
		SourceDir:   ".",
		TargetDir:   conf.TargetDir,
		Websocket:   conf.SorgEnv == sorgEnvDevelopment,
	}
}
