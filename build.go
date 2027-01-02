package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"maps"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"

	"github.com/brandur/sorg/internal/atomfeed"
	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/imageresize"
	"github.com/brandur/sorg/internal/markdown"
	"github.com/brandur/sorg/internal/newsletter"
	"github.com/brandur/sorg/internal/quantified"
	"github.com/brandur/sorg/internal/templatefuncs"
	"github.com/brandur/sorg/internal/toc"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Constants
//
//
//
//////////////////////////////////////////////////////////////////////////////

// A set of tag constants to hopefully help ensure that this set doesn't grow
// very much.
const (
	tagPostgres Tag = "postgres"
)

const (
	// Number of recent atoms and pieces of writing shown on the home page.
	homeNumAtoms    = 3
	homeNumWritings = 3

	// Number of recent atoms and pieces of writing shown on /feather, the
	// plain version of the home page, and how long its atom excerpts can be.
	featherExcerptLength = 160
	featherNumAtoms      = 5
	featherNumWritings   = 10

	// featherDescription describes /feather in search, where it's indexed by
	// this alone because the rest of the page is content that's already
	// searchable on its own.
	featherDescription = "Featherweight version of brandur.org. Single HTML page. No external assets."

	// deadDescription describes /dead in search, where it's indexed by this
	// alone for the same reason.
	deadDescription = "Dead Letters, the goth and industrial magazine edition of brandur.org. " +
		"For the hours after midnight, in black, bone, and blood red, or cybergoth neon in light mode. " +
		"Astrid is on the cover."

	// shutterDescription describes /shutter in search, where it's indexed by
	// this alone for the same reason.
	shutterDescription = "Sequences & Shutter, the magazine edition of brandur.org. " +
		"The world’s finest gazette of the typeset word and the silver print, in a vintage 1950s newspaper style."

	// soundingsDescription describes /soundings in search, where it's indexed
	// by this alone for the same reason.
	soundingsDescription = "Soundings, the oceanographic edition of brandur.org, where depth is time. " +
		"Dive from a reef in Sogod Bay in the Philippines through every article back to the first, on the sea floor."

	// deepDescription describes /deep in search, where it's indexed
	// by this alone. It's not linked from anywhere, so this is one of the ways to find it.
	deepDescription = "The Deep: a gallery and specimen inventory of every sea creature on brandur.org. " +
		"Turtles, octopuses, squid, jellyfish, plankton, sharks, and whales, the ship’s company of Astrid and Ned, and what’s been lost overboard."

	// Maximum length of an atom's rendered description, as specified by
	// Spring '83, even though they're also posted off Spring '83. Atoms with
	// LengthExempted can be longer.
	maxAtomBytes = 2217

	// Number of atoms on the atom index page (the rest are on the archive page
	// instead).
	maxAtomsIndex = 15

	// The top tweets page shows up to this many tweets a year, each with at
	// least this many likes.
	twitterTopPerYear  = 10
	twitterTopMinLikes = 5
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Variables
//
//
//
//////////////////////////////////////////////////////////////////////////////

// These are all objects that are persisted between build loops so that if
// necessary we can rebuild jobs that depend on them like index pages without
// reparsing all the source material. In each case we try to only reparse the
// sources if those source files actually changed.
var (
	articles     []*Article
	atoms        []*Atom
	dependencies = NewDependencyRegistry()
	fragments    []*Fragment
	nanoglyphs   []*newsletter.Issue
	passages     []*newsletter.Issue
	pages        = make(map[string]*Page)
	photos       []*Photo
	photosOther  []*Photo
	sequences    []*SequenceEntry
	tweets       []*quantified.Tweet
)

// List of common build dependencies, a change in any of which will trigger a
// rebuild on everything: partial views, JavaScripts, and stylesheets. Even
// though some of those changes will be false positives, these sources are
// pervasive enough, and changes infrequent enough, that it's worth the
// tradeoff. This variable is a global because so many render functions access
// it.
var universalSources []string

// The newsletters, which build the same way except for their names.
var (
	newsletterNanoglyphs = &newsletterKind{dir: "nanoglyphs", title: "Nanoglyph"}
	newsletterPassages   = &newsletterKind{dir: "passages", title: "Passages & Glass"}
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Build function
//
//
//
//////////////////////////////////////////////////////////////////////////////

//nolint:maintidx
func build(c *builder.Context) []error {
	c.Log.Debugf("Running build loop")

	ctx := context.Background()

	//
	// PHASE 0: Setup
	//
	// Work that jobs depend on, so it happens before any are enqueued.
	//

	// This is where we store "versioned" assets like compiled JS and CSS.
	// Their version is a hash of them, so a change to one is at a new URL.
	if !conf.LocalDev {
		release, err := assetsRelease(c.SourceDir)
		if err != nil {
			return []error{err}
		}
		Release = release
	}
	versionedAssetsDir := path.Join(c.TargetDir, "assets", Release)

	//
	// Universal sources
	//

	{
		universalSources = nil

		for _, dir := range []string{"content/javascripts", "content/stylesheets", "views"} {
			sources, err := fileutil.ReadDirCached(c.SourceDir+"/"+dir, &fileutil.ReadDirOptions{ShowMeta: true})
			if err != nil {
				return []error{err}
			}

			for _, source := range sources {
				// Of views, only partials are included everywhere.
				if dir == "views" && !strings.HasPrefix(filepath.Base(source), "_") {
					continue
				}
				universalSources = append(universalSources, source)
			}
		}
	}

	//
	// Common directories
	//

	{
		commonDirs := []string{
			c.TargetDir + "/articles",
			c.TargetDir + "/atoms",
			c.TargetDir + "/fragments",
			c.TargetDir + "/nanoglyphs",
			c.TargetDir + "/passages",
			c.TargetDir + "/photos",
			c.TargetDir + "/reading",
			c.TargetDir + "/runs",
			c.TargetDir + "/sequences",
			c.TargetDir + "/twitter",
			common.TempDir,
			versionedAssetsDir,

			// Symlinked into the target below. It's not in Git, and a build
			// that has nothing to download wouldn't otherwise make it, which
			// would leave a broken symlink that fails `make deploy`.
			c.SourceDir + "/content/videos",
		}
		for _, dir := range commonDirs {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return []error{fmt.Errorf("error creating directory: %w", err)}
			}
		}
	}

	//
	// Symlinks
	//

	{
		commonSymlinks := [][2]string{
			{c.SourceDir + "/content/fonts", c.TargetDir + "/assets/fonts"},
			{c.SourceDir + "/content/images", c.TargetDir + "/assets/images"},
			{c.SourceDir + "/content/javascripts", versionedAssetsDir + "/javascripts"},

			// For backwards compatibility as many emails with this style of path
			// have already gone out.
			{c.SourceDir + "/content/images/passages", c.TargetDir + "/assets/passages"},

			{c.SourceDir + "/content/photographs", c.TargetDir + "/photographs"},
			{c.SourceDir + "/content/stylesheets", versionedAssetsDir + "/stylesheets"},
			{c.SourceDir + "/content/videos", c.TargetDir + "/videos"},
		}
		for _, link := range commonSymlinks {
			if err := fileutil.EnsureSymlink(link[0], link[1]); err != nil {
				return []error{err}
			}
		}
	}

	//
	// PHASE 1: Sources
	//
	// The build is broken into phases because some jobs depend on jobs that
	// ran before them. For example, we need to parse all our article metadata
	// before we can create an article index and render the home page (which
	// contains a short list of articles).
	//
	// After each phase, we call `Wait` on our context which will wait for the
	// worker pool to finish all its current work and restart it to accept new
	// jobs after it has.
	//
	// The general rule is to make sure that work is done as early as it
	// possibly can be. e.g. Jobs with no dependencies should always run in
	// phase 1. Try to use as few phases as necessary.
	//

	//
	// Articles
	//

	var articlesChanged bool
	var articlesMu sync.Mutex

	// How deep dates are in the Soundings theme, which depends on when articles
	// were published. Only read if there's something to render.
	var depths func() (*soundingsDepths, error)

	// Read before articles' jobs start, which need to know when fragments were
	// published too.
	fragmentSources, err := readSources(c, "content/fragments", "content/fragments-drafts", nil)
	if err != nil {
		return []error{err}
	}

	{
		sources, err := readSources(c, "content/articles", "content/drafts", nil)
		if err != nil {
			return []error{err}
		}

		depths = sync.OnceValues(func() (*soundingsDepths, error) {
			return readSoundingsDepths(sources, fragmentSources)
		})

		for _, source := range sources {
			c.AddJob("article: "+filepath.Base(source), func() (bool, error) {
				return renderArticle(ctx, c, source, depths, &articles, &articlesChanged, &articlesMu)
			})
		}
	}

	//
	// Atoms (read `_meta.toml`)
	//

	var atomsChanged bool

	c.AddJob("atoms", func() (bool, error) {
		return loadAtoms(c, &atomsChanged)
	})

	//
	// Fragments
	//

	var fragmentsChanged bool
	var fragmentsMu sync.Mutex

	{
		for _, source := range fragmentSources {
			c.AddJob("fragment: "+filepath.Base(source), func() (bool, error) {
				return renderFragment(ctx, c, source, depths, &fragments, &fragmentsChanged, &fragmentsMu)
			})
		}
	}

	//
	// Nanoglyphs
	//

	var nanoglyphsChanged bool
	var nanoglyphsMu sync.Mutex

	{
		sources, err := readSources(c, "content/nanoglyphs", "content/nanoglyphs-drafts", nil)
		if err != nil {
			return []error{err}
		}

		for _, source := range sources {
			c.AddJob("nanoglyph: "+filepath.Base(source), func() (bool, error) {
				return renderNewsletterIssue(ctx, c, newsletterNanoglyphs, source, depths,
					&nanoglyphs, &nanoglyphsChanged, &nanoglyphsMu)
			})
		}
	}

	//
	// Pages (render each view, and now entries, which render like pages and
	// are indexed like them)
	//

	var pagesChanged bool
	var pagesMu sync.RWMutex

	{
		// Wraps a page job to note when it rendered something.
		pageJob := func(render func() (bool, error)) func() (bool, error) {
			return func() (bool, error) {
				executed, err := render()
				if executed {
					pagesMu.Lock()
					pagesChanged = true
					pagesMu.Unlock()
				}
				return executed, err
			}
		}

		sources, err := readSources(c, "pages", "pages-drafts", &fileutil.ReadDirOptions{RecurseDirs: true})
		if err != nil {
			return []error{err}
		}

		for _, source := range sources {
			c.AddJob("page: "+filepath.Base(source), pageJob(func() (bool, error) {
				return renderPage(ctx, c, source, pages, &pagesMu)
			}))
		}

		c.AddJob("now", pageJob(func() (bool, error) {
			return renderNow(ctx, c, depths, pages, &pagesMu)
		}))
	}

	//
	// Passages
	//

	var passagesChanged bool
	var passagesMu sync.Mutex

	{
		sources, err := readSources(c, "content/passages", "content/passages-drafts", nil)
		if err != nil {
			return []error{err}
		}

		for _, source := range sources {
			c.AddJob("passage: "+filepath.Base(source), func() (bool, error) {
				return renderNewsletterIssue(ctx, c, newsletterPassages, source, depths,
					&passages, &passagesChanged, &passagesMu)
			})
		}
	}

	//
	// Photos (read `_meta.toml` and `_other_meta.toml`)
	//

	var photosChanged bool

	c.AddJob("photos", func() (bool, error) {
		return loadPhotos(c, &photosChanged)
	})

	c.AddJob("photos (other)", func() (bool, error) {
		return loadPhotosOther(c)
	})

	//
	// Reading
	//

	c.AddJob("reading", func() (bool, error) {
		return renderReading(ctx, c, depths)
	})

	//
	// Robots.txt
	//

	c.AddJob("robots.txt", func() (bool, error) {
		return renderRobotsTxt(c)
	})

	//
	// Runs
	//

	c.AddJob("runs", func() (bool, error) {
		return renderRuns(ctx, c)
	})

	//
	// Sequences (read `_meta.toml`)
	//

	var sequencesChanged bool

	c.AddJob("sequences", func() (bool, error) {
		return loadSequences(c, &sequencesChanged)
	})

	//
	// Twitter (read `data/twitter.toml`)
	//

	var tweetsChanged bool

	c.AddJob("twitter", func() (bool, error) {
		return loadTweets(c, &tweetsChanged)
	})

	//
	// PHASE 2: Indexes, feeds, and assets
	//
	// Everything that depends on the sources read in phase 1.
	//

	if errors := c.Wait(); errors != nil {
		c.Log.Errorf("Cancelling next phase due to build errors")
		return errors
	}

	// Sort anything that's built up from individual sources, newest first.
	// Atoms and sequences are sorted as they're read so that they can be
	// compared against the last build's.
	slices.SortFunc(articles, func(a, b *Article) int { return b.PublishedAt.Compare(a.PublishedAt) })
	slices.SortFunc(fragments, func(a, b *Fragment) int { return b.PublishedAt.Compare(a.PublishedAt) })
	slices.SortFunc(nanoglyphs, func(a, b *newsletter.Issue) int { return b.PublishedAt.Compare(a.PublishedAt) })
	slices.SortFunc(passages, func(a, b *newsletter.Issue) int { return b.PublishedAt.Compare(a.PublishedAt) })
	slices.SortFunc(photos, func(a, b *Photo) int { return b.OccurredAt.Compare(a.OccurredAt) })

	//
	// Articles
	//

	c.AddJob("articles index", func() (bool, error) {
		return renderArticlesIndex(ctx, c, depths, articles, articlesChanged)
	})

	c.AddJob("articles feed", func() (bool, error) {
		return renderArticlesFeed(c, articles, nil, articlesChanged)
	})

	c.AddJob("articles feed (postgres)", func() (bool, error) {
		return renderArticlesFeed(c, articles, new(tagPostgres), articlesChanged)
	})

	//
	// Atoms (index, feed, and each atom with its photos and videos)
	//

	c.AddJob("atoms archive", func() (bool, error) {
		return renderAtomArchive(ctx, c, depths, atoms, atomsChanged)
	})

	c.AddJob("atoms index", func() (bool, error) {
		return renderAtomIndex(ctx, c, depths, atoms, atomsChanged)
	})

	c.AddJob("atoms feed", func() (bool, error) {
		return renderAtomFeed(ctx, c, atoms, atomsChanged)
	})

	// Every atom's page is rendered again if its template changes, and not just
	// those for atoms that have changed.
	atomViewChanged := viewChanged(c, common.ViewsDir+"/atoms/show.tmpl.html")

	for i, atom := range atoms {
		if !atom.changed && !atomViewChanged {
			continue
		}

		c.AddJob("atom: "+atom.Slug, func() (bool, error) {
			return renderAtom(ctx, c, depths, atom, i, len(atoms), atomsChanged)
		})

		for _, photo := range atom.Photos {
			c.AddJob(fmt.Sprintf("atom %q photo: %s", atom.Slug, photo.Slug), func() (bool, error) {
				return fetchAndResizePhoto(c, c.SourceDir+"/content/photographs/atoms/"+atom.Slug, photo)
			})
		}

		for _, video := range atom.Videos {
			for _, videoURL := range video.URL {
				c.AddJob(fmt.Sprintf("atom %q video: %s", atom.Slug, filepath.Base(videoURL)), func() (bool, error) {
					return fetchVideo(ctx, c, c.SourceDir+"/content/videos/atoms/"+atom.Slug, videoURL)
				})
			}
		}
	}

	//
	// Fragments (index, feed, and each one's photo)
	//

	c.AddJob("fragments index", func() (bool, error) {
		return renderFragmentsIndex(ctx, c, depths, fragments, fragmentsChanged)
	})

	c.AddJob("fragments feed", func() (bool, error) {
		return renderFragmentsFeed(c, fragments, fragmentsChanged)
	})

	for _, fragment := range fragments {
		if fragment.ImageURL == "" {
			continue
		}

		c.AddJob(fmt.Sprintf("fragment %q vista", fragment.Slug), func() (bool, error) {
			return fetchAndResizePhotoOther(c,
				c.SourceDir+"/content/photographs/fragments/"+fragment.Slug+"/vista", &Photo{
					CropWidth:        1024,
					OriginalImageURL: fragment.ImageURL,
				})
		})
	}

	//
	// Home
	//

	c.AddJob("home", func() (bool, error) {
		return renderHome(ctx, c, articles, atoms, fragments, nanoglyphs, sequences,
			articlesChanged, atomsChanged, fragmentsChanged, nanoglyphsChanged, photosChanged, sequencesChanged)
	})

	//
	// The Deep
	//

	c.AddJob("deep", func() (bool, error) {
		return renderDeep(ctx, c, depths, articles, atoms, fragments, nanoglyphs, passages,
			articlesChanged || atomsChanged || fragmentsChanged || nanoglyphsChanged || passagesChanged)
	})

	//
	// Stats
	//

	c.AddJob("stats", func() (bool, error) {
		return renderStats(ctx, c, articles, fragments, nanoglyphs, passages,
			articlesChanged || fragmentsChanged || nanoglyphsChanged || passagesChanged)
	})

	//
	// Nanoglyphs
	//

	c.AddJob("nanoglyphs index", func() (bool, error) {
		return renderNewsletterIndex(ctx, c, newsletterNanoglyphs, depths, nanoglyphs, nanoglyphsChanged)
	})

	c.AddJob("nanoglyphs feed", func() (bool, error) {
		return renderNewsletterFeed(c, newsletterNanoglyphs, nanoglyphs, nanoglyphsChanged)
	})

	//
	// Passages
	//

	c.AddJob("passages index", func() (bool, error) {
		return renderNewsletterIndex(ctx, c, newsletterPassages, depths, passages, passagesChanged)
	})

	c.AddJob("passages feed", func() (bool, error) {
		return renderNewsletterFeed(c, newsletterPassages, passages, passagesChanged)
	})

	//
	// Photos (index, and every photo that content uses)
	//

	c.AddJob("photos index", func() (bool, error) {
		return renderPhotoIndex(ctx, c, depths, photos, photosChanged)
	})

	for _, photo := range photos {
		c.AddJob("photo: "+photo.Slug, func() (bool, error) {
			return fetchAndResizePhoto(c, c.SourceDir+"/content/photographs", photo)
		})
	}

	for _, photo := range photosOther {
		c.AddJob("photo (other): "+photo.Slug, func() (bool, error) {
			return fetchAndResizePhotoOther(c, c.SourceDir+"/content/photographs", photo)
		})
	}

	// Photos that newsletter issues embed by the URL of their original.
	for _, issue := range slices.Concat(nanoglyphs, passages) {
		for _, p := range issue.Photos {
			photo := &Photo{
				CropWidth:        p.Width,
				OriginalImageURL: p.OriginalImageURL,
				Slug:             p.Slug,
			}

			c.AddJob("newsletter photo: "+photo.Slug, func() (bool, error) {
				return fetchAndResizePhotoOther(c, c.SourceDir+"/content/photographs", photo)
			})
		}
	}

	// From `DownloadedImage` template tags, which are recorded with what asked
	// for them.
	{
		var images []*downloadedImage
		for _, article := range articles {
			images = append(images, article.downloadedImages...)
		}
		for _, fragment := range fragments {
			images = append(images, fragment.downloadedImages...)
		}
		for _, page := range pages {
			images = append(images, page.downloadedImages...)
		}

		// The same image can be in more than one place (like the latest now
		// entry, which is on its own page and the index), but should only be
		// made once.
		seen := make(map[string]struct{})
		for _, image := range images {
			if _, ok := seen[image.Slug]; ok {
				continue
			}
			seen[image.Slug] = struct{}{}

			c.AddJob("downloaded image: "+image.Slug, func() (bool, error) {
				return fetchAndResizeDownloadedImage(c, c.SourceDir+"/content/photographs", image)
			})
		}
	}

	//
	// Search documents
	//

	c.AddJob("search documents", func() (bool, error) {
		return renderSearchDocuments(c,
			articlesChanged || atomsChanged || fragmentsChanged || nanoglyphsChanged ||
				pagesChanged || passagesChanged || sequencesChanged)
	})

	//
	// Sequences (index, feed, and each entry with its photos)
	//

	c.AddJob("sequences index", func() (bool, error) {
		return renderSequencesIndex(ctx, c, depths, sequences, sequencesChanged)
	})

	c.AddJob("sequences feed", func() (bool, error) {
		return renderSequencesFeed(ctx, c, sequences, sequencesChanged)
	})

	for _, entry := range sequences {
		if !entry.changed {
			continue
		}

		c.AddJob("sequence: "+entry.Slug, func() (bool, error) {
			return renderSequenceEntry(ctx, c, depths, entry, sequencesChanged)
		})

		for _, photo := range entry.Photos {
			c.AddJob(fmt.Sprintf("sequence %s photo: %s", entry.Slug, photo.Slug), func() (bool, error) {
				return fetchAndResizePhoto(c, c.SourceDir+"/content/photographs/sequences", photo)
			})
		}
	}

	//
	// Twitter (indexes and photos)
	//

	for _, page := range []twitterPage{twitterPageTimeline, twitterPageWithReplies, twitterPageTop} {
		c.AddJob("twitter: "+string(page), func() (bool, error) {
			return renderTwitter(ctx, c, depths, tweets, tweetsChanged, page)
		})
	}

	for _, tweet := range tweets {
		if tweet.Entities == nil {
			continue
		}

		for _, media := range tweet.Entities.Medias {
			if media.Type != "photo" {
				continue
			}

			c.AddJob(fmt.Sprintf("twitter photo: %v", media.ID), func() (bool, error) {
				return fetchAndResizePhotoTwitter(c, c.SourceDir+"/content/photographs/twitter", tweet, media)
			})
		}
	}

	//
	// PHASE 3: Things that use photos made in phase 2: social cards, and pages,
	// which use the photos' AVIF versions
	//

	if errors := c.Wait(); errors != nil {
		c.Log.Errorf("Cancelling next phase due to build errors")
		return errors
	}

	for _, card := range takeDeferredCards() {
		c.AddJob("social card: "+card.pagePath, card.draw)
	}

	for _, target := range takeRenderedPages() {
		c.AddJob("pictures: "+target, func() (bool, error) {
			return addPictures(c, target)
		})
	}

	return nil
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Types
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Article represents an article to be rendered.
type Article struct {
	// Attributions are any attributions for content that may be included in
	// the article (like an image in the header for example).
	Attributions template.HTML `toml:"attributions,omitempty"`

	// Content is the HTML content of the article. It isn't included as TOML
	// frontmatter, and is rather split out of an article's Markdown file,
	// rendered, and then added separately.
	Content template.HTML `toml:"-"`

	// Draft indicates that the article is not yet published.
	Draft bool `toml:"-"`

	// Footnotes are HTML footnotes extracted from content.
	Footnotes template.HTML `toml:"-"`

	// HNLink is an optional link to comments on Hacker News.
	HNLink string `toml:"hn_link,omitempty"`

	// Hook is a leading sentence or two to succinctly introduce the article.
	Hook template.HTML `toml:"hook"`

	// HookImageURL is the URL for a hook image for the article (to be shown on
	// the article index) if one was found.
	HookImageURL string `toml:"-"`

	// Image is an optional image that may be included with an article.
	Image string `toml:"image,omitempty"`

	// Location is the geographical location where this article was written.
	Location string `toml:"location,omitempty" validate:"required"`

	// PublishedAt is when the article was published.
	PublishedAt time.Time `toml:"published_at" validate:"required"`

	// Slug is a unique identifier for the article that also helps determine
	// where it's addressable by URL.
	Slug string `toml:"-"`

	// Tags are the set of tags that the article is tagged with.
	Tags []Tag `toml:"tags,omitempty"`

	// Title is the article's title.
	Title string `toml:"title" validate:"required"`

	// TOC is the HTML rendered table of contents of the article. It isn't
	// included as TOML frontmatter, but rather calculated from the article's
	// content, rendered, and then added separately.
	TOC template.HTML `toml:"-"`

	// downloadedImages are images that the article's content asks for with
	// `DownloadedImage`, which the build downloads and resizes.
	downloadedImages []*downloadedImage
}

// publishingInfo produces a brief spiel about publication which is intended to
// go into the left sidebar when an article is shown.
func (a *Article) publishingInfo() map[string]string {
	return map[string]string{
		"Article":   a.Title,
		"Location":  a.Location,
		"Published": a.PublishedAt.In(templatefuncs.LocalLocation).Format("January 2, 2006"),
	}
}

// taggedWith returns true if the given tag is in this article's set of tags
// and false otherwise.
func (a *Article) taggedWith(tag Tag) bool {
	return slices.Contains(a.Tags, tag)
}

func (a *Article) validate(source string) error {
	if err := validateStruct(a); err != nil {
		return fmt.Errorf("error validating article %q: %w", source, err)
	}
	return nil
}

// Atom is a single atom entry.
type Atom struct {
	// Description is the description of the entry.
	Description string `toml:"description" validate:"required"`

	// DescriptionHTML is the description rendered to HTML.
	DescriptionHTML template.HTML `toml:"-" validate:"-"`

	// LengthExempted indicates that the atom is allowed to be longer than the
	// standard limit of maxAtomBytes.
	LengthExempted bool `toml:"length_exempted" validate:"-"`

	// Photos are any photos associated with the atom.
	Photos []*Photo `toml:"photos" validate:"omitempty,dive"`

	// PublishedAt is UTC time when the atom was published. It also serves to
	// provide a stable permalink.
	PublishedAt time.Time `toml:"published_at" validate:"required"`

	// Slug is a stable URL slug for the atom which is derived from its
	// timestamp.
	Slug string `toml:"-" validate:"-"`

	// Title is a title for the atom, but is optional. Atoms don't need and
	// mostly don't have titles.
	Title *string `toml:"title" validate:"-"`

	// Videos are any videos associated with the atom.
	Videos []*AtomVideo `toml:"videos" validate:"omitempty,dive"`

	// Tracks whether the atom has changed since the last build run so that
	// atoms can be rendered incrementally.
	changed bool
}

func (a *Atom) Equal(other *Atom) bool {
	return a.Description == other.Description &&
		slices.EqualFunc(a.Photos, other.Photos, (*Photo).Equal) &&
		a.PublishedAt.Equal(other.PublishedAt) &&
		a.Title == other.Title &&
		slices.EqualFunc(a.Videos, other.Videos, (*AtomVideo).Equal)
}

// title is the atom's title, or one made from its slug if it doesn't have one
// (most don't). A made up title avoids characters like "<" or ">" because
// Twitter doesn't play nicely showing them.
func (a *Atom) title() string {
	if a.Title != nil {
		return *a.Title
	}
	return "Atom #" + a.Slug
}

// AtomVideo is a video associated with an atom.
type AtomVideo struct {
	// URL is the video in each of its formats.
	URL []string `toml:"url" validate:"required"`
}

func (v *AtomVideo) Equal(other *AtomVideo) bool {
	return slices.Equal(v.URL, other.URL)
}

// AtomWrapper is the top level of the atoms data file
// `content/atoms/_meta.toml`.
type AtomWrapper struct {
	Atoms []*Atom `toml:"atoms" validate:"required,dive"`
}

func (w *AtomWrapper) validate() error {
	if err := validateStruct(w); err != nil {
		return fmt.Errorf("error validating atoms: %w", err)
	}
	return nil
}

// Fragment represents a fragment (that is, a short "stream of consciousness"
// style article) to be rendered.
type Fragment struct {
	// Attributions are any attributions for content that may be included in
	// the article (like an image in the header for example).
	Attributions template.HTML `toml:"attributions,omitempty"`

	// Content is the HTML content of the fragment. It isn't included as TOML
	// frontmatter, and is rather split out of a fragment's Markdown file,
	// rendered, and then added separately.
	Content template.HTML `toml:"-"`

	// Draft indicates that the fragment is not yet published.
	Draft bool `toml:"-"`

	// Footnotes are HTML footnotes extracted from content.
	Footnotes template.HTML `toml:"-"`

	// HNLink is an optional link to comments on Hacker News.
	HNLink string `toml:"hn_link,omitempty"`

	// Hook is a leading sentence or two to succinctly introduce the fragment.
	Hook template.HTML `toml:"hook"`

	// Image is an optional image that may be included with a fragment.
	Image string `toml:"image,omitempty"`

	// ImageURL is an optional image that may be included with a fragment, but
	// this one fetched from a remote source like Dropbox for convenience.
	ImageURL string `toml:"image_url,omitempty"`

	// Location is the geographical location where this article was written.
	Location string `toml:"location,omitempty"`

	// PublishedAt is when the fragment was published.
	PublishedAt time.Time `toml:"published_at" validate:"required"`

	// Slug is a unique identifier for the fragment that also helps determine
	// where it's addressable by URL.
	Slug string `toml:"-"`

	// Title is the fragment's title.
	Title string `toml:"title" validate:"required"`

	// downloadedImages are images that the fragment's content asks for with
	// `DownloadedImage`, which the build downloads and resizes.
	downloadedImages []*downloadedImage
}

// publishingInfo produces a brief spiel about publication which is intended to
// go into the left sidebar when a fragment is shown.
func (f *Fragment) publishingInfo() map[string]string {
	info := map[string]string{
		"Fragment":  html.EscapeString(f.Title),
		"Published": f.PublishedAt.In(templatefuncs.LocalLocation).Format("January 2, 2006"),
	}

	if f.Location != "" {
		info["Location"] = f.Location
	}

	return info
}

func (f *Fragment) validate(source string) error {
	if err := validateStruct(f); err != nil {
		return fmt.Errorf("error validating fragment %q: %w", source, err)
	}
	return nil
}

// Page is the metadata for a static HTML page generated from a Go template.
type Page struct {
	// Draft is true if the page came from the drafts directory.
	Draft bool

	// Target is the path that the page was rendered to.
	Target string

	// Paths for external dependencies that the page included as it was being
	// rendered, and which should be watched so that we can re-render it when
	// one changes.
	//
	// Set the first time a page is rendered and updated every subsequent
	// render.
	dependencies []string

	// downloadedImages are images that the page asks for with
	// `DownloadedImage`, which the build downloads and resizes.
	downloadedImages []*downloadedImage
}

// Photo is a photograph.
type Photo struct {
	// CropGravity is the gravity to use with ImageMagick when doing a square
	// crop. Should be one of: northwest, north, northeast, west, center, east,
	// southwest, south, southeast. Defaults to center.
	CropGravity string `toml:"crop_gravity"`

	// CropWidth is the width to crop the photo to.
	//
	// This should be the non-retina target width. A second file will be
	// created with the `@2x` suffix with twice this number.
	//
	// This is a required property for photos that are not part of the main
	// photographs sequence. It's ignored for photos that *are* part of the
	// main photographs sequence.
	CropWidth int `toml:"crop_width"`

	// Description is the description of the photograph.
	Description string `toml:"description"`

	// KeepInHomeRotation is a special override for photos I really like that
	// keeps them in the home page's random rotation. The rotation then
	// consists of either a recent photo or one of these explicitly selected
	// old ones.
	KeepInHomeRotation bool `toml:"keep_in_home_rotation"`

	// LinkURL is a URL to have the image link to. This is only respected for
	// some uses of photographs like in atoms.
	LinkURL string `toml:"link_url" validate:"-"`

	// NoCrop disables cropping on this photo (normally photos are cropped to
	// 3:2 or 2:3).
	NoCrop bool `toml:"no_crop"`

	// OccurredAt is UTC time when the photo was published.
	OccurredAt time.Time `toml:"occurred_at"`

	// OriginalImageURL is the location where the original-sized version of the
	// photo can be downloaded from.
	OriginalImageURL string `toml:"original_image_url" validate:"required"`

	// OverrideExt is an extension like `.webp` that should be used for the
	// resized versions of the photo. Mostly useful for when a screenshot or
	// something is saved as a `.png` and it should really have been a `.jpg` or
	// something because the source being displayed was already lossy.
	OverrideExt string `toml:"override_ext" validate:"-"`

	// Portrait is a hint to indicate that the photo is in portrait instead of
	// landscape. This helps the build pick a better stand-in image for lazy
	// loading so that there's less jumping around as photos that get loaded in
	// change size.
	Portrait bool `toml:"portrait"`

	// Slug is a unique identifier for the photo. Originally these were
	// generated from Flickr, but I've since just started reusing them for
	// filenames.
	Slug string `toml:"slug" validate:"required"`

	// Title is the title of the photograph.
	Title string `toml:"title"`
}

func (p *Photo) Equal(other *Photo) bool {
	return p.CropGravity == other.CropGravity &&
		p.CropWidth == other.CropWidth &&
		p.Description == other.Description &&
		p.KeepInHomeRotation == other.KeepInHomeRotation &&
		p.LinkURL == other.LinkURL &&
		p.NoCrop == other.NoCrop &&
		p.OccurredAt.Equal(other.OccurredAt) &&
		p.OriginalImageURL == other.OriginalImageURL &&
		p.OverrideExt == other.OverrideExt &&
		p.Portrait == other.Portrait &&
		p.Slug == other.Slug &&
		p.Title == other.Title
}

// TargetExt is the extension of the photo's resized files.
func (p *Photo) TargetExt() string {
	if p.OverrideExt != "" {
		return p.OverrideExt
	}
	return imageresize.TargetExt(p.OriginalImageURL)
}

// PhotoWrapper is the top level of the photograph data files like
// `content/photographs/_meta.toml`.
type PhotoWrapper struct {
	// Photos is a collection of photos within the top-level wrapper.
	Photos []*Photo `toml:"photographs" validate:"required,dive"`
}

func (w *PhotoWrapper) validate() error {
	if err := validateStruct(w); err != nil {
		return fmt.Errorf("error validating photos: %w", err)
	}
	return nil
}

// SequenceEntry is a single entry in a sequence.
type SequenceEntry struct {
	// Description is the description of the entry.
	Description string `toml:"description" validate:"required"`

	// DescriptionHTML is the description rendered to HTML.
	DescriptionHTML template.HTML `toml:"-" validate:"-"`

	// Photos is a collection of photos within this particular entry. Many
	// sequence entries will only have a single photo, but there are alternate
	// layouts for when one contains a number of different ones.
	Photos []*Photo `toml:"photographs" validate:"required,dive"`

	// PublishedAt is UTC time when the entry was published.
	PublishedAt time.Time `toml:"published_at" validate:"required"`

	// Slug is a unique identifier for the entry.
	Slug string `toml:"slug" validate:"required"`

	// Title is the title of the entry.
	Title string `toml:"title" validate:"required"`

	// Tracks whether the entry has changed since the last build run so that
	// entries can be rendered incrementally.
	changed bool
}

func (e *SequenceEntry) Equal(other *SequenceEntry) bool {
	return e.Description == other.Description &&
		slices.EqualFunc(e.Photos, other.Photos, (*Photo).Equal) &&
		e.PublishedAt.Equal(other.PublishedAt) &&
		e.Slug == other.Slug &&
		e.Title == other.Title
}

// SequenceWrapper is the top level of the sequences data file
// `content/sequences/_meta.toml`.
type SequenceWrapper struct {
	Entries []*SequenceEntry `toml:"entries" validate:"required,dive"`
}

func (w *SequenceWrapper) validate() error {
	if err := validateStruct(w); err != nil {
		return fmt.Errorf("error validating sequences: %w", err)
	}

	entrySlugs := make(map[string]struct{})

	for i, entry := range w.Entries {
		if entry.Slug == "" {
			return fmt.Errorf("no slug set for sequence entry: index %v", i)
		}

		if _, ok := entrySlugs[entry.Slug]; ok {
			return fmt.Errorf("duplicate sequence entry slug: %v", entry.Slug)
		}
		entrySlugs[entry.Slug] = struct{}{}

		photoSlugs := make(map[string]struct{})
		for _, photo := range entry.Photos {
			if !strings.HasPrefix(photo.Slug, entry.Slug) {
				return fmt.Errorf("photo slug '%v' should share prefix with entry slug '%v'",
					photo.Slug, entry.Slug)
			}

			if _, ok := photoSlugs[photo.Slug]; ok {
				return fmt.Errorf("duplicate photo slug: %v", photo.Slug)
			}
			photoSlugs[photo.Slug] = struct{}{}
		}
	}

	return nil
}

// Tag is a symbol assigned to an article to categorize it.
//
// This feature is not meant to be overused. It's really just for tagging a
// few particular things so that we can generate content-specific feeds for
// certain aggregates (so far just Planet Postgres).
type Tag string

// newsletterKind is one of the newsletters, which build the same way.
type newsletterKind struct {
	// dir is the newsletter's name in paths, like `nanoglyphs` in
	// `content/nanoglyphs`, `views/nanoglyphs`, and `/nanoglyphs`.
	dir string

	// title is the newsletter's name, like "Nanoglyph".
	title string
}

// recentWriting is an entry in the home page's list of recent writing, which
// can be an article, fragment, or Nanoglyph issue.
// featherAtom is an atom on /feather, the plain version of the home page,
// which shows a short plain text excerpt instead of its HTML.
type featherAtom struct {
	Excerpt     string
	PublishedAt time.Time
	Slug        string
	Title       string
}

// htmlBlockTagRE and htmlTagRE match block tags and all HTML tags, to strip
// tags from HTML this build rendered itself. They're not good enough for
// arbitrary HTML. Block tags are replaced with a space so that text in
// separate paragraphs doesn't run together.
var (
	htmlBlockTagRE = regexp.MustCompile(`(?i)</?(blockquote|br|div|h[1-6]|li|ol|p|pre|td|th|tr|ul)\b[^>]*>`)
	htmlTagRE      = regexp.MustCompile(`<[^>]*>`)
)

// featherExcerpt returns the start of an atom's rendered description as
// plain text, cut at a word to at most maxLen characters.
func featherExcerpt(descriptionHTML template.HTML, maxLen int) string {
	text := htmlBlockTagRE.ReplaceAllString(string(descriptionHTML), " ")
	text = html.UnescapeString(htmlTagRE.ReplaceAllString(text, ""))
	text = strings.Join(strings.Fields(text), " ")

	runes := []rune(text)
	if len(runes) <= maxLen {
		return text
	}

	cut := string(runes[:maxLen])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:-") + "…"
}

type recentWriting struct {
	Hook        template.HTML
	Kind        string // "article", "fragment", or "nanoglyph"
	KindURL     string // index page for the kind, e.g. "/articles"
	PublishedAt time.Time
	Title       string
	URL         string
}

// twitterCard represents a Twitter "card" (i.e. one of those rich media boxes
// that sometimes appear under tweets official clients) for use in templates.
type twitterCard struct {
	// Description is the description to show in the card.
	Description string

	// ImageURL is the URL to the image to show in the card. An absolute URL
	// will be prepended, so this should be a relative URL. A blank value will
	// use the site's favicon.
	ImageURL string

	// Title is the title to show in the card.
	Title string
}

// twitterPage is one of the pages listing tweets, named for its path under
// `/twitter`.
type twitterPage string

const (
	twitterPageTimeline    twitterPage = "index.html"
	twitterPageTop         twitterPage = "top"
	twitterPageWithReplies twitterPage = "with-replies"
)

// yearGroup is a year's worth of something, like articles, for an index page
// that's broken up by year.
type yearGroup[T any] struct {
	Year  int
	Items []T
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Loaders
//
//
//
//////////////////////////////////////////////////////////////////////////////

// loadAtoms reads atoms from their `_meta.toml`, rendering any that changed
// since the last build.
func loadAtoms(c *builder.Context, atomsChanged *bool) (bool, error) {
	source := c.SourceDir + "/content/atoms/_meta.toml"
	if !c.Changed(source) {
		return false, nil
	}

	*atomsChanged = true

	var wrapper AtomWrapper
	if err := fileutil.ParseTOMLFile(source, &wrapper); err != nil {
		return true, err
	}

	if err := wrapper.validate(); err != nil {
		return true, err
	}

	slices.SortFunc(wrapper.Atoms, func(a, b *Atom) int { return b.PublishedAt.Compare(a.PublishedAt) })

	// Atoms that haven't changed are reused because they already have
	// rendered properties like DescriptionHTML. Last build's atoms only line
	// up with this one's if there are the same number of them.
	reuse := len(atoms) == len(wrapper.Atoms)

	for i, atom := range wrapper.Atoms {
		if reuse && atoms[i].Equal(atom) {
			atoms[i].changed = false
			wrapper.Atoms[i] = atoms[i]
			continue
		}

		atom.DescriptionHTML = template.HTML(wrapTables(markdown.RenderPlain(atom.Description)))
		atom.Slug = atomSlug(atom.PublishedAt)
		atom.changed = true

		// Syntax highlighting's markup doesn't count toward an atom's length.
		if length := markdown.UnhighlightedLength(atom.Description); length > maxAtomBytes && !atom.LengthExempted {
			return true, fmt.Errorf("atom's length is greater than %d bytes (was %d): %q",
				maxAtomBytes, length, truncateString(atom.Description, 100))
		}
	}

	atoms = wrapper.Atoms
	return true, nil
}

// loadPhotos reads photos from `content/photographs/_meta.toml`.
func loadPhotos(c *builder.Context, photosChanged *bool) (bool, error) {
	source := c.SourceDir + "/content/photographs/_meta.toml"
	if !c.Changed(source) {
		return false, nil
	}

	var wrapper PhotoWrapper
	if err := fileutil.ParseTOMLFile(source, &wrapper); err != nil {
		return true, err
	}

	photos = wrapper.Photos
	*photosChanged = true
	return true, nil
}

// loadPhotosOther reads photos from `content/photographs/_other_meta.toml`,
// which aren't shown on the photos page, but are used elsewhere.
func loadPhotosOther(c *builder.Context) (bool, error) {
	source := c.SourceDir + "/content/photographs/_other_meta.toml"
	if !c.Changed(source) {
		return false, nil
	}

	var wrapper PhotoWrapper
	if err := fileutil.ParseTOMLFile(source, &wrapper); err != nil {
		return true, err
	}

	if err := wrapper.validate(); err != nil {
		return true, err
	}

	photosOther = wrapper.Photos
	return true, nil
}

// loadSequences reads sequence entries from their `_meta.toml`, rendering any
// that changed since the last build.
func loadSequences(c *builder.Context, sequencesChanged *bool) (bool, error) {
	source := c.SourceDir + "/content/sequences/_meta.toml"
	if !c.Changed(source) {
		return false, nil
	}

	*sequencesChanged = true

	var wrapper SequenceWrapper
	if err := fileutil.ParseTOMLFile(source, &wrapper); err != nil {
		return true, err
	}

	if err := wrapper.validate(); err != nil {
		return true, err
	}

	slices.SortFunc(wrapper.Entries, func(a, b *SequenceEntry) int { return b.PublishedAt.Compare(a.PublishedAt) })

	// Like with atoms, entries that haven't changed are reused because they
	// already have rendered properties like DescriptionHTML.
	reuse := len(sequences) == len(wrapper.Entries)

	for i, entry := range wrapper.Entries {
		if reuse && sequences[i].Equal(entry) {
			sequences[i].changed = false
			wrapper.Entries[i] = sequences[i]
			continue
		}

		entry.DescriptionHTML = template.HTML(wrapTables(markdown.RenderPlain(entry.Description)))
		entry.changed = true
	}

	sequences = wrapper.Entries
	return true, nil
}

// loadTweets reads tweets from `data/twitter.toml`.
func loadTweets(c *builder.Context, tweetsChanged *bool) (bool, error) {
	source := common.DataDir + "/twitter.toml"
	if !c.Changed(source) {
		return false, nil
	}

	var err error
	tweets, err = quantified.ReadTwitterData(c, source)
	if err != nil {
		return true, err
	}

	*tweetsChanged = true
	return true, nil
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Renderers
//
//
//
//////////////////////////////////////////////////////////////////////////////

func renderArticle(ctx context.Context, c *builder.Context, source string,
	depths func() (*soundingsDepths, error), articles *[]*Article, articlesChanged *bool, mu *sync.Mutex,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/articles/show.tmpl.html"

	sourceChanged := c.Changed(source)
	viewsChanged := viewChanged(c, sourceTmpl)
	if !sourceChanged && !viewsChanged {
		return false, nil
	}

	var article Article
	data, err := fileutil.ParseTOMLFrontmatter(source, &article)
	if err != nil {
		return true, err
	}

	if err := article.validate(source); err != nil {
		return true, err
	}

	article.Draft = common.IsDraft(source)
	article.Slug = common.ExtractSlug(source)

	article.Content, article.Footnotes, article.downloadedImages, err = renderContent(data)
	if err != nil {
		return true, err
	}

	tocHTML, err := toc.RenderFromHTML(string(article.Content))
	if err != nil {
		return true, err
	}
	article.TOC = template.HTML(tocHTML)

	article.Hook, err = renderHook(article.Hook)
	if err != nil {
		return true, err
	}

	article.HookImageURL = findImage(c.SourceDir, article.Slug, "hook")

	card := &twitterCard{
		Title:       article.Title,
		Description: htmlToPlainText(string(article.Hook)),
		ImageURL:    findImage(c.SourceDir, article.Slug, "twitter@2x"),
	}
	if card.ImageURL == "" && !article.Draft {
		card.ImageURL, err = makeWritingCard(ctx, c, article.Slug, "Article", article.Title, article.Content, article.Image)
		if err != nil {
			return true, err
		}
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Article":        article,
		"PublishingInfo": article.publishingInfo(),
		"Soundings":      soundings.place(article.PublishedAt, time.Now()),
		"TwitterCard":    card,
	})

	err = dependencies.renderGoTemplate(ctx, c, sourceTmpl, path.Join(c.TargetDir, article.Slug), locals)
	if err != nil {
		return true, err
	}

	mu.Lock()
	insertOrReplace(articles, &article, func(a *Article) string { return a.Slug })
	*articlesChanged = true
	mu.Unlock()

	return true, nil
}

func renderArticlesFeed(c *builder.Context, articles []*Article, tag *Tag, articlesChanged bool) (bool, error) {
	if !articlesChanged {
		return false, nil
	}

	name := "articles"
	title := "Articles" + common.TitleSuffix
	if tag != nil {
		name += "-" + string(*tag)
		title += " (" + string(*tag) + ")"
	}

	feed := newFeed(title, "2013:/"+name, name+".atom")

	for _, article := range articles {
		if tag != nil && !article.taggedWith(*tag) {
			continue
		}

		if len(feed.Entries) >= conf.NumAtomEntries {
			break
		}

		feed.Entries = append(feed.Entries, &atomfeed.Entry{
			Title:     article.Title,
			Summary:   string(article.Hook),
			Content:   &atomfeed.EntryContent{Content: string(article.Content), Type: "html"},
			Published: article.PublishedAt,
			Updated:   article.PublishedAt,
			Link:      &atomfeed.Link{Href: conf.AbsoluteURL + "/" + article.Slug},
			ID:        feedEntryID(article.PublishedAt, article.Slug),

			AuthorName: common.AtomAuthorName,
			AuthorURI:  conf.AbsoluteURL,
		})
	}

	return true, writeFeed(c, feed, name+".atom")
}

func renderArticlesIndex(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), articles []*Article,
	articlesChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/articles/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !articlesChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	byYear := groupByYear(articles, func(a *Article) int { return a.PublishedAt.Year() })
	locals := getLocals(map[string]any{
		"ArticlesByYear": byYear,
		"Soundings":      newSoundingsSurvey(soundings, byYear, func(a *Article) time.Time { return a.PublishedAt }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "articles/index.html"), locals)
}

func renderAtom(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), atom *Atom, atomIndex, numAtoms int,
	atomsChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/atoms/show.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !atomsChanged && !viewsChanged {
		return false, nil
	}

	card := &twitterCard{
		Description: truncateString(htmlToPlainText(string(atom.DescriptionHTML)), 200),
		Title:       atom.title(),
	}
	if len(atom.Photos) > 0 {
		photo := atom.Photos[0]
		card.ImageURL = fmt.Sprintf("/photographs/atoms/%s/%s_large@2x%s",
			atom.Slug, photo.Slug, photo.TargetExt())
	} else {
		var err error
		card.ImageURL, err = makeAtomCard(ctx, c, atom)
		if err != nil {
			return true, err
		}
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Atom":        atom,
		"AtomIndex":   atomIndex,
		"AtomNumber":  numAtoms - atomIndex, // counted from the oldest, so that it doesn't change
		"IndexMax":    maxAtomsIndex,
		"Soundings":   soundings.place(atom.PublishedAt, time.Now()),
		"Title":       atom.title(),
		"TwitterCard": card,
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "atoms", atom.Slug), locals)
}

func renderAtomArchive(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), atoms []*Atom,
	atomsChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/atoms/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !atomsChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Atoms":            atoms,
		"ContributionGrid": buildContributionGrid(atoms, time.Now()),
		"NumAtoms":         len(atoms),
		"Soundings":        newSoundingsLog(soundings, atoms, func(x *Atom) (time.Time, string) { return x.PublishedAt, x.Slug }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "atoms/archive"), locals)
}

