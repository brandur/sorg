package main

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	nethtml "golang.org/x/net/html"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/fileutil"
)

// pagesRendered are the pages that have been written since their photos were
// last given AVIF versions by addPictures.
//
// Only pages are ever added to it. Feeds and newsletter emails, whose readers
// often don't support AVIF, are rendered without being written as pages.
var pagesRendered struct {
	sync.Mutex

	paths []string
}

func addRenderedPage(target string) {
	pagesRendered.Lock()
	defer pagesRendered.Unlock()

	pagesRendered.paths = append(pagesRendered.paths, target)
}

// takeRenderedPages returns pages added since the last time it was called.
func takeRenderedPages() []string {
	pagesRendered.Lock()
	defer pagesRendered.Unlock()

	paths := pagesRendered.paths
	pagesRendered.paths = nil

	slices.Sort(paths)
	return slices.Compact(paths)
}

// addPictures has a page that's already been written use the AVIF versions of
// its photos. It returns whether the page changed.
//
// It should only be called once photos have been made, or a new photo's AVIF
// version won't be found.
func addPictures(c *builder.Context, target string) (bool, error) {
	data, err := os.ReadFile(target)
	if err != nil {
		return false, fmt.Errorf("error reading page: %w", err)
	}

	newData, err := addPicturesToHTML(data, func(url string) bool { return imageExists(c, url) })
	if err != nil {
		return false, fmt.Errorf("error adding pictures to %q: %w", target, err)
	}
	if bytes.Equal(data, newData) {
		return false, nil
	}

	if err := os.WriteFile(target, newData, 0o644); err != nil { //nolint:gosec // published
		return true, fmt.Errorf("error writing page: %w", err)
	}
	return true, nil
}

// imageExists returns whether a page can use an image, given its path on the
// site: a photo, or one of the site's own, which are all in the repository.
func imageExists(c *builder.Context, path string) bool {
	if file, ok := strings.CutPrefix(path, photosURLPrefix); ok {
		return photoExists(c, file)
	}
	file, ok := strings.CutPrefix(path, imagesURLPrefix)
	return ok && fileutil.Exists(filepath.Join(c.SourceDir, "content", "images", file))
}

// photoExists returns whether a page can use a photo's file, which is relative
// to the photographs directory. It must be sure, because a browser doesn't fall
// back to another version when it can't load the one that it picked.
//
// Files are either here, or in CI, on a complete list of the ones that
// production has.
func photoExists(c *builder.Context, file string) bool {
	return fileutil.Exists(filepath.Join(c.SourceDir, "content", assetKindPhotos.dir, file)) ||
		photoPublished.listed(file)
}

// Where images that may have an AVIF version are on the site.
const (
	imagesURLPrefix = "/assets/images/"
	photosURLPrefix = "/photographs/"
)

// addPicturesToHTML wraps each image that has an AVIF version in a `<picture>`
// that offers it, and otherwise leaves a page exactly as it was. Browsers that
// don't support AVIF use the `<img>` as before.
//
// In a `<picture>` that's already there, the AVIF version of each `<source>`,
// and of the `<img>`, goes right before it, for the same `media`. One with a
// `type` picks its own formats, so it's left alone.
func addPicturesToHTML(data []byte, exists func(path string) bool) ([]byte, error) {
	if !bytes.Contains(data, []byte(photosURLPrefix)) && !bytes.Contains(data, []byte(imagesURLPrefix)) {
		return data, nil
	}

	var (
		inPicture bool
		hasTypes  bool // the current picture
		out       = bytes.NewBuffer(make([]byte, 0, len(data)+len(data)/4))
		tokenizer = nethtml.NewTokenizer(bytes.NewReader(data))
	)
	for {
		tokenType := tokenizer.Next()
		if tokenType == nethtml.ErrorToken {
			if err := tokenizer.Err(); !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("error parsing: %w", err)
			}
			out.Write(tokenizer.Raw())
			return out.Bytes(), nil
		}

		// Parsing a token modifies its raw bytes.
		raw := bytes.Clone(tokenizer.Raw())

		if tokenType == nethtml.StartTagToken || tokenType == nethtml.SelfClosingTagToken || tokenType == nethtml.EndTagToken {
			switch token := tokenizer.Token(); token.Data {
			case "picture":
				inPicture = tokenType == nethtml.StartTagToken
				hasTypes = false

			case "source", "img":
				if token.Data == "source" && !inPicture { // like a video's
					break
				}

				_, hasType := attr(token, "type")
				hasTypes = inPicture && (hasTypes || hasType)
				if hasTypes {
					break
				}

				source := avifSource(token, exists)
				if source != "" && !inPicture {
					raw = fmt.Appendf(nil, "<picture>%s%s</picture>", source, raw)
				} else {
					out.WriteString(source)
				}
			}
		}
		out.Write(raw)
	}
}

// avifSource returns a `<source>` for the AVIF version of an `<img>` or another
// `<source>`, or nothing if it doesn't have one.
func avifSource(token nethtml.Token, exists func(path string) bool) string {
	srcset := avifSrcset(token, exists)
	if srcset == "" {
		return ""
	}
	return fmt.Sprintf(`<source type="image/avif" srcset="%s"%s%s>`,
		html.EscapeString(srcset), copyAttr(token, "media"), copyAttr(token, "sizes"))
}

// avifSrcset returns a `srcset` with the AVIF version of everything that an
// `<img>` or `<source>` may load, or nothing if any of them don't have one.
func avifSrcset(img nethtml.Token, exists func(path string) bool) string {
	srcset, _ := attr(img, "srcset")
	if srcset == "" {
		srcset, _ = attr(img, "src")
	}

	var candidates []string
	for candidate := range strings.SplitSeq(srcset, ",") {
		// A URL that may be followed by a size, like `2x`.
		fields := strings.Fields(candidate)
		if len(fields) < 1 {
			return ""
		}

		if !strings.HasPrefix(fields[0], photosURLPrefix) && !strings.HasPrefix(fields[0], imagesURLPrefix) {
			return ""
		}

		avif, ok := avifName(fields[0])
		if !ok {
			return ""
		}
		path, err := url.PathUnescape(avif)
		if err != nil || !exists(path) {
			return ""
		}

		fields[0] = avif
		candidates = append(candidates, strings.Join(fields, " "))
	}
	return strings.Join(candidates, ", ")
}

// attr returns the value of an attribute, and whether a tag has it.
func attr(token nethtml.Token, name string) (string, bool) {
	for _, attr := range token.Attr {
		if attr.Key == name {
			return attr.Val, true
		}
	}
	return "", false
}

// copyAttr returns an attribute as it's written in a tag, if the token has it.
// An `<img>`'s `<source>` needs the same `sizes`, or it's taken to be as wide as
// the window.
func copyAttr(token nethtml.Token, name string) string {
	val, ok := attr(token, name)
	if !ok {
		return ""
	}
	return fmt.Sprintf(` %s="%s"`, name, html.EscapeString(val))
}

// avifName returns the name or URL of a photo's AVIF version. It returns false
// for a kind of image that doesn't get one.
func avifName(file string) (string, bool) {
	switch ext := path.Ext(file); ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		return strings.TrimSuffix(file, ext) + ".avif", true
	default:
		return "", false
	}
}
