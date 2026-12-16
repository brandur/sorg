package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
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

func searchServe(port int) error {
	client, err := turbopufferReadClient()
	if err != nil {
		return err
	}

	handler := &ssearch.Handler{
		Searcher:    &ssearch.Searcher{Client: client, Namespace: conf.TurbopufferNamespace},
		Logger:      slog.New(slog.NewTextHandler(os.Stderr, nil)),
		AllowOrigin: "*",
	}

	addr := fmt.Sprintf("localhost:%d", port)
	getLog().Infof("Serving search API on http://%s/api/search?q=...", addr)

	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil {
		return xerrors.Errorf("error serving: %w", err)
	}
	return nil
}