// renderAtomFeed renders an Atom feed for atoms. The atoms slice is assumed
// to be pre-sorted.
func renderAtomFeed(ctx context.Context, c *builder.Context, atoms []*Atom,
	atomsChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/atoms/_atom_atom.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !atomsChanged && !viewsChanged {
		return false, nil
	}

	feed := newFeed("Atoms"+common.TitleSuffix, "2019:atoms", "atoms.atom")

	for _, atom := range atoms {
		if len(feed.Entries) >= conf.NumAtomEntries {
			break
		}

		var content bytes.Buffer
		err := dependencies.renderGoTemplateWriter(ctx, c, sourceTmpl, &content,
			getLocals(map[string]any{"Atom": atom}))
		if err != nil {
			return true, err
		}

		feed.Entries = append(feed.Entries, &atomfeed.Entry{
			Title:     atom.title(),
			Content:   &atomfeed.EntryContent{Content: content.String(), Type: "html"},
			Published: atom.PublishedAt,
			Updated:   atom.PublishedAt,
			Link:      &atomfeed.Link{Href: conf.AbsoluteURL + "/atoms/" + atom.Slug},
			ID:        feedEntryID(atom.PublishedAt, "atoms:"+atom.Slug),

			AuthorName: common.AtomAuthorName,
			AuthorURI:  conf.AbsoluteURL,
		})
	}

	return true, writeFeed(c, feed, "atoms.atom")
}

