package search

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChunkSourceHTML(t *testing.T) {
	src := &Source{
		Type:        TypeArticle,
		Slug:        "idempotency-keys",
		Title:       "Idempotency Keys",
		URL:         "/idempotency-keys",
		PublishedAt: time.Date(2017, 10, 27, 13, 52, 12, 0, time.FixedZone("PDT", -7*3600)),
		HTML: `<p>Intro <em>paragraph</em>.<sup id="fnref:1"><a href="#fn:1">1</a></sup></p>
<figure><img src="x.png"><figcaption>A caption.</figcaption></figure>
<h2 id="keys" class="link"><a href="#keys">Idempotency with keys</a></h2>
<p>Keys section.</p>
<pre><code>SELECT 1;</code></pre>
<script>alert("no")</script>
<!-- comment -->
<h3 id="lifecycle"><a href="#lifecycle">The request lifecycle</a></h3>
<ul><li>One</li><li>Two</li></ul>`,
	}

	docs := ChunkSource(src)
	require.Len(t, docs, 3)

	require.Equal(t, "article:idempotency-keys:0", docs[0].ID)
	require.Equal(t, "article:idempotency-keys", docs[0].DocID)
	require.Empty(t, docs[0].Heading)
	require.Equal(t, "/idempotency-keys", docs[0].URL)
	require.Equal(t, "Intro paragraph.\n\nA caption.", docs[0].Body)
	require.Equal(t, 2017, docs[0].Year)
	require.Equal(t, time.UTC, docs[0].PublishedAt.Location())

	require.Equal(t, "Idempotency with keys", docs[1].Heading)
	require.Equal(t, "/idempotency-keys#keys", docs[1].URL)
	require.Equal(t, "Keys section.\n\nSELECT 1;", docs[1].Body)
	require.Equal(t, "Idempotency Keys\nIdempotency with keys\n\nKeys section.\n\nSELECT 1;", docs[1].ContextText)

	require.Equal(t, "The request lifecycle", docs[2].Heading)
	require.Equal(t, "/idempotency-keys#lifecycle", docs[2].URL)
	require.Equal(t, "One\n\nTwo", docs[2].Body)
	require.Equal(t, 2, docs[2].Chunk)

	// Hashes are stable and differ by content.
	require.Equal(t, docs[1].ContentHash, ChunkSource(src)[1].ContentHash)
	require.NotEqual(t, docs[0].ContentHash, docs[1].ContentHash)
}

func TestChunkSourceKeywords(t *testing.T) {
	src := &Source{Type: TypePage, Slug: "dead", Title: "Dead Letters", URL: "/dead", HTML: "<p>One</p><h2>Two</h2><p>Two</p>"}
	without := ChunkSource(src)
	src.Keywords = "Goth,  dark   wave,"
	docs := ChunkSource(src)

	// Only on the first chunk, whose hash changes so that it's reindexed.
	require.Len(t, docs, 2)
	require.Equal(t, []string{"goth", "dark wave"}, docs[0].Keywords)
	require.Empty(t, docs[1].Keywords)
	require.NotEqual(t, without[0].ContentHash, docs[0].ContentHash)
	require.Equal(t, without[1].ContentHash, docs[1].ContentHash)

	require.Equal(t, docs[0].Keywords, docRow(docs[0])["keywords"])
	require.NotContains(t, docRow(docs[1]), "keywords")
}

func TestChunkSourceRenderedPage(t *testing.T) {
	docs := ChunkSource(&Source{Type: TypePage, Slug: "about", Title: "About", URL: "/about", HTML: `<!doctype html>
<html><head><title>About — brandur.org</title><script>var x = 1;</script></head>
<body>
	<div data-search-skip><a href="/articles">Articles</a> <a href="/atoms">Atoms</a></div>
	<h1>About</h1>
	<p>I'm a software engineer.</p>
	<div id="search_modal" data-search-skip><input placeholder="Search…"><p>Hybrid search.</p></div>
</body></html>`})
	require.Len(t, docs, 1)
	require.Equal(t, "I'm a software engineer.", docs[0].Body) // leading <h1> repeating the title dropped
	require.Equal(t, "page:about", docs[0].DocID)

	// Pages have no date, so they're written with a placeholder date old
	// enough to get no recency boost, and without a year.
	require.Zero(t, docs[0].Year)
	row := docRow(docs[0])
	require.Equal(t, UndatedPublishedAt, row["published_at"])
	require.Nil(t, row["year"])
	require.Empty(t, publishedAtFromRow(Row{"published_at": mustJSON("1970-01-01T00:00:00.000000000Z")}))
}

func TestChunkSourceLongSection(t *testing.T) {
	para := strings.Repeat("word ", 300) // ~1500 chars
	docs := ChunkSource(&Source{
		Type: TypeFragment,
		Slug: "long",
		HTML: "<p>" + para + "</p><p>" + para + "</p><p>" + strings.Repeat("x ", 1500) + "</p>",
	})

	require.Len(t, docs, 4)
	for _, doc := range docs {
		require.LessOrEqual(t, len(doc.Body), MaxChunkChars)
	}
}

