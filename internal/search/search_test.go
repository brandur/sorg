package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

func TestParamsValidate(t *testing.T) {
	p := &Params{Query: "  postgres   queues "}
	require.NoError(t, p.Validate())
	require.Equal(t, "postgres queues", p.Query)
	require.Equal(t, ModeFast, p.Mode)
	require.Equal(t, DefaultLimit, p.Limit)

	require.EqualError(t, (&Params{Query: " "}).Validate(), "query is required")
	require.EqualError(t, (&Params{Query: strings.Repeat("a", MaxQueryChars+1)}).Validate(),
		"query must be at most 200 characters")
	require.EqualError(t, (&Params{Query: "x", Types: []string{"tweet"}}).Validate(), `unknown type: "tweet"`)
	require.EqualError(t, (&Params{Query: "x", Mode: "slow"}).Validate(), `unknown mode: "slow"`)
}

func toJSONValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(data, &out))
	return out
}

func TestRerankCandidateTokens(t *testing.T) {
	var (
		key    = []byte("key")
		params = &Params{Query: "postgres", Types: []string{"fragment", "article"}}
		ids    = []string{"article:a:0", "fragment:b:2"}
		token  = signCandidates(key, params, ids)
	)

	require.True(t, strings.HasPrefix(token, "article:a:0,fragment:b:2."))

	require.Equal(t, ids, verifyCandidates(key, params, token))
	// Types are signed regardless of order.
	require.Equal(t, ids, verifyCandidates(key, &Params{Query: "postgres", Types: []string{"article", "fragment"}}, token))

	for name, bad := range map[string]struct {
		params *Params
		token  string
		key    []byte
	}{
		"OtherQuery":  {&Params{Query: "sqlite", Types: params.Types}, token, key},
		"OtherTypes":  {&Params{Query: "postgres"}, token, key},
		"OtherKey":    {params, token, []byte("other")},
		"Tampered":    {params, strings.Replace(token, "article:a:0", "article:z:0", 1), key},
		"NoSignature": {params, "article:a:0,fragment:b:2", key},
		"Empty":       {params, "", key},
	} {
		require.Nil(t, verifyCandidates(bad.key, bad.params, bad.token), name)
	}

	// Too many IDs are refused even when signed.
	many := make([]string, maxRerankCandidates+1)
	for i := range many {
		many[i] = fmt.Sprintf("article:a:%d", i)
	}
	require.Nil(t, verifyCandidates(key, params, signCandidates(key, params, many)))
	require.Empty(t, signCandidates(key, params, nil))
}

func TestBuildRerankByIDQueries(t *testing.T) {
	params := &Params{Query: "postgres", Types: []string{"article"}, Mode: ModeRerank}
	ids := make([]string, 17)
	for i := range ids {
		ids[i] = fmt.Sprintf("article:a:%d", i)
	}
	bodies := BuildRerankByIDQueries(params, ids)
	require.Len(t, bodies, rerankParts)
	require.Len(t, filteredIDs(bodies[0]["filters"]), 9)
	require.Len(t, filteredIDs(bodies[1]["filters"]), 8)
	require.Equal(t, 9, bodies[0]["limit"])
	require.Contains(t, bodies[0]["include_attributes"], "context_text")
	require.Equal(t, map[string]any{"model": RerankModel, "attribute": "context_text", "query": "postgres"}, bodies[0]["rerank_by"])
	require.Equal(t, toJSONValue(t, []any{"And", []any{typeFilter(params.Types), []any{"id", "In", ids[:9]}}}), toJSONValue(t, bodies[0]["filters"]))

	// A single candidate is one request.
	require.Len(t, BuildRerankByIDQueries(params, ids[:1]), 1)
}

func TestMergeReranked(t *testing.T) {
	row := func(id string, dist float64) Row {
		return Row{"id": json.RawMessage(strconv.Quote(id)), "$dist": json.RawMessage(strconv.FormatFloat(dist, 'f', -1, 64))}
	}
	merged := mergeReranked([]*QueryResponse{
		{Rows: []Row{row("c", 0.9), row("a", 0.5)}},
		{Rows: []Row{row("d", 0.7), row("b", 0.5)}},
	})
	ids := make([]string, 0, len(merged.Results[0].Rows))
	for _, r := range merged.Results[0].Rows {
		ids = append(ids, r.ID())
	}
	// By score, with ties broken by ID.
	require.Equal(t, []string{"c", "d", "a", "b"}, ids)
}