func renderAtomIndex(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), atoms []*Atom,
	atomsChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/atoms/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !atomsChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Atoms":            atoms[:min(len(atoms), maxAtomsIndex)],
		"ContributionGrid": buildContributionGrid(atoms, time.Now()),
		"IndexMax":         maxAtomsIndex,
		"NumAtoms":         len(atoms),
		"Soundings":        newSoundingsLog(soundings, atoms[:min(len(atoms), maxAtomsIndex)], func(x *Atom) (time.Time, string) { return x.PublishedAt, x.Slug }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "atoms/index.html"), locals)
}

func renderFragment(ctx context.Context, c *builder.Context, source string,
	depths func() (*soundingsDepths, error), fragments *[]*Fragment, fragmentsChanged *bool, mu *sync.Mutex,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/fragments/show.tmpl.html"

	sourceChanged := c.Changed(source)
	viewsChanged := viewChanged(c, sourceTmpl)
	if !sourceChanged && !viewsChanged {
		return false, nil
	}

	var fragment Fragment
	data, err := fileutil.ParseTOMLFrontmatter(source, &fragment)
	if err != nil {
		return true, err
	}

	if err := fragment.validate(source); err != nil {
		return true, err
	}

	fragment.Draft = common.IsDraft(source)
	fragment.Slug = common.ExtractSlug(source)

	fragment.Content, fragment.Footnotes, fragment.downloadedImages, err = renderContent(data)
	if err != nil {
		return true, err
	}

	fragment.Hook, err = renderHook(fragment.Hook)
	if err != nil {
		return true, err
	}

	card := &twitterCard{
		Title:       fragment.Title,
		Description: htmlToPlainText(string(fragment.Hook)),
		ImageURL:    findImage(c.SourceDir, "fragments/"+fragment.Slug, "twitter@2x"),
	}
	if card.ImageURL == "" && !fragment.Draft {
		image := fragment.Image
		if fragment.ImageURL != "" {
			image = "/photographs/fragments/" + fragment.Slug + "/vista" + imageresize.TargetExt(fragment.ImageURL)
		}
		card.ImageURL, err = makeWritingCard(ctx, c, "fragments/"+fragment.Slug, "Fragment", fragment.Title, fragment.Content, image)
		if err != nil {
			return true, err
		}
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Fragment":       fragment,
		"PublishingInfo": fragment.publishingInfo(),
		"Soundings":      soundings.place(fragment.PublishedAt, time.Now()),
		"TwitterCard":    card,
	})

	err = dependencies.renderGoTemplate(ctx, c, sourceTmpl, path.Join(c.TargetDir, "fragments", fragment.Slug), locals)
	if err != nil {
		return true, err
	}

	mu.Lock()
	insertOrReplace(fragments, &fragment, func(f *Fragment) string { return f.Slug })
	*fragmentsChanged = true
	mu.Unlock()

	return true, nil
}

