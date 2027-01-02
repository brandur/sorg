package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
)

// EmbeddingModel is the model Turbopuffer uses to embed documents (at write
// time) and queries (at query time). Nemotron 3.5 8B is an open-weight model
// with a 32k token context window and strong retrieval benchmarks, and running
// it inside Turbopuffer means there's no separate embedding service to call.
//
// Changing the model requires a new namespace (see DefaultNamespace) because
// vectors from different models aren't comparable.
const EmbeddingModel = "nvidia/nemotron-3.5-embed-8b"

// EmbeddingDims is the size of stored vectors. Nemotron produces up to 4096
// dimensions, but is trained with Matryoshka representation learning so that
// truncated vectors stay accurate. 1024 is plenty for a corpus this size.
const EmbeddingDims = 1024

// DefaultNamespace is the namespace that site content is indexed into. Bump
// its version when making incompatible schema changes (e.g. a new embedding
// model), reindex, and then point the search API at the new one.
const DefaultNamespace = "brandur-org-search-v1"

// DefaultRegion is the Turbopuffer region to use. It's close to the AWS
// region where the search Lambda runs.
const DefaultRegion = "aws-us-east-1"

func fullTextSearch() map[string]any {
	return map[string]any{
		"language":         "english",
		"stemming":         true,
		"remove_stopwords": true,
	}
}

// Schema is the namespace's schema. It's sent with every write, which
// Turbopuffer explicitly supports at no performance cost.
func Schema() map[string]any {
	return map[string]any{
		"doc_id": map[string]any{"type": "string", "filterable": true},
		"type":   map[string]any{"type": "string", "filterable": true},
		"title": map[string]any{
			"type":             "string",
			"full_text_search": fullTextSearch(),
		},
		// A plain copy of the title with a fuzzy index so that a typo in a
		// query ("idempotncy") still turns up the right article.
		"title_fuzzy": map[string]any{"type": "string", "fuzzy": true},
		"heading": map[string]any{
			"type":             "string",
			"full_text_search": fullTextSearch(),
		},
		"body": map[string]any{
			"type":             "string",
			"full_text_search": fullTextSearch(),
		},
		"context_text": map[string]any{
			"type":       "string",
			"filterable": false,
			"embed": map[string]any{
				"model":     EmbeddingModel,
				"attribute": "vector",
				"dims":      EmbeddingDims,
			},
		},
		"url":          map[string]any{"type": "string", "filterable": false},
		"image_url":    map[string]any{"type": "string", "filterable": false},
		"published_at": map[string]any{"type": "datetime", "filterable": true},
		"year":         map[string]any{"type": "int", "filterable": true},
		"chunk":        map[string]any{"type": "int", "filterable": false},
		"content_hash": map[string]any{"type": "string", "filterable": false},
		"code_ranges":  map[string]any{"type": "[]int", "filterable": false},
		"keywords":     map[string]any{"type": "[]string", "filterable": true},
	}
}

// IndexStats reports what an index run did.
type IndexStats struct {
	Total           int
	Unchanged       int
	Upserted        int
	Deleted         int
	EmbeddingTokens int
}

// IndexOptions configures Index.
type IndexOptions struct {
	// DryRun computes what would change without writing anything.
	DryRun bool

	// Logf receives progress messages. Optional.
	Logf func(format string, args ...any)
}

// upsertBatchSize is the number of rows sent per write. Rows are small, so
// this is mainly about keeping embedding work per request reasonable.
const upsertBatchSize = 250

