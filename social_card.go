package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"path"
	"path/filepath"

	"github.com/brandur/sorg/modules/builder"
	"github.com/brandur/sorg/modules/imageresize"
	"github.com/brandur/sorg/modules/socialcard"
)

// Banners for pages that don't have an image of their own to show when they're
// shared, like on Twitter. See modules/socialcard.

// makeWritingCard makes the card for an article or fragment, and returns its
// URL. The URL is empty if it can't be drawn, in which case the page's Twitter
// card falls back to the site's icon.
func makeWritingCard(ctx context.Context, c *builder.Context,
	pagePath, label, title string, content template.HTML,
) (string, error) {
	card, err := socialcard.NewWriting(label, title, string(content))
	return makeSocialCard(ctx, c, pagePath, card, err)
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
		if _, err := makePhoto(ctx, c, targetNoExt, []string{".png"}, func(ctx context.Context) error {
			return card.Draw(ctx, imageresize.MagickBin,
				filepath.Join(c.SourceDir, "modules", "socialcard", socialcard.FontFile), targetNoExt+".png")
		}); err != nil {
			return "", err
		}
	}

	return "/photographs/" + slug + ".png", nil
}