func renderFragmentsFeed(c *builder.Context, fragments []*Fragment, fragmentsChanged bool) (bool, error) {
	if !fragmentsChanged {
		return false, nil
	}

	feed := newFeed("Fragments"+common.TitleSuffix, "2013:/fragments", "fragments.atom")

	for _, fragment := range fragments {
		if len(feed.Entries) >= conf.NumAtomEntries {
			break
		}

		feed.Entries = append(feed.Entries, &atomfeed.Entry{
			Title:     fragment.Title,
			Summary:   string(fragment.Hook),
			Content:   &atomfeed.EntryContent{Content: string(fragment.Content), Type: "html"},
			Published: fragment.PublishedAt,
			Updated:   fragment.PublishedAt,
			Link:      &atomfeed.Link{Href: conf.AbsoluteURL + "/fragments/" + fragment.Slug},
			ID:        feedEntryID(fragment.PublishedAt, "fragments/"+fragment.Slug),

			AuthorName: common.AtomAuthorName,
			AuthorURI:  conf.AbsoluteURL,
		})
	}

	return true, writeFeed(c, feed, "fragments.atom")
}

func renderFragmentsIndex(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), fragments []*Fragment,
	fragmentsChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/fragments/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !fragmentsChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	byYear := groupByYear(fragments, func(f *Fragment) int { return f.PublishedAt.Year() })
	locals := getLocals(map[string]any{
		"FragmentsByYear": byYear,
		"Soundings":       newSoundingsSurvey(soundings, byYear, func(f *Fragment) time.Time { return f.PublishedAt }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "fragments/index.html"), locals)
}

