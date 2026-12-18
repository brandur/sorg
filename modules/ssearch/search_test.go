package ssearch

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

func TestSearchParamsValidate(t *testing.T) {
	p := &SearchParams{Query: "  postgres   queues "}
	require.NoError(t, p.Validate())
	require.Equal(t, "postgres queues", p.Query)
	require.Equal(t, ModeFast, p.Mode)
	require.Equal(t, DefaultLimit, p.Limit)

	require.EqualError(t, (&SearchParams{Query: " "}).Validate(), "query is required")
	require.EqualError(t, (&SearchParams{Query: strings.Repeat("a", MaxQueryChars+1)}).Validate(),
		"query must be at most 200 characters")
	require.EqualError(t, (&SearchParams{Query: "x", Types: []string{"tweet"}}).Validate(), `unknown type: "tweet"`)
	require.EqualError(t, (&SearchParams{Query: "x", Mode: "slow"}).Validate(), `unknown mode: "slow"`)
}

func TestBuildSearchQuery(t *testing.T) {
	t.Run("FastWithAllSignals", func(t *testing.T) {
		params := &SearchParams{Query: "postgres", Types: []string{TypeArticle}, Now: testNow}
		require.NoError(t, params.Validate())

		body := BuildSearchQuery(params)
		queries := body["queries"].([]any)
		require.Len(t, queries, 3) // keyword, semantic, fuzzy
		require.Equal(t, 60, body["limit"])
		require.Equal(t, []any{"RRF", map[string]any{"weights": []float64{rrfWeightKeyword, rrfWeightSemantic, rrfWeightFuzzy}}}, body["rerank_by"])

		semantic := queries[1].(map[string]any)
		require.Equal(t, []any{"context_text", "ANN", []any{"Embed", "postgres"}}, semantic["rank_by"])
		require.Equal(t, []any{"type", "In", []string{TypeArticle}}, semantic["filters"])
		require.NotContains(t, semantic["include_attributes"], "context_text")

		// Every fused subquery must define highlight identically.
		for _, q := range queries {
			require.Equal(t, queries[0].(map[string]any)["compute_attributes"], q.(map[string]any)["compute_attributes"])
		}
	})

	t.Run("LongQuerySkipsFuzzy", func(t *testing.T) {
		params := &SearchParams{Query: "why do microservices hurt so much", Now: testNow}
		require.NoError(t, params.Validate())
		require.Len(t, BuildSearchQuery(params)["queries"], 2)
	})

	t.Run("StopwordsOnlyIsSemanticOnly", func(t *testing.T) {
		params := &SearchParams{Query: "how do i", Now: testNow}
		require.NoError(t, params.Validate())

		body := BuildSearchQuery(params)
		require.Len(t, body["queries"], 1)
		require.NotContains(t, body, "rerank_by")
		require.NotContains(t, body, "limit")

		require.Len(t, BuildSignalsQuery(params)["queries"], 1)
		require.Nil(t, BuildFacetsQuery(params)) // no keyword signal to count
	})

	t.Run("Rerank", func(t *testing.T) {
		params := &SearchParams{Query: "postgres", Mode: ModeRerank, Now: testNow}
		require.NoError(t, params.Validate())

		body := BuildSearchQuery(params)
		require.Equal(t, map[string]any{"model": RerankModel, "attribute": "context_text", "query": "postgres"}, body["rerank_by"])
		queries := body["queries"].([]any)
		for _, q := range queries {
			require.Contains(t, q.(map[string]any)["include_attributes"], "context_text")
			require.Equal(t, rerankCandidatesPerSubquery, q.(map[string]any)["limit"].(map[string]any)["total"])
		}
		require.Equal(t, rerankCandidatesPerSubquery*len(queries), body["limit"])

		// Signals keep the full candidate count so ranks match fast mode's.
		for _, q := range BuildSignalsQuery(params)["queries"].([]any) {
			require.Equal(t, candidatesPerSubquery, q.(map[string]any)["limit"].(map[string]any)["total"])
		}
	})
}

