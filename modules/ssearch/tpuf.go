package ssearch

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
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
		HTTPClient: &http.Client{Timeout: 60 * time.Second, Transport: newTransport()},
	}
}

// newTransport returns an HTTP transport for Turbopuffer. Its API speaks only
// HTTP/1.1, so every request in flight at once needs its own connection, and
// a search can make several at once. Go's default keeps only two idle
// connections per host, so any more would open (and TLS handshake) a new
// connection on every search.
func newTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 8
	return transport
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

	// Client is how the request went from this side of the network,
	// measured by the client rather than returned by Turbopuffer.
	Client *ClientTiming `json:"-"`
}

// ClientTiming breaks down a request to Turbopuffer as seen by the client,
// with durations in milliseconds. Phases follow each other in order: encode,
// conn, send, wait, read, and decode.
type ClientTiming struct {
	// Conn is "reused" if the request went over a connection that was
	// already open, or "new" if one had to be opened first.
	Conn string `json:"conn"`

	// IdleMS is how long a reused connection had sat idle before this
	// request.
	IdleMS float64 `json:"idle_ms,omitempty"`

	// DNSMS, ConnectMS, and TLSMS break down opening a new connection: the
	// DNS lookup, the TCP connection, and the TLS handshake.
	DNSMS     float64 `json:"dns_ms,omitempty"`
	ConnectMS float64 `json:"connect_ms,omitempty"`
	TLSMS     float64 `json:"tls_ms,omitempty"`

	// EncodeMS is the time spent encoding the request body as JSON.
	EncodeMS float64 `json:"encode_ms"`

	// ConnMS is the time spent getting a connection: next to nothing when
	// one is reused, or DNS, TCP, and TLS when a new one is opened.
	ConnMS float64 `json:"conn_ms"`

	// SendMS is the time spent writing the request to the connection.
	SendMS float64 `json:"send_ms"`

	// WaitMS is the time from the request being sent to the first byte of
	// the response: the network round trip plus Turbopuffer's own time.
	WaitMS float64 `json:"wait_ms"`

	// ReadMS is the time spent reading the response body.
	ReadMS float64 `json:"read_ms"`

	// DecodeMS is the time spent decoding the response body's JSON.
	DecodeMS float64 `json:"decode_ms"`

	// ResponseBytes is the size of the response body.
	ResponseBytes int `json:"response_bytes"`

	// TraceID is Turbopuffer's ID for the request (its x-trace-id header),
	// which Turbopuffer can use to look it up.
	TraceID string `json:"trace_id,omitempty"`
}

// clientTrace records the moments that make up a request, from which a
// ClientTiming is computed.
type clientTrace struct {
	start, encoded, gotConn, wrote, firstByte, read, decoded        time.Time
	dnsStart, dnsDone, connectStart, connectDone, tlsStart, tlsDone time.Time

	reused bool
	idle   time.Duration

	responseBytes int
	traceID       string
}

// attach returns ctx with an httptrace.ClientTrace that records into t.
func (t *clientTrace) attach(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSStart:     func(httptrace.DNSStartInfo) { t.dnsStart = time.Now() },
		DNSDone:      func(httptrace.DNSDoneInfo) { t.dnsDone = time.Now() },
		ConnectStart: func(_, _ string) { t.connectStart = time.Now() },
		ConnectDone: func(_, _ string, _ error) {
			// With several addresses to try, keep the last attempt.
			t.connectDone = time.Now()
		},
		TLSHandshakeStart: func() { t.tlsStart = time.Now() },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { t.tlsDone = time.Now() },
		GotConn: func(info httptrace.GotConnInfo) {
			t.gotConn = time.Now()
			t.reused = info.Reused
			t.idle = info.IdleTime
		},
		WroteRequest:         func(httptrace.WroteRequestInfo) { t.wrote = time.Now() },
		GotFirstResponseByte: func() { t.firstByte = time.Now() },
	})
}

// timing computes a ClientTiming from the recorded moments. A phase whose
// moments weren't both recorded comes out as zero.
func (t *clientTrace) timing() *ClientTiming {
	timing := &ClientTiming{
		Conn:          "new",
		EncodeMS:      spanMS(t.start, t.encoded),
		ConnMS:        spanMS(t.encoded, t.gotConn),
		SendMS:        spanMS(t.gotConn, t.wrote),
		WaitMS:        spanMS(t.wrote, t.firstByte),
		ReadMS:        spanMS(t.firstByte, t.read),
		DecodeMS:      spanMS(t.read, t.decoded),
		ResponseBytes: t.responseBytes,
		TraceID:       t.traceID,
	}
	if t.reused {
		timing.Conn = "reused"
		timing.IdleMS = durationMS(t.idle)
	} else {
		timing.DNSMS = spanMS(t.dnsStart, t.dnsDone)
		timing.ConnectMS = spanMS(t.connectStart, t.connectDone)
		timing.TLSMS = spanMS(t.tlsStart, t.tlsDone)
	}
	return timing
}

// spanMS returns the milliseconds from start to end, or zero if either
// wasn't recorded.
func spanMS(start, end time.Time) float64 {
	if start.IsZero() || end.IsZero() || end.Before(start) {
		return 0
	}
	return durationMS(end.Sub(start))
}

// durationMS converts a duration to milliseconds, keeping microsecond
// precision.
func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

// Query runs a query (single or multi) against a namespace. The body is any
// value that marshals to a valid Turbopuffer query body.
func (c *Client) Query(ctx context.Context, namespace string, body any) (*QueryResponse, error) {
	var (
		resp  QueryResponse
		trace clientTrace
	)
	if err := c.do(ctx, http.MethodPost, "/v2/namespaces/"+namespace+"/query", body, &resp, &trace); err != nil {
		return nil, err
	}
	resp.Client = trace.timing()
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
	if err := c.do(ctx, http.MethodPost, "/v2/namespaces/"+namespace, body, &resp, nil); err != nil {
		return nil, err
	}
	return &resp, nil
}

// HintCacheWarm asks Turbopuffer to start loading a namespace into cache so
// that a query that follows shortly afterwards is fast. It's free if the
// namespace is already warm.
func (c *Client) HintCacheWarm(ctx context.Context, namespace string) error {
	return c.do(ctx, http.MethodGet, "/v1/namespaces/"+namespace+"/hint_cache_warm", nil, nil, nil)
}

// do sends a request, decoding the response into out if it's non-nil. If trace
// is non-nil, it records the request's timing into it.
func (c *Client) do(ctx context.Context, method, path string, body, out any, trace *clientTrace) error {
	if trace != nil {
		trace.start = time.Now()
		ctx = trace.attach(ctx)
	}

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return xerrors.Errorf("error marshaling request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}
	if trace != nil {
		trace.encoded = time.Now()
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
	if trace != nil {
		trace.read = time.Now()
		trace.responseBytes = len(data)
		trace.traceID = resp.Header.Get("X-Trace-Id")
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
	if trace != nil {
		trace.decoded = time.Now()
	}
	return nil
}