func renderHome(ctx context.Context, c *builder.Context,
	articles []*Article, atoms []*Atom, fragments []*Fragment, nanoglyphs []*newsletter.Issue, sequences []*SequenceEntry,
	articlesChanged, atomsChanged, fragmentsChanged, nanoglyphsChanged, photosChanged, sequencesChanged bool,
) (bool, error) {
	var (
		sourceTmpl        = common.ViewsDir + "/index.tmpl.html"
		deadSourceTmpl    = common.ViewsDir + "/themes/dead/index.tmpl.html"
		featherSourceTmpl = common.ViewsDir + "/feather.tmpl.html"
		shutterSourceTmpl = common.ViewsDir + "/themes/shutter/index.tmpl.html"

		soundingsSourceTmpl = common.ViewsDir + "/themes/soundings/index.tmpl.html"
	)

	viewsChanged := viewChanged(c, sourceTmpl) || viewChanged(c, deadSourceTmpl) ||
		viewChanged(c, featherSourceTmpl) || viewChanged(c, shutterSourceTmpl) ||
		viewChanged(c, soundingsSourceTmpl)
	if !articlesChanged && !atomsChanged && !fragmentsChanged && !nanoglyphsChanged && !photosChanged &&
		!sequencesChanged && !viewsChanged {
		return false, nil
	}

	// A merged list of recent writing across all content types.
	var writings []recentWriting
	for _, a := range articles {
		if a.Draft {
			continue
		}
		writings = append(writings, recentWriting{
			Hook:        a.Hook,
			Kind:        "article",
			KindURL:     "/articles",
			PublishedAt: a.PublishedAt,
			Title:       a.Title,
			URL:         "/" + a.Slug,
		})
	}
	for _, f := range fragments {
		if f.Draft {
			continue
		}
		writings = append(writings, recentWriting{
			Hook:        f.Hook,
			Kind:        "fragment",
			KindURL:     "/fragments",
			PublishedAt: f.PublishedAt,
			Title:       f.Title,
			URL:         "/fragments/" + f.Slug,
		})
	}
	for _, n := range nanoglyphs {
		if n.Draft {
			continue
		}
		writings = append(writings, recentWriting{
			Hook:        n.Hook,
			Kind:        "nanoglyph",
			KindURL:     "/nanoglyphs",
			PublishedAt: n.PublishedAt,
			Title:       "ⓝ " + n.Number + " — " + n.Title,
			URL:         "/nanoglyphs/" + n.Slug,
		})
	}
	slices.SortFunc(writings, func(a, b recentWriting) int {
		return b.PublishedAt.Compare(a.PublishedAt)
	})

	var sequence *SequenceEntry
	if len(sequences) > 0 {
		sequence = sequences[0]
	}

	if err := checkThemeCharacter(conf.ThemeCharacter); err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"RecentAtoms":    atoms[:min(len(atoms), homeNumAtoms)], // stored newest first
		"RecentWritings": writings[:min(len(writings), homeNumWritings)],
		"Sequence":       sequence,

		// For the Soundings theme, which has all of the archive.
		"Soundings": newSoundings(soundingsNanoglyphs(writings, nanoglyphs), sequences),
	})

	// The same, with a theme's own card for Twitter (scripts/theme_social_cards.py).
	withCard := func(card *twitterCard) map[string]any {
		cardLocals := maps.Clone(locals)
		cardLocals["TwitterCard"] = card
		return cardLocals
	}

	if err := dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "index.html"), locals); err != nil {
		return true, err
	}

	// /shutter is the home page in the Sequences & Shutter theme, whether
	// or not the rest of the site is (see docs/themes.md).
	if err := dependencies.renderGoTemplate(ctx, c, shutterSourceTmpl,
		path.Join(c.TargetDir, "shutter"), withCard(&twitterCard{
			Title:       "Sequences & Shutter",
			Description: "The world’s finest gazette of the typeset word and silver print.",
			ImageURL:    "/assets/images/themes/shutter/card@2x.jpg",
		})); err != nil {
		return true, err
	}

	// /dead is the same in the Dead Letters theme.
	if err := dependencies.renderGoTemplate(ctx, c, deadSourceTmpl,
		path.Join(c.TargetDir, "dead"), withCard(&twitterCard{
			Title:       "Dead Letters",
			Description: "A magazine for the hours after midnight, set in whatever ink was left.",
			ImageURL:    "/assets/images/themes/dead/card@2x.jpg",
		})); err != nil {
		return true, err
	}

	// /soundings is the whole archive as a dive (see docs/themes.md).
	if err := dependencies.renderGoTemplate(ctx, c, soundingsSourceTmpl,
		path.Join(c.TargetDir, "soundings"), withCard(&twitterCard{
			Title:       "Soundings",
			Description: "Depth is time. A dive through everything written here, from a reef in Sogod Bay to the sea floor.",
			ImageURL:    "/assets/images/themes/soundings/card-2@2x.jpg",
		})); err != nil {
		return true, err
	}

	// /feather is a plain version of the home page, with no external assets.
	featherAtoms := make([]featherAtom, 0, featherNumAtoms)
	for _, a := range atoms[:min(len(atoms), featherNumAtoms)] {
		fa := featherAtom{
			Excerpt:     featherExcerpt(a.DescriptionHTML, featherExcerptLength),
			PublishedAt: a.PublishedAt,
			Slug:        a.Slug,
		}
		if a.Title != nil {
			fa.Title = *a.Title
		}
		featherAtoms = append(featherAtoms, fa)
	}

	featherLocals := getLocals(map[string]any{
		"RecentAtoms":    featherAtoms,
		"RecentWritings": writings[:min(len(writings), featherNumWritings)],
	})

	featherTarget := path.Join(c.TargetDir, "feather")
	if err := dependencies.renderGoTemplate(ctx, c, featherSourceTmpl,
		featherTarget, featherLocals); err != nil {
		return true, err
	}

	return true, fillFeatherSize(featherTarget)
}

