// Command search is the search API for brandur.org, deployed as an AWS Lambda
// function with a function URL. CloudFront routes /api/* on the main site to
// it, so the browser calls it from the same origin.
//
// It's a thin adapter around ssearch.Handler, which does the real work and is
// also run locally by `sorg search-serve`.
package main

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"

	"github.com/brandur/sorg/modules/ssearch"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	apiKey := os.Getenv("TURBOPUFFER_READ_API_KEY")
	if apiKey == "" {
		logger.Error("TURBOPUFFER_READ_API_KEY must be set")
		os.Exit(1)
	}

	handler := &ssearch.Handler{
		Searcher: &ssearch.Searcher{
			Client:    ssearch.NewClient(apiKey, envOr("TURBOPUFFER_REGION", ssearch.DefaultRegion)),
			Namespace: envOr("TURBOPUFFER_NAMESPACE", ssearch.DefaultNamespace),
		},
		Logger: logger,
	}

	lambda.Start(func(ctx context.Context, event events.LambdaFunctionURLRequest) (events.LambdaFunctionURLResponse, error) {
		return serve(ctx, handler, event), nil
	})
}

// serve translates a function URL event into an http.Request, runs it through
// the handler, and translates the result back.
func serve(ctx context.Context, handler http.Handler, event events.LambdaFunctionURLRequest) events.LambdaFunctionURLResponse {
	u := &url.URL{Path: event.RawPath, RawQuery: event.RawQueryString}

	var body string
	if event.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(event.Body)
		if err == nil {
			body = string(decoded)
		}
	} else {
		body = event.Body
	}

	req, err := http.NewRequestWithContext(ctx, event.RequestContext.HTTP.Method, u.String(), strings.NewReader(body))
	if err != nil {
		return events.LambdaFunctionURLResponse{StatusCode: http.StatusBadRequest}
	}
	for k, v := range event.Headers {
		req.Header.Set(k, v)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	headers := make(map[string]string, len(recorder.Header()))
	for k, v := range recorder.Header() {
		headers[k] = strings.Join(v, ", ")
	}

	return events.LambdaFunctionURLResponse{
		StatusCode: recorder.Code,
		Headers:    headers,
		Body:       recorder.Body.String(),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
