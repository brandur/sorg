package main

import (
	"fmt"
	htmltemplate "html/template"
	"net/url"
	"os"
	"slices"
	texttemplate "text/template"

	"github.com/brandur/sorg/internal/imageresize"
	"github.com/brandur/sorg/internal/markdown"
)

// downloadedImage is an image that content asks for with `DownloadedImage`,
// which is fetched from its original URL and resized at build time.
type downloadedImage struct {
	// Slug is where the image is stored under `content/photographs` and served
	// under `/photographs`, without an extension. e.g. `/belize/01/main`.
	Slug string

	// Uncropped leaves the image as it is, instead of cropping it to 3:2 (or
	// 2:3 if it's portrait) like a photo. Useful for screenshots.
	Uncropped bool

	// URL is the image's original.
	URL *url.URL

	// Width is the image's width. A version twice as wide is made for high-DPI
	// screens too.
	Width int
}

// Options for `DownloadedImage`, after its width.
const (
	downloadedImageUncropped = "uncropped"
)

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
		"Excerpt":         featherExcerpt,
		"IncludeMarkdown": r.includeMarkdown,
	}
}

// renderMarkdown renders Markdown with the recorder's functions available to
// its templates.
func (r *renderRecorder) renderMarkdown(source string) (string, error) {
	return markdown.Render(source, &markdown.RenderOptions{FuncMap: r.textFuncs()})
}

// downloadedImage is the `DownloadedImage` template function. It records an
// image to download from imageURL and store at slug, and returns its path
// relative to `/photographs`, like:
//
//	<img src="/photographs{{DownloadedImage "/belize/01/main" "https://..." 1200}}">
//
// Images are cropped to 3:2 (or 2:3 if they're portrait) unless given the
// "uncropped" option after their width:
//
//	<img src="/photographs{{DownloadedImage "/fragments/foo/screenshot" "https://..." 650 "uncropped"}}">
func (r *renderRecorder) downloadedImage(slug, imageURL string, width int, options ...string) (string, error) {
	u, err := url.Parse(imageURL)
	if err != nil {
		return "", fmt.Errorf("error parsing image URL %q: %w", imageURL, err)
	}

	image := &downloadedImage{Slug: slug, URL: u, Width: width}

	for _, option := range options {
		switch option {
		case downloadedImageUncropped:
			image.Uncropped = true
		default:
			return "", fmt.Errorf("unknown option %q for downloaded image %q (expected %q)",
				option, slug, downloadedImageUncropped)
		}
	}

	if err := r.addImage(image); err != nil {
		return "", err
	}

	return image.path(), nil
}

// addImage records an image. The same image can be asked for more than once,
// but two different images can't share a slug, because they'd overwrite each
// other's files. That includes the same image at two widths, or cropped and
// uncropped.
func (r *renderRecorder) addImage(image *downloadedImage) error {
	for _, existing := range r.images {
		if existing.Slug != image.Slug {
			continue
		}
		if *existing.URL != *image.URL || existing.Uncropped != image.Uncropped || existing.Width != image.Width {
			return fmt.Errorf("downloaded image %q is used for two different images, widths, or crops", image.Slug)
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
		return "", fmt.Errorf("error including Markdown: %w", err)
	}

	if !slices.Contains(r.includes, filename) {
		r.includes = append(r.includes, filename)
	}

	s, err := r.renderMarkdown(string(data))
	if err != nil {
		return "", fmt.Errorf("error rendering included Markdown %q: %w", filename, err)
	}

	return htmltemplate.HTML(s), nil
}

// path returns where the image is served relative to `/photographs`.
func (i *downloadedImage) path() string {
	return i.Slug + i.targetExt()
}

// targetExt returns the extension of the image's resized files.
func (i *downloadedImage) targetExt() string {
	return imageresize.TargetExt(i.URL.Path)
}