// featherSizePlaceholder and featherBrotliPlaceholder are replaced in
// /feather with the page's own size in kB, uncompressed and compressed with
// Brotli (estimated), which can only be known once it's been rendered.
const (
	featherBrotliPlaceholder = "FEATHER_BROTLI_KB"
	featherSizePlaceholder   = "FEATHER_SIZE_KB"
)

// fillFeatherSize replaces the size placeholders in the rendered /feather
// page with its sizes. The sizes are part of the page they measure, so
// they're filled in again until they stop changing, which takes a pass or
// two.
func fillFeatherSize(target string) error {
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("error reading /feather: %w", err)
	}

	tmpl, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("error reading /feather: %w", err)
	}

	for _, placeholder := range []string{featherBrotliPlaceholder, featherSizePlaceholder} {
		if !bytes.Contains(tmpl, []byte(placeholder)) {
			return fmt.Errorf("/feather is missing its size placeholder %q", placeholder)
		}
	}

	var (
		data             = tmpl
		brotliKB, sizeKB string
	)
	for range 5 {
		newBrotliKB, newSizeKB := formatKB(brotliSize(data)), formatKB(len(data))
		if newBrotliKB == brotliKB && newSizeKB == sizeKB {
			break
		}
		brotliKB, sizeKB = newBrotliKB, newSizeKB

		data = bytes.ReplaceAll(tmpl, []byte(featherBrotliPlaceholder), []byte(brotliKB))
		data = bytes.ReplaceAll(data, []byte(featherSizePlaceholder), []byte(sizeKB))
	}

	if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil { //nolint:gosec // the page this build just rendered
		return fmt.Errorf("error writing /feather: %w", err)
	}
	return nil
}

// brotliRatio is about how much smaller Brotli makes /feather than gzip does,
// measured with the brotli and gzip command line tools at their best levels.
const brotliRatio = 0.78

// brotliSize estimates the size of data compressed with Brotli, which is
// about what a browser downloads, since pages are compressed when they're
// served. Go has no Brotli in its standard library, so it's estimated from
// gzip's size instead. It doesn't need to be exact.
func brotliSize(data []byte) int {
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression) // only fails on a bad level
	_, _ = w.Write(data)                                    // writes to a bytes.Buffer don't fail
	_ = w.Close()
	return int(float64(buf.Len()) * brotliRatio)
}

// formatKB formats a size in bytes as kB with one decimal, like "7.6".
func formatKB(size int) string {
	return strconv.FormatFloat(float64(size)/1000, 'f', 1, 64)
}

