package main

import (
	"html/template"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/search"
)

// Not parallel because it uses the build's globals, like `articles`.
func TestRenderSearchDocumentsCache(t *testing.T) {
	var (
		origArticles      = articles
		origPages         = pages
		origSearchChunks  = searchChunks
		origSearchDocsDir = conf.SearchDocumentsDir
	)
	t.Cleanup(func() {
		articles = origArticles
		pages = origPages
		searchChunks = origSearchChunks
		conf.SearchDocumentsDir = origSearchDocsDir
	})

	var (
		c = &builder.Context{Log: getLog(), SourceDir: t.TempDir()}

		article = func(slug, content string) *Article {
			return &Article{
				Content:     template.HTML(content),
				PublishedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
				Slug:        slug,
				Title:       "Title of " + slug,
			}
		}

		render = func() []*search.Document {
			t.Helper()

			_, err := renderSearchDocuments(c, true)
			require.NoError(t, err)

			docs, err := search.ReadDocumentsFile(filepath.Join(conf.SearchDocumentsDir, "search-documents.json"))
			require.NoError(t, err)
			return docs
		}

		bodies = func(docs []*search.Document) []string {
			bodies := make([]string, 0, len(docs))
			for _, doc := range docs {
				bodies = append(bodies, doc.Body)
			}
			return bodies
		}
	)

	articles = []*Article{article("first", "<p>First article.</p>"), article("second", "<p>Second article.</p>")}
	pages = map[string]*Page{}
	searchChunks = nil
	conf.SearchDocumentsDir = t.TempDir()

	// /dead, /feather, /deep, /shutter, /soundings, and /stats are always indexed by their descriptions.
	require.Equal(t, []string{"First article.", "Second article.", deadDescription, featherDescription, deepDescription, shutterDescription, soundingsDescription, statsDescription}, bodies(render()))
	require.Len(t, searchChunks, 8)

	// An edited article is chunked again, like it would be by a fresh build.
	// The build replaces an edited article rather than changing it.
	articles[1] = article("second", "<p>Second article, edited.</p>")
	cached := render()
	require.Equal(t, []string{"First article.", "Second article, edited.", deadDescription, featherDescription, deepDescription, shutterDescription, soundingsDescription, statsDescription}, bodies(cached))

	searchChunks = nil
	require.Equal(t, cached, render())

	// Only the last build's sources are kept, so the cache doesn't grow.
	articles = articles[:1]
	require.Equal(t, []string{"First article.", deadDescription, featherDescription, deepDescription, shutterDescription, soundingsDescription, statsDescription}, bodies(render()))
	require.Len(t, searchChunks, 7)
}

func TestAtomSearchHTML(t *testing.T) {
	t.Parallel()

	require.Equal(t, "<p>Text.</p>\n", atomSearchHTML(&Atom{
		DescriptionHTML: "<p>Text.</p>\n",
		Photos:          []*Photo{{Slug: "undescribed"}},
	}))

	require.Equal(t, "<p>Text.</p>\n<p>Photo: A &lt;b&gt; hat.</p>", atomSearchHTML(&Atom{
		DescriptionHTML: "<p>Text.</p>\n",
		Photos: []*Photo{
			{Slug: "undescribed"},
			{Description: "A <b> hat.", Slug: "described"},
		},
	}))
}

func TestSearchPageSources(t *testing.T) {
	t.Parallel()

	var (
		sourceDir = t.TempDir()
		imagesDir = filepath.Join(sourceDir, "content", "images", "lies")
		target    = filepath.Join(sourceDir, "page")
	)
	require.NoError(t, os.MkdirAll(imagesDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(imagesDir, "card@2x.jpg"), nil, 0o600))
	require.NoError(t, os.WriteFile(target, []byte("<title>A page</title><p>Text.</p>"), 0o600))

	sources, err := searchPageSources(sourceDir, map[string]*Page{
		"about": {Target: target},
		"draft": {Draft: true, Target: target},
		"lies":  {Target: target},
	})
	require.NoError(t, err)
	require.Len(t, sources, 2)

	require.Equal(t, "/about", sources[0].URL)
	require.Equal(t, "A page", sources[0].Title)
	require.Empty(t, sources[0].ImageURL)

	require.Equal(t, "/lies", sources[1].URL)
	require.Equal(t, "/assets/images/lies/card@2x.jpg", sources[1].ImageURL)
}

func TestSearchImageURL(t *testing.T) {
	t.Parallel()

	var (
		sourceDir = t.TempDir()
		imagesDir = filepath.Join(sourceDir, "content", "images", "go-lambda")
	)
	require.NoError(t, os.MkdirAll(imagesDir, 0o755))
	require.Equal(t, "fallback", searchImageURL(sourceDir, "go-lambda", "fallback"))

	// From least to most preferred.
	for _, name := range []string{"vista.jpg", "hook@2x.jpg", "card@2x.jpg", "twitter@2x.jpg"} {
		require.NoError(t, os.WriteFile(filepath.Join(imagesDir, name), nil, 0o600))
		require.Equal(t, "/assets/images/go-lambda/"+name, searchImageURL(sourceDir, "go-lambda", "fallback"))
	}
}
