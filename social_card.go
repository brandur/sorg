package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"path"
	"path/filepath"
	"strings"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/imageresize"
	"github.com/brandur/sorg/internal/socialcard"
)

// Banners for pages that don't have an image of their own to show when they're
// shared, like on Twitter. See internal/socialcard.

// makeWritingCard makes the card for an article or fragment, and returns its
// URL. imageURL is the image at the top of its page, if it has one. The URL is empty if it can't be drawn, in which case the page's Twitter
// card falls back to the site's icon.
func makeWritingCard(ctx context.Context, c *builder.Context,
	pagePath, label, title string, content template.HTML, imageURL string,
) (string, error) {
	card, err := socialcard.NewWriting(label, title, string(content), cardPhotoPath(c.SourceDir, imageURL))
	return makeSocialCard(ctx, c, pagePath, card, err)
}

// cardPhotoPath returns the path of the image that a page has at its top so
// that its card can use it, preferring its retina version. It's empty if the
// page has no image, or has one that isn't in the repository, like a photo
// that's downloaded, because a build may not have a copy of it.
func cardPhotoPath(sourceDir, imageURL string) string {
	file, ok := strings.CutPrefix(imageURL, "/assets/images/")
	if !ok {
		return ""
	}

	ext := path.Ext(file)
	if ext != ".jpg" && ext != ".png" {
		return ""
	}

	for _, suffix := range []string{"@2x", ""} {
		photoPath := filepath.Join(sourceDir, "content", "images", strings.TrimSuffix(file, ext)+suffix+ext)
		if fileutil.Exists(photoPath) {
			return photoPath
		}
	}
	return ""
}

// makeAtomCard is like makeWritingCard for an atom.
func makeAtomCard(ctx context.Context, c *builder.Context, atom *Atom) (string, error) {
	content := string(atom.DescriptionHTML)
	if atom.Title != nil {
		content = "<p>" + template.HTMLEscapeString(*atom.Title) + "</p>" + content
	}
	card, err := socialcard.NewQuote("Atom · "+atom.PublishedAt.Format("Jan 2, 2006"), content)
	return makeSocialCard(ctx, c, "atoms/"+atom.Slug, card, err)
}

// makeSocialCard draws a card that was made for the page at pagePath, unless
// it's already been drawn. Cards are kept with photographs so that, like them,
// they're only made when production doesn't have them.
//
// A card's name has a hash of what it looks like, so that it's drawn again
// when its page changes, and sites that cache images by URL get the new one.
func makeSocialCard(ctx context.Context, c *builder.Context,
	pagePath string, card *socialcard.Card, err error,
) (string, error) {
	if errors.Is(err, socialcard.ErrUndrawable) {
		c.Log.Debugf("No social card for %s: %v", pagePath, err)
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("error making social card for '%s': %w", pagePath, err)
	}

	slug := path.Join("cards", pagePath+"-"+card.Hash())

	// Nothing shares a page on a development machine, so don't draw a new card
	// each time that one is saved.
	if !conf.LocalDev {
		targetNoExt := filepath.Join(c.SourceDir, "content", assetKindPhotos.dir, slug)
		if _, err := makePhoto(ctx, c, targetNoExt, []string{card.Ext()}, func(ctx context.Context) error {
			return card.Draw(ctx, imageresize.MagickBin,
				filepath.Join(c.SourceDir, "internal", "socialcard"), targetNoExt+card.Ext())
		}); err != nil {
			return "", err
		}
	}

	return "/photographs/" + slug + card.Ext(), nil
}
