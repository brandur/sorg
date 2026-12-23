package main

import (
	htmltemplate "html/template"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	texttemplate "text/template"

	"golang.org/x/xerrors"

	"github.com/brandur/modulir/modules/mmarkdownext"
	"github.com/brandur/sorg/modules/scommon"
)

// downloadedImage is an image that content asks for with `DownloadedImage`,
// which is fetched from its original URL and resized at build time.
type downloadedImage struct {
	// Slug is where the image is stored under `content/photographs` and served
	// under `/photographs`, without an extension. e.g. `/belize/01/main`.
	Slug string

	// URL is the image's original.
	URL *url.URL

	// Width is the image's width. A version twice as wide is made for high-DPI
	// screens too.
	Width int
}

// renderRecorder records what one render's templates use, through template
// functions bound to it: images to download (`DownloadedImage`) and Markdown
// files to include (`IncludeMarkdown`). Its functions are passed to a single
// render, so that what they record goes back to whatever's rendering, which
// can keep it alongside what it rendered.
//
// A render runs in a single goroutine, so a recorder needs no locking, but it
// mustn't be shared between renders.
type renderRecorder struct {
	// images are images the render asked for, in the order they were first
	// asked for.
	images []*downloadedImage

	// includes are Markdown files the render included, which are dependencies
	// that should rebuild it when they change.
	includes []string
}

// htmlFuncs returns the recorder's functions for an HTML template.
func (r *renderRecorder) htmlFuncs() htmltemplate.FuncMap {
	return htmltemplate.FuncMap(r.funcs())
}

// textFuncs returns the recorder's functions for a text template, like the Go
// template pass of Markdown rendering.
func (r *renderRecorder) textFuncs() texttemplate.FuncMap {
	return texttemplate.FuncMap(r.funcs())
}

func (r *renderRecorder) funcs() map[string]any {
	return map[string]any{
		"DownloadedImage": r.downloadedImage,
		"IncludeMarkdown": r.includeMarkdown,
	}
}

// renderMarkdown renders Markdown with the recorder's functions available to
// its templates.
func (r *renderRecorder) renderMarkdown(source string, options *mmarkdownext.RenderOptions) (string, error) {
	var opts mmarkdownext.RenderOptions
	if options != nil {
		opts = *options
	}
	opts.FuncMap = r.textFuncs()

	return mmarkdownext.Render(source, &opts)
}

// downloadedImage is the `DownloadedImage` template function. It records an
// image to download from imageURL and store at slug, and returns its path
// relative to `/photographs`, like:
//
//	<img src="/photographs{{DownloadedImage "/belize/01/main" "https://..." 1200}}">
func (r *renderRecorder) downloadedImage(slug, imageURL string, width int) (string, error) {
	u, err := url.Parse(imageURL)
	if err != nil {
		return "", xerrors.Errorf("error parsing image URL %q: %w", imageURL, err)
	}

	image := &downloadedImage{Slug: slug, URL: u, Width: width}
	if err := r.addImage(image); err != nil {
		return "", err
	}

	return image.path(), nil
}

// addImage records an image. The same image can be asked for more than once,
// but two different images can't share a slug, because they'd overwrite each
// other's files.
func (r *renderRecorder) addImage(image *downloadedImage) error {
	for _, existing := range r.images {
		if existing.Slug != image.Slug {
			continue
		}
		if *existing.URL != *image.URL || existing.Width != image.Width {
			return xerrors.Errorf("downloaded image %q is used for two different images or widths", image.Slug)
		}
		return nil
	}

	r.images = append(r.images, image)
	return nil
}

// includeMarkdown is the `IncludeMarkdown` template function. It renders a
// Markdown file, which can use the recorder's functions too, and records it as
// an include.
func (r *renderRecorder) includeMarkdown(filename string) (htmltemplate.HTML, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return "", xerrors.Errorf("error including Markdown: %w", err)
	}

	if !slices.Contains(r.includes, filename) {
		r.includes = append(r.includes, filename)
	}

	s, err := r.renderMarkdown(string(data), nil)
	if err != nil {
		return "", xerrors.Errorf("error rendering included Markdown %q: %w", filename, err)
	}

	return htmltemplate.HTML(s), nil
}

// path returns where the image is served relative to `/photographs`.
func (i *downloadedImage) path() string {
	return i.Slug + i.targetExt()
}

// targetExt returns the extension of the image's resized files, which is the
// same as its original's, except for formats that aren't web friendly.
func (i *downloadedImage) targetExt() string {
	return scommon.ImageTargetExt(strings.ToLower(filepath.Ext(i.URL.Path)))
}