func TestChunkSourceText(t *testing.T) {
	docs := ChunkSource(&Source{Type: TypeAtom, Slug: "123", Title: "Red Lighthouse", Text: "A red lighthouse.\n\nIn Iceland."})
	require.Len(t, docs, 1)
	require.Equal(t, "A red lighthouse.\n\nIn Iceland.", docs[0].Body)

	// A source with a title but no text still produces a document.
	docs = ChunkSource(&Source{Type: TypeAtom, Slug: "456", Title: "Untitled Sky"})
	require.Len(t, docs, 1)
	require.Equal(t, "Untitled Sky", docs[0].ContextText)

	// And one with neither produces nothing.
	require.Empty(t, ChunkSource(&Source{Type: TypeAtom, Slug: "789"}))
}

func TestChunkID(t *testing.T) {
	require.Equal(t, "article:short:3", chunkID("article:short", 3))

	long := chunkID("nanoglyph:"+strings.Repeat("ü", 40), 12)
	require.LessOrEqual(t, len(long), maxIDBytes)
	require.NotEqual(t, long, chunkID("nanoglyph:"+strings.Repeat("ü", 40), 13))
}

func TestDocumentsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "docs.json")
	docs := ChunkSource(&Source{Type: TypeAtom, Slug: "abc", Text: "Hello.", PublishedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})

	require.NoError(t, WriteDocumentsFile(path, docs))
	read, err := ReadDocumentsFile(path)
	require.NoError(t, err)
	require.Equal(t, docs, read)

	t.Run("ConcurrentWrites", func(t *testing.T) {
		// Like two build loops writing the same file at once.
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Go(func() {
				for range 20 {
					if err := WriteDocumentsFile(path, docs); err != nil {
						errs[i] = err
						return
					}
				}
			})
		}
		wg.Wait()
		require.NoError(t, errors.Join(errs...))

		read, err := ReadDocumentsFile(path)
		require.NoError(t, err)
		require.Equal(t, docs, read)

		// No temporary files are left behind.
		entries, err := os.ReadDir(filepath.Dir(path))
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})
}

func TestContentTokens(t *testing.T) {
	require.Equal(t, "microservices hurt", contentTokens("Why do microservices hurt?"))
	require.Equal(t, "postgres queues", contentTokens("postgres queues"))
	require.Empty(t, contentTokens("how do i"))
	// A trailing stopword may be a word still being typed ("her" on the way to
	// "heroku"), so it's kept.
	require.Equal(t, "her", contentTokens("her"))
	require.Empty(t, contentTokens("to"))
}

func TestChunkSourceCode(t *testing.T) {
	docs := ChunkSource(&Source{
		Type:  TypeArticle,
		Slug:  "code",
		Title: "Code",
		URL:   "/code",
		HTML: `<p>Call <code>fmt.Println</code> to print.</p>
<pre><code>struct RString {
    long len;
};</code></pre>
<p>Plain prose.</p>`,
	})
	require.Len(t, docs, 1)

	doc := docs[0]
	require.Equal(t, "Call fmt.Println to print.\n\nstruct RString { long len; };\n\nPlain prose.", doc.Body)
	require.NotContains(t, doc.ContextText, string(codeStart))

	var code []string
	for i := 0; i < len(doc.CodeRanges); i += 2 {
		code = append(code, doc.Body[doc.CodeRanges[i]:doc.CodeRanges[i+1]])
	}
	require.Equal(t, []string{"fmt.Println", "struct RString { long len; };"}, code)

	// Chunks without code hash the same as before code ranges existed.
	plain := ChunkSource(&Source{Type: TypeArticle, Slug: "plain", Title: "Plain", HTML: `<p>Plain prose.</p>`})[0]
	require.Nil(t, plain.CodeRanges)
}

func TestExtractCodeRanges(t *testing.T) {
	s, e := string(codeStart), string(codeEnd)

	text, ranges := extractCodeRanges("no code")
	require.Equal(t, "no code", text)
	require.Nil(t, ranges)

	// Whitespace at a range's edges is trimmed and empty ranges dropped.
	text, ranges = extractCodeRanges("a " + s + " b " + e + " c " + s + e)
	require.Equal(t, "a  b  c ", text)
	require.Equal(t, []int{3, 4}, ranges)

	// A chunk split in the middle of code has unbalanced markers.
	text, ranges = extractCodeRanges("x y" + e + " z " + s + "w")
	require.Equal(t, "x y z w", text)
	require.Equal(t, []int{0, 3, 6, 7}, ranges)

	// Offsets are UTF-16, so astral characters count twice.
	text, ranges = extractCodeRanges("🐡 " + s + "x" + e)
	require.Equal(t, "🐡 x", text)
	require.Equal(t, []int{3, 4}, ranges)
}
