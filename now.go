package main

import (
	"context"
	"fmt"
	"html/template"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
)

// nowDir holds now page entries, one Markdown file per entry named for its
// date (e.g. `2026-12-19.md`). Each is rendered to its own page at
// `/now/<date>`, and the latest is also `/now`.
const nowDir = "content/markdown/now"

// NowEntry is an entry on the now page. Its fields other than Date and
// Content come from TOML frontmatter.
type NowEntry struct {
	// Anchor is the ID of the entry's heading. Defaults to "entry".
	Anchor string `toml:"anchor,omitempty"`

	// Content is the entry's rendered HTML, including its heading.
	Content template.HTML `toml:"-"`

	// Date is when the entry was published, from its filename.
	Date time.Time `toml:"-"`

	// ImageAlt is alt text for the header image.
	ImageAlt string `toml:"image_alt,omitempty"`

	// ImageSlug is where a downloaded header image (see ImageURL) is stored
	// under `content/photographs`, without an extension. Defaults to
	// `/now/<yyyy-mon-dd>` (e.g. `/now/2026-dec-19`).
	ImageSlug string `toml:"image_slug,omitempty"`

	// ImageSrc is the path of a header image already hosted on the site. Use
	// either it or ImageURL.
	ImageSrc string `toml:"image_src,omitempty"`

	// ImageURL is the URL of a header image to download and resize at build
	// time, like the `DownloadedImage` template function (at 1300 wide).
	ImageURL string `toml:"image_url,omitempty"`

	// Title is a short summary of the entry, shown in its heading after its
	// month (e.g. "December 2026: <title>") and in the archive list.
	Title string `toml:"title"`

	// downloadedImages are images that the entry asks for, like its header
	// image (see ImageURL), which the build downloads and resizes.
	downloadedImages []*downloadedImage
}

// Slug is the entry's date as used in its URL, like "2026-12-19".
func (e *NowEntry) Slug() string { return e.Date.Format("2006-01-02") }

// URL is the entry's permalink.
func (e *NowEntry) URL() string { return "/now/" + e.Slug() }

func (e *NowEntry) validate(source string) error {
	if e.Title == "" {
		return fmt.Errorf("no title for now entry: %v", source)
	}
	if e.ImageSrc != "" && e.ImageURL != "" {
		return fmt.Errorf("now entry should have only one of image_src and image_url: %v", source)
	}
	if (e.ImageSrc != "" || e.ImageURL != "") && e.ImageAlt == "" {
		return fmt.Errorf("no image_alt for now entry's image: %v", source)
	}
	return nil
}

// nowYear groups now entries by year for the archive list.
type nowYear struct {
	Year    int
	Entries []*NowEntry
}

func groupNowEntriesByYear(entries []*NowEntry) []*nowYear {
	var years []*nowYear
	for _, entry := range entries {
		if len(years) == 0 || years[len(years)-1].Year != entry.Date.Year() {
			years = append(years, &nowYear{Year: entry.Date.Year()})
		}
		year := years[len(years)-1]
		year.Entries = append(year.Entries, entry)
	}
	return years
}

