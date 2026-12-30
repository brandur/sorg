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

	newData, err := addPicturesToHTML(data, func(file string) bool { return photoExists(c, file) })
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

// addPicturesToHTML wraps each photo that has an AVIF version in a `<picture>`
// that offers it, and otherwise leaves a page exactly as it was. Browsers that
// don't support AVIF use the `<img>` as before.
func addPicturesToHTML(data []byte, exists func(file string) bool) ([]byte, error) {
	if !bytes.Contains(data, []byte("/"+assetKindPhotos.dir+"/")) {
		return data, nil
	}

	var (
		inPicture bool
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

			case "img":
				if srcset := avifSrcset(token, exists); srcset != "" && !inPicture {
					fmt.Fprintf(out, `<picture><source type="image/avif" srcset="%s"%s>%s</picture>`,
						html.EscapeString(srcset), sizesAttr(token), raw)
					continue
				}
			}
		}
		out.Write(raw)
	}
}

// avifSrcset returns a `srcset` with the AVIF version of everything that an
// `<img>` may load, or nothing if any of them don't have one.
func avifSrcset(img nethtml.Token, exists func(file string) bool) string {
	var src, srcset string
	for _, attr := range img.Attr {
		switch attr.Key {
		case "src":
			src = attr.Val
		case "srcset":
			srcset = attr.Val
		}
	}
	if srcset == "" {
		srcset = src
	}

	var candidates []string
	for candidate := range strings.SplitSeq(srcset, ",") {
		// A URL that may be followed by a size, like `2x`.
		fields := strings.Fields(candidate)
		if len(fields) < 1 {
			return ""
		}

		file, ok := strings.CutPrefix(fields[0], "/"+assetKindPhotos.dir+"/")
		if !ok {
			return ""
		}

		file, ok = avifName(file)
		if !ok {
			return ""
		}
		file, err := url.PathUnescape(file)
		if err != nil || !exists(file) {
			return ""
		}

		fields[0], _ = avifName(fields[0])
		candidates = append(candidates, strings.Join(fields, " "))
	}
	return strings.Join(candidates, ", ")
}

// sizesAttr returns an `<img>`'s `sizes`, if it has any, for its `<source>`,
// which would otherwise be taken to be as wide as the window.
func sizesAttr(img nethtml.Token) string {
	for _, attr := range img.Attr {
		if attr.Key == "sizes" {
			return fmt.Sprintf(` sizes="%s"`, html.EscapeString(attr.Val))
		}
	}
	return ""
}

// avifName returns the name or URL of a photo's AVIF version. It returns false
// for a kind of image that doesn't get one.
func avifName(file string) (string, bool) {
	switch ext := path.Ext(file); ext {
	case ".jpg", ".jpeg", ".webp":
		return strings.TrimSuffix(file, ext) + ".avif", true
	default:
		return "", false
	}
}