func TestBuildQueries(t *testing.T) {
	t.Run("FastWithAllSignals", func(t *testing.T) {
		params := &Params{Query: "postgres", Types: []string{TypeArticle}, Now: testNow}
		require.NoError(t, params.Validate())

		// Fast mode is a single request: each signal unfused, then facets.
		body := BuildSignalsQuery(params, true)
		require.NotContains(t, body, "rerank_by")
		queries := body["queries"].([]any)
		require.Len(t, queries, 5) // keyword, semantic, fuzzy, type facets, year facets

		keyword := queries[0].(map[string]any)
		require.Equal(t, candidatesPerSubquery, keyword["limit"].(map[string]any)["total"])
		require.Contains(t, keyword["include_attributes"], "body")
		require.Contains(t, keyword["compute_attributes"], "highlight")
		require.Contains(t, keyword["compute_attributes"], "recency")

		semantic := queries[1].(map[string]any)
		require.Equal(t, []any{"context_text", "ANN", []any{"Embed", "postgres"}}, semantic["rank_by"])
		require.Equal(t, []any{"type", "In", []string{TypeArticle}}, semantic["filters"])
		require.NotContains(t, semantic["include_attributes"], "context_text")
		require.NotContains(t, semantic["compute_attributes"], "recency")

		require.Contains(t, queries[3].(map[string]any), "aggregate_by")
		require.Contains(t, queries[4].(map[string]any), "aggregate_by")
	})

	t.Run("LongQuerySkipsFuzzy", func(t *testing.T) {
		params := &Params{Query: "why do microservices hurt so much", Now: testNow}
		require.NoError(t, params.Validate())
		require.Len(t, signals(params), 2)
		require.Len(t, BuildSignalsQuery(params, true)["queries"], 4)
	})

	t.Run("StopwordsOnlyIsSemanticOnly", func(t *testing.T) {
		params := &Params{Query: "how do i", Now: testNow}
		require.NoError(t, params.Validate())

		require.Nil(t, FacetQueries(params)) // no keyword signal to count
		require.Len(t, BuildSignalsQuery(params, true)["queries"], 1)
	})

	t.Run("Rerank", func(t *testing.T) {
		params := &Params{Query: "postgres", Mode: ModeRerank, Now: testNow}
		require.NoError(t, params.Validate())

		body := BuildRerankQuery(params)
		require.Equal(t, map[string]any{"model": RerankModel, "attribute": "context_text", "query": "postgres"}, body["rerank_by"])
		queries := body["queries"].([]any)
		require.Len(t, queries, 3)
		for _, q := range queries {
			q := q.(map[string]any)
			require.Contains(t, q["include_attributes"], "context_text")
			require.Equal(t, rerankCandidatesPerSubquery, q["limit"].(map[string]any)["total"])
			// Fused subqueries must define computed attributes identically.
			require.Equal(t, queries[0].(map[string]any)["compute_attributes"], q["compute_attributes"])
		}
		require.Equal(t, rerankCandidatesPerSubquery*len(queries), body["limit"])

		// The signals request alongside it is trimmed to ranks, but keeps
		// the full candidate count so ranks match fast mode's.
		signalsQueries := BuildSignalsQuery(params, false)["queries"].([]any)
		require.Len(t, signalsQueries, 5)
		for _, q := range signalsQueries[:3] {
			q := q.(map[string]any)
			require.Equal(t, []string{"doc_id"}, q["include_attributes"])
			require.Equal(t, candidatesPerSubquery, q["limit"].(map[string]any)["total"])
		}
	})
}

func TestLexicalFilter(t *testing.T) {
	prefix := map[string]any{"last_as_prefix": true}
	require.Equal(t, []any{"Or", []any{
		[]any{"title", "ContainsAnyToken", "postgres queues", prefix},
		[]any{"heading", "ContainsAnyToken", "postgres queues", prefix},
		// No prefix matching on body: it's very slow (see lexicalFilter).
		[]any{"body", "ContainsAnyToken", "postgres queues"},
		[]any{"keywords", "Contains", "why postgres queues"},
	}}, lexicalFilter("why postgres queues"))
}

