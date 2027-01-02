# Search

Search at [/search](https://brandur.org/search) is powered by [Turbopuffer](https://turbopuffer.com). Every article, fragment, atom, newsletter, and sequence entry is indexed, along with static pages like /about and /uses. /dead, /feather, /shutter, /soundings, and /stats are indexed by a short description instead of their content (`deadDescription`, `featherDescription`, `shutterDescription`, `soundingsDescription`, and `statsDescription`), because the first four repeat other content and the last is numbers that change daily. An atom is indexed with the descriptions of its photos, each starting with "Photo:", so it can be found by what they show. Standalone photos are left out because their short captions carry too little context and tend to crowd out better results.

## How it works

**Indexing.** The build chunks all content into sections (split on `h2`/`h3`, then on paragraphs to stay under ~2,000 characters) and writes them to `tmp/search-documents.json` (`search_documents.go`, `internal/search/document.go`). Drafts are never included. `sorg search-index` syncs that file to a namespace in `aws-us-east-1`: `brandur-org-search-v1` in production, or `brandur-org-search-dev` locally (see [Namespaces](#namespaces)). It reads back every existing ID and content hash, then upserts only new or changed chunks and deletes removed ones. Static pages have no structured source, so they're indexed from their rendered HTML after the build, skipping any element marked `data-search-skip` (the nav and search popup). A page with a card in `content/images/<page>/`, like /crying and /lies, uses it as a thumbnail. They have no publish date, and are stored with a 1970 date so that the recency boost ignores them (Turbopuffer treats a missing date as maximally recent). Turbopuffer embeds chunks itself (`nvidia/nemotron-3.5-embed-8b` at 1024 dimensions) from a `context_text` attribute that prefixes each chunk with its title and section heading.

Text inside `<code>` and `<pre>` is recorded in a `code_ranges` attribute: a flat list of `[start, end)` pairs of UTF-16 offsets into the body. (Turbopuffer doesn't support nested arrays.) During extraction, code is wrapped in private-use marker characters (U+E000/U+E001) so that its position survives whitespace normalization and chunking. `extractCodeRanges` then removes the markers and records the offsets. The body text itself is unchanged, so BM25 and embeddings are unaffected. The API clips the ranges to each snippet, and the frontend renders them in a monospace `<code>`. A chunk's content hash only includes `code_ranges` when it has some, so adding the attribute didn't change the hashes of chunks without code.

Diffing happens client-side rather than with a conditional write because Turbopuffer embeds before evaluating write conditions, so a conditional upsert would re-embed (and bill for) the whole site on every deploy.

**Querying.** While typing (fast mode), each search is a single Turbopuffer multi-query. It has a subquery for each signal, plus two `CountDistinct` aggregations that count keyword matches by type and year for the facet chips:

* **Keyword:** BM25 over title (×3), heading (×1.5), and body, plus prefix matching on the last word for search-as-you-type, plus a recency `Decay` boost. A filter limits it to documents containing a query word, since the recency boost would otherwise score every document. The filter prefix-matches the last word in title and heading but not body, which is very slow (see "Performance notes").
* **Semantic:** ANN over embeddings, with the query embedded by Turbopuffer (`["Embed", q]`).
* **Fuzzy title:** typo-tolerant title matching for short queries ("idempotncy").

The subqueries come back unfused, and the search API combines them with weighted reciprocal rank fusion (`fuseRRF` in `internal/search/search.go`). Weights are keyword 1, semantic 1.2 and fuzzy 0.5, and k is 60, which is what Turbopuffer's RRF uses. When this was built, fusing in the API was checked against Turbopuffer's server-side RRF on 30 query and type-filter combinations, and gave identical results and scores. Running fusion in the API means the per-signal ranks shown under each result come from the same rows as the results. Before, a second, unfused request fetched those ranks, and a third fetched the facets, so one Turbopuffer request now does the work of three.

Every subquery returns at most one chunk per document (`limit.per`). The API merges a document's chunks into one result (`mergeByDocument`). Summing its chunks' RRF scores is exactly document-level RRF.

**Preferring exact matches.** When a fast search's words match 15 or fewer documents (`exactMatchMaxDocs`, counted from the type facet, and only the selected types when filtered), documents containing them are listed before all others, each group in RRF order (`exactMatches`). Few matches means a specific term like a name, and RRF alone let documents that never mention it outrank ones that do: for "sinatra", the about page was keyword #5 but missed the semantic top 10, scoring 1/65 ≈ 0.0154 against 1.2/68 ≈ 0.0176 for a semantic-only #8. Vague queries ("how to be productive") match hundreds of documents on common words, where semantic matches are better, so they're left alone. So the RRF scores shown on results aren't always in descending order.

This was tuned in December 2026 on 45 queries (names, topics, and vague questions), fusing production's signal rankings offline under each variant and scoring against the reranker's top 10 with nDCG@10. Results:

| Variant | nDCG@10 |
|---|---|
| Current RRF | 0.838 |
| Prefer exact matches, ≤15 matching documents | 0.845 |
| Prefer exact matches, ≤25 | 0.844 |
| Prefer exact matches, always | 0.762 |
| Semantic weight 1.0 (equal to keyword) | 0.809 |
| Neutral recency (0.5) for undated pages | 0.838 (no change) |

At ≤15, "sinatra", "kubernetes", "leica", "kindle", and "tailwind" improved, and "mongodb" got worse (a post saying "Mongo" isn't a keyword match, so it drops below ones that say "mongodb"). Always preferring exact matches wrecked vague queries (0.77 → 0.18 for "how to be productive") and stemming collisions ("cycling" matches "lifecycle"). The threshold is an absolute count tuned on ~2,700 documents, so revisit it if the site grows a lot.

**Keywords.** A source can have keywords (`Keywords` on `search.Source`, separated by commas): searches that list it first, in both modes, whatever its score. /dead has "goth" and "gothic", for example, set in `deadSearchSource`. The search has to be the whole keyword, in any case, so "got" and "goth music" are ranked as usual. They're stored in a `keywords` attribute on the source's first chunk. A match adds 100 to the chunk's keyword score (`keywordsWeight`), so that it's always retrieved, and then `mergeByDocument` lists it first. Like `code_ranges`, they're only in the content hash of chunks that have some.

Pressing enter instead reranks the candidates with the `zeroentropy/zerank-2` cross-encoder (rerank mode). This needs Turbopuffer to fuse with `rerank_by`, which doesn't allow aggregations, so rerank mode sends two requests in parallel:

1. The reranked search (`BuildRerankQuery`), with 10 candidates per subquery to keep the model's latency down.
2. The same signals-and-facets request as fast mode, trimmed to return only IDs, for x-ray ranks and facet counts (`BuildSignalsQuery` with `withResults` false).

Usually, though, the browser has already run a fast search of the same query while it was typed, which retrieved every chunk the rerank would score (rerank mode's subqueries are fast mode's, cut to their top 10). So fast responses include those chunk IDs in `rerank_candidates`, and the browser sends them back as the `candidates` parameter on enter. The reranked search then scores them directly (`BuildRerankByIDQueries`), skipping retrieval and query embedding, split across two requests in parallel (`search-1` and `search-2`) whose results merge by score. Without candidates, as when a `mode=rerank` URL is loaded directly, it falls back to `BuildRerankQuery`.

On the search page, the rerank usually starts before enter is pressed. Once typing has paused for 500 ms after fast results come back, the page reranks the same search in the background (`Searcher.prototype.prefetch` in `search.js`), and pressing enter shows that result, or waits for it if it's still running, instead of starting another. The Round trip stats box then says it "ran as you typed", and how long after enter it was ready. It only happens for queries of three or more characters, while the tab is visible, at most once per search every five minutes, and not in the Cmd+K popup, where enter opens a result instead. The tradeoff is cost: every pause on the search page now calls the reranking model, where before only pressing enter did. Without it, a rerank takes about 200 ms from enter. With it, results showed 28 ms after enter (just rendering) in testing.

The candidates are signed with an HMAC (`internal/search/candidates.go`) because CloudFront's cache key includes only `q`, `types`, and `mode`, not `candidates`. Unsigned, anyone could have arbitrary chunks reranked and get the result cached for everyone running the same search. Invalid candidates are ignored in favor of the fallback, which gives the same results, so whichever response gets cached is right. The key is derived from the Turbopuffer API key, so no new secret needs configuring.

A query of only stopwords ("how do i") has no keyword signal, so it's semantic search alone. It has nothing to fuse, and no facets.

**Telemetry.** Every response itemizes its Turbopuffer requests in `timing.requests`. Each entry has a name (`search` for the request that produced results, or `search-1`, `search-2` when a rerank is split, and `signals` for the extra request in rerank mode), what the request returned (`results`, `ranks`, `facets`), Turbopuffer's own `performance` fields, and `round_trip_ms` as measured by the search API, network included. `timing.fusion_ms` is the time spent fusing and merging in the API, and `fusion` says how results were ranked (`rrf`, `rerank`, or `none`). The stats boxes are built from these, and the Lambda logs per-request timings too. Turbopuffer times a multi-query only as a whole, with no breakdown per subquery. So in fast mode, the "Signals / facets" box shows the request's `query_execution_ms` minus its `embedding_ms` (execution time includes embedding the query), which is the time spent running the signal and facet subqueries, plus `fusion_ms`.

Search responses are cacheable for 5 minutes (`Cache-Control: public, max-age=300`), by the browser and by CloudFront, so a repeat search can come back in a few milliseconds with timings from when it first ran. `search.js` detects this and says so in the "Round trip" box. It knows a response came from the browser's cache because resource timing shows it transferred no bytes, and from CloudFront by its `x-cache: Hit from cloudfront` header. Under `make dev`, the API is on another origin, so it sends `Timing-Allow-Origin` to let the page see transfer sizes.

The older `timing.search`, `timing.signals`, and `timing.facets` fields are still filled in, describing whichever request returned each. Browsers can have an older `search.js` cached for up to an hour after a deploy, and it reads those fields. The current `search.js` also handles responses without `timing.requests`, which CloudFront may have cached from before the change.

Snippets come from Turbopuffer's `Highlight` on the body, with fragments ranked by BM25 so that results found only by semantic search still get a relevant sentence.

**Trace.** The search page's stats panel has a collapsible "Trace" waterfall that lays out every phase of a search on one timeline, from the browser starting the request to the results being painted. It's assembled from four sources:

* **The browser's Resource Timing entry** for the request: connection setup, request sent, first byte, and download. `search.js` also times reading and parsing the body, rendering, and the next painted frame (a `requestAnimationFrame` callback plus a queued task).
* **The search API's own timing** (`timing.total_ms`), placed in the middle of the time to first byte. The network legs on either side are each half of what's left, and marked as estimates (≈), since only round trips can be measured, not each direction.
* **Client-side timing of each Turbopuffer request** (`timing.requests[].client`), recorded with Go's `net/http/httptrace` in `internal/search/tpuf.go`: whether the connection was new or reused (and how long it had been idle), DNS, TCP, and TLS for new ones, sending, waiting for the first byte, reading, and decoding. It also has Turbopuffer's `x-trace-id`, which Turbopuffer can use to look up a request. Each request's `start_ms` places it relative to the search's start, and `fusion_start_ms` does the same for fusion.
* **Turbopuffer's `performance`**: server time, split into embedding, query, and reranking. Its network legs are again half of the round trip left after server time.

`timing.instance_request` counts searches handled by the serving process, so 1 means a fresh instance, like a Lambda cold start. Responses also carry a `Server-Timing` header with the main numbers, which browsers show in their developer tools. When a response came from a cache, the trace shows a single cache row in place of the search API, since its timings are from when the search first ran.

**Serving.** The API (`internal/search`) runs as a Lambda (`lambdas/search`) behind CloudFront at `/api/*`, so the browser calls it from the same origin and never sees the Turbopuffer key. Its function URL uses `AWS_IAM` auth with CloudFront origin access control, so only CloudFront can call it. CloudFront caches results for five minutes per query, and reserved concurrency caps cost under abuse. When a search box is focused or the Cmd+K popup opens, the page calls `/api/warm`, which asks Turbopuffer to warm its cache (`hint_cache_warm`) so the first query is fast.

## Performance notes

Findings from benchmarking query variants against the production namespace (December 2026, ~2,700 rows), so future changes don't have to rediscover them. Server times exclude query embedding, which adds ~45 ms whenever the query text hasn't been embedded recently.

**Full-text search dominates, not vector search.** Timed alone, a trivial query took ~15 ms, semantic ANN ~18 ms, and fuzzy title matching ~13 ms, while the keyword (BM25) subquery took ~183 ms and the facet aggregations ~162 ms. Both of the slow ones used the lexical filter.

**Prefix matching on `body` in the lexical filter was the cost.** `lexicalFilter` used to match the query's last word as a prefix (`last_as_prefix`) in title, heading, *and* body. Dropping it for body alone took the keyword subquery from ~177 ms to ~38 ms, and the whole fast-mode multi-query from ~184 ms to ~40 ms (median). The prefix term in the keyword *ranking* (`bm25Prefix` on body) is cheap, about 8 ms, so it stays. Results were unchanged: the same top 10 for 20 whole-word and 16 partial-word queries ("postg", "job que"), with the same top 3 in every case. Partial words are still covered by prefix matching on title and heading, the body prefix term in the ranking, and the semantic and fuzzy signals. Facet counts changed by 1–3 for some queries, and oddly went *up* without body prefix matching (e.g. "postgres" counted 49 fragments instead of 48), which suggests the prefix version missed some documents. That, and its cost on such a small namespace, may be worth raising with Turbopuffer. Don't add body prefix matching back to the filter without measuring it.

**Reranking is mostly the model's time, and much of that is fixed.** A reranked search's ~142 ms in Turbopuffer was ~100 ms of zerank-2 (scoring ~17 unique chunks, ~4,300 tokens) and ~40 ms of retrieval and query embedding. The model has a high fixed cost per call: one chunk per call still took ~80 ms, and 15 titles (121 tokens) 53 ms, with each extra 1,000 tokens adding ~12 ms. Turbopuffer calls zerank-2 on Baseten and sends up to 128 documents per call (`crates/tpuf-infer/src/rerank/baseten.rs` in its monorepo). Benchmarked on the same candidates (December 2026, 20 queries):

* **Reranking chunks by ID** instead of retrieving them took Turbopuffer's time from ~142 to ~112 ms. **Splitting them in two parallel requests** took it to ~92 ms. Three, six, or one chunk per request were no better than two. Results were identical, since zerank-2's scores are deterministic and absolute, so they compare across requests. This is what rerank mode does when it has candidates (see above).
* Turbopuffer's API speaks only HTTP/1.1, so parallel requests each need a connection, and Go keeps only two idle ones per host by default. Beyond that, every search opened and TLS handshook a new one, which made parallel splits slower overall until `newTransport` in `internal/search/tpuf.go` raised the limit.
* **Truncating the text reranked** saves little and changes results a lot: cutting chunks to 1,200, 800, or 500 characters saved ~10, ~20, and ~30 ms, but changed the top 3 for 60%, 80%, and 85% of queries.
* **Fewer candidates** (7 per subquery instead of 10) saved ~15 ms but changed 22% of the top 10.
* **Other models** weren't faster: `voyage/rerank-3-lite` ~105 ms, `voyage/rerank-3` ~118 ms, and `cohere/rerank-v3.5` ~157 ms, against zerank-2's ~114 ms on the same chunks, and all disagreed with zerank-2's top 3 for most queries. `cohere/rerank-v4.0-fast` isn't available on Turbopuffer.

**Things that didn't help:**

* **Splitting the multi-query into parallel requests** (one per signal, plus facets) was slower: ~293 ms wall time vs. ~231 ms from a laptop, since the search waits for the slowest of four requests, and it doubled total Turbopuffer time. Multi-query has no meaningful overhead per subquery.
* **Eventual consistency** (`"consistency": {"level": "eventual"}`) saved ~2 ms. The index was up to date, so strong consistency's check against object storage is cheap.
* **Dropping facets** (~8 ms) or **highlighting** (~6 ms), or **halving candidates** to 10 per signal (no gain, and 15% of the top 10 changed).
* **Dropping the fuzzy signal** gained nothing, and changed the top 3 for 30% of queries.

The production namespace was about twice as slow as the dev namespace on the keyword path (183 vs. 95 ms) with identical content. Its vector index reports roughly twice its row count, likely left over from reindexing. A fresh namespace may help, separately from the above.

To rerun a benchmark like this, write a test in `internal/search` behind a build tag (so it's not part of the normal suite) that builds bodies with `BuildSignalsQuery`, modifies them, queries a real namespace with `TURBOPUFFER_API_KEY`, and compares `performance.server_total_ms` and the fused top results from `fuseRRF` and `mergeByDocument`. Warm each query first so cached embeddings don't favor whichever variant runs second, and shuffle variant order between rounds.

## Namespaces

`TURBOPUFFER_NAMESPACE` selects the namespace for both indexing and searching. It defaults to production's, `brandur-org-search-v1` (`search.DefaultNamespace`, and the default in `main.go`), which is also what the Lambda and CI use since neither sets it.

| Namespace | Indexed by | Searched by |
|---|---|---|
| `brandur-org-search-v1` (production) | CI only (`make search-index` in the production deploy job) | The Lambda |
| `brandur-org-search-dev` (development) | `sorg loop` under `make dev`, after each build | `sorg search-serve` under `make dev` |

Production is indexed only by CI. Indexing makes a namespace match the local documents exactly. If production were indexed from a checkout, unreleased edits would show up in live search. If the checkout were behind master, newer content would be deleted from it. `sorg loop` refuses to index production on build (`checkSearchIndexOnBuild` in `search_index_on_build.go`). Running `make search-index` by hand still can, because it uses the default namespace.

A separate development namespace also means local search code always runs against an index built by the same code. That matters when a change adds a queried attribute. For example, querying production with `code_ranges` in `include_attributes` before it had been reindexed failed with "attribute not found in schema".

## Development

    # Builds and serves the site on :5002, serves the search API on :5003, and
    # indexes into the development namespace after every build that changes
    # search documents. Needs TURBOPUFFER_API_KEY with write access.
    make dev

    open http://localhost:5002/search?q=postgres

How `make dev` works:

* It exports `TURBOPUFFER_NAMESPACE=$(SEARCH_DEV_NAMESPACE)` (default `brandur-org-search-dev`) for both processes.
* `sorg search-serve` runs in the background on port 5003. It uses `TURBOPUFFER_READ_API_KEY` if set, and falls back to `TURBOPUFFER_API_KEY`. It's killed when the loop exits.
* `sorg loop` runs with `SEARCH_API_URL=http://localhost:5003/api`, so pages call the local API, and with `SEARCH_INDEX_ON_BUILD=true`.
* With `SEARCH_INDEX_ON_BUILD`, `renderSearchDocuments` calls `triggerSearchIndex()` each time it writes `search-documents.json`. That sends to a channel with room for one value that a background goroutine reads (`search_index_on_build.go`). Builds never block on indexing. The goroutine waits two seconds so a burst of saves collapses into one run, then runs the same code as `sorg search-index`. A build that finishes during an index run queues exactly one more run.
* Because indexing is diffed, a run where nothing changed takes about 40ms and embeds nothing. Editing a section re-embeds only its chunks.

The first `make dev` against an empty namespace indexes everything: about 2,700 chunks and 680k embedding tokens, in roughly 10 seconds. Until that finishes, searches return 503 with "search index not built yet" (Turbopuffer returns 404 for a namespace that doesn't exist). If the dev namespace is deleted, the next `make dev` rebuilds it.

Other commands:

    # Build to produce tmp/search-documents.json
    make build

    # Preview what syncing would change, or sync. These use
    # TURBOPUFFER_NAMESPACE, which defaults to production, so set it to the
    # dev namespace unless you mean to touch production.
    TURBOPUFFER_NAMESPACE=brandur-org-search-dev go run . search-index --dry-run
    TURBOPUFFER_NAMESPACE=brandur-org-search-dev make search-index

Ranking knobs (field weights, RRF weights, recency midpoint) are constants at the top of `internal/search/search.go`.

## Deployment

CI's production deploy job:

1. Runs `make search-index` after deploying the site, if the `TURBOPUFFER_API_KEY` secret is set.
2. Runs `make search-lambda-update` to deploy the `brandur-org-search` Lambda. The function must already exist (see below), or the deploy fails.

This order matters when a change adds an attribute that queries ask for, like `code_ranges` or `keywords`. Turbopuffer rejects a query that includes an attribute missing from the namespace's schema, so the index has to have it before the Lambda starts asking. The steps run in sequence, so if indexing fails, the Lambda isn't deployed.

The Lambda, its function URL, and the CloudFront origin and behavior are created once with:

    CLOUDFRONT_ID=... TURBOPUFFER_READ_API_KEY=<read-only key> scripts/search_lambda_setup.sh

The script shows the CloudFront config diff and asks before applying it.

## Alternatives to Lambda

Running the API as an always-on server on Lightsail was trialled and rolled back. It helped mostly with bursts of overlapping searches, which wasn't worth maintaining a box. See [search_lightsail_trial.md](search_lightsail_trial.md) for the setup, benchmarks, and gotchas, if it's worth revisiting.

## Changing the schema or embedding model

Vectors from different models aren't comparable, and attribute types can't change in place. For changes like these, bump the namespace version (`brandur-org-search-v2`) in `internal/search/indexer.go` and in `TURBOPUFFER_NAMESPACE`'s default in `main.go`. Then index into the new namespace and deploy the Lambda. Delete the old namespace once nothing reads from it.
