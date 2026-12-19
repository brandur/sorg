package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/modules/ssearch"
)

func TestSearchServeRequiresOriginSecret(t *testing.T) {
	err := searchServe(&searchServeOptions{RequireOriginSecret: true})
	require.EqualError(t, err, "--require-origin-secret is set, but SEARCH_ORIGIN_SECRETS is empty")
}

func TestNewSearchServeHandler(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	serve := func(handler http.Handler, path, secret string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		if secret != "" {
			req.Header.Set(ssearch.OriginSecretHeader, secret)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	t.Run("WithoutSecrets", func(t *testing.T) {
		handler := newSearchServeHandler(&searchServeOptions{}, api)
		require.Equal(t, http.StatusTeapot, serve(handler, "/api/search?q=postgres", "").Code)
		require.Equal(t, http.StatusOK, serve(handler, "/healthz", "").Code)
	})

	t.Run("WithSecrets", func(t *testing.T) {
		handler := newSearchServeHandler(&searchServeOptions{OriginSecrets: []string{"secret"}}, api)

		require.Equal(t, http.StatusForbidden, serve(handler, "/api/search?q=postgres", "").Code)
		require.Equal(t, http.StatusForbidden, serve(handler, "/api/warm", "wrong").Code)
		require.Equal(t, http.StatusTeapot, serve(handler, "/api/search?q=postgres", "secret").Code)

		// The health check is only reachable on the box itself, so it doesn't
		// need the secret.
		rec := serve(handler, "/healthz", "")
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "ok\n", rec.Body.String())
	})
}

func TestRunSearchServerGracefulShutdown(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte("done"))
	})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	serverErr := make(chan error, 1)
	go func() { serverErr <- runSearchServer(ctx, listener, handler) }()

	type result struct {
		body string
		err  error
	}
	respChan := make(chan result, 1)
	go func() {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String()+"/", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			respChan <- result{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		respChan <- result{body: string(body), err: err}
	}()

	// Shut down while a request is in flight. The server should stop
	// accepting new connections, but wait for the request to finish.
	<-started
	cancel()

	select {
	case err := <-serverErr:
		t.Fatalf("server exited before in-flight request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	res := <-respChan
	require.NoError(t, res.err)
	require.Equal(t, "done", res.body)
	require.NoError(t, <-serverErr)
}
