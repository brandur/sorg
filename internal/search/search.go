// Package search indexes the site's content into Turbopuffer and serves search
// queries against it.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Tunables for ranking. These are deliberately all in one place since they're
// the knobs that'll want tweaking as search gets real use.
const (
	// Weights for BM25 matches in each text field, summed together.
	titleWeight   = 3.0
	headingWeight = 1.5
	bodyWeight    = 1.0

	// keywordsWeight is added for a document with the query as one of its
	// keywords (see Source.Keywords). It's far more than BM25 gives, so that
	// the document is always the first keyword match, and so always retrieved.
	// mergeByDocument then lists it first.
	keywordsWeight = 100.0

	// prefixWeight scales prefix matches on the query's last word, which
	// let results appear while a word is still being typed ("postg"). A
	// prefix clause scores a flat 1.0 per match rather than a real BM25
	// score, so it's kept small relative to full-word matches.
	prefixWeight = 0.5

	// recencyWeight scales the recency boost added to the BM25 score. Recency
	// is a Decay function that's 1.0 for something published today, 0.5 for
	// something published recencyMidpoint ago, and approaches 0 from there.
	recencyWeight   = 0.75
	recencyMidpoint = "1095d" // ~3 years

	// RRF weights for each subquery's results. Semantic is weighted a bit
	// above keyword because the corpus is prose and people tend to search it
	// with half-remembered ideas rather than exact words.
	rrfWeightKeyword  = 1.0
	rrfWeightSemantic = 1.2
	rrfWeightFuzzy    = 0.5

	// exactMatchMaxDocs is the most documents a fast search's words can
	// match for documents containing them to be listed before any that
	// don't. Few matches means a specific term, like a name ("sinatra"), and
	// then a document that contains it beats one that's only semantically
	// similar, which RRF alone doesn't ensure: a result at keyword rank 5
	// scores below one at semantic rank 8. Vague queries match hundreds of
	// documents on common words, where semantic matches are often better.
	// Tuned on ~2,700 documents. See "Preferring exact matches" in
	// docs/search.md.
	exactMatchMaxDocs = 15

	// rrfK is RRF's rank constant: a result at rank r (1-based) in a signal
	// contributes weight / (rrfK + r). 60 is the conventional value, and is
	// what Turbopuffer uses, so scores match those it produced when fusion
	// ran inside Turbopuffer.
	rrfK = 60

	// candidatesPerSubquery is the number of documents each subquery
	// contributes to RRF fusion, and to x-ray ranks.
	candidatesPerSubquery = 20

	// rerankCandidatesPerSubquery is the number of documents each subquery
	// contributes in rerank mode. The model re-scores the union of these, and
	// its latency grows with the text it reads, so this is kept lower than
	// for RRF. Candidates ranked this deep by every signal rarely make the
	// top results after reranking.
	rerankCandidatesPerSubquery = 10

	// rerankParts is how many parallel requests a rerank by chunk ID is split
	// into. Each call to the reranking model has a high fixed cost, but
	// scoring two halves at once was still ~20 ms faster than scoring
	// everything in one call, and more parts didn't help further. Scores from
	// the model are absolute, so the parts' results merge by score.
	rerankParts = 2

	// maxRerankCandidates caps the chunk IDs accepted in a candidates token.
	maxRerankCandidates = 3 * rerankCandidatesPerSubquery

	// minFuzzyQueryChars is the shortest query that gets a fuzzy title
	// subquery. Shorter queries produce too many spurious fuzzy matches.
	minFuzzyQueryChars = 5

	// MaxQueryChars caps query length to keep requests (and embedding and
	// reranking costs) bounded.
	MaxQueryChars = 200

	// RerankModel is the cross-encoder Turbopuffer uses in rerank mode.
	RerankModel = "zeroentropy/zerank-2"

	// DefaultLimit is the number of results returned.
	DefaultLimit = 10
)

// Mode selects how subquery results are combined.
type Mode string

const (
	// ModeFast fuses subquery results with reciprocal rank fusion (RRF) in the
	// search API. It's cheap and fast enough to run on every keystroke.
	ModeFast Mode = "fast"

	// ModeRerank sends the union of subquery candidates through a
	// cross-encoder reranking model inside Turbopuffer. It's slower and costs
	// more, so it's used when a user submits a query explicitly.
	ModeRerank Mode = "rerank"
)

// Signal names for each subquery, used as keys in x-ray output.
const (
	SignalKeyword  = "keyword"
	SignalSemantic = "semantic"
	SignalFuzzy    = "fuzzy"
)

// Params are the inputs to a search.
type Params struct {
	Query string
	Types []string
	Mode  Mode
	Limit int

	// Now is used as the origin of the recency boost. Defaults to the current
	// time, and is mainly here for testing.
	Now time.Time

	// Candidates is an optional signed list of chunk IDs to rerank, taken
	// from a fast search's Response.RerankCandidates for the same query
	// and types. With valid candidates, rerank mode scores them directly
	// instead of retrieving them again. An invalid token is ignored.
	Candidates string
}

// Validate normalizes and checks params.
func (p *Params) Validate() error {
	p.Query = normalizeSpace(p.Query)
	if p.Query == "" {
		return errors.New("query is required")
	}
	if utf8.RuneCountInString(p.Query) > MaxQueryChars {
		return fmt.Errorf("query must be at most %d characters", MaxQueryChars)
	}

	for _, t := range p.Types {
		if !slices.Contains(AllTypes, t) {
			return fmt.Errorf("unknown type: %q", t)
		}
	}

	switch p.Mode {
	case "":
		p.Mode = ModeFast
	case ModeFast, ModeRerank:
	default:
		return fmt.Errorf("unknown mode: %q", p.Mode)
	}

	if p.Limit <= 0 || p.Limit > 50 {
		p.Limit = DefaultLimit
	}
	if p.Now.IsZero() {
		p.Now = time.Now()
	}
	return nil
}