func TestMergeByDocument(t *testing.T) {
	row := func(id, docID string, dist float64, highlight string) Row {
		r := Row{
			"id":     mustJSON(id),
			"doc_id": mustJSON(docID),
			"$dist":  mustJSON(dist),
			"body":   mustJSON("Body of " + id),
		}
		if highlight != "" {
			r["highlight"] = json.RawMessage(highlight)
		}
		return r
	}

	rows := []Row{
		row("a:0", "a", 0.016, ""),
		row("b:0", "b", 0.020, ""),
		row("a:3", "a", 0.015, `[{"text":"Body of a:3","fragment_range":[0,11],"match_ranges":[[8,11]]}]`),
		row("c:0", "c", 0.010, ""),
	}

	t.Run("RRFSumsScores", func(t *testing.T) {
		results := mergeByDocument(&SearchParams{Query: "postgres", Mode: ModeFast, Limit: 2}, rows)
		require.Len(t, results, 2)

		require.Equal(t, "a", results[0].DocID)
		require.InDelta(t, 0.031, results[0].Score, 1e-9)
		require.Equal(t, 2, results[0].XRay.FusedChunks)
		// The chunk with a highlighted match is preferred for display.
		require.Equal(t, "a:3", results[0].ID)
		require.Equal(t, &Snippet{Text: "Body of a:3", MatchRanges: [][2]int{{8, 11}}}, results[0].Snippet)

		require.Equal(t, "b", results[1].DocID)
		require.Equal(t, &Snippet{Text: "Body of b:0"}, results[1].Snippet)
	})

	t.Run("RerankTakesMax", func(t *testing.T) {
		results := mergeByDocument(&SearchParams{Query: "postgres", Mode: ModeRerank, Limit: 10}, rows)
		require.Len(t, results, 3)
		require.Equal(t, "b", results[0].DocID)
		require.InDelta(t, 0.016, results[1].Score, 1e-9)
	})

	// A stopwords-only query runs semantic search alone, unfused, so rows
	// carry cosine distances where lower is better.
	t.Run("UnfusedSemanticOrdersByDistance", func(t *testing.T) {
		results := mergeByDocument(&SearchParams{Query: "how do i", Mode: ModeFast, Limit: 10}, []Row{
			row("a:0", "a", 0.30, ""),
			row("b:0", "b", 0.20, ""),
			row("c:0", "c", 0.40, ""),
		})
		require.Equal(t, []string{"b", "a", "c"}, []string{results[0].DocID, results[1].DocID, results[2].DocID})
		require.InDelta(t, 0.80, results[0].Score, 1e-9)
	})
}

func TestHighlightFragmentSnippet(t *testing.T) {
	f := &highlightFragment{
		Text:          "🐡 Postgres queue",
		FragmentRange: [2]int{50, 67},
		MatchRanges:   [][2]int{{53, 61}, {62, 67}, {10, 20}, {60, 80}},
	}
	snippet := f.snippet()
	require.Equal(t, [][2]int{{3, 11}, {12, 17}}, snippet.MatchRanges)
}

func TestWindowSnippet(t *testing.T) {
	body := "Intro paragraph here.\n\nIn APIs idempotency is a powerful concept. An idempotent endpoint can be called any number of times while guaranteeing that side effects only occur once."

	// The fragment is the short sentence. A body that fits in the window is
	// shown whole.
	f := &highlightFragment{
		Text:          "In APIs idempotency is a powerful concept.",
		FragmentRange: [2]int{23, 65},
		MatchRanges:   [][2]int{{31, 42}},
	}
	snippet := windowSnippet(body, f, 300, nil)
	require.Equal(t, body, snippet.Text)
	require.Equal(t, [][2]int{{31, 42}}, snippet.MatchRanges)

	// A short window is cut at a word boundary with an ellipsis.
	snippet = windowSnippet(body, f, 60, nil)
	require.Equal(t, "In APIs idempotency is a powerful concept. An idempotent…", snippet.Text)

	// A fragment at the end of the body shifts the window back, starting at
	// a sentence boundary.
	f = &highlightFragment{
		Text:          "An idempotent endpoint can be called any number of times while guaranteeing that side effects only occur once.",
		FragmentRange: [2]int{66, 177},
		MatchRanges:   [][2]int{{69, 79}},
	}
	snippet = windowSnippet(body, f, 140, nil)
	require.Equal(t, "…An idempotent endpoint can be called any number of times while guaranteeing that side effects only occur once.", snippet.Text)
	require.Equal(t, "idempotent", string([]rune(snippet.Text)[snippet.MatchRanges[0][0]:snippet.MatchRanges[0][1]]))

	// Offsets are UTF-16, so astral characters count twice.
	body = "🐡 Puffer. Fish are great and so on."
	f = &highlightFragment{Text: "🐡 Puffer.", FragmentRange: [2]int{0, 10}, MatchRanges: [][2]int{{3, 9}}}
	snippet = windowSnippet(body, f, 300, nil)
	require.Equal(t, body, snippet.Text)
	require.Equal(t, [][2]int{{3, 9}}, snippet.MatchRanges)
}