func TestFuseRRF(t *testing.T) {
	row := func(id string) Row {
		return Row{"id": mustJSON(id), "doc_id": mustJSON(strings.Split(id, "#")[0]), "$dist": mustJSON(0.5)}
	}
	params := &Params{Query: "postgres", Now: testNow}
	require.NoError(t, params.Validate())
	require.Equal(t, []string{SignalKeyword, SignalSemantic, SignalFuzzy}, signals(params))

	rows := fuseRRF(params, []QueryResult{
		{Rows: []Row{row("a#0"), row("b#0")}}, // keyword
		{Rows: []Row{row("b#0"), row("a#1")}}, // semantic
		{Rows: []Row{row("c#0")}},             // fuzzy
	})

	ids := make([]string, 0, len(rows))
	scores := make(map[string]float64)
	for _, r := range rows {
		ids = append(ids, r.ID())
		scores[r.ID()] = r.Dist()
	}
	// b#0 was ranked by two signals, so its contributions are summed.
	require.Equal(t, []string{"b#0", "a#1", "a#0", "c#0"}, ids)
	require.InDelta(t, 1.0/62+1.2/61, scores["b#0"], 1e-12)
	require.InDelta(t, 1.2/62, scores["a#1"], 1e-12)
	require.InDelta(t, 1.0/61, scores["a#0"], 1e-12)
	require.InDelta(t, 0.5/61, scores["c#0"], 1e-12)

	// Merged by document, a's chunks sum to exact document-level RRF.
	results := mergeByDocument(params, rows, nil)
	require.Equal(t, "a", results[1].DocID)
	require.InDelta(t, 1.0/61+1.2/62, results[1].Score, 1e-12)
	require.Equal(t, 2, results[1].XRay.FusedChunks)

	// Input rows aren't modified.
	require.InDelta(t, 0.5, row("b#0").Dist(), 1e-12)

	// A single signal isn't fused.
	params = &Params{Query: "how do i", Now: testNow}
	require.NoError(t, params.Validate())
	unfused := []Row{row("a#0")}
	require.Equal(t, unfused, fuseRRF(params, []QueryResult{{Rows: unfused}}))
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
		results := mergeByDocument(&Params{Query: "postgres", Mode: ModeFast, Limit: 2}, rows, nil)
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
		results := mergeByDocument(&Params{Query: "postgres", Mode: ModeRerank, Limit: 10}, rows, nil)
		require.Len(t, results, 3)
		require.Equal(t, "b", results[0].DocID)
		require.InDelta(t, 0.016, results[1].Score, 1e-9)
	})

	// A stopwords-only query runs semantic search alone, unfused, so rows
	// carry cosine distances where lower is better.
	t.Run("UnfusedSemanticOrdersByDistance", func(t *testing.T) {
		results := mergeByDocument(&Params{Query: "how do i", Mode: ModeFast, Limit: 10}, []Row{
			row("a:0", "a", 0.30, ""),
			row("b:0", "b", 0.20, ""),
			row("c:0", "c", 0.40, ""),
		}, nil)
		require.Equal(t, []string{"b", "a", "c"}, []string{results[0].DocID, results[1].DocID, results[2].DocID})
		require.InDelta(t, 0.80, results[0].Score, 1e-9)
	})

	// A document with the query as a keyword comes before even preferred ones,
	// in both modes, but not if the query's only part of the keyword.
	t.Run("KeywordFirst", func(t *testing.T) {
		withKeyword := append(slices.Clone(rows), row("d:0", "d", 0.001, ""))
		withKeyword[len(withKeyword)-1]["keywords"] = mustJSON([]string{"goth"})

		for _, mode := range []Mode{ModeFast, ModeRerank} {
			results := mergeByDocument(&Params{Query: "Goth", Mode: mode, Limit: 2}, withKeyword, map[string]bool{"c": true})
			require.Equal(t, []string{"d", "c"}, []string{results[0].DocID, results[1].DocID})

			results = mergeByDocument(&Params{Query: "got", Mode: mode, Limit: 10}, withKeyword, nil)
			require.Equal(t, "d", results[len(results)-1].DocID)
		}
	})

	// Preferred documents come first even with lower scores, and the limit
	// applies after, so they aren't cut.
	t.Run("PreferredFirst", func(t *testing.T) {
		results := mergeByDocument(&Params{Query: "postgres", Mode: ModeFast, Limit: 2}, rows, map[string]bool{"c": true})
		require.Equal(t, []string{"c", "a"}, []string{results[0].DocID, results[1].DocID})
		require.InDelta(t, 0.010, results[0].Score, 1e-9)
	})
}