// renderNow renders every now entry to its own page, and the latest to
// `/now`. They're rendered together because every page lists all entries
// in its archive.
//
// Rendered pages are added to pageMeta like static pages so that they're
// indexed for search.
func renderNow(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error), pageMeta map[string]*Page, mu *sync.RWMutex) (bool, error) {
	// Not cached like other content directories, which would miss a newly
	// added entry for a while in a build loop. There are few entries, so
	// listing them is cheap.
	sources, err := fileutil.ReadDir(path.Join(c.SourceDir, nowDir), &fileutil.ReadDirOptions{})
	if err != nil {
		return false, err
	}

	// A removed entry changes no file that still exists, so the list of
	// entries is compared too.
	listChanged := !slices.Equal(sources, nowLastSources)
	nowLastSources = sources

	// Both are always evaluated because checking a file is also what has
	// the build loop watch it (and its directory, for new entries).
	sourcesChanged := c.ChangedAny(sources...)
	viewsChanged := c.ChangedAny(dependencies.getDependencies(nowView)...)
	if !listChanged && !sourcesChanged && !viewsChanged {
		return false, nil
	}

	entries := make([]*NowEntry, 0, len(sources))
	for _, source := range sources {
		if filepath.Ext(source) != ".md" {
			continue
		}
		entry, err := parseNowEntry(source)
		if err != nil {
			return true, err
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return true, nil
	}

	// Newest first.
	slices.SortFunc(entries, func(a, b *NowEntry) int { return b.Date.Compare(a.Date) })
	years := groupNowEntriesByYear(entries)

	soundings, err := depths()
	if err != nil {
		return true, err
	}

	if err := os.MkdirAll(path.Join(c.TargetDir, "now"), 0o755); err != nil {
		return true, fmt.Errorf("error creating directory: %w", err)
	}

	render := func(pagePath string, entry *NowEntry, isIndex bool) error {
		target := path.Join(c.TargetDir, pagePath)
		if isIndex {
			target += ".html"
		}

		locals := getLocals(map[string]any{
			"Current":   entries[0],
			"Entry":     entry,
			"IsIndex":   isIndex,
			"Soundings": soundings.place(entry.Date.Add(12*time.Hour), time.Now()), // the same day in any time zone,
			"Years":     years,
		})
		if err := dependencies.renderGoTemplate(ctx, c, nowView, target, locals); err != nil {
			return err
		}

		mu.Lock()
		pageMeta[pagePath] = &Page{Target: target, downloadedImages: entry.downloadedImages}
		mu.Unlock()
		return nil
	}

	// Forget previously rendered entries so that a removed one is no longer
	// indexed for search.
	mu.Lock()
	for pagePath := range pageMeta {
		if strings.HasPrefix(pagePath, "now/") {
			delete(pageMeta, pagePath)
		}
	}
	mu.Unlock()

	if err := render("now/index", entries[0], true); err != nil {
		return true, err
	}
	for _, entry := range entries {
		if err := render(path.Join("now", entry.Slug()), entry, false); err != nil {
			return true, err
		}
	}

	return true, nil
}

// nowLastSources is the list of now entry files seen by the last run of
// renderNow. Only accessed from its job, which never runs concurrently with
// itself.
var nowLastSources []string

// nowView is the template for every now page.
const nowView = common.ViewsDir + "/now/show.tmpl.html"

func parseNowEntry(source string) (*NowEntry, error) {
	var entry NowEntry
	data, err := fileutil.ParseTOMLFrontmatter(source, &entry)
	if err != nil {
		return nil, err
	}

	entry.Date, err = time.Parse("2006-01-02", strings.TrimSuffix(filepath.Base(source), ".md"))
	if err != nil {
		return nil, fmt.Errorf("now entry should be named for its date, like 2026-12-19.md: %v", source)
	}

	if err := entry.validate(source); err != nil {
		return nil, err
	}

	if entry.Anchor == "" {
		entry.Anchor = "entry"
	}
	if entry.ImageURL != "" && entry.ImageSlug == "" {
		entry.ImageSlug = "/now/" + strings.ToLower(entry.Date.Format("2006-Jan-02"))
	}

	// The header image and heading go through Markdown like the rest of the
	// entry so that the image gets a srcset for high-DPI screens and the
	// heading gets the same linked anchor as other headings.
	//
	// Frontmatter parsing trims the content's trailing newline, which is put
	// back because without it an HTML block ending the file (like the
	// comment at the end of the 2018 entry) isn't recognized as one.
	var rec renderRecorder
	imageHTML, err := nowImageHTML(&entry, &rec)
	if err != nil {
		return nil, err
	}
	markdownSource := imageHTML +
		fmt.Sprintf("## %s: %s (#%s)\n\n%s\n", entry.Date.Format("January 2006"), entry.Title, entry.Anchor, data)

	content, err := rec.renderMarkdown(markdownSource)
	if err != nil {
		return nil, err
	}
	entry.Content = template.HTML(content)
	entry.downloadedImages = rec.images

	return &entry, nil
}

// nowImageHTML returns the HTML for an entry's header image, which bleeds
// past the text column on larger screens, or an empty string if it has none.
// A downloaded image is recorded in rec.
func nowImageHTML(entry *NowEntry, rec *renderRecorder) (string, error) {
	var src string
	switch {
	case entry.ImageURL != "":
		path, err := rec.downloadedImage(entry.ImageSlug, entry.ImageURL, 1300)
		if err != nil {
			return "", err
		}
		src = template.HTMLEscapeString("/photographs" + path)
	case entry.ImageSrc != "":
		src = template.HTMLEscapeString(entry.ImageSrc)
	default:
		return "", nil
	}

	return `<div class="my-16
            ml-[calc(-1rem)] mr-[calc(-1rem)] w-[calc(100%+2rem)]
            lg:mr-[calc(-1rem-75px)] lg:ml-[calc(-1rem-75px)] lg:w-[calc(100%+2rem+2*75px)]
            xl:mr-[calc(-1rem-150px)] xl:ml-[calc(-1rem-150px)] xl:w-[calc(100%+2rem+2*150px)]
            ">
    <img src="` + src + `" alt="` + template.HTMLEscapeString(entry.ImageAlt) + `" class="lg:rounded-lg w-full" loading="lazy">
</div>

`, nil
}
