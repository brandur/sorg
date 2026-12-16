package main

import (
	"fmt"
	"html"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/xerrors"

	"github.com/brandur/modulir"
	"github.com/brandur/sorg/modules/scommon"
	"github.com/brandur/sorg/modules/snewsletter"
	"github.com/brandur/sorg/modules/ssearch"
)

// searchDocumentsPath is where the build writes documents for search
// indexing. It's outside of TARGET_DIR so that it isn't deployed. The
// `search-index` command reads it and syncs it to Turbopuffer.
func searchDocumentsPath() string {
	return path.Join(conf.SearchDocumentsDir, "search-documents.json")
}

// searchSources gathers all indexable content from the build's in-memory
// state. Drafts are excluded, as are photos, whose short captions carry too
// little context and tend to crowd out better results.
func searchSources(sourceDir string, articles []*Article, atoms []*Atom, fragments []*Fragment,
	nanoglyphs, passages []*snewsletter.Issue, sequences []*SequenceEntry,
) []*ssearch.Source {
	var sources []*ssearch.Source

	for _, a := range articles {
		if a.Draft {
			continue
		}
		sources = append(sources, &ssearch.Source{
			Type:        ssearch.TypeArticle,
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
		sources = append(sources, &ssearch.Source{
			Type:        ssearch.TypeFragment,
			Slug:        f.Slug,
			Title:       f.Title,
			URL:         "/fragments/" + f.Slug,
			PublishedAt: f.PublishedAt,
			HTML:        "<p>" + string(f.Hook) + "</p>" + string(f.Content),
		})
	}

	for _, issues := range []struct {
		typ    string
		issues []*snewsletter.Issue
	}{
		{ssearch.TypeNanoglyph, nanoglyphs},
		{ssearch.TypePassage, passages},
	} {
		for _, issue := range issues.issues {
			if issue.Draft {
				continue
			}
			sources = append(sources, &ssearch.Source{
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
		sources = append(sources, &ssearch.Source{
			Type:        ssearch.TypeAtom,
			Slug:        a.Slug,
			Title:       title,
			URL:         "/atoms/" + a.Slug,
			ImageURL:    imageURL,
			PublishedAt: a.PublishedAt,
			HTML:        string(a.DescriptionHTML),
		})
	}

	for _, e := range sequences {
		var imageURL string
		if len(e.Photos) > 0 {
			imageURL = fmt.Sprintf("/photographs/sequences/%s_large%s", e.Photos[0].Slug, e.Photos[0].TargetExt())
		}
		sources = append(sources, &ssearch.Source{
			Type:        ssearch.TypeSequence,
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

// renderSearchDocuments chunks all indexable content and writes it out for
// the `search-index` command.
func renderSearchDocuments(c *modulir.Context, anyChanged bool) (bool, error) {
	if !anyChanged {
		return false, nil
	}

	pageSources, err := searchPageSources(pages)
	if err != nil {
		return true, err
	}

	var docs []*ssearch.Document
	for _, src := range searchSources(c.SourceDir, articles, atoms, fragments, nanoglyphs, passages, sequences) {
		docs = append(docs, ssearch.ChunkSource(src)...)
	}
	for _, src := range pageSources {
		pageDocs := ssearch.ChunkSource(src)

		// Some pages are purely visual (e.g. /glass), leaving only their
		// title, which makes for a useless result.
		if len(pageDocs) == 1 && pageDocs[0].Body == "" {
			continue
		}
		docs = append(docs, pageDocs...)
	}

	target := searchDocumentsPath()
	if err := ssearch.WriteDocumentsFile(target, docs); err != nil {
		return true, err
	}

	c.Log.Debugf("Wrote %d search document(s) to %s", len(docs), target)
	triggerSearchIndex()
	return true, nil
}

// searchImageURL picks the best image for a search result thumbnail from an
// article's images under content/images/<imageDir>. Hook images are tiny
// (75px, or 150px at @2x) because they're made for the articles index, so the
// larger Twitter card image is preferred, then the @2x hook, then hookURL.
func searchImageURL(sourceDir, imageDir, hookURL string) string {
	for _, name := range []string{"twitter@2x", "hook@2x"} {
		if format, ok := pathAsImage(path.Join(sourceDir, "content", "images", imageDir, name)); ok {
			return "/assets/images/" + imageDir + "/" + name + "." + format
		}
	}
	return hookURL
}

// issueSearchImageURL picks a newsletter issue's thumbnail. Nanoglyphs have a
// full size main image, which is better than the tiny hook image when present.
func issueSearchImageURL(sourceDir, typ string, issue *snewsletter.Issue) string {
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
// ssearch.SkipAttr so that only a page's own content is indexed. Pages have
// no publish date, so they get no recency boost.
func searchPageSources(pages map[string]*Page) ([]*ssearch.Source, error) {
	pagePaths := make([]string, 0, len(pages))
	for pagePath := range pages {
		pagePaths = append(pagePaths, pagePath)
	}
	slices.Sort(pagePaths)

	sources := make([]*ssearch.Source, 0, len(pagePaths))
	for _, pagePath := range pagePaths {
		page := pages[pagePath]
		if page.Draft || page.Target == "" || slices.Contains(searchExcludedPages, pagePath) {
			continue
		}

		data, err := os.ReadFile(page.Target)
		if err != nil {
			return nil, xerrors.Errorf("error reading rendered page %q: %w", page.Target, err)
		}
		content := string(data)

		title := pagePath
		if m := titleRE.FindStringSubmatch(content); m != nil {
			title = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(html.UnescapeString(m[1])), scommon.TitleSuffix))
		}

		sources = append(sources, &ssearch.Source{
			Type:  ssearch.TypePage,
			Slug:  pagePath,
			Title: title,
			URL:   "/" + strings.TrimSuffix(pagePath, "/index"),
			HTML:  content,
		})
	}
	return sources, nil
}
