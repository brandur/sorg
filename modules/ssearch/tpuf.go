package ssearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/xerrors"
)

// Client is a minimal Turbopuffer HTTP client. It deliberately speaks raw JSON
// rather than using an SDK so that it's easy to send any query expression
// Turbopuffer supports (including recently launched ones) and so that
// responses can be surfaced as-is in search's "x-ray" mode.
type Client struct {
	APIKey     string
	BaseURL    string // e.g. https://aws-us-east-1.turbopuffer.com
	HTTPClient *http.Client
}

// NewClient returns a client for the given region (e.g. "aws-us-east-1").
func NewClient(apiKey, region string) *Client {
	return &Client{
		APIKey:     apiKey,
		BaseURL:    "https://" + region + ".turbopuffer.com",
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// APIError is an error returned by the Turbopuffer API.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("turbopuffer: HTTP %d: %s", e.StatusCode, e.Message)
}

// Performance is the subset of query performance information that's displayed
// in x-ray mode.
type Performance struct {
	CacheHitRatio       float64 `json:"cache_hit_ratio"`
	CacheTemperature    string  `json:"cache_temperature"`
	EmbeddingMS         float64 `json:"embedding_ms,omitempty"`
	EmbeddingTokens     int     `json:"embedding_tokens,omitempty"`
	ApproxNamespaceSize int64   `json:"approx_namespace_size"`
	QueryExecutionMS    float64 `json:"query_execution_ms"`
	RerankingMS         float64 `json:"reranking_ms,omitempty"`
	RerankingTokens     int     `json:"reranking_tokens,omitempty"`
	ServerTotalMS       float64 `json:"server_total_ms"`
}

// Row is a single result row. Attributes are left raw so callers can decode
// the ones they asked for.
type Row map[string]json.RawMessage

// ID returns the row's ID as a string.
func (r Row) ID() string { return r.String("id") }

// Dist returns the row's `$dist` (score) value.
func (r Row) Dist() float64 {
	var f float64
	_ = json.Unmarshal(r["$dist"], &f)
	return f
}

// String decodes a string attribute, returning an empty string if absent.
func (r Row) String(key string) string {
	var s string
	_ = json.Unmarshal(r[key], &s)
	return s
}

// Float decodes a numeric attribute, returning zero if absent.
func (r Row) Float(key string) float64 {
	var f float64
	_ = json.Unmarshal(r[key], &f)
	return f
}

// QueryResult is the result of a single query or subquery.
type QueryResult struct {
	Rows              []Row            `json:"rows,omitempty"`
	AggregationGroups []map[string]any `json:"aggregation_groups,omitempty"`
	Aggregations      map[string]any   `json:"aggregations,omitempty"`
}

// QueryResponse is a response from the query endpoint. For a multi-query,
// Results is populated. For a single query, the embedded QueryResult is.
type QueryResponse struct {
	QueryResult

	Results     []QueryResult `json:"results,omitempty"`
	Performance Performance   `json:"performance"`
}

// Query runs a query (single or multi) against a namespace. The body is any
// value that marshals to a valid Turbopuffer query body.
func (c *Client) Query(ctx context.Context, namespace string, body any) (*QueryResponse, error) {
	var resp QueryResponse
	if err := c.do(ctx, http.MethodPost, "/v2/namespaces/"+namespace+"/query", body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// WriteResponse is a response from the write endpoint.
type WriteResponse struct {
	RowsAffected int `json:"rows_affected"`
	RowsDeleted  int `json:"rows_deleted"`
	RowsUpserted int `json:"rows_upserted"`
	Performance  struct {
		EmbeddingTokens int     `json:"embedding_tokens"`
		ServerTotalMS   float64 `json:"server_total_ms"`
	} `json:"performance"`
}

// Write sends a write request (upserts, deletes, schema changes) to a
// namespace.
func (c *Client) Write(ctx context.Context, namespace string, body any) (*WriteResponse, error) {
	var resp WriteResponse
	if err := c.do(ctx, http.MethodPost, "/v2/namespaces/"+namespace, body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// HintCacheWarm asks Turbopuffer to start loading a namespace into cache so
// that a query that follows shortly afterwards is fast. It's free if the
// namespace is already warm.
func (c *Client) HintCacheWarm(ctx context.Context, namespace string) error {
	return c.do(ctx, http.MethodGet, "/v1/namespaces/"+namespace+"/hint_cache_warm", nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return xerrors.Errorf("error marshaling request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.BaseURL, "/")+path, reqBody)
	if err != nil {
		return xerrors.Errorf("error building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return xerrors.Errorf("turbopuffer: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return xerrors.Errorf("turbopuffer: error reading response: %w", err)
	}

	if resp.StatusCode >= 300 {
		var errResp struct {
			Error string `json:"error"`
		}
		msg := string(data)
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != "" {
			msg = errResp.Error
		}
		return &APIError{StatusCode: resp.StatusCode, Message: msg}
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return xerrors.Errorf("turbopuffer: error decoding response: %w", err)
	}
	return nil
}