// renderNewsletterFeed renders an Atom feed for a newsletter's issues. The
// issues slice is assumed to be pre-sorted.
func renderNewsletterFeed(c *builder.Context, kind *newsletterKind, issues []*newsletter.Issue,
	issuesChanged bool,
) (bool, error) {
	if !issuesChanged {
		return false, nil
	}

	feed := newFeed(kind.title+common.TitleSuffix, "2013:/"+kind.dir, kind.dir+".atom")

	for _, issue := range issues {
		if len(feed.Entries) >= conf.NumAtomEntries {
			break
		}

		content := issue.Content
		if issue.ImageURL != "" {
			content = template.HTML(fmt.Sprintf(`<p><img src="%s" alt="%s" /></p>`, issue.ImageURL, issue.ImageAlt)) +
				content
		}

		feed.Entries = append(feed.Entries, &atomfeed.Entry{
			Title:     fmt.Sprintf("%s %s — %s", kind.title, issue.Number, issue.Title),
			Content:   &atomfeed.EntryContent{Content: string(content), Type: "html"},
			Published: issue.PublishedAt,
			Updated:   issue.PublishedAt,
			Link:      &atomfeed.Link{Href: conf.AbsoluteURL + "/" + kind.dir + "/" + issue.Slug},
			ID:        feedEntryID(issue.PublishedAt, issue.Slug),

			AuthorName: common.AtomAuthorName,
			AuthorURI:  conf.AbsoluteURL,
		})
	}

	return true, writeFeed(c, feed, kind.dir+".atom")
}

func renderNewsletterIndex(ctx context.Context, c *builder.Context, kind *newsletterKind,
	depths func() (*soundingsDepths, error), issues []*newsletter.Issue, issuesChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/" + kind.dir + "/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !issuesChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Issues":    issues,
		"Soundings": newSoundingsLog(soundings, issues, func(x *newsletter.Issue) (time.Time, string) { return x.PublishedAt, x.Slug }),
		"URLPrefix": "", // Relative prefix for the web version
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, kind.dir, "index.html"), locals)
}

func renderNewsletterIssue(ctx context.Context, c *builder.Context, kind *newsletterKind, source string,
	depths func() (*soundingsDepths, error), issues *[]*newsletter.Issue, issuesChanged *bool, mu *sync.Mutex,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/" + kind.dir + "/show.tmpl.html"

	sourceChanged := c.Changed(source)
	viewsChanged := viewChanged(c, sourceTmpl)
	if !sourceChanged && !viewsChanged {
		return false, nil
	}

	issue, err := newsletter.Render(filepath.Dir(source), filepath.Base(source), "", false)
	if err != nil {
		return true, err
	}

	issue.HookImageURL = findImage(c.SourceDir, kind.dir+"/"+issue.Slug, "hook")

	card := &twitterCard{
		Title:       fmt.Sprintf("%s %s — %s", kind.title, issue.Number, issue.Title),
		Description: htmlToPlainText(string(issue.Hook)),
		ImageURL:    findImage(c.SourceDir, kind.dir+"/"+issue.Slug, "twitter@2x"),
	}
	if card.ImageURL == "" && !issue.Draft {
		card.ImageURL, err = makeWritingCard(ctx, c, kind.dir+"/"+issue.Slug, kind.title+" "+issue.Number,
			issue.Title, issue.Content, issue.ImageURL)
		if err != nil {
			return true, err
		}
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"InEmail":     false,
		"Issue":       issue,
		"Soundings":   soundings.place(issue.PublishedAt, time.Now()),
		"TwitterCard": card,
		"URLPrefix":   "", // Relative prefix for the web version
	})

	err = dependencies.renderGoTemplate(ctx, c, sourceTmpl, path.Join(c.TargetDir, kind.dir, issue.Slug), locals)
	if err != nil {
		return true, err
	}

	mu.Lock()
	insertOrReplace(issues, issue, func(i *newsletter.Issue) string { return i.Slug })
	*issuesChanged = true
	mu.Unlock()

	return true, nil
}

func renderPage(ctx context.Context, c *builder.Context,
	source string, meta map[string]*Page, mu *sync.RWMutex,
) (bool, error) {
	pagePath := pagePathKey(source)

	// Other dependencies a page might have if it say, included an external
	// Markdown file. These are added the first time a page is rendered (and
	// watched), and updated on every subsequent run.
	var pageDependencies []string

	mu.RLock()
	pageMeta, ok := meta[pagePath]
	if ok {
		pageDependencies = pageMeta.dependencies
	}
	mu.RUnlock()

	viewsChanged := c.ChangedAny(slices.Concat([]string{source}, universalSources, pageDependencies)...)
	if !viewsChanged {
		return false, nil
	}

	// Looks something like "./public/about".
	target := path.Join(c.TargetDir, pagePath)

	// Put a ".html" on if this page is an index. This will allow our local
	// server to serve it at a directory path, and our upload script is smart
	// enough to do the right thing with it as well.
	if path.Base(pagePath) == "index" {
		target += ".html"
	}

	// Reuse existing metadata for this page, or create metadata if this is the
	// first time we're rendering it.
	if pageMeta == nil {
		pageMeta = &Page{}

		mu.Lock()
		meta[pagePath] = pageMeta
		mu.Unlock()
	}

	if err := os.MkdirAll(path.Dir(target), 0o755); err != nil {
		return true, fmt.Errorf("error creating directory: %w", err)
	}

	pageMeta.dependencies = nil
	pageMeta.Draft = strings.Contains(source, "/pages-drafts/")
	pageMeta.Target = target

	var rec renderRecorder
	err := dependencies.renderGoTemplateRecording(ctx, c, source, target, getLocals(nil), &rec)
	if err != nil {
		return true, err
	}

	pageMeta.dependencies = dependencies.getDependencies(source)
	pageMeta.downloadedImages = rec.images

	return true, nil
}

func renderPhotoIndex(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), photos []*Photo,
	photosChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/photos/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !photosChanged && !viewsChanged {
		return false, nil
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Photos":    photos,
		"Soundings": newSoundingsLog(soundings, photos, func(x *Photo) (time.Time, string) { return x.OccurredAt, x.Slug }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "photos", "index.html"), locals)
}

func renderReading(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error)) (bool, error) {
	source := c.SourceDir + "/content/reading/_meta.toml"
	sourceTmpl := common.ViewsDir + "/reading/index.tmpl.html"

	viewsChanged := c.ChangedAny(append([]string{source}, dependencies.getDependencies(sourceTmpl)...)...)
	if !c.FirstRun && !viewsChanged {
		return false, nil
	}

	readings, err := quantified.GetReadingsData(c, source)
	if err != nil {
		return true, err
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	byYear := groupByYear(readings, func(r *quantified.Reading) int { return r.ReadAt.Year() })
	locals := getLocals(map[string]any{
		"ReadingsByYear": byYear,
		"Soundings":      newSoundingsSurvey(soundings, byYear, func(r *quantified.Reading) time.Time { return r.ReadAt }),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "reading/index.html"), locals)
}

func renderRobotsTxt(c *builder.Context) (bool, error) {
	if !c.FirstRun && !c.Forced {
		return false, nil
	}

	var content string
	if conf.Drafts {
		// Allow Twitterbot so that we can preview card images on dev.
		//
		// Disallow everything else.
		content = `User-agent: Twitterbot
Disallow:

User-agent: *
Disallow: /
`
	} else {
		// Disallow access to photos because the content isn't very
		// interesting for robots and they're bandwidth heavy.
		content = `User-agent: Twitterbot
Disallow:

User-agent: *
Disallow: /photographs/
Disallow: /photos
`
	}

	return true, writeFile(c.TargetDir+"/robots.txt", func(w io.Writer) error {
		if _, err := io.WriteString(w, content); err != nil {
			return fmt.Errorf("error writing robots.txt: %w", err)
		}
		return nil
	})
}

func renderRuns(ctx context.Context, c *builder.Context) (bool, error) {
	sourceTmpl := common.ViewsDir + "/runs/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !c.FirstRun && !viewsChanged {
		return false, nil
	}

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "runs", "index.html"), getLocals(nil))
}

func renderSequenceEntry(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), entry *SequenceEntry,
	sequencesChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/sequences/show.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !sequencesChanged && !viewsChanged {
		return false, nil
	}

	title := entry.Title + " — " + entry.Slug

	var card *twitterCard
	if len(entry.Photos) > 0 {
		photo := entry.Photos[0]
		card = &twitterCard{
			ImageURL: fmt.Sprintf("/photographs/sequences/%s_large@2x%s", photo.Slug, photo.TargetExt()),
			Title:    title,
		}
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	locals := getLocals(map[string]any{
		"Entry":       entry,
		"Soundings":   soundings.place(entry.PublishedAt, time.Now()),
		"Title":       title,
		"TwitterCard": card,
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "sequences", entry.Slug), locals)
}

// renderSequencesFeed renders an Atom feed for sequences. The entries slice
// is assumed to be pre-sorted.
func renderSequencesFeed(ctx context.Context, c *builder.Context, entries []*SequenceEntry,
	sequencesChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/sequences/_entry_atom.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !sequencesChanged && !viewsChanged {
		return false, nil
	}

	feed := newFeed("Sequences"+common.TitleSuffix, "2019:sequences", "sequences.atom")

	for _, entry := range entries {
		if len(feed.Entries) >= conf.NumAtomEntries {
			break
		}

		var content bytes.Buffer
		err := dependencies.renderGoTemplateWriter(ctx, c, sourceTmpl, &content,
			getLocals(map[string]any{"Entry": entry}))
		if err != nil {
			return true, err
		}

		feed.Entries = append(feed.Entries, &atomfeed.Entry{
			Title:     entry.Slug + " — " + entry.Title,
			Content:   &atomfeed.EntryContent{Content: content.String(), Type: "html"},
			Published: entry.PublishedAt,
			Updated:   entry.PublishedAt,
			Link:      &atomfeed.Link{Href: conf.AbsoluteURL + "/sequences/" + entry.Slug},
			ID:        feedEntryID(entry.PublishedAt, "sequences:"+entry.Slug),

			AuthorName: common.AtomAuthorName,
			AuthorURI:  conf.AbsoluteURL,
		})
	}

	return true, writeFeed(c, feed, "sequences.atom")
}

// sequencesIndexLarge is how many of the newest sequence entries are at full size
// on `/sequences`.
const sequencesIndexLarge = 10

func renderSequencesIndex(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), entries []*SequenceEntry,
	sequencesChanged bool,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/sequences/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !sequencesChanged && !viewsChanged {
		return false, nil
	}

	// Only the newest are at full size, or the page is so long that no one gets to
	// the end of it. The rest are small, on a contact sheet for each year.
	numLarge := min(sequencesIndexLarge, len(entries))

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	sheets := groupByYear(entries[numLarge:], func(e *SequenceEntry) int { return e.PublishedAt.Year() })

	locals := getLocals(map[string]any{
		"Entries":      entries[:numLarge],
		"SheetsByYear": sheets,
		"Soundings":    newSoundingsSheets(soundings, entries[:numLarge], sheets),
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "sequences/index.html"), locals)
}

