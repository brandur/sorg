package main

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/stretchr/testify/require"
)

func TestServe(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Add("X-Multi", "a")
		w.Header().Add("X-Multi", "b")
		w.WriteHeader(http.StatusTeapot)
		out := r.Method + " " + r.URL.Path + "?" + r.URL.RawQuery + " " + r.Header.Get("Accept") + " " + string(body)
		_, _ = w.Write([]byte(out)) //nolint:gosec // test handler echoing its input
	})

	event := events.LambdaFunctionURLRequest{
		RawPath:         "/api/search",
		RawQueryString:  "q=postgres+queues&mode=rerank",
		Headers:         map[string]string{"accept": "application/json"},
		Body:            base64.StdEncoding.EncodeToString([]byte("hello")),
		IsBase64Encoded: true,
	}
	event.RequestContext.HTTP.Method = http.MethodGet

	resp := serve(context.Background(), handler, event)
	require.Equal(t, http.StatusTeapot, resp.StatusCode)
	require.Equal(t, "GET /api/search?q=postgres+queues&mode=rerank application/json hello", resp.Body)
	require.Equal(t, "text/plain", resp.Headers["Content-Type"])
	require.Equal(t, "a, b", resp.Headers["X-Multi"])
}
