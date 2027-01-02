package main

import (
	"fmt"
	"html"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/newsletter"
	"github.com/brandur/sorg/internal/search"
)

// searchDocumentsPath is where the build writes documents for search
// indexing. It's outside of TARGET_DIR so that it isn't deployed. The
// `search-index` command reads it and syncs it to Turbopuffer.
func searchDocumentsPath() string {
	return path.Join(conf.SearchDocumentsDir, "search-documents.json")
}

// searchChunks are the documents chunked from each source by the last build,
// so that a rebuild only chunks sources that changed. Chunking parses each
// source's HTML, which made it nearly all of the time of a rebuild after
// editing one article.
var searchChunks map[search.Source][]*search.Document

// searchSources gathers all indexable content from the build's in-memory
// state. Drafts are excluded, as are photos, whose short captions carry too
// little context and tend to crowd out better results.
func searchSources(sourceDir string, articles []*Article, atoms []*Atom, fragments []*Fragment,
	nanoglyphs, passages []*newsletter.Issue, sequences []*SequenceEntry,
) []*search.Source {
	var sources []*search.Source

	for _, a := range articles {
		if a.Draft {
			continue
		}
		sources = append(sources, &search.Source{
			Type:        search.TypeArticle,
			Slug:        a.Slug,
			Title:       a.Title,
			URL:         "/" + a.Slug,
			ImageURL:    searchImageURL(sourceDir, a.Slug, a.HookImageURL),
			PublishedAt: a.PublishedAt,
			HTML:        "<p>" + string(a.Hook) + "</p>" + string(a.Content),
		})
	}

	for _, f := range fragments {
		if f.Draft {
			continue
		}
		sources = append(sources, &search.Source{
			Type:        search.TypeFragment,
			Slug:        f.Slug,
			Title:       f.Title,
			URL:         "/fragments/" + f.Slug,
			PublishedAt: f.PublishedAt,
			HTML:        "<p>" + string(f.Hook) + "</p>" + string(f.Content),
		})
	}

	for _, issues := range []struct {
		typ    string
		issues []*newsletter.Issue
	}{
		{search.TypeNanoglyph, nanoglyphs},
		{search.TypePassage, passages},
	} {
		for _, issue := range issues.issues {
			if issue.Draft {
				continue
			}
			sources = append(sources, &search.Source{
				Type:        issues.typ,
				Slug:        issue.Slug,
				Title:       issue.Title,
				URL:         "/" + issues.typ + "s/" + issue.Slug,
				ImageURL:    issueSearchImageURL(sourceDir, issues.typ, issue),
				PublishedAt: issue.PublishedAt,
				HTML:        "<p>" + string(issue.Hook) + "</p>" + string(issue.Content),
			})
		}
	}

	for _, a := range atoms {
		var title string
		if a.Title != nil {
			title = *a.Title
		}
		var imageURL string
		if len(a.Photos) > 0 {
			imageURL = fmt.Sprintf("/photographs/atoms/%s/%s_large%s", a.Slug, a.Photos[0].Slug, a.Photos[0].TargetExt())
		}
		sources = append(sources, &search.Source{
			Type:        search.TypeAtom,
			Slug:        a.Slug,
			Title:       title,
			URL:         "/atoms/" + a.Slug,
			ImageURL:    imageURL,
			PublishedAt: a.PublishedAt,
			HTML:        atomSearchHTML(a),
		})
	}

	for _, e := range sequences {
		var imageURL string
		if len(e.Photos) > 0 {
			imageURL = fmt.Sprintf("/photographs/sequences/%s_large%s", e.Photos[0].Slug, e.Photos[0].TargetExt())
		}
		sources = append(sources, &search.Source{
			Type:        search.TypeSequence,
			Slug:        e.Slug,
			Title:       e.Title,
			URL:         "/sequences/" + e.Slug,
			ImageURL:    imageURL,
			PublishedAt: e.PublishedAt,
			HTML:        string(e.DescriptionHTML),
		})
	}

	return sources
}

// atomSearchHTML is an atom's content for search: its text, followed by the
// descriptions of its photos, so that it's found by what's in them. Each is
// labeled as a photo because a search result can show it as the atom's snippet.
func atomSearchHTML(a *Atom) string {
	var sb strings.Builder
	sb.WriteString(string(a.DescriptionHTML))
	for _, photo := range a.Photos {
		if photo.Description != "" {
			sb.WriteString("<p>Photo: " + html.EscapeString(photo.Description) + "</p>")
		}
	}
	return sb.String()
}

// renderSearchDocuments chunks all indexable content and writes it out for
// the `search-index` command.
func renderSearchDocuments(c *builder.Context, anyChanged bool) (bool, error) {
	if !anyChanged {
		return false, nil
	}

	pageSources, err := searchPageSources(c.SourceDir, pages)
	if err != nil {
		return true, err
	}

	// Only the sources of this build are kept, so that the cache doesn't grow.
	chunks := make(map[search.Source][]*search.Document, len(searchChunks))
	chunk := func(src *search.Source) []*search.Document {
		srcDocs, ok := searchChunks[*src]
		if !ok {
			srcDocs = search.ChunkSource(src)
		}
		chunks[*src] = srcDocs
		return srcDocs
	}

	var docs []*search.Document
	for _, src := range searchSources(c.SourceDir, articles, atoms, fragments, nanoglyphs, passages, sequences) {
		docs = append(docs, chunk(src)...)
	}
	docs = append(docs, chunk(deadSearchSource())...)
	docs = append(docs, chunk(featherSearchSource())...)
	docs = append(docs, chunk(deepSearchSource())...)
	docs = append(docs, chunk(shutterSearchSource())...)
	docs = append(docs, chunk(soundingsSearchSource())...)
	docs = append(docs, chunk(statsSearchSource())...)
	for _, src := range pageSources {
		pageDocs := chunk(src)

		// Some pages are purely visual (e.g. /glass), leaving only their
		// title, which makes for a useless result.
		if len(pageDocs) == 1 && pageDocs[0].Body == "" {
			continue
		}
		docs = append(docs, pageDocs...)
	}

	target := searchDocumentsPath()
	if err := search.WriteDocumentsFile(target, docs); err != nil {
		return true, err
	}
	searchChunks = chunks

	c.Log.Debugf("Wrote %d search document(s) to %s", len(docs), target)
	triggerSearchIndex()
	return true, nil
}

