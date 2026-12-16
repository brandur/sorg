# Search

Search at [/search](https://brandur.org/search) is powered by [Turbopuffer](https://turbopuffer.com). Every article, fragment, atom, newsletter, and sequence entry is indexed, along with static pages like /about and /uses. Standalone photos are left out because their short captions carry too little context and tend to crowd out better results.

## How it works

**Indexing.** The build chunks all content into sections (split on `h2`/`h3`, then on paragraphs to stay under ~2,000 characters) and writes them to `tmp/search-documents.json` (`search_documents.go`, `modules/ssearch/document.go`). Drafts are never included. `sorg search-index` syncs that file to a namespace in `aws-us-east-1`: `brandur-org-search-v1` in production, or `brandur-org-search-dev` locally (see [Namespaces](#namespaces)). It reads back every existing ID and content hash, then upserts only new or changed chunks and deletes removed ones. Static pages have no structured source, so they're indexed from their rendered HTML after the build, skipping any element marked `data-search-skip` (the nav and search popup). They have no publish date, and are stored with a 1970 date so that the recency boost ignores them (Turbopuffer treats a missing date as maximally recent). Turbopuffer embeds chunks itself (`nvidia/nemotron-3.5-embed-8b` at 1024 dimensions) from a `context_text` attribute that prefixes each chunk with its title and section heading.

Text inside `<code>` and `<pre>` is recorded in a `code_ranges` attribute: a flat list of `[start, end)` pairs of UTF-16 offsets into the body. (Turbopuffer doesn't support nested arrays.) During extraction, code is wrapped in private-use marker characters (U+E000/U+E001) so that its position survives whitespace normalization and chunking. `extractCodeRanges` then removes the markers and records the offsets. The body text itself is unchanged, so BM25 and embeddings are unaffected. The API clips the ranges to each snippet, and the frontend renders them in a monospace `<code>`. A chunk's content hash only includes `code_ranges` when it has some, so adding the attribute didn't change the hashes of chunks without code.

Diffing happens client-side rather than with a conditional write because Turbopuffer embeds before evaluating write conditions, so a conditional upsert would re-embed (and bill for) the whole site on every deploy.

**Querying.** Each search sends up to three requests to Turbopuffer in parallel:

1. A multi-query with up to three subqueries, fused inside Turbopuffer:
    * **Keyword:** BM25 over title (×3), heading (×1.5), and body, plus prefix matching on the last word for search-as-you-type, plus a recency `Decay` boost.
    * **Semantic:** ANN over embeddings, with the query embedded by Turbopuffer (`["Embed", q]`).
    * **Fuzzy title:** typo-tolerant title matching for short queries ("idempotncy").

    While typing, results are fused with weighted reciprocal rank fusion (RRF). Pressing enter instead reranks the candidates with the `zeroentropy/zerank-2` cross-encoder. Every subquery returns at most one chunk per document (`limit.per`), and the API merges a document's fused chunks back into one result. With RRF, summing those rows' scores is exactly document-level RRF.

2. The same subqueries unfused. The per-signal ranks shown under each result come from these, since fused results don't say which subquery found them.

3. `CountDistinct` aggregations grouped by type and year, which feed the facet chips. Turbopuffer doesn't allow aggregations in a reranked multi-query, so they can't be part of request 1. They could share request 2, but a separate request lets the stats show what each costs. Queries with no keyword terms (only stopwords) skip this request.

Snippets come from Turbopuffer's `Highlight` on the body, with fragments ranked by BM25 so that results found only by semantic search still get a relevant sentence.

**Serving.** The API (`modules/ssearch`) runs as a Lambda (`lambdas/search`) behind CloudFront at `/api/*`, so the browser calls it from the same origin and never sees the Turbopuffer key. Its function URL uses `AWS_IAM` auth with CloudFront origin access control, so only CloudFront can call it. CloudFront caches results for five minutes per query, and reserved concurrency caps cost under abuse. When a search box is focused or the Cmd+K popup opens, the page calls `/api/warm`, which asks Turbopuffer to warm its cache (`hint_cache_warm`) so the first query is fast.

## Namespaces

`TURBOPUFFER_NAMESPACE` selects the namespace for both indexing and searching. It defaults to production's, `brandur-org-search-v1` (`ssearch.DefaultNamespace`, and the default in `main.go`), which is also what the Lambda and CI use since neither sets it.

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

Ranking knobs (field weights, RRF weights, recency midpoint) are constants at the top of `modules/ssearch/search.go`.

## Deployment

CI's production deploy job:

1. Runs `make search-index` after deploying the site, if the `TURBOPUFFER_API_KEY` secret is set.
2. Runs `make search-lambda-deploy` to deploy the `brandur-org-search` Lambda. The function must already exist (see below), or the deploy fails.

This order matters when a change adds an attribute that queries ask for, like `code_ranges`. Turbopuffer rejects a query that includes an attribute missing from the namespace's schema, so the index has to have it before the Lambda starts asking. The steps run in sequence, so if indexing fails, the Lambda isn't deployed.

The Lambda, its function URL, and the CloudFront origin and behavior are created once with:

    CLOUDFRONT_ID=... TURBOPUFFER_READ_API_KEY=<read-only key> scripts/search_lambda_setup.sh

The script shows the CloudFront config diff and asks before applying it.

## Changing the schema or embedding model

Vectors from different models aren't comparable, and attribute types can't change in place. For changes like these, bump the namespace version (`brandur-org-search-v2`) in `modules/ssearch/indexer.go` and in `TURBOPUFFER_NAMESPACE`'s default in `main.go`. Then index into the new namespace and deploy the Lambda. Delete the old namespace once nothing reads from it.