// Index syncs a namespace so that it contains exactly the given documents.
//
// It first reads back every ID and content hash already in the namespace,
// then upserts only new or changed documents and deletes documents that no
// longer exist. Diffing client-side rather than using a conditional write
// matters here: Turbopuffer computes embeddings before evaluating a write
// condition, so a conditional upsert would re-embed (and bill for) the entire
// site on every deploy.
func Index(ctx context.Context, client *Client, namespace string, docs []*Document, opts *IndexOptions) (*IndexStats, error) {
	if opts == nil {
		opts = &IndexOptions{}
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}

	existing, err := existingHashes(ctx, client, namespace)
	if err != nil {
		return nil, err
	}
	logf("Namespace %q has %d existing document(s)", namespace, len(existing))

	stats := &IndexStats{Total: len(docs)}

	seen := make(map[string]bool, len(docs))
	var upserts []map[string]any
	for _, doc := range docs {
		if seen[doc.ID] {
			return nil, fmt.Errorf("duplicate document ID: %q", doc.ID)
		}
		seen[doc.ID] = true

		if existing[doc.ID] == doc.ContentHash {
			stats.Unchanged++
			continue
		}
		upserts = append(upserts, docRow(doc))
	}

	var deletes []string
	for id := range existing {
		if !seen[id] {
			deletes = append(deletes, id)
		}
	}
	sort.Strings(deletes)

	logf("%d unchanged, %d to upsert, %d to delete", stats.Unchanged, len(upserts), len(deletes))

	if opts.DryRun {
		stats.Upserted = len(upserts)
		stats.Deleted = len(deletes)
		return stats, nil
	}

	for i := 0; i < len(upserts); i += upsertBatchSize {
		batch := upserts[i:min(i+upsertBatchSize, len(upserts))]
		resp, err := client.Write(ctx, namespace, map[string]any{
			"distance_metric": "cosine_distance",
			"schema":          Schema(),
			"upsert_rows":     batch,
		})
		if err != nil {
			return stats, fmt.Errorf("error upserting batch at offset %d: %w", i, err)
		}
		stats.Upserted += len(batch)
		stats.EmbeddingTokens += resp.Performance.EmbeddingTokens
		logf("Upserted %d/%d (%d embedding tokens)", stats.Upserted, len(upserts), resp.Performance.EmbeddingTokens)
	}

	for i := 0; i < len(deletes); i += upsertBatchSize {
		batch := deletes[i:min(i+upsertBatchSize, len(deletes))]
		if _, err := client.Write(ctx, namespace, map[string]any{"deletes": batch}); err != nil {
			return stats, fmt.Errorf("error deleting batch at offset %d: %w", i, err)
		}
		stats.Deleted += len(batch)
	}
	if len(deletes) > 0 {
		logf("Deleted %d", stats.Deleted)
	}

	return stats, nil
}

func docRow(doc *Document) map[string]any {
	// Content without a date (like a static page) gets UndatedPublishedAt so
	// that it gets no recency boost. Leaving the date unset doesn't work
	// because Turbopuffer scores a missing date's decay as 1, the maximum.
	publishedAt := UndatedPublishedAt
	var year any
	if !doc.PublishedAt.IsZero() {
		publishedAt = doc.PublishedAt.UTC().Format("2006-01-02T15:04:05Z")
		year = doc.Year
	}

	row := map[string]any{
		"id":           doc.ID,
		"doc_id":       doc.DocID,
		"type":         doc.Type,
		"title":        doc.Title,
		"title_fuzzy":  doc.Title,
		"heading":      doc.Heading,
		"body":         doc.Body,
		"context_text": doc.ContextText,
		"url":          doc.URL,
		"image_url":    doc.ImageURL,
		"published_at": publishedAt,
		"year":         year,
		"chunk":        doc.Chunk,
		"content_hash": doc.ContentHash,
	}
	if len(doc.CodeRanges) > 0 {
		row["code_ranges"] = doc.CodeRanges
	}
	if len(doc.Keywords) > 0 {
		row["keywords"] = doc.Keywords
	}
	return row
}

// UndatedPublishedAt is the published_at given to content without a date.
// It's old enough that its recency boost is negligible, and search results
// report it as no date at all.
const UndatedPublishedAt = "1970-01-01T00:00:00Z"

// pageSize is how many IDs are read back per request when listing existing
// documents.
const pageSize = 5000

// existingHashes pages through every document in the namespace, ordered by
// ID, returning a map of ID to content hash.
func existingHashes(ctx context.Context, client *Client, namespace string) (map[string]string, error) {
	hashes := make(map[string]string)
	var lastID string

	for {
		body := map[string]any{
			"rank_by":            []any{"id", "asc"},
			"limit":              pageSize,
			"include_attributes": []string{"content_hash"},
		}
		if lastID != "" {
			body["filters"] = []any{"id", "Gt", lastID}
		}

		resp, err := client.Query(ctx, namespace, body)
		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
				return hashes, nil // namespace doesn't exist yet
			}
			return nil, fmt.Errorf("error listing existing documents: %w", err)
		}

		for _, row := range resp.Rows {
			hashes[row.ID()] = row.String("content_hash")
		}

		if len(resp.Rows) < pageSize {
			return hashes, nil
		}
		lastID = resp.Rows[len(resp.Rows)-1].ID()
	}
}