func TestWholeBodySnippet(t *testing.T) {
	body := "🐡 Rain overnight.\n\nGoing to miss the tropical rain."
	fragments := []highlightFragment{
		{Text: "Going to miss the tropical rain.", FragmentRange: [2]int{20, 52}, MatchRanges: [][2]int{{47, 51}}},
		{Text: "🐡 Rain overnight.", FragmentRange: [2]int{0, 18}, MatchRanges: [][2]int{{3, 7}, {47, 51}}},
	}

	snippet := wholeBodySnippet(body, fragments, 700)
	require.Equal(t, body, snippet.Text)
	require.Equal(t, [][2]int{{3, 7}, {47, 51}}, snippet.MatchRanges)

	// Cut at a word boundary, dropping matches past the cut.
	snippet = wholeBodySnippet(body, fragments, 30)
	require.Equal(t, "🐡 Rain overnight.\n\nGoing to…", snippet.Text)
	require.Equal(t, [][2]int{{3, 7}}, snippet.MatchRanges)
}

func TestTruncateWords(t *testing.T) {
	require.Equal(t, "short", truncateWords("short", 10))
	require.Equal(t, "one two…", truncateWords("one two three four", 12))
}

// fakeTurbopuffer serves canned query responses and records requests.
type fakeTurbopuffer struct {
	mu       sync.Mutex
	requests []map[string]any
}

func (f *fakeTurbopuffer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)

	f.mu.Lock()
	f.requests = append(f.requests, body)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if strings.HasSuffix(r.URL.Path, "/hint_cache_warm") {
		_, _ = w.Write([]byte(`{"status":"ACCEPTED"}`))
		return
	}

	// The facets request is all aggregations.
	if queries, _ := body["queries"].([]any); len(queries) > 0 {
		if _, ok := queries[0].(map[string]any)["aggregate_by"]; ok {
			_, _ = w.Write([]byte(`{
				"results": [
					{"aggregation_groups": [{"type": "fragment", "count": 2}, {"type": "article", "count": 5}]},
					{"aggregation_groups": [{"year": 2017, "count": 3}, {"year": 2024, "count": 4}]}
				],
				"performance": {"server_total_ms": 8, "cache_temperature": "hot"}
			}`))
			return
		}
	}

	// The signals request is the one without rerank_by.
	if _, ok := body["rerank_by"]; !ok {
		_, _ = w.Write([]byte(`{
			"results": [
				{"rows": [{"id": "article:a:0", "doc_id": "article:a", "$dist": 12.5, "recency": 0.25}]},
				{"rows": [{"id": "fragment:b:2", "doc_id": "fragment:b", "$dist": 0.31}, {"id": "article:a:4", "doc_id": "article:a", "$dist": 0.4}]},
				{"rows": []}
			],
			"performance": {"server_total_ms": 20, "cache_temperature": "hot"}
		}`))
		return
	}

	_, _ = w.Write([]byte(`{
		"results": [{"rows": [
			{"id": "article:a:0", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a", "published_at": "2017-01-01T00:00:00Z", "$dist": 0.0164, "body": "Article A."},
			{"id": "fragment:b:2", "doc_id": "fragment:b", "type": "fragment", "title": "B", "url": "/fragments/b#x", "$dist": 0.0197, "body": "Fragment B."},
			{"id": "article:a:4", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a#y", "$dist": 0.0161, "body": "Later in A."}
		]}],
		"performance": {"server_total_ms": 30, "cache_temperature": "hot", "embedding_ms": 12}
	}`))
}