// deadSearchSource is /dead, the home page as a goth magazine. Like /feather,
// it's rendered with the home page.
func deadSearchSource() *search.Source {
	return &search.Source{
		Type:     search.TypePage,
		Slug:     "dead",
		Title:    "Dead Letters",
		URL:      "/dead",
		Keywords: "goth,gothic",
		Text:     deadDescription,
	}
}

// featherSearchSource is /feather, the plain version of the home page. It's
// not in pages because it's rendered with the home page.
func featherSearchSource() *search.Source {
	return &search.Source{
		Type:  search.TypePage,
		Slug:  "feather",
		Title: "Featherweight edition",
		URL:   "/feather",
		Text:  featherDescription,
	}
}

// shutterSearchSource is /shutter, the home page as a magazine. Like
// /feather, it's rendered with the home page.
func shutterSearchSource() *search.Source {
	return &search.Source{
		Type:  search.TypePage,
		Slug:  "shutter",
		Title: "Sequences & Shutter",
		URL:   "/shutter",
		Text:  shutterDescription,
	}
}

// deepSearchSource is /deep. It's not in pages because it's rendered
// from a list of specimens.
func deepSearchSource() *search.Source {
	return &search.Source{
		Type:  search.TypePage,
		Slug:  "deep",
		Title: "The Deep",
		URL:   "/deep",
		Text:  deepDescription,
	}
}

// soundingsSearchSource is /soundings, the home page as a dive. Like /feather,
// it's rendered with the home page.
func soundingsSearchSource() *search.Source {
	return &search.Source{
		Type:  search.TypePage,
		Slug:  "soundings",
		Title: "Soundings",
		URL:   "/soundings",
		Text:  soundingsDescription,
	}
}

// statsSearchSource is /stats. It's not in pages because it's rendered from
// daily summaries of logs.
func statsSearchSource() *search.Source {
	return &search.Source{
		Type:  search.TypePage,
		Slug:  "stats",
		Title: "Stats",
		URL:   "/stats",
		Text:  statsDescription,
	}
}

// searchImageURL picks the best image for a search result thumbnail from an
// article's images under content/images/<imageDir>. Hook images are tiny
// (75px, or 150px at @2x) because they're made for the articles index, so the
// larger Twitter card image is preferred, or the photo behind a drawn one, then
// the @2x hook, then the image at the top of the article, then hookURL.
func searchImageURL(sourceDir, imageDir, hookURL string) string {
	for _, name := range []string{"twitter@2x", "card@2x", "hook@2x", "vista"} {
		if url := findImage(sourceDir, imageDir, name); url != "" {
			return url
		}
	}
	return hookURL
}

// issueSearchImageURL picks a newsletter issue's thumbnail. Nanoglyphs have a
// full size main image, which is better than the tiny hook image when present.
func issueSearchImageURL(sourceDir, typ string, issue *newsletter.Issue) string {
	if issue.ImageURL != "" {
		return issue.ImageURL
	}
	return searchImageURL(sourceDir, typ+"s/"+issue.Slug, issue.HookImageURL)
}

// searchExcludedPages are static pages left out of search because they're
// indexes of content that's already searchable on its own.
var searchExcludedPages = []string{"newsletter", "search"}

var titleRE = regexp.MustCompile(`(?s)<title>(.*?)</title>`)

// searchPageSources gathers static pages like /about and /now for search.
//
// Unlike other content, pages are Go templates without any structured data,
// so they're indexed from their rendered HTML, which is why this runs after
// pages are built. Site chrome like navigation is marked with
// search.SkipAttr so that only a page's own content is indexed. Pages have
// no publish date, so they get no recency boost. Those with a card or the like
// in content/images/<page> use it as a thumbnail.
func searchPageSources(sourceDir string, pages map[string]*Page) ([]*search.Source, error) {
	pagePaths := make([]string, 0, len(pages))
	for pagePath := range pages {
		pagePaths = append(pagePaths, pagePath)
	}
	slices.Sort(pagePaths)

	sources := make([]*search.Source, 0, len(pagePaths))
	for _, pagePath := range pagePaths {
		page := pages[pagePath]
		if page.Draft || page.Target == "" || slices.Contains(searchExcludedPages, pagePath) {
			continue
		}

		data, err := os.ReadFile(page.Target)
		if err != nil {
			return nil, fmt.Errorf("error reading rendered page %q: %w", page.Target, err)
		}
		content := string(data)

		title := pagePath
		if m := titleRE.FindStringSubmatch(content); m != nil {
			title = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(html.UnescapeString(m[1])), common.TitleSuffix))
		}

		sources = append(sources, &search.Source{
			Type:     search.TypePage,
			Slug:     pagePath,
			Title:    title,
			URL:      "/" + strings.TrimSuffix(pagePath, "/index"),
			ImageURL: searchImageURL(sourceDir, pagePath, ""),
			HTML:     content,
		})
	}
	return sources, nil
}