func renderTwitter(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), tweets []*quantified.Tweet,
	tweetsChanged bool, page twitterPage,
) (bool, error) {
	sourceTmpl := common.ViewsDir + "/twitter/index.tmpl.html"

	viewsChanged := viewChanged(c, sourceTmpl)
	if !tweetsChanged && !viewsChanged {
		return false, nil
	}

	// Threads are shown together under their first tweet, so the timelines
	// list only first tweets, and counts include the rest of their threads.
	timeline := quantified.TimelineTweets(tweets, false)

	shown := timeline
	if page == twitterPageWithReplies {
		shown = quantified.TimelineTweets(tweets, true)
	}

	var tweetsByYearAndMonth []*quantified.TweetYear
	if page == twitterPageTop {
		tweetsByYearAndMonth = quantified.TopTweetsByYear(timeline, twitterTopPerYear, twitterTopMinLikes)
	} else {
		tweetsByYearAndMonth = quantified.GroupTwitterByYearAndMonth(shown)
	}

	tweetCountsByMonth, err := json.Marshal(quantified.GetTwitterByMonth(quantified.WithThreads(shown)))
	if err != nil {
		return true, fmt.Errorf("error marshaling tweet counts: %w", err)
	}

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	byYear := make([]*yearGroup[*quantified.Tweet], len(tweetsByYearAndMonth))
	for i, year := range tweetsByYearAndMonth {
		byYear[i] = &yearGroup[*quantified.Tweet]{Year: year.Year}
		for _, month := range year.Months {
			byYear[i].Items = append(byYear[i].Items, month.Tweets...)
		}
	}

	locals := getLocals(map[string]any{
		"NumTweets":            len(quantified.WithThreads(timeline)),
		"NumTweetsWithReplies": len(tweets),
		"Soundings":            newSoundingsSurvey(soundings, byYear, func(t *quantified.Tweet) time.Time { return t.CreatedAt }),
		"Top":                  page == twitterPageTop,
		"TopMinLikes":          twitterTopMinLikes,
		"TopPerYear":           twitterTopPerYear,
		"TweetCountsByMonth":   template.HTML(tweetCountsByMonth), // chart: tweets by month
		"TweetsByYearAndMonth": tweetsByYearAndMonth,
		"WithReplies":          page == twitterPageWithReplies,
	})

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "twitter", string(page)), locals)
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Helpers
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Very similar to RFC 4648 base32 except that numbers come first instead of
// last so that sortable values encoded to base32 will sort in the same
// lexicographic (alphabetical) order as the original values. Also, use lower
// case characters instead of upper.
var lexicographicBase32 = "234567abcdefghijklmnopqrstuvwxyz"

var lexicographicBase32Encoding = base32.NewEncoding(lexicographicBase32).
	WithPadding(base32.NoPadding)

var markdownTableRE = regexp.MustCompile(`(?s)<table>.*?</table>`)

// atomSlug produces an atom slug from its timestamp, which is the timestamp's
// unix time encoded via base32.
func atomSlug(publishedAt time.Time) string {
	i := big.NewInt(publishedAt.Unix())
	return lexicographicBase32Encoding.EncodeToString(i.Bytes())
}

// feedEntryID is an Atom feed entry's ID, made from when it was published and
// an ID that's unique within its feed, like `atoms:<slug>`.
func feedEntryID(publishedAt time.Time, id string) string {
	return "tag:" + common.AtomTag + "," + publishedAt.Format("2006-01-02") + ":" + id
}

// findImage looks for an image in `content/images/<dir>` called name (like
// `hook`) with an extension of either `.jpg` or `.png`. It returns the
// image's URL, or an empty string if there isn't one.
func findImage(sourceDir, dir, name string) string {
	for _, ext := range []string{".jpg", ".png"} {
		file := path.Join(dir, name+ext)
		if _, err := os.Stat(path.Join(sourceDir, "content", "images", file)); err == nil {
			return "/assets/images/" + file
		}
	}
	return ""
}

// getLocals gets a map of local values for use while rendering a template and
// includes a few "special" values that are globally relevant to all templates.
func getLocals(locals map[string]any) map[string]any {
	defaults := map[string]any{
		"AbsoluteURL":    conf.AbsoluteURL,
		"LocalDev":       conf.LocalDev,
		"LocalFonts":     conf.LocalFonts,
		"Release":        Release,
		"SearchAPIURL":   conf.SearchAPIURL,
		"ThemeCharacter": conf.ThemeCharacter,
		"TitleSuffix":    common.TitleSuffix,
		"TwitterCard":    nil,
		"TwitterInfo":    common.TwitterInfo,
	}

	maps.Copy(defaults, locals)

	return defaults
}

// groupByYear groups items, which are sorted by date, by the year that
// yearOf gives for each.
func groupByYear[T any](items []T, yearOf func(T) int) []*yearGroup[T] {
	var groups []*yearGroup[T]

	for _, item := range items {
		year := yearOf(item)
		if len(groups) == 0 || groups[len(groups)-1].Year != year {
			groups = append(groups, &yearGroup[T]{Year: year})
		}

		group := groups[len(groups)-1]
		group.Items = append(group.Items, item)
	}

	return groups
}

// htmlToPlainText turns a snippet of rendered HTML like a hook back into
// plain text for places that can't show HTML, like the descriptions in a
// page's social preview tags. Tags are dropped and entities are decoded, so
// "Go&rsquo;s <code>cmp.Or</code>" becomes "Go’s cmp.Or".
func htmlToPlainText(s string) string {
	doc, err := xhtml.Parse(strings.NewReader(s))
	if err != nil {
		// Parsing HTML is lenient enough that this shouldn't happen, but
		// fall back to the unchanged string rather than lose it.
		return s
	}

	var sb strings.Builder
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			sb.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)

	return strings.Join(strings.Fields(sb.String()), " ")
}

// insertOrReplace replaces the item in items with the same slug as item, or
// appends item if there isn't one.
func insertOrReplace[T any](items *[]T, item T, slug func(T) string) {
	i := slices.IndexFunc(*items, func(other T) bool { return slug(other) == slug(item) })
	if i == -1 {
		*items = append(*items, item)
		return
	}
	(*items)[i] = item
}

// newFeed makes an Atom feed that's served at feedPath (like `articles.atom`)
// and identified by id (like `2013:/articles`). writeFeed fills in when it
// was updated.
func newFeed(title, id, feedPath string) *atomfeed.Feed {
	return &atomfeed.Feed{
		Title: title,
		ID:    "tag:" + common.AtomTag + "," + id,

		Links: []*atomfeed.Link{
			{Rel: "self", Type: "application/atom+xml", Href: "https://brandur.org/" + feedPath},
			{Rel: "alternate", Type: "text/html", Href: "https://brandur.org"},
		},
	}
}

// pagePathKey removes the "./pages" directory and extension from a page's
// source, but keeps the rest of the path. Looks something like "about", or
// "nested/about".
func pagePathKey(source string) string {
	pagePath := fileutil.MustAbs(source)
	pagePath = strings.TrimPrefix(pagePath, fileutil.MustAbs("./pages-drafts")+"/")
	pagePath = strings.TrimPrefix(pagePath, fileutil.MustAbs("./pages")+"/")
	pagePath = strings.TrimSuffix(pagePath, path.Ext(pagePath))
	pagePath = strings.TrimSuffix(pagePath, path.Ext(pagePath)) // again, for `.tmpl.html`
	return pagePath
}

// readSources lists the sources in a content directory like
// `content/articles`, along with those in its drafts directory when drafts
// are being built.
func readSources(c *builder.Context, dir, draftsDir string, opts *fileutil.ReadDirOptions) ([]string, error) {
	sources, err := fileutil.ReadDirCached(c.SourceDir+"/"+dir, opts)
	if err != nil {
		return nil, err
	}

	if conf.Drafts {
		drafts, err := fileutil.ReadDirCached(c.SourceDir+"/"+draftsDir, opts)
		if err != nil {
			return nil, err
		}
		sources = append(sources, drafts...)
	}

	return sources, nil
}

// renderContent renders the Markdown body of an article or fragment,
// splitting off its footnotes (which may be empty) to be shown separately.
func renderContent(data []byte) (template.HTML, template.HTML, []*downloadedImage, error) {
	var rec renderRecorder
	content, err := rec.renderMarkdown(string(data))
	if err != nil {
		return "", "", nil, err
	}

	content, footnotes, ok := strings.Cut(content, `<div class="footnotes">`)
	if ok {
		footnotes = strings.TrimSuffix(footnotes, "</div>")
	}

	return template.HTML(wrapTables(content)), template.HTML(footnotes), rec.images, nil
}

// renderHook renders a hook, which is written in Markdown, to HTML without
// paragraph tags so that it can be shown inline.
func renderHook(hook template.HTML) (template.HTML, error) {
	if hook == "" {
		return "", nil
	}

	rendered, err := markdown.Render(string(hook), nil)
	if err != nil {
		return "", err
	}

	return template.HTML(templatefuncs.CollapseParagraphs(rendered)), nil
}

// truncateString shortens a string to at most maxLength characters (not
// bytes, so a multi-byte character is never cut in half), ending it with an
// ellipsis if it was cut.
func truncateString(str string, maxLength int) string {
	runes := []rune(str)
	if len(runes) <= maxLength {
		return str
	}
	return strings.TrimRight(string(runes[0:maxLength-2]), " ") + " …"
}

// viewChanged reports whether a view or any of its dependencies changed since
// the last build. It also starts watching them, so it must be called on every
// build (and not skipped by short circuiting).
func viewChanged(c *builder.Context, view string) bool {
	return c.ChangedAny(dependencies.getDependencies(view)...)
}

// wrapTables wraps each table rendered from Markdown in a container that
// scrolls horizontally, so tables wider than a phone screen can be scrolled
// instead of being cut off. Tables written as HTML with their own class
// attribute are left alone.
func wrapTables(html string) string {
	return markdownTableRE.ReplaceAllString(html, `<div class="table_wrap">$0</div>`)
}

// writeFeed writes an Atom feed to feedPath in the target directory, marking
// it updated when its newest entry was.
func writeFeed(c *builder.Context, feed *atomfeed.Feed, feedPath string) error {
	if len(feed.Entries) > 0 {
		feed.Updated = feed.Entries[0].Published
	}

	return writeFile(path.Join(c.TargetDir, feedPath), func(w io.Writer) error {
		return feed.Encode(w, "  ")
	})
}

// writeFile creates a file and writes its contents with write.
func writeFile(name string, write func(w io.Writer) error) error {
	f, err := os.Create(name)
	if err != nil {
		return fmt.Errorf("error creating file '%s': %w", name, err)
	}

	if err := write(f); err != nil {
		f.Close()
		return fmt.Errorf("error writing file '%s': %w", name, err)
	}

	if err := f.Close(); err != nil {
		return fmt.Errorf("error closing file '%s': %w", name, err)
	}
	return nil
}
