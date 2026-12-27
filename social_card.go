package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/imageresize"
	"github.com/brandur/sorg/internal/socialcard"
)

// Banners for pages that don't have an image of their own to show when they're
// shared, like on Twitter. See internal/socialcard.

// makeWritingCard makes the card for an article, fragment, or newsletter issue,
// and returns its URL. imageURL is the image at the top of its page, if it has
// one, and goes behind the title unless there's a `card@2x` image in the page's
// directory of content/images. The URL is empty if the card can't be drawn, in
// which case the page's Twitter card falls back to the site's icon.
func makeWritingCard(ctx context.Context, c *builder.Context,
	pagePath, label, title string, content template.HTML, imageURL string,
) (string, error) {
	if cardImageURL := findImage(c.SourceDir, pagePath, "card@2x"); cardImageURL != "" {
		imageURL = cardImageURL
	}
	photo := cardPhoto(c.SourceDir, imageURL)
	card, err := socialcard.NewWriting(label, title, string(content), photo)
	return makeSocialCard(ctx, c, pagePath, card, photo, err)
}

// cardPhoto returns the image that a page has at its top so that its card can
// use it, preferring its retina version. It's nil if there isn't one.
//
// One that's in the repository has a path. One that the build downloads may not
// be there yet, or at all if it's already published, so it only has a name,
// and fetchCardPhoto gets it if its card needs to be drawn.
func cardPhoto(sourceDir, imageURL string) *socialcard.Photo {
	ext := path.Ext(imageURL)
	if ext != ".jpg" && ext != ".png" {
		return nil
	}
	imageNoExt := strings.TrimSuffix(strings.TrimSuffix(imageURL, ext), "@2x")

	if name, ok := strings.CutPrefix(imageNoExt, "/"+assetKindPhotos.dir+"/"); ok {
		return &socialcard.Photo{Name: name + "@2x" + ext}
	}

	name, ok := strings.CutPrefix(imageNoExt, "/assets/images/")
	if !ok {
		return nil
	}
	for _, suffix := range []string{"@2x", ""} {
		photoPath := filepath.Join(sourceDir, "content", "images", name+suffix+ext)
		if fileutil.Exists(photoPath) {
			return &socialcard.Photo{Path: photoPath}
		}
	}
	return nil
}

// fetchCardPhoto sets the path of a photo that only has a name: its local file
// if there is one, or otherwise a temporary copy of the published one. The
// returned function removes any copy.
func fetchCardPhoto(ctx context.Context, sourceDir, baseURL string, photo *socialcard.Photo) (func(), error) {
	photo.Path = filepath.Join(sourceDir, "content", assetKindPhotos.dir, photo.Name)
	if fileutil.Exists(photo.Path) {
		return func() {}, nil
	}

	photoURL, err := url.Parse(baseURL + "/" + (&url.URL{Path: photo.Name}).EscapedPath())
	if err != nil {
		return nil, fmt.Errorf("error parsing URL: %w", err)
	}

	download, err := downloadTemp(ctx, photoURL)
	if err != nil {
		return nil, fmt.Errorf("photo '%s' isn't local, and can't be downloaded: %w", photo.Name, err)
	}
	photo.Path = download
	return func() { os.Remove(download) }, nil
}

// deferredCard is a card that's drawn at the end of a build, after the photo
// that it uses has been made.
type deferredCard struct {
	draw     func() (bool, error)
	pagePath string
}

// deferredCards are the cards that the current build has yet to draw.
var (
	deferredCards   []*deferredCard
	deferredCardsMu sync.Mutex
)

// takeDeferredCards returns the cards left to draw, and clears them.
func takeDeferredCards() []*deferredCard {
	deferredCardsMu.Lock()
	defer deferredCardsMu.Unlock()

	cards := deferredCards
	deferredCards = nil
	return cards
}

// makeAtomCard is like makeWritingCard for an atom.
func makeAtomCard(ctx context.Context, c *builder.Context, atom *Atom) (string, error) {
	content := string(atom.DescriptionHTML)
	if atom.Title != nil {
		content = "<p>" + template.HTMLEscapeString(*atom.Title) + "</p>" + content
	}
	card, err := socialcard.NewQuote("Atom · "+atom.PublishedAt.Format("Jan 2, 2006"), content)
	return makeSocialCard(ctx, c, "atoms/"+atom.Slug, card, nil, err)
}

// makeSocialCard draws a card that was made for the page at pagePath, unless
// it's already been drawn. Cards are kept with photographs so that, like them,
// they're only made when production doesn't have them.
//
// A card's name has a hash of what it looks like, so that it's drawn again
// when its page changes, and sites that cache images by URL get the new one.
//
// If the card has a photo that may not be there yet, it's only drawn at the end
// of the build, but its URL is known now.
func makeSocialCard(ctx context.Context, c *builder.Context,
	pagePath string, card *socialcard.Card, photo *socialcard.Photo, err error,
) (string, error) {
	if errors.Is(err, socialcard.ErrUndrawable) {
		c.Log.Debugf("No social card for %s: %v", pagePath, err)
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("error making social card for '%s': %w", pagePath, err)
	}

	slug := path.Join("cards", pagePath+"-"+card.Hash())

	cardURL := "/photographs/" + slug + card.Ext()

	// Nothing shares a page on a development machine, so don't draw a new card
	// each time that one is saved.
	if conf.LocalDev {
		return cardURL, nil
	}

	var (
		needsPhoto  = photo != nil && photo.Name != ""
		targetNoExt = filepath.Join(c.SourceDir, "content", assetKindPhotos.dir, slug)
	)
	draw := func() (bool, error) {
		return makePhoto(ctx, c, targetNoExt, []string{card.Ext()}, func(ctx context.Context) error {
			if needsPhoto {
				cleanup, err := fetchCardPhoto(ctx, c.SourceDir, assetKindPhotos.baseURL(), photo)
				if err != nil {
					return err
				}
				defer cleanup()
			}
			return card.Draw(ctx, imageresize.MagickBin,
				filepath.Join(c.SourceDir, "internal", "socialcard"), targetNoExt+card.Ext())
		})
	}

	if needsPhoto {
		deferredCardsMu.Lock()
		deferredCards = append(deferredCards, &deferredCard{draw: draw, pagePath: pagePath})
		deferredCardsMu.Unlock()
		return cardURL, nil
	}

	if _, err := draw(); err != nil {
		return "", err
	}
	return cardURL, nil
}
