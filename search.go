package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/xerrors"

	"github.com/brandur/sorg/modules/ssearch"
)

// turbopufferClient returns a client using the write key, for indexing.
func turbopufferClient() (*ssearch.Client, error) {
	if conf.TurbopufferAPIKey == "" {
		return nil, xerrors.New("TURBOPUFFER_API_KEY must be set")
	}
	return ssearch.NewClient(conf.TurbopufferAPIKey, conf.TurbopufferRegion), nil
}

// turbopufferReadClient returns a client for serving searches. It uses the
// read-only key, falling back to the write key so that local development only
// needs one key.
func turbopufferReadClient() (*ssearch.Client, error) {
	apiKey := conf.TurbopufferReadAPIKey
	if apiKey == "" {
		apiKey = conf.TurbopufferAPIKey
	}
	if apiKey == "" {
		return nil, xerrors.New("TURBOPUFFER_READ_API_KEY (or TURBOPUFFER_API_KEY) must be set")
	}
	return ssearch.NewClient(apiKey, conf.TurbopufferRegion), nil
}

func searchIndex(dryRun bool) error {
	client, err := turbopufferClient()
	if err != nil {
		return err
	}

	path := searchDocumentsPath()
	docs, err := ssearch.ReadDocumentsFile(path)
	if err != nil {
		return xerrors.Errorf("error reading search documents (run a build first?): %w", err)
	}
	if len(docs) == 0 {
		// Guard against a broken build wiping out the whole index.
		return xerrors.Errorf("no documents found in %s; refusing to index", path)
	}

	log := getLog()
	start := time.Now()

	stats, err := ssearch.Index(context.Background(), client, conf.TurbopufferNamespace, docs,
		&ssearch.IndexOptions{
			DryRun: dryRun,
			Logf:   log.Infof,
		})
	if err != nil {
		return err
	}

	log.Infof("Indexed %d document(s) into %q in %v: %d unchanged, %d upserted, %d deleted, %d embedding tokens (dry run: %v)",
		stats.Total, conf.TurbopufferNamespace, time.Since(start).Round(time.Millisecond),
		stats.Unchanged, stats.Upserted, stats.Deleted, stats.EmbeddingTokens, dryRun)
	return nil
}

// searchServeOptions configures `sorg search-serve`. The defaults suit
// `make dev`. In production (see scripts/search_lightsail_setup.sh), it runs
// behind Caddy and CloudFront with:
//
//	--allow-origin= --require-origin-secret --keepalive=30s
type searchServeOptions struct {
	// Host and Port are the address to listen on. Host defaults to localhost
	// so that it's not reachable from other machines. In production Caddy is
	// the only thing that talks to it.
	Host string
	Port int

	// AllowOrigin is sent as Access-Control-Allow-Origin and
	// Timing-Allow-Origin. `make dev` needs "*" because the site is on another
	// port. In production, CloudFront serves the API and the site from the
	// same origin, so it's empty.
	AllowOrigin string

	// KeepaliveInterval, if non-zero, is how often to ping Turbopuffer while
	// otherwise idle, so the server's connection to it stays open and a search
	// after a quiet period doesn't pay for a new TLS handshake.
	KeepaliveInterval time.Duration

	// OriginSecrets, if any, are values of X-Origin-Secret that requests must
	// carry, proving they came through CloudFront. Read from
	// SEARCH_ORIGIN_SECRETS. RequireOriginSecret refuses to start without
	// any, so a misconfigured box fails closed instead of serving everyone.
	OriginSecrets       []string
	RequireOriginSecret bool
}

const (
	// searchServeShutdownTimeout is how long in-flight requests get to finish
	// after SIGTERM before the server exits anyway. It's under systemd's
	// default TimeoutStopSec of 90s.
	searchServeShutdownTimeout = 15 * time.Second

	// searchServeTurbopufferTimeout bounds a single request to Turbopuffer.
	searchServeTurbopufferTimeout = 30 * time.Second
)

func searchServe(opts *searchServeOptions) error {
	if opts.RequireOriginSecret && len(opts.OriginSecrets) == 0 {
		return xerrors.New("--require-origin-secret is set, but SEARCH_ORIGIN_SECRETS is empty")
	}

	client, err := turbopufferReadClient()
	if err != nil {
		return err
	}
	client.HTTPClient = searchServeHTTPClient()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if os.Getenv("INVOCATION_ID") != "" {
		// Running under systemd, so logs go to journald. JSON is easier to
		// query there, and matches what the Lambda logs.
		logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	}

	searcher := &ssearch.Searcher{Client: client, Namespace: conf.TurbopufferNamespace}
	handler := newSearchServeHandler(opts, &ssearch.Handler{
		Searcher:    searcher,
		Logger:      logger,
		AllowOrigin: opts.AllowOrigin,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if opts.KeepaliveInterval > 0 {
		go searchKeepalive(ctx, logger, searcher, opts.KeepaliveInterval)
	}

	addr := net.JoinHostPort(opts.Host, strconv.Itoa(opts.Port))
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return xerrors.Errorf("error listening on %s: %w", addr, err)
	}
	getLog().Infof("Serving search API on http://%s/api/search?q=... (origin secret required: %v)",
		addr, len(opts.OriginSecrets) > 0)

	return runSearchServer(ctx, listener, handler)
}

// newSearchServeHandler routes /healthz to a health check, and everything else
// to the search API behind the origin secret check. The health check is for
// deploys to confirm a new binary came up. It isn't reachable from outside the
// box because Caddy only proxies the API's paths.
func newSearchServeHandler(opts *searchServeOptions, api http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/", ssearch.RequireOriginSecret(opts.OriginSecrets, api))
	return mux
}

// runSearchServer serves on listener until ctx is cancelled, then stops
// accepting connections and waits for in-flight requests to finish.
func runSearchServer(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      searchServeTurbopufferTimeout + 5*time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errChan := make(chan error, 1)
	go func() { errChan <- server.Serve(listener) }()

	select {
	case err := <-errChan:
		return xerrors.Errorf("error serving: %w", err)
	case <-ctx.Done():
	}

	getLog().Infof("Shutting down search API")
	// ctx is already cancelled, so detach from it for the shutdown deadline.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), searchServeShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return xerrors.Errorf("error shutting down: %w", err)
	}
	if err := <-errChan; !errors.Is(err, http.ErrServerClosed) {
		return xerrors.Errorf("error serving: %w", err)
	}
	return nil
}

// searchServeHTTPClient is the HTTP client for Turbopuffer. Unlike the
// Lambda, which handles one request at a time and is frozen between them, a
// long-running server benefits from keeping more connections open for
// longer, so that concurrent searches don't each open a new one.
func searchServeHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert
	transport.MaxIdleConnsPerHost = 16
	transport.IdleConnTimeout = 5 * time.Minute
	return &http.Client{Timeout: searchServeTurbopufferTimeout, Transport: transport}
}

// searchKeepalive asks Turbopuffer to warm the namespace's cache every
// interval until ctx is done. It's the same call the site makes when a search
// box is focused. Besides keeping Turbopuffer's cache warm, it keeps a
// connection to Turbopuffer open.
func searchKeepalive(ctx context.Context, logger *slog.Logger, searcher *ssearch.Searcher, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		start := time.Now()
		err := searcher.Client.HintCacheWarm(reqCtx, searcher.Namespace)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("keepalive error", "error", err, "duration_ms", time.Since(start).Milliseconds())
		}
	}
}