// Response is what the search API returns to the browser.
type Response struct {
	Query   string    `json:"query"`
	Mode    Mode      `json:"mode"`
	Results []*Result `json:"results"`
	Facets  Facets    `json:"facets"`
	Timing  Timing    `json:"timing"`

	// Fusion is how Results were ranked: "rrf" (fused in the search API),
	// "rerank" (by a model in Turbopuffer), or "none" (a single semantic
	// subquery, so its raw ranking).
	Fusion string `json:"fusion"`

	// Request is the exact query body that was sent to Turbopuffer to produce
	// Results, shown in x-ray mode. When results came from several parallel
	// requests, it's a list of their bodies.
	Request any `json:"request"`

	// RerankCandidates, in fast mode, is a signed list of the chunks a rerank
	// of the same query would score: the union of each signal's top
	// candidates. Sending it back as the `candidates` parameter of a rerank
	// search skips retrieving them again. It's opaque to the browser.
	RerankCandidates string `json:"rerank_candidates,omitempty"`
}

// Fusion values for Response.Fusion.
const (
	FusionNone   = "none"
	FusionRerank = "rerank"
	FusionRRF    = "rrf"
)

// Result is a single search result.
type Result struct {
	ID          string   `json:"id"`
	DocID       string   `json:"doc_id"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Heading     string   `json:"heading,omitempty"`
	URL         string   `json:"url"`
	ImageURL    string   `json:"image_url,omitempty"`
	PublishedAt string   `json:"published_at"`
	Snippet     *Snippet `json:"snippet,omitempty"`
	Score       float64  `json:"score"`
	XRay        *XRay    `json:"xray"`
}

// Snippet is a highlighted fragment of a result's text. Match ranges are
// [start, end) offsets in UTF-16 code units, which is what JavaScript strings
// use, so the browser can slice Text directly.
type Snippet struct {
	Text        string   `json:"text"`
	MatchRanges [][2]int `json:"match_ranges,omitempty"`

	// CodeRanges are the parts of Text that are code, as UTF-16 offsets.
	CodeRanges [][2]int `json:"code_ranges,omitempty"`
}

// XRay explains how a result was ranked.
type XRay struct {
	// Ranks maps a signal name (keyword, semantic, fuzzy) to the 1-based
	// position this result had in that subquery's results. Absent means the
	// subquery didn't return it.
	Ranks map[string]int `json:"ranks"`

	// Scores maps a signal name to the raw score from that subquery: BM25
	// score for keyword, cosine distance for semantic.
	Scores map[string]float64 `json:"scores"`

	// Recency is the value of the recency boost (0 to 1) before weighting.
	Recency *float64 `json:"recency,omitempty"`

	// FusedChunks is the number of chunks of this document that came back
	// from fusion and were merged into this result.
	FusedChunks int `json:"fused_chunks"`
}

// Facets are result counts by type and year.
type Facets struct {
	Types []Facet `json:"types"`
	Years []Facet `json:"years"`
}

// Facet is a single facet value and the number of documents matching it.
type Facet struct {
	Value any `json:"value"`
	Count int `json:"count"`
}

// Timing is latency information for x-ray mode.
type Timing struct {
	// Requests has an entry for every request sent to Turbopuffer, all of
	// which run in parallel. The first is always the one that produced
	// Results.
	Requests []*RequestTiming `json:"requests"`

	// FusionMS is the time the search API spent combining Turbopuffer's
	// results: RRF and merging chunks into one result per document.
	FusionMS float64 `json:"fusion_ms"`

	// FusionStartMS is when fusion started, in milliseconds since the search
	// did.
	FusionStartMS float64 `json:"fusion_start_ms"`

	// InstanceRequest is how many searches the serving process has handled,
	// including this one. 1 means a fresh instance, like a Lambda cold start.
	InstanceRequest int64 `json:"instance_request,omitempty"`

	// TotalMS is the time spent in the search API, including network round
	// trips to Turbopuffer.
	TotalMS float64 `json:"total_ms"`

	// Search, Signals, and Facets are the Turbopuffer performance of the
	// requests that returned results, signal ranks, and facets. More than
	// one can be the same request. They predate Requests, and are kept so
	// that pages with older JavaScript still cached in browsers keep
	// working. Facets is nil when facets weren't queried.
	Search  Performance  `json:"search"`
	Signals Performance  `json:"signals"`
	Facets  *Performance `json:"facets,omitempty"`
}

// RequestTiming is the timing of a single request to Turbopuffer.
type RequestTiming struct {
	// Performance is Turbopuffer's own report of the request's cost.
	Performance

	// Name identifies the request: "search" for the one that produced
	// results, or "signals" for the one that fetched signal ranks and facets
	// alongside a reranked search. A rerank of given candidates is split
	// across parallel requests named "search-1", "search-2", and so on,
	// which all return results.
	Name string `json:"name"`

	// Returns lists what the request returned: any of "results", "ranks",
	// and "facets".
	Returns []string `json:"returns"`

	// RoundTripMS is the request's duration as measured by the search API,
	// including the network round trip to Turbopuffer.
	RoundTripMS float64 `json:"round_trip_ms"`

	// StartMS is when the request started, in milliseconds since the search
	// did. Requests run in parallel, so they all start at about the same
	// time.
	StartMS float64 `json:"start_ms"`

	// Client breaks down the round trip as seen by the search API:
	// connecting, sending, waiting, and reading the response.
	Client *ClientTiming `json:"client,omitempty"`
}

// Values for RequestTiming.Returns.
const (
	ReturnsFacets  = "facets"
	ReturnsRanks   = "ranks"
	ReturnsResults = "results"
)

// Searcher runs searches against a Turbopuffer namespace.
type Searcher struct {
	Client    *Client
	Namespace string
}

// Search runs a search.
//
// In fast mode, it's a single multi-query to Turbopuffer, with a subquery
// for each signal: keyword (BM25), semantic (ANN on embeddings computed by
// Turbopuffer), and fuzzy title matching. Their results come back unfused,
// which shows how each result was found, and are combined by RRF here (see
// fuseRRF). Aggregations counting keyword matches by type and year ride
// along in the same request. The response includes the chunks a rerank of
// the same search would score, signed (see RerankCandidates).
//
// In rerank mode, that request (trimmed to just ranks and facets) runs in
// parallel with a rerank by a model inside Turbopuffer. Given valid
// candidates from a fast search, the rerank scores those chunks directly,
// split across parallel requests (see BuildRerankByIDQueries). Otherwise,
// it's one request that retrieves the candidates and reranks them (see
// BuildRerankQuery).
func (s *Searcher) Search(ctx context.Context, params *Params) (*Response, error) {
	start := time.Now()

	if err := params.Validate(); err != nil {
		return nil, err
	}

	facets := FacetQueries(params) != nil
	signalsReq := &tpufRequest{body: BuildSignalsQuery(params, params.Mode == ModeFast)}
	var resultsReqs []*tpufRequest

	if params.Mode == ModeRerank {
		resultsReqs = s.rerankRequests(params)
		signalsReq.timing = &RequestTiming{Name: "signals", Returns: []string{ReturnsRanks}}
	} else {
		signalsReq.timing = &RequestTiming{Name: "search", Returns: []string{ReturnsResults, ReturnsRanks}}
	}
	if facets {
		signalsReq.timing.Returns = append(signalsReq.timing.Returns, ReturnsFacets)
	}
	requests := append(slices.Clone(resultsReqs), signalsReq)
	if len(resultsReqs) == 0 {
		resultsReqs = []*tpufRequest{signalsReq}
	}

	// Queries run in parallel, and the first to fail cancels the rest.
	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		firstErr     error
		firstErrOnce sync.Once
		wg           sync.WaitGroup
	)

	for _, req := range requests {
		wg.Go(func() {
			reqStart := time.Now()
			resp, err := s.Client.Query(queryCtx, s.Namespace, req.body)
			if err != nil {
				firstErrOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
			req.resp = resp
			req.timing.Performance = resp.Performance
			req.timing.RoundTripMS = msSince(reqStart)
			req.timing.StartMS = durationMS(reqStart.Sub(start))
			req.timing.Client = resp.Client
		})
	}
	wg.Wait()
	if firstErr != nil {
		return nil, fmt.Errorf("error querying turbopuffer: %w", firstErr)
	}

	var rerankResp *QueryResponse
	if params.Mode == ModeRerank {
		resps := make([]*QueryResponse, len(resultsReqs))
		for i, req := range resultsReqs {
			resps[i] = req.resp
		}
		rerankResp = mergeReranked(resps)
	}
	// Fusion is the first thing assembleResponse does.
	fusionStart := durationMS(time.Since(start))
	resp := assembleResponse(params, rerankResp, signalsReq.resp)
	resp.Timing.FusionStartMS = fusionStart
	if len(resultsReqs) == 1 {
		resp.Request = resultsReqs[0].body
	} else {
		bodies := make([]any, len(resultsReqs))
		for i, req := range resultsReqs {
			bodies[i] = req.body
		}
		resp.Request = bodies
	}
	if params.Mode == ModeFast {
		resp.RerankCandidates = signCandidates(s.candidateKey(), params, rerankCandidates(params, signalsReq.resp))
	}
	resp.Timing.Requests = make([]*RequestTiming, len(requests))
	for i, req := range requests {
		resp.Timing.Requests[i] = req.timing
	}
	resp.Timing.Search = requests[0].timing.Performance
	resp.Timing.Signals = signalsReq.timing.Performance
	if facets {
		resp.Timing.Facets = &signalsReq.timing.Performance
	}
	resp.Timing.TotalMS = msSince(start)
	return resp, nil
}

// rerankRequests builds the requests for a rerank mode search's results:
// a rerank of params's candidates split across parallel requests if they're
// valid, or otherwise one request that retrieves its own candidates.
func (s *Searcher) rerankRequests(params *Params) []*tpufRequest {
	ids := verifyCandidates(s.candidateKey(), params, params.Candidates)
	if ids == nil {
		return []*tpufRequest{{
			timing: &RequestTiming{Name: "search", Returns: []string{ReturnsResults}},
			body:   BuildRerankQuery(params),
		}}
	}

	bodies := BuildRerankByIDQueries(params, ids)
	reqs := make([]*tpufRequest, len(bodies))
	for i, body := range bodies {
		name := "search"
		if len(bodies) > 1 {
			name = "search-" + strconv.Itoa(i+1)
		}
		reqs[i] = &tpufRequest{
			timing: &RequestTiming{Name: name, Returns: []string{ReturnsResults}},
			body:   body,
		}
	}
	return reqs
}

// tpufRequest is a request to Turbopuffer made as part of a search.
type tpufRequest struct {
	body   map[string]any
	resp   *QueryResponse
	timing *RequestTiming
}

func msSince(t time.Time) float64 {
	return durationMS(time.Since(t))
}

//
// Query building
//

// includeAttributes are returned for every result.
// includeAttributes are returned for every result. Body is used as a fallback
// snippet for results whose text has no keyword match to highlight (i.e. they
// were found by semantic search alone).
var includeAttributes = []string{"doc_id", "type", "title", "heading", "url", "image_url", "published_at", "body", "code_ranges", "keywords"}

func signals(params *Params) []string {
	var sigs []string
	// A query made up entirely of stopwords ("how do i") has nothing for
	// keyword search to match on, so it's left to semantic search.
	if contentTokens(params.Query) != "" {
		sigs = append(sigs, SignalKeyword)
	}
	sigs = append(sigs, SignalSemantic)
	if useFuzzy(params.Query) {
		sigs = append(sigs, SignalFuzzy)
	}
	return sigs
}

func useFuzzy(query string) bool {
	// Fuzzy matching is aimed at a mistyped word or two, so skip it for longer
	// natural language queries where it'd only add noise, and for queries made
	// of stopwords, which would fuzzy match all kinds of titles.
	terms := contentTokens(query)
	return utf8.RuneCountInString(terms) >= minFuzzyQueryChars && len(strings.Fields(query)) <= 3
}

func bm25(attr, query string) []any {
	return []any{attr, "BM25", query}
}

func bm25Prefix(attr, word string) []any {
	return []any{attr, "BM25", word, map[string]any{"last_as_prefix": true}}
}

func recencyExpr(now time.Time) []any {
	return []any{
		"Decay",
		[]any{"Dist", []any{"Attribute", "published_at"}, now.UTC().Format("2006-01-02T15:04:05Z")},
		map[string]any{"midpoint": recencyMidpoint},
	}
}

// keywordRankBy scores keyword matches as a weighted sum of BM25 over each
// text field, prefix matches on the last word, and a recency boost.
//
// Stopwords are stripped client-side (see contentTokens) because they
// otherwise contribute to BM25 scores: "why do microservices hurt" would rank
// titles containing "do" above "Microservices". And last_as_prefix is only
// used in separate single-word clauses because it changes how a whole BM25
// clause is scored.
func keywordRankBy(params *Params) []any {
	var (
		terms = contentTokens(params.Query)
		words = strings.Fields(terms)
		last  = words[len(words)-1]
	)

	return []any{"Sum", []any{
		[]any{"Product", titleWeight, bm25("title", terms)},
		[]any{"Product", headingWeight, bm25("heading", terms)},
		[]any{"Product", bodyWeight, bm25("body", terms)},
		[]any{"Product", titleWeight * prefixWeight, bm25Prefix("title", last)},
		[]any{"Product", bodyWeight * prefixWeight, bm25Prefix("body", last)},
		[]any{"Product", recencyWeight, recencyExpr(params.Now)},
		[]any{"Product", keywordsWeight, keywordsFilter(params.Query)},
	}}
}

// keywordsFilter matches documents that have the whole query as a keyword.
func keywordsFilter(query string) []any {
	return []any{"keywords", "Contains", keywordFromQuery(query)}
}

// lexicalFilter matches documents containing at least one non-stopword query
// token in any text field, or that have the query as a keyword. It's needed on the keyword subquery because the
// recency term in its rank_by would otherwise give every document a nonzero
// score. Facet counts use it too.
//
// The last word is matched as a prefix (for search-as-you-type) in title and
// heading, but not in body. Prefix matching on body made this filter cost
// ~140 ms per query on a ~2,700-row namespace, most of a search's time in
// Turbopuffer, while leaving results unchanged in testing. See "Performance
// notes" in docs/search.md before adding it back.
func lexicalFilter(query string) []any {
	terms := contentTokens(query)
	prefix := map[string]any{"last_as_prefix": true}
	return []any{"Or", []any{
		[]any{"title", "ContainsAnyToken", terms, prefix},
		[]any{"heading", "ContainsAnyToken", terms, prefix},
		[]any{"body", "ContainsAnyToken", terms},
		keywordsFilter(query),
	}}
}

func fuzzyFilter(query string) []any {
	return []any{"title_fuzzy", "Fuzzy", contentTokens(query), map[string]any{
		"max_edit_distance": []any{
			map[string]any{"min_query_chars": 3, "distance": 0},
			map[string]any{"min_query_chars": 6, "distance": 1},
			map[string]any{"min_query_chars": 9, "distance": 2},
		},
	}}
}

func typeFilter(types []string) []any {
	if len(types) == 0 {
		return nil
	}
	return []any{"type", "In", types}
}

func andFilters(filters ...[]any) []any {
	var nonNil []any
	for _, f := range filters {
		if f != nil {
			nonNil = append(nonNil, f)
		}
	}
	switch len(nonNil) {
	case 0:
		return nil
	case 1:
		return nonNil[0].([]any)
	default:
		return []any{"And", nonNil}
	}
}

func highlightExpr(query string) []any {
	terms := contentTokens(query)
	if terms == "" {
		terms = query
	}
	return []any{"Highlight", "body", map[string]any{
		"fragment_by":     "sentence",
		"fragment_limit":  1,
		"include_offsets": "utf-16",
		// Subqueries not ranked by BM25 on body (semantic, fuzzy) give
		// Turbopuffer nothing to infer the best fragment from, so rank
		// fragments by BM25 explicitly. This lets results that came from
		// semantic search get a relevant snippet too. Fused subqueries must
		// share one definition, so it's set for all of them.
		"rank_fragments_by": []any{"$fragment", "BM25", terms},
	}}
}

// subqueryKind is what a subquery is used for, which determines what it
// returns.
type subqueryKind int

const (
	// subqueryRanks returns only what's needed for a document's rank in a
	// signal, for x-ray.
	subqueryRanks subqueryKind = iota

	// subqueryResults returns everything needed to display results, and
	// ranks for x-ray. Used in fast mode.
	subqueryResults

	// subqueryRerank returns everything needed to display results and for
	// the reranking model to read. Used in rerank mode.
	subqueryRerank
)

// subquery builds the subquery for a signal.
func subquery(params *Params, signal string, kind subqueryKind) map[string]any {
	limit := candidatesPerSubquery
	if kind == subqueryRerank {
		limit = rerankCandidatesPerSubquery
	}

	sq := map[string]any{
		"limit": map[string]any{
			"total": limit,
			// Return at most one chunk per document so that a long article
			// doesn't crowd out everything else.
			"per": map[string]any{"attributes": []string{"doc_id"}, "limit": 1},
		},
	}

	var filters []any
	switch signal {
	case SignalKeyword:
		sq["rank_by"] = keywordRankBy(params)
		filters = andFilters(typeFilter(params.Types), lexicalFilter(params.Query))
	case SignalSemantic:
		sq["rank_by"] = []any{"context_text", "ANN", []any{"Embed", params.Query}}
		filters = typeFilter(params.Types)
	case SignalFuzzy:
		sq["rank_by"] = recencyExpr(params.Now)
		filters = andFilters(typeFilter(params.Types), fuzzyFilter(params.Query))
	}
	if filters != nil {
		sq["filters"] = filters
	}

	// Keyword results carry the recency boost that was added to their score,
	// for x-ray. The reranked request doesn't need it (its x-ray comes from
	// the signals request), and leaves it out because fused subqueries must
	// all compute the same attributes.
	computed := map[string]any{}
	if signal == SignalKeyword && kind != subqueryRerank {
		computed["recency"] = recencyExpr(params.Now)
	}

	if kind == subqueryRanks {
		sq["include_attributes"] = []string{"doc_id"}
	} else {
		attrs := slices.Clone(includeAttributes)
		if kind == subqueryRerank {
			// The reranker reads the attribute it scores from each
			// subquery's results, so it has to be included.
			attrs = append(attrs, "context_text")
		}
		sq["include_attributes"] = attrs
		computed["highlight"] = highlightExpr(params.Query)
	}
	if len(computed) > 0 {
		sq["compute_attributes"] = computed
	}
	return sq
}

// BuildSignalsQuery builds the request that runs each signal's subquery
// unfused, giving each document's rank in each signal, followed by facet
// aggregations (see FacetQueries). In fast mode, it's the only request, so
// withResults has its subqueries return everything needed to display
// results, which are fused by fuseRRF.
func BuildSignalsQuery(params *Params, withResults bool) map[string]any {
	kind := subqueryRanks
	if withResults {
		kind = subqueryResults
	}

	var (
		sigs    = signals(params)
		facets  = FacetQueries(params)
		queries = make([]any, 0, len(sigs)+len(facets))
	)

	for _, sig := range sigs {
		queries = append(queries, subquery(params, sig, kind))
	}
	queries = append(queries, facets...)
	return map[string]any{"queries": queries}
}

// BuildRerankQuery builds the rerank mode search request, which sends the
// union of the subqueries' candidates through a reranking model in
// Turbopuffer.
//
// It asks for every candidate rather than just the top results. Each
// subquery returns at most one chunk per document, but different subqueries
// can pick different chunks of the same document (keyword search matching
// an article's intro and semantic search matching a later section). Those
// are reranked as separate rows, and are merged back into one result per
// document by mergeByDocument.
func BuildRerankQuery(params *Params) map[string]any {
	sigs := signals(params)

	queries := make([]any, len(sigs))
	for i, sig := range sigs {
		queries[i] = subquery(params, sig, subqueryRerank)
	}
	return map[string]any{
		"queries": queries,
		"limit":   rerankCandidatesPerSubquery * len(queries),
		"rerank_by": map[string]any{
			"model":     RerankModel,
			"attribute": "context_text",
			"query":     params.Query,
		},
	}
}

// BuildRerankByIDQueries builds the requests for a rerank of given chunks
// (see Params.Candidates), splitting them into rerankParts requests to
// run in parallel. Each scores its chunks directly, without retrieving them
// by any signal, so they skip query embedding and retrieval too.
//
// Benchmarked against BuildRerankQuery on the same candidates, results were
// identical, and Turbopuffer's time dropped from ~142 ms to ~112 ms for
// skipping retrieval, and to ~92 ms when split in two. See "Performance
// notes" in docs/search.md.
func BuildRerankByIDQueries(params *Params, ids []string) []map[string]any {
	attrs := append(slices.Clone(includeAttributes), "context_text")
	size := (len(ids) + rerankParts - 1) / rerankParts
	var bodies []map[string]any
	for part := range slices.Chunk(ids, max(size, 1)) {
		idsAny := make([]any, len(part))
		for i, id := range part {
			idsAny[i] = id
		}
		bodies = append(bodies, map[string]any{
			// Order doesn't matter, since the model reorders everything, but
			// a query needs a rank_by.
			"rank_by":            []any{"id", "asc"},
			"filters":            andFilters(typeFilter(params.Types), []any{"id", "In", idsAny}),
			"limit":              len(part),
			"include_attributes": attrs,
			"compute_attributes": map[string]any{"highlight": highlightExpr(params.Query)},
			"rerank_by": map[string]any{
				"model":     RerankModel,
				"attribute": "context_text",
				"query":     params.Query,
			},
		})
	}
	return bodies
}

// mergeReranked combines the results of parallel rerank requests into one
// response, ordered by score as Turbopuffer orders a single one: highest
// first, then by ID.
func mergeReranked(resps []*QueryResponse) *QueryResponse {
	if len(resps) == 1 {
		return resps[0]
	}
	var rows []Row
	for _, r := range resps {
		if len(r.Results) > 0 {
			rows = append(rows, r.Results[0].Rows...)
		} else {
			rows = append(rows, r.Rows...)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if di, dj := rows[i].Dist(), rows[j].Dist(); di != dj {
			return di > dj
		}
		return rows[i].ID() < rows[j].ID()
	})
	return &QueryResponse{Results: []QueryResult{{Rows: rows}}}
}

// rrfWeight is the weight of a signal in RRF.
func rrfWeight(signal string) float64 {
	switch signal {
	case SignalKeyword:
		return rrfWeightKeyword
	case SignalSemantic:
		return rrfWeightSemantic
	case SignalFuzzy:
		return rrfWeightFuzzy
	}
	return 0
}

// FacetQueries builds aggregations counting results by type and year, or
// returns nil if the query has no keyword signal to count.
//
// Facets count distinct documents (not chunks) with a keyword match.
// Semantic search matches everything to some degree, so it can't contribute
// meaningful counts. Type counts ignore the type filter so that every type
// chip shows a count even while one is selected.
func FacetQueries(params *Params) []any {
	if !slices.Contains(signals(params), SignalKeyword) {
		return nil
	}

	return []any{
		map[string]any{
			"aggregate_by": map[string]any{"count": []any{"CountDistinct", "doc_id"}},
			"group_by":     []string{"type"},
			"filters":      lexicalFilter(params.Query),
		},
		map[string]any{
			"aggregate_by": map[string]any{"count": []any{"CountDistinct", "doc_id"}},
			"group_by":     []string{"year"},
			"filters":      andFilters(typeFilter(params.Types), lexicalFilter(params.Query)),
		},
	}
}

//
// Response assembly
//

// fuseRRF combines unfused subquery results (one per signal, in the order of
// signals) with weighted reciprocal rank fusion, returning one row per chunk
// with its fused score in `$dist`, best first. This is what Turbopuffer's
// RRF produced when fusion ran there, so rows go through mergeByDocument the
// same way.
//
// A chunk returned by more than one subquery gets the sum of their
// contributions. Ties keep the order chunks were first seen in.
//
// With a single subquery (a query of all stopwords) there's nothing to fuse,
// and its rows are returned as is, with cosine distances.
func fuseRRF(params *Params, results []QueryResult) []Row {
	if isUnfused(params) {
		if len(results) == 0 {
			return nil
		}
		return results[0].Rows
	}

	type chunk struct {
		row   Row
		score float64
	}
	var chunks []*chunk
	byID := make(map[string]*chunk)

	sigs := signals(params)
	for i, result := range results {
		if i >= len(sigs) {
			break
		}
		weight := rrfWeight(sigs[i])
		for rank, row := range result.Rows {
			c, ok := byID[row.ID()]
			if !ok {
				c = &chunk{row: row}
				byID[row.ID()] = c
				chunks = append(chunks, c)
			}
			c.score += weight / float64(rrfK+rank+1)
		}
	}

	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].score > chunks[j].score })

	rows := make([]Row, len(chunks))
	for i, c := range chunks {
		row := maps.Clone(c.row)
		row["$dist"] = json.RawMessage(strconv.FormatFloat(c.score, 'g', -1, 64))
		rows[i] = row
	}
	return rows
}

// mergeByDocument combines fused rows into one result per document.
//
// With RRF, a document's score is the sum of its rows' scores. This is exact
// document-level RRF: RRF sums 1/(k + rank) contributions from each
// subquery, and since each subquery contributes at most one chunk per
// document, summing across a document's chunks counts each subquery's
// contribution exactly once. With model reranking, each chunk was scored
// independently against the query, so the best chunk's score is used.
//
// When the search wasn't fused (a single semantic subquery; see fuseRRF),
// rows carry cosine distances where lower is better, so they're converted to
// similarities to keep higher scores better.
//
// The chunk shown is the highest scoring one, unless a lower scoring chunk
// has highlighted keyword matches and it doesn't.
//
// Documents with the query as a keyword (see Source.Keywords) are listed first,
// in both modes. Then come those in preferred, if any (see exactMatchMaxDocs),
// and then all others, each group keeping its order by score.
func mergeByDocument(params *Params, rows []Row, preferred map[string]bool) []*Result {
	var results []*Result
	byDoc := make(map[string]*Result)
	hasKeyword := make(map[string]bool)
	keyword := keywordFromQuery(params.Query)
	unfused := isUnfused(params)

	for _, row := range rows {
		result := resultFromRow(row)

		var keywords []string
		_ = json.Unmarshal(row["keywords"], &keywords)
		if slices.Contains(keywords, keyword) {
			hasKeyword[result.DocID] = true
		}

		if unfused {
			result.Score = 1 - result.Score
		}

		existing, ok := byDoc[result.DocID]
		if !ok {
			byDoc[result.DocID] = result
			results = append(results, result)
			continue
		}

		existing.XRay.FusedChunks++
		if params.Mode == ModeFast && !unfused {
			existing.Score += result.Score
		} else {
			existing.Score = max(existing.Score, result.Score)
		}

		if !existing.Snippet.hasMatches() && result.Snippet.hasMatches() {
			existing.ID = result.ID
			existing.Heading = result.Heading
			existing.URL = result.URL
			existing.Snippet = result.Snippet
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if ki, kj := hasKeyword[results[i].DocID], hasKeyword[results[j].DocID]; ki != kj {
			return ki
		}
		if pi, pj := preferred[results[i].DocID], preferred[results[j].DocID]; pi != pj {
			return pi
		}
		return results[i].Score > results[j].Score
	})
	if len(results) > params.Limit {
		results = results[:params.Limit]
	}
	return results
}

// exactMatches returns the documents matching a fast search's words if
// there are few enough of them to be listed first (see exactMatchMaxDocs),
// or nil otherwise.
//
// The count comes from the type facet, which counts distinct documents with
// a keyword match. With a type filter, only the selected types count, since
// the facet ignores the filter. With exactMatchMaxDocs below
// candidatesPerSubquery, the keyword subquery has returned all of them.
func exactMatches(params *Params, signalResults, facetResults []QueryResult) map[string]bool {
	if params.Mode != ModeFast || isUnfused(params) || len(facetResults) == 0 {
		return nil
	}
	keyword := slices.Index(signals(params), SignalKeyword)
	if keyword < 0 || keyword >= len(signalResults) {
		return nil
	}

	var count int
	for _, f := range facetsFrom(facetResults[0].AggregationGroups, "type") {
		if len(params.Types) == 0 || slices.Contains(params.Types, fmt.Sprint(f.Value)) {
			count += f.Count
		}
	}
	if count == 0 || count > exactMatchMaxDocs {
		return nil
	}

	matches := make(map[string]bool)
	for _, row := range signalResults[keyword].Rows {
		matches[row.String("doc_id")] = true
	}
	return matches
}

// isUnfused returns true if a fast search has a single subquery, so there's
// nothing to fuse and its results are that subquery's raw ranking.
func isUnfused(params *Params) bool {
	return len(signals(params)) == 1 && params.Mode == ModeFast
}

// publishedAtFromRow returns a row's publish date, or an empty string for
// undated content (see UndatedPublishedAt).
func publishedAtFromRow(row Row) string {
	publishedAt := row.String("published_at")
	if strings.HasPrefix(publishedAt, UndatedPublishedAt[:len("1970-01-01")]) {
		return ""
	}
	return publishedAt
}

func resultFromRow(row Row) *Result {
	result := &Result{
		ID:          row.ID(),
		DocID:       row.String("doc_id"),
		Type:        row.String("type"),
		Title:       row.String("title"),
		Heading:     row.String("heading"),
		URL:         row.String("url"),
		ImageURL:    row.String("image_url"),
		PublishedAt: publishedAtFromRow(row),
		Score:       row.Dist(),
		XRay: &XRay{
			Ranks:       map[string]int{},
			Scores:      map[string]float64{},
			FusedChunks: 1,
		},
	}

	var fragments []highlightFragment
	_ = json.Unmarshal(row["highlight"], &fragments)
	body := row.String("body")

	var codeRanges []int
	_ = json.Unmarshal(row["code_ranges"], &codeRanges)

	switch {
	// Sequence entries are short descriptions of a photo that read best
	// whole, so show the full description rather than one sentence of it.
	case result.Type == TypeSequence && body != "":
		result.Snippet = wholeBodySnippet(body, fragments, wholeBodySnippetChars)
		result.Snippet.CodeRanges = clipRanges(codeRanges, 0, utf16Len(strings.TrimSuffix(result.Snippet.Text, "…")), 0)
	// Expand the best matching sentence with the text around it, because a
	// sentence on its own (e.g. "In APIs idempotency is a powerful concept.")
	// often doesn't give enough context.
	case len(fragments) > 0 && fragments[0].Text != "" && body != "":
		result.Snippet = windowSnippet(body, &fragments[0], windowSnippetChars, codeRanges)
	case len(fragments) > 0 && fragments[0].Text != "":
		result.Snippet = fragments[0].snippet()
	case body != "":
		result.Snippet = &Snippet{Text: truncateWords(body, fallbackSnippetChars)}
	}

	return result
}

// windowSnippetChars is the target length of a snippet expanded from a
// highlighted sentence.
const windowSnippetChars = 300

// windowSnippet expands a highlight fragment into a window of about maxChars
// UTF-16 units of the body. The window starts at the fragment and runs
// forward, or if the fragment is near the end of the body, is shifted back so
// it's still full. Its edges are moved to word boundaries and marked with an
// ellipsis where text was cut. Match ranges inside the window are kept.
func windowSnippet(body string, f *highlightFragment, maxChars int, codeRanges []int) *Snippet {
	units := utf16Offsets(body)
	total := len(units) - 1

	start := min(f.FragmentRange[0], total)
	end := min(max(start+maxChars, f.FragmentRange[1]), total)
	if end-start < maxChars {
		start = max(0, end-maxChars)
	}

	startByte, endByte := units[start], units[end]

	// Move the start forward to the beginning of a word (or, if the window
	// was shifted back, of a sentence or paragraph if there's one nearby),
	// and the end back to the end of a word.
	if start > 0 && start < f.FragmentRange[0] {
		if i := strings.LastIndexAny(body[startByte:units[f.FragmentRange[0]]], "\n"); i >= 0 {
			startByte += i + 1
		} else if i := strings.Index(body[startByte:units[f.FragmentRange[0]]], ". "); i >= 0 {
			startByte += i + 2
		} else if i := strings.IndexAny(body[startByte:], " "); i >= 0 {
			startByte += i + 1
		}
	}
	if end < total {
		if i := strings.LastIndexAny(body[startByte:endByte], " \n"); i > 0 {
			endByte = startByte + i
		}
	}

	text := strings.TrimSpace(body[startByte:endByte])
	leadingTrimmed := len(body[startByte:endByte]) - len(strings.TrimLeft(body[startByte:endByte], " \n"))
	startByte += leadingTrimmed
	endByte = startByte + len(text)

	prefix := ""
	if startByte > 0 && body[startByte-1] != '\n' {
		prefix = "…"
	}
	suffix := ""
	if endByte < len(body) {
		text = strings.TrimRight(text, ",;:—- ")
		endByte = startByte + len(text)
		suffix = "…"
	}

	var (
		startUnit = byteToUTF16(units, startByte)
		endUnit   = byteToUTF16(units, endByte)
		shift     = utf16Len(prefix)
	)

	snippet := &Snippet{Text: prefix + text + suffix}
	for _, r := range f.MatchRanges {
		if r[0] < startUnit || r[1] > endUnit || r[0] >= r[1] {
			continue
		}
		snippet.MatchRanges = append(snippet.MatchRanges, [2]int{r[0] - startUnit + shift, r[1] - startUnit + shift})
	}
	snippet.CodeRanges = clipRanges(codeRanges, startUnit, endUnit, shift)
	return snippet
}

// clipRanges converts flat [start, end) pairs of UTF-16 offsets into a body
// (as stored in a document's code_ranges) into ranges in a snippet of the
// body that runs from offset from to to. Ranges are cut at the snippet's
// edges, dropped if they fall outside it, and shifted by shift to account for
// a prefix (like a leading ellipsis).
func clipRanges(flat []int, from, to, shift int) [][2]int {
	var out [][2]int
	for i := 0; i+1 < len(flat); i += 2 {
		start, end := max(flat[i], from), min(flat[i+1], to)
		if start >= end {
			continue
		}
		out = append(out, [2]int{start - from + shift, end - from + shift})
	}
	return out
}

// utf16Offsets maps each UTF-16 offset in s to a byte offset. The returned
// slice has one more element than s has UTF-16 units, for the end of s.
// Offsets that fall inside a surrogate pair map to the start of its rune.
func utf16Offsets(s string) []int {
	offsets := make([]int, 0, len(s)+1)
	for i, r := range s {
		offsets = append(offsets, i)
		if r >= 0x10000 {
			offsets = append(offsets, i)
		}
	}
	return append(offsets, len(s))
}

// byteToUTF16 converts a byte offset to a UTF-16 offset using a table from
// utf16Offsets.
func byteToUTF16(offsets []int, b int) int {
	i, _ := slices.BinarySearch(offsets, b)
	return i
}

// wholeBodySnippetChars is the maximum length of a whole body snippet.
const wholeBodySnippetChars = 700

// wholeBodySnippet makes a snippet of an entire body (cut at a word boundary
// if it's longer than maxChars UTF-16 units), with highlight matches from all
// fragments. Turbopuffer gives match ranges as offsets into the whole
// attribute, so they apply to the body directly. The body isn't
// whitespace-normalized because that would shift the offsets.
func wholeBodySnippet(body string, fragments []highlightFragment, maxChars int) *Snippet {
	text := body
	textLen := utf16Len(body)
	if textLen > maxChars {
		var (
			n         int
			cut       = len(body)
			lastSpace = -1
		)

		for i, r := range body {
			if r == ' ' || r == '\n' {
				lastSpace = i
			}
			width := 1
			if r >= 0x10000 {
				width = 2
			}
			if n+width > maxChars {
				cut = i
				break
			}
			n += width
		}
		if lastSpace > cut/2 {
			cut = lastSpace
		}
		text = strings.TrimRight(body[:cut], ",.;:—- \n")
		textLen = utf16Len(text)
		text += "…"
	}

	snippet := &Snippet{Text: text}
	seen := make(map[[2]int]bool)
	for _, f := range fragments {
		for _, r := range f.MatchRanges {
			if r[0] < 0 || r[1] > textLen || r[0] >= r[1] || seen[r] {
				continue
			}
			seen[r] = true
			snippet.MatchRanges = append(snippet.MatchRanges, r)
		}
	}
	slices.SortFunc(snippet.MatchRanges, func(a, b [2]int) int { return a[0] - b[0] })
	return snippet
}

func (s *Snippet) hasMatches() bool {
	return s != nil && len(s.MatchRanges) > 0
}

type highlightFragment struct {
	Text          string   `json:"text"`
	FragmentRange [2]int   `json:"fragment_range"`
	MatchRanges   [][2]int `json:"match_ranges"`
}

// snippet converts a highlight fragment to a snippet. Turbopuffer gives match
// ranges as offsets into the whole attribute rather than the fragment, so
// they're shifted to be relative to the fragment's text, and any that fall
// outside it are dropped.
func (f *highlightFragment) snippet() *Snippet {
	textLen := utf16Len(f.Text)
	snippet := &Snippet{Text: f.Text}
	for _, r := range f.MatchRanges {
		start, end := r[0]-f.FragmentRange[0], r[1]-f.FragmentRange[0]
		if start < 0 || end > textLen || start >= end {
			continue
		}
		snippet.MatchRanges = append(snippet.MatchRanges, [2]int{start, end})
	}
	return snippet
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// assembleResponse builds a response from Turbopuffer's results.
// signalsResp has a result for each signal (see signals) followed by facet
// aggregations. In rerank mode, rerankResp has the reranked results.
// Otherwise, results are fused from signalsResp.
func assembleResponse(params *Params, rerankResp, signalsResp *QueryResponse) *Response {
	var (
		sigs          = signals(params)
		signalResults = signalsResp.Results[:min(len(sigs), len(signalsResp.Results))]
		facetResults  = signalsResp.Results[len(signalResults):]
	)

	resp := &Response{
		Query:   params.Query,
		Mode:    params.Mode,
		Results: []*Result{},
		Facets:  Facets{Types: []Facet{}, Years: []Facet{}},
	}

	fusionStart := time.Now()
	var rows []Row
	switch {
	case rerankResp != nil:
		resp.Fusion = FusionRerank
		if len(rerankResp.Results) > 0 {
			rows = rerankResp.Results[0].Rows
		} else {
			rows = rerankResp.Rows
		}
	case isUnfused(params):
		resp.Fusion = FusionNone
		rows = fuseRRF(params, signalResults)
	default:
		resp.Fusion = FusionRRF
		rows = fuseRRF(params, signalResults)
	}
	resp.Results = mergeByDocument(params, rows, exactMatches(params, signalResults, facetResults))
	resp.Timing.FusionMS = msSince(fusionStart)

	// Ranks and scores of each document in each unfused subquery. These are
	// keyed by document rather than chunk ID because a subquery may have
	// matched a different chunk of the document than the one shown.
	type signalHit struct {
		rank  int
		score float64
	}
	hits := make(map[string]map[string]signalHit)
	recency := make(map[string]float64)
	for i, sig := range sigs {
		if i >= len(signalResults) {
			break
		}
		for rank, row := range signalResults[i].Rows {
			docID := row.String("doc_id")
			if hits[docID] == nil {
				hits[docID] = make(map[string]signalHit)
			}
			// A document's first row is its best in the signal. Subqueries
			// return one chunk per document, so there's only ever one.
			if _, ok := hits[docID][sig]; !ok {
				hits[docID][sig] = signalHit{rank: rank + 1, score: row.Dist()}
			}
			if _, ok := row["recency"]; ok {
				recency[docID] = row.Float("recency")
			}
		}
	}

	for _, result := range resp.Results {
		for sig, hit := range hits[result.DocID] {
			result.XRay.Ranks[sig] = hit.rank
			result.XRay.Scores[sig] = hit.score
		}
		if r, ok := recency[result.DocID]; ok {
			result.XRay.Recency = &r
		}
	}

	if len(facetResults) > 0 {
		resp.Facets.Types = facetsFrom(facetResults[0].AggregationGroups, "type")
		// Present types in a consistent order rather than by count so that
		// chips don't jump around while typing.
		sort.SliceStable(resp.Facets.Types, func(i, j int) bool {
			return slices.Index(AllTypes, fmt.Sprint(resp.Facets.Types[i].Value)) <
				slices.Index(AllTypes, fmt.Sprint(resp.Facets.Types[j].Value))
		})
	}
	if len(facetResults) > 1 {
		resp.Facets.Years = facetsFrom(facetResults[1].AggregationGroups, "year")
		sort.SliceStable(resp.Facets.Years, func(i, j int) bool {
			return toFloat(resp.Facets.Years[i].Value) > toFloat(resp.Facets.Years[j].Value)
		})
	}

	return resp
}

// fallbackSnippetChars is the length of a snippet taken from the start of a
// result's text when there's no highlight.
const fallbackSnippetChars = 240

// truncateWords shortens s to at most maxChars, cutting at a word boundary
// and adding an ellipsis.
func truncateWords(s string, maxChars int) string {
	s = normalizeSpace(s)
	if utf8.RuneCountInString(s) <= maxChars {
		return s
	}
	runes := []rune(s)[:maxChars]
	cut := string(runes)
	if i := strings.LastIndex(cut, " "); i > maxChars/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, ",.;:—- ") + "…"
}

func facetsFrom(groups []map[string]any, key string) []Facet {
	facets := make([]Facet, 0, len(groups))
	for _, g := range groups {
		facets = append(facets, Facet{Value: g[key], Count: int(toFloat(g["count"]))})
	}
	return facets
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}