func TestExactMatches(t *testing.T) {
	keywordRows := func(docIDs ...string) QueryResult {
		rows := make([]Row, 0, len(docIDs))
		for _, d := range docIDs {
			rows = append(rows, Row{"id": mustJSON(d + ":0"), "doc_id": mustJSON(d)})
		}
		return QueryResult{Rows: rows}
	}
	typeFacet := func(counts map[string]int) []QueryResult {
		groups := make([]map[string]any, 0, len(counts))
		for typ, n := range counts {
			groups = append(groups, map[string]any{"type": typ, "count": float64(n)})
		}
		return []QueryResult{{AggregationGroups: groups}}
	}

	// signalResults in the order of signals(params), with keyword results
	// for the given documents and none for other signals.
	signalResults := func(params *Params, docIDs ...string) []QueryResult {
		var results []QueryResult
		for _, sig := range signals(params) {
			if sig == SignalKeyword {
				results = append(results, keywordRows(docIDs...))
			} else {
				results = append(results, QueryResult{})
			}
		}
		return results
	}

	fast := &Params{Query: "sinatra", Mode: ModeFast}

	t.Run("FewMatches", func(t *testing.T) {
		got := exactMatches(fast, signalResults(fast, "page:about", "article:a"), typeFacet(map[string]int{"page": 1, "article": 1}))
		require.Equal(t, map[string]bool{"page:about": true, "article:a": true}, got)
	})

	t.Run("ManyMatches", func(t *testing.T) {
		got := exactMatches(fast, signalResults(fast, "article:a"), typeFacet(map[string]int{"article": exactMatchMaxDocs + 1}))
		require.Nil(t, got)
	})

	t.Run("NoMatches", func(t *testing.T) {
		require.Nil(t, exactMatches(fast, signalResults(fast), typeFacet(map[string]int{})))
	})

	// The facet ignores the type filter, so only selected types count.
	t.Run("TypeFilter", func(t *testing.T) {
		params := &Params{Query: "sinatra", Mode: ModeFast, Types: []string{TypePage}}
		facets := typeFacet(map[string]int{"page": 1, "article": exactMatchMaxDocs})
		require.Equal(t, map[string]bool{"page:about": true}, exactMatches(params, signalResults(params, "page:about"), facets))
	})

	t.Run("Rerank", func(t *testing.T) {
		params := &Params{Query: "sinatra", Mode: ModeRerank}
		require.Nil(t, exactMatches(params, signalResults(params, "page:about"), typeFacet(map[string]int{"page": 1})))
	})

	t.Run("NoFacets", func(t *testing.T) {
		require.Nil(t, exactMatches(fast, signalResults(fast, "page:about"), nil))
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
	w.Header().Set("X-Trace-Id", "fake-trace")

	if strings.HasSuffix(r.URL.Path, "/hint_cache_warm") {
		_, _ = w.Write([]byte(`{"status":"ACCEPTED"}`))
		return
	}

	// A rerank of given chunk IDs (in an "id In" filter) scores each one.
	if ids := filteredIDs(body["filters"]); ids != nil {
		rows := map[string]string{
			"article:a:0":  `{"id": "article:a:0", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a", "published_at": "2017-01-01T00:00:00Z", "$dist": 0.7, "body": "Article A."}`,
			"article:a:4":  `{"id": "article:a:4", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a#y", "$dist": 0.5, "body": "Later in A."}`,
			"fragment:b:2": `{"id": "fragment:b:2", "doc_id": "fragment:b", "type": "fragment", "title": "B", "url": "/fragments/b#x", "$dist": 0.9, "body": "Fragment B."}`,
		}
		var out []string
		for _, id := range ids {
			out = append(out, rows[id])
		}
		fmt.Fprintf(w, `{"rows": [%s], "performance": {"server_total_ms": 35, "cache_temperature": "hot", "reranking_ms": 25}}`, strings.Join(out, ","))
		return
	}

	// Rerank mode's search request fuses its subqueries with a model.
	if _, ok := body["rerank_by"]; ok {
		_, _ = w.Write([]byte(`{
			"results": [{"rows": [
				{"id": "fragment:b:2", "doc_id": "fragment:b", "type": "fragment", "title": "B", "url": "/fragments/b#x", "$dist": 0.9, "body": "Fragment B."},
				{"id": "article:a:0", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a", "published_at": "2017-01-01T00:00:00Z", "$dist": 0.7, "body": "Article A."}
			]}],
			"performance": {"server_total_ms": 50, "cache_temperature": "hot", "embedding_ms": 12, "reranking_ms": 30}
		}`))
		return
	}

	// The signals request has a result for each signal (keyword, semantic,
	// and fuzzy for "postgres"), then type and year facets.
	_, _ = w.Write([]byte(`{
		"results": [
			{"rows": [{"id": "article:a:0", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a", "published_at": "2017-01-01T00:00:00Z", "$dist": 12.5, "recency": 0.25, "body": "Article A."}]},
			{"rows": [
				{"id": "fragment:b:2", "doc_id": "fragment:b", "type": "fragment", "title": "B", "url": "/fragments/b#x", "$dist": 0.31, "body": "Fragment B."},
				{"id": "article:a:4", "doc_id": "article:a", "type": "article", "title": "A", "url": "/a#y", "$dist": 0.4, "body": "Later in A."}
			]},
			{"rows": []},
			{"aggregation_groups": [{"type": "fragment", "count": 2}, {"type": "article", "count": 5}]},
			{"aggregation_groups": [{"year": 2017, "count": 3}, {"year": 2024, "count": 4}]}
		],
		"performance": {"server_total_ms": 20, "cache_temperature": "hot", "embedding_ms": 12}
	}`))
}

// filteredIDs returns the IDs in an ["id", "In", [...]] filter anywhere in
// filters, or nil if there's none.
func filteredIDs(filters any) []string {
	f, ok := filters.([]any)
	if !ok {
		return nil
	}
	if len(f) == 3 && f[0] == "id" && f[1] == "In" {
		var ids []string
		for _, id := range f[2].([]any) {
			ids = append(ids, id.(string))
		}
		return ids
	}
	for _, sub := range f {
		if ids := filteredIDs(sub); ids != nil {
			return ids
		}
	}
	return nil
}

func TestSearchAndHandler(t *testing.T) {
	fake := &fakeTurbopuffer{}
	server := httptest.NewServer(fake)
	defer server.Close()

	client := &Client{APIKey: "key", BaseURL: server.URL, HTTPClient: server.Client()}
	searcher := &Searcher{Client: client, Namespace: "ns"}

	t.Run("Search", func(t *testing.T) {
		resp, err := searcher.Search(context.Background(), &Params{Query: "postgres", Now: testNow})
		require.NoError(t, err)
		require.Equal(t, FusionRRF, resp.Fusion)

		// a is keyword #1 (one chunk) and semantic #2 (another chunk). b is
		// semantic #1.
		require.Len(t, resp.Results, 2)
		a := resp.Results[0]
		require.Equal(t, "article:a", a.DocID)
		require.InDelta(t, 1.0/61+1.2/62, a.Score, 1e-12)
		require.Equal(t, 2, a.XRay.FusedChunks)
		require.Equal(t, map[string]int{"keyword": 1, "semantic": 2}, a.XRay.Ranks)
		require.InDelta(t, 0.25, *a.XRay.Recency, 1e-9)
		require.Equal(t, "fragment:b", resp.Results[1].DocID)
		require.InDelta(t, 1.2/61, resp.Results[1].Score, 1e-12)

		require.Equal(t, []Facet{{Value: "article", Count: 5}, {Value: "fragment", Count: 2}}, resp.Facets.Types)
		require.Equal(t, []Facet{{Value: float64(2024), Count: 4}, {Value: float64(2017), Count: 3}}, resp.Facets.Years)

		// One request returns everything.
		require.Len(t, resp.Timing.Requests, 1)
		req := resp.Timing.Requests[0]
		require.Equal(t, "search", req.Name)
		require.Equal(t, []string{ReturnsResults, ReturnsRanks, ReturnsFacets}, req.Returns)
		require.InDelta(t, 20, req.ServerTotalMS, 1e-9)
		require.InDelta(t, 12, req.EmbeddingMS, 1e-9)
		require.Positive(t, req.RoundTripMS)
		require.GreaterOrEqual(t, req.StartMS, 0.0)
		require.NotNil(t, req.Client)
		require.Contains(t, []string{"new", "reused"}, req.Client.Conn)
		require.Positive(t, req.Client.ResponseBytes)
		require.Equal(t, "fake-trace", req.Client.TraceID)
		require.GreaterOrEqual(t, resp.Timing.FusionStartMS, req.StartMS)

		// Fields kept for older JavaScript all describe that request.
		require.InDelta(t, 20, resp.Timing.Search.ServerTotalMS, 1e-9)
		require.InDelta(t, 20, resp.Timing.Signals.ServerTotalMS, 1e-9)
		require.InDelta(t, 20, resp.Timing.Facets.ServerTotalMS, 1e-9)
		require.NotNil(t, resp.Request)

		// Candidates for a rerank are each signal's top chunks, signed.
		require.Equal(t, []string{"article:a:0", "fragment:b:2", "article:a:4"},
			verifyCandidates(searcher.candidateKey(), &Params{Query: "postgres"}, resp.RerankCandidates))
	})

	t.Run("SearchRerank", func(t *testing.T) {
		resp, err := searcher.Search(context.Background(), &Params{Query: "postgres", Mode: ModeRerank, Now: testNow})
		require.NoError(t, err)
		require.Equal(t, FusionRerank, resp.Fusion)

		require.Len(t, resp.Results, 2)
		require.Equal(t, "fragment:b", resp.Results[0].DocID)
		require.InDelta(t, 0.9, resp.Results[0].Score, 1e-12)
		require.Equal(t, map[string]int{"semantic": 1}, resp.Results[0].XRay.Ranks)
		require.Len(t, resp.Facets.Types, 2)

		require.Len(t, resp.Timing.Requests, 2)
		require.Equal(t, "search", resp.Timing.Requests[0].Name)
		require.Equal(t, []string{ReturnsResults}, resp.Timing.Requests[0].Returns)
		require.InDelta(t, 30, resp.Timing.Requests[0].RerankingMS, 1e-9)
		require.Equal(t, "signals", resp.Timing.Requests[1].Name)
		require.Equal(t, []string{ReturnsRanks, ReturnsFacets}, resp.Timing.Requests[1].Returns)

		require.InDelta(t, 50, resp.Timing.Search.ServerTotalMS, 1e-9)
		require.InDelta(t, 20, resp.Timing.Signals.ServerTotalMS, 1e-9)
		require.Contains(t, resp.Request, "rerank_by")
	})

	t.Run("SearchError", func(t *testing.T) {
		failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}))
		defer failing.Close()

		failingSearcher := &Searcher{
			Client:    &Client{APIKey: "key", BaseURL: failing.URL, HTTPClient: failing.Client()},
			Namespace: "ns",
		}

		// Rerank mode sends two queries in parallel.
		_, err := failingSearcher.Search(context.Background(), &Params{Query: "postgres", Mode: ModeRerank, Now: testNow})
		require.ErrorContains(t, err, "error querying turbopuffer")
	})

	fast, err := searcher.Search(context.Background(), &Params{Query: "postgres", Now: testNow})
	require.NoError(t, err)
	candidates := fast.RerankCandidates

	t.Run("SearchRerankCandidates", func(t *testing.T) {
		resp, err := searcher.Search(context.Background(), &Params{Query: "postgres", Mode: ModeRerank, Now: testNow, Candidates: candidates})
		require.NoError(t, err)
		require.Equal(t, FusionRerank, resp.Fusion)

		// The candidates are scored in two parallel requests, whose results
		// merge by score. Both of a's chunks were scored, and its best
		// counts.
		require.Len(t, resp.Results, 2)
		require.Equal(t, "fragment:b", resp.Results[0].DocID)
		require.InDelta(t, 0.9, resp.Results[0].Score, 1e-12)
		require.Equal(t, "article:a", resp.Results[1].DocID)
		require.InDelta(t, 0.7, resp.Results[1].Score, 1e-12)
		require.Equal(t, 2, resp.Results[1].XRay.FusedChunks)
		require.Equal(t, map[string]int{"semantic": 1}, resp.Results[0].XRay.Ranks)
		require.Len(t, resp.Facets.Types, 2)

		require.Len(t, resp.Timing.Requests, 3)
		for i, name := range []string{"search-1", "search-2"} {
			require.Equal(t, name, resp.Timing.Requests[i].Name)
			require.Equal(t, []string{ReturnsResults}, resp.Timing.Requests[i].Returns)
			require.InDelta(t, 25, resp.Timing.Requests[i].RerankingMS, 1e-9)
		}
		require.Equal(t, "signals", resp.Timing.Requests[2].Name)
		require.InDelta(t, 35, resp.Timing.Search.ServerTotalMS, 1e-9)

		bodies, ok := resp.Request.([]any)
		require.True(t, ok)
		require.Len(t, bodies, 2)
		require.Equal(t, []string{"article:a:0", "fragment:b:2"}, filteredIDs(toJSONValue(t, bodies[0]).(map[string]any)["filters"]))
		require.Equal(t, []string{"article:a:4"}, filteredIDs(toJSONValue(t, bodies[1]).(map[string]any)["filters"]))
	})

	t.Run("SearchRerankBadCandidates", func(t *testing.T) {
		// Candidates signed for another query, or tampered with, are ignored,
		// and the rerank retrieves its own.
		for _, params := range []*Params{
			{Query: "sqlite", Mode: ModeRerank, Now: testNow, Candidates: candidates},
			{Query: "postgres", Mode: ModeRerank, Now: testNow, Candidates: "article:x:0," + candidates},
		} {
			resp, err := searcher.Search(context.Background(), params)
			require.NoError(t, err)
			require.Len(t, resp.Timing.Requests, 2)
			require.Equal(t, "search", resp.Timing.Requests[0].Name)
			require.Contains(t, resp.Request, "queries")
		}
	})

	handler := &Handler{Searcher: searcher, AllowOrigin: "*"}

	t.Run("HandlerRerankCandidates", func(t *testing.T) {
		// Its own handler, so as not to count toward the instance requests
		// that HandlerSearch checks.
		handler := &Handler{Searcher: searcher, AllowOrigin: "*"}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet,
			"/api/search?q=postgres&mode=rerank&candidates="+url.QueryEscape(candidates), nil))
		require.Equal(t, http.StatusOK, rec.Code)
		serverTiming := rec.Header().Get("Server-Timing")
		require.Contains(t, serverTiming, `tpuf-search-1;dur=35`)
		require.Contains(t, serverTiming, `rerank-search-2;dur=25`)
	})

	t.Run("HandlerSearch", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/search?q=postgres&types=article,fragment", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "public, max-age=300", rec.Header().Get("Cache-Control"))
		require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "*", rec.Header().Get("Timing-Allow-Origin"))

		var resp Response
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Results, 2)

		// The handler's first search, so a fresh instance.
		require.Equal(t, int64(1), resp.Timing.InstanceRequest)
		serverTiming := rec.Header().Get("Server-Timing")
		require.Contains(t, serverTiming, `app;dur=`)
		require.Contains(t, serverTiming, `tpuf-search;dur=20;desc="Turbopuffer search"`)
		require.Contains(t, serverTiming, `embed-search;dur=12`)
		require.Contains(t, serverTiming, `instance;desc="fresh"`)

		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/search?q=postgres", nil))
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Equal(t, int64(2), resp.Timing.InstanceRequest)
		require.NotContains(t, rec.Header().Get("Server-Timing"), "instance")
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

func TestClientTiming(t *testing.T) {
	server := httptest.NewServer(&fakeTurbopuffer{})
	defer server.Close()

	// A client of its own, so its first request needs a new connection.
	client := &Client{APIKey: "key", BaseURL: server.URL, HTTPClient: &http.Client{Transport: &http.Transport{}}}
	body := map[string]any{"queries": []any{}}

	resp, err := client.Query(context.Background(), "ns", body)
	require.NoError(t, err)
	timing := resp.Client
	require.Equal(t, "new", timing.Conn)
	require.Positive(t, timing.ConnMS)
	require.Positive(t, timing.ConnectMS) // plain HTTP, so no TLS
	require.Zero(t, timing.TLSMS)
	require.Positive(t, timing.WaitMS)
	require.Positive(t, timing.ResponseBytes)
	require.Equal(t, "fake-trace", timing.TraceID)

	// The connection is kept open and reused.
	resp, err = client.Query(context.Background(), "ns", body)
	require.NoError(t, err)
	require.Equal(t, "reused", resp.Client.Conn)
	require.Zero(t, resp.Client.ConnectMS)
}