func TestSearchAndHandler(t *testing.T) {
	fake := &fakeTurbopuffer{}
	server := httptest.NewServer(fake)
	defer server.Close()

	client := &Client{APIKey: "key", BaseURL: server.URL, HTTPClient: server.Client()}
	searcher := &Searcher{Client: client, Namespace: "ns"}

	t.Run("Search", func(t *testing.T) {
		resp, err := searcher.Search(context.Background(), &SearchParams{Query: "postgres", Now: testNow})
		require.NoError(t, err)

		require.Len(t, resp.Results, 2)
		a := resp.Results[0]
		require.Equal(t, "article:a", a.DocID)
		require.InDelta(t, 0.0325, a.Score, 1e-9)
		require.Equal(t, map[string]int{"keyword": 1, "semantic": 2}, a.XRay.Ranks)
		require.InDelta(t, 0.25, *a.XRay.Recency, 1e-9)
		require.Equal(t, "fragment:b", resp.Results[1].DocID)

		require.Equal(t, []Facet{{Value: "article", Count: 5}, {Value: "fragment", Count: 2}}, resp.Facets.Types)
		require.Equal(t, []Facet{{Value: float64(2024), Count: 4}, {Value: float64(2017), Count: 3}}, resp.Facets.Years)

		require.InDelta(t, 30, resp.Timing.Search.ServerTotalMS, 1e-9)
		require.InDelta(t, 20, resp.Timing.Signals.ServerTotalMS, 1e-9)
		require.InDelta(t, 8, resp.Timing.Facets.ServerTotalMS, 1e-9)
		require.InDelta(t, 12, resp.Timing.Search.EmbeddingMS, 1e-9)
		require.NotNil(t, resp.Request)
	})

	handler := &Handler{Searcher: searcher, AllowOrigin: "*"}

	t.Run("HandlerSearch", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/search?q=postgres&types=article,fragment", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
		require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))

		var resp SearchResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Results, 2)
	})

	t.Run("HandlerBadRequest", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/search?q=x&types=tweet", nil))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.JSONEq(t, `{"error":"unknown type: \"tweet\""}`, rec.Body.String())
	})

	t.Run("HandlerWarm", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/warm", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	})

	t.Run("HandlerNotFoundAndMethod", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/nope", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)

		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/search", nil))
		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})
}

func TestIndex(t *testing.T) {
	var mu sync.Mutex
	var writes []map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)

		if strings.HasSuffix(r.URL.Path, "/query") {
			// Existing namespace: "keep" is unchanged, "stale" was removed,
			// "change" has an old hash.
			_, _ = w.Write([]byte(`{"rows": [
				{"id": "atom:change:0", "content_hash": "old"},
				{"id": "atom:keep:0", "content_hash": "` + keepHash() + `"},
				{"id": "atom:stale:0", "content_hash": "x"}
			]}`))
			return
		}

		mu.Lock()
		writes = append(writes, body)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"rows_affected": 1, "performance": {"embedding_tokens": 7}}`))
	}))
	defer server.Close()

	client := &Client{APIKey: "key", BaseURL: server.URL, HTTPClient: server.Client()}

	docs := make([]*Document, 0, 3)
	for _, slug := range []string{"keep", "change", "new"} {
		docs = append(docs, ChunkSource(&Source{Type: TypeAtom, Slug: slug, Text: slug + " text"})...)
	}

	stats, err := Index(context.Background(), client, "ns", docs, &IndexOptions{DryRun: true})
	require.NoError(t, err)
	require.Equal(t, &IndexStats{Total: 3, Unchanged: 1, Upserted: 2, Deleted: 1}, stats)
	require.Empty(t, writes)

	stats, err = Index(context.Background(), client, "ns", docs, nil)
	require.NoError(t, err)
	require.Equal(t, &IndexStats{Total: 3, Unchanged: 1, Upserted: 2, Deleted: 1, EmbeddingTokens: 7}, stats)

	require.Len(t, writes, 2)
	upserts := writes[0]["upsert_rows"].([]any)
	require.Len(t, upserts, 2)
	require.Equal(t, "atom:change:0", upserts[0].(map[string]any)["id"])
	require.Equal(t, "cosine_distance", writes[0]["distance_metric"])
	require.NotNil(t, writes[0]["schema"])
	require.Equal(t, []any{"atom:stale:0"}, writes[1]["deletes"])

	// Duplicate IDs are rejected rather than silently overwriting each other.
	_, err = Index(context.Background(), client, "ns", append(docs, docs[0]), &IndexOptions{DryRun: true})
	require.ErrorContains(t, err, "duplicate document ID")
}

func keepHash() string {
	return ChunkSource(&Source{Type: TypeAtom, Slug: "keep", Text: "keep text"})[0].ContentHash
}

func mustJSON(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func TestWindowSnippetCodeRanges(t *testing.T) {
	body := "Intro here.\n\nUse fmt.Println to print a line of output to stdout."
	f := &highlightFragment{FragmentRange: [2]int{13, 63}}

	// Ranges are shifted into the snippet. One outside the window is dropped
	// and one that runs past its edge is cut.
	snippet := windowSnippet(body, f, 44, []int{0, 5, 17, 28, 50, 65})
	require.Equal(t, "Use fmt.Println to print a line of output to…", snippet.Text)
	require.Equal(t, [][2]int{{4, 15}, {37, 44}}, snippet.CodeRanges)
	require.Equal(t, "fmt.Println", snippet.Text[4:15])
	require.Equal(t, "tput to", snippet.Text[37:44])
}
