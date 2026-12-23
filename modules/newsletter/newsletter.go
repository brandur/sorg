// Package newsletter renders issues of the site's newsletters, Nanoglyph and
// Passages & Glass.
package newsletter

import (
	"fmt"
	"html"
	"html/template"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"golang.org/x/xerrors"

	"github.com/brandur/sorg/modules/common"
	"github.com/brandur/sorg/modules/fileutil"
	"github.com/brandur/sorg/modules/imageresize"
	"github.com/brandur/sorg/modules/markdown"
	"github.com/brandur/sorg/modules/templatefuncs"
)

// Possible orientations for a newsletter's main image.
const (
	ImageOrientationLandscape = "landscape"
	ImageOrientationPortrait  = "portrait"
)

// Issue represents a single burst of the Nanoglyph or Passages & Glass
// newsletters to be rendered.
type Issue struct {
	// Content is the HTML content of the issue. It isn't included as TOML
	// frontmatter, and is rather split out of an issue's Markdown file,
	// rendered, and then added separately.
	Content template.HTML `toml:"-"`

	// ContentRaw is the raw Markdown content of the issue.
	ContentRaw string `toml:"-"`

	// Draft indicates that the issue is not yet published.
	Draft bool `toml:"-"`

	// Hook is a leading sentence or two to succinctly introduce the issue.
	Hook template.HTML `toml:"hook"`

	// HookImageURL is the URL for a hook image for the issue (to be shown on
	// the newsletter index) if one was found. Should generally be the same
	// image as ImageURL.
	HookImageURL string `toml:"-"`

	// ImageAlt is the alternate description text for the issue's main image.
	//
	// Currently not used by Passages.
	ImageAlt string `toml:"image_alt"`

	// ImageOrientation is the orientation of the main image (either landscape
	// or portrait).
	//
	// Currently not used by Passages.
	ImageOrientation string `toml:"image_orientation"`

	// ImageURL is the source URL for the issue's main image.
	//
	// Currently not used by Passages.
	ImageURL string `toml:"image_url"`

	// Number is the number of the issue like "001". Notably, it's a number,
	// but zero-padded.
	Number string `toml:"-"`

	// Photos are photos that the issue embeds by the URL of their original
	// (see Render), which the build downloads and resizes.
	Photos []*Photo `toml:"-"`

	// PublishedAt is when the issue was published.
	PublishedAt time.Time `toml:"published_at"`

	// Slug is a unique identifier for the issue that also helps determine
	// where it's addressable by URL. It's a combination of an issue number
	// (like `001` and a short identifier).
	Slug string `toml:"-"`

	// Title is the issue's title.
	Title string `toml:"title"`
}

func (p *Issue) validate(source string) error {
	// Unfortunately, no default values with TOML.
	if p.ImageOrientation == "" {
		p.ImageOrientation = ImageOrientationLandscape
	}
	if p.ImageOrientation != ImageOrientationLandscape && p.ImageOrientation != ImageOrientationPortrait {
		return xerrors.Errorf("unsupported image orientation for issue: %v (must be '%v' or '%v')",
			source,
			ImageOrientationLandscape,
			ImageOrientationPortrait)
	}

	if p.Title == "" {
		return xerrors.Errorf("no title for issue: %v", source)
	}

	if p.PublishedAt.IsZero() {
		return xerrors.Errorf("no publish date for issue: %v", source)
	}

	return nil
}

// Render reads a newsletter file and builds an Issue object from it.
//
// The email parameter specifies whether or not the issue is being rendered
// to be sent it an email (as opposed for rendering on the web) and affects
// things like whether images should use absolute URLs.
func Render(dir, name, absoluteURL string, email bool) (*Issue, error) {
	source := path.Join(dir, name)

	var issue Issue
	data, err := fileutil.ParseTOMLFrontmatter(source, &issue)
	if err != nil {
		return nil, err
	}

	issue.ContentRaw = string(data)
	issue.Draft = common.IsDraft(source)
	issue.Slug = common.ExtractSlug(name)

	if issue.Hook != "" {
		hook, err := markdown.Render(string(issue.Hook), nil)
		if err != nil {
			return nil, err
		}

		issue.Hook = template.HTML(templatefuncs.CollapseParagraphs(hook))
	}

	slugParts := strings.Split(issue.Slug, "-")
	if len(slugParts) < 2 {
		return nil, xerrors.Errorf("expected slug to contain issue number: %v",
			issue.Slug)
	}
	issue.Number = slugParts[0]

	err = issue.validate(source)
	if err != nil {
		return nil, err
	}

	photos := &issuePhotos{dir: path.Join(strings.TrimSuffix(filepath.Base(dir), "-drafts"), issue.Slug)}

	if isRemoteURL(issue.ImageURL) {
		photo, err := photos.add(issue.ImageURL, issue.ImageAlt, issue.ImageOrientation == ImageOrientationPortrait)
		if err != nil {
			return nil, xerrors.Errorf("error with image_url of %v: %w", source, err)
		}
		issue.ImageURL = photo.Src()
	}

	contentRaw, err := photos.transformMarkdown(issue.ContentRaw)
	if err != nil {
		return nil, xerrors.Errorf("error with photo in %v: %w", source, err)
	}
	issue.Photos = photos.photos

	content, err := markdown.Render(contentRaw, &markdown.RenderOptions{
		AbsoluteURL:     absoluteURL,
		NoFootnoteLinks: email,
		NoFollow:        true,
		NoHeaderLinks:   email,
		NoRetina:        true,

		// Pass a special template var so that we can optionally render signup
		// forms right inside the body of a newsletter issue.
		TemplateData: map[string]any{
			"InEmail": email,
		},
	})
	if err != nil {
		return nil, err
	}

	issue.Content = template.HTML(content)

	return &issue, nil
}

// Widths that photos in issues are resized to (they're stored at twice this
// size too for retina displays).
const (
	photoWidthLandscape = 1200
	photoWidthPortrait  = 900
)

// Photo is a photo that an issue embeds by the URL of its original, either in
// its content or as its main image. The build downloads and resizes it like
// one listed in `content/photographs/_other_meta.toml`.
type Photo struct {
	// OriginalImageURL is the URL that the original photo is downloaded from.
	OriginalImageURL string

	// Slug is where the photo is stored under `content/photographs`, without
	// an extension, like `nanoglyphs/053-example/2w4a9041-crop`.
	Slug string

	// TargetExt is the extension of the resized photo, like `.jpg`.
	TargetExt string

	// Width is the width the photo is resized to.
	Width int
}

// Src is the path of the photo's retina version on the site.
func (p *Photo) Src() string {
	return "/photographs/" + p.Slug + "@2x" + p.TargetExt
}

// issuePhotos collects the photos embedded in a single issue.
type issuePhotos struct {
	// dir is where photos are stored under `content/photographs`, like
	// `nanoglyphs/053-example`.
	dir string

	photos []*Photo
}

// add registers a photo by the URL of its original and returns it. A photo is
// named after its caption, so "Zlatnite Mostove (Golden Bridges)" is stored as
// `<dir>/zlatnite-mostove-golden-bridges`, or after its original's file name
// if it has no caption.
//
// Because a photo is only downloaded if it isn't already stored under its
// name, replacing a photo with another while keeping its caption needs a
// change to the caption (or the old files deleted) to take effect.
func (p *issuePhotos) add(originalURL, caption string, portrait bool) (*Photo, error) {
	u, err := url.Parse(originalURL)
	if err != nil {
		return nil, xerrors.Errorf("error parsing photo URL %q: %w", originalURL, err)
	}

	ext := strings.ToLower(filepath.Ext(u.Path))
	if ext == "" {
		return nil, xerrors.Errorf("photo URL %q needs to end in a file name with an extension", originalURL)
	}

	name := slugify(caption)
	if name == "" {
		name = slugify(strings.TrimSuffix(path.Base(u.Path), filepath.Ext(u.Path)))
	}
	if name == "" {
		return nil, xerrors.Errorf("photo URL %q needs a caption or a file name to be named after", originalURL)
	}

	// A Dropbox share link shows a preview page unless asked for a download,
	// so make sure it is.
	if u.Host == "dropbox.com" || strings.HasSuffix(u.Host, ".dropbox.com") {
		query := u.Query()
		query.Set("dl", "1")
		u.RawQuery = query.Encode()
	}

	width := photoWidthLandscape
	if portrait {
		width = photoWidthPortrait
	}

	photo := &Photo{
		OriginalImageURL: u.String(),
		Slug:             p.dir + "/" + name,
		TargetExt:        imageresize.TargetExt(u.Path),
		Width:            width,
	}

	for _, existing := range p.photos {
		if existing.Slug != photo.Slug {
			continue
		}

		if *existing != *photo {
			return nil, xerrors.Errorf("two different photos would be stored as %q; give them different captions",
				photo.Slug)
		}

		return existing, nil
	}

	p.photos = append(p.photos, photo)
	return photo, nil
}

// transformMarkdown replaces each image in Markdown content whose source is a
// remote URL, on a line of its own, with a full-width image of the photo once
// it's downloaded. A title of "portrait" marks a portrait photo:
//
//	![Sofia](https://www.dropbox.com/scl/fi/.../2W4A8936-crop.jpg?rlkey=...&dl=0)
//	![Gondola](https://www.dropbox.com/scl/fi/.../2W4A9097.JPG?rlkey=...&dl=0 "portrait")
//
// This applies to a remote URL on any host, not just Dropbox, so an image
// like `![Chart](https://example.com/chart.png)` on its own line is also
// downloaded, resized, and served from the site instead of hotlinked. Images
// with local paths (like `/assets/images/...`), images within a paragraph,
// and raw `<img>` tags are left alone.
func (p *issuePhotos) transformMarkdown(content string) (string, error) {
	var err error
	content = remoteImageRE.ReplaceAllStringFunc(content, func(match string) string {
		if err != nil {
			return match
		}

		matches := remoteImageRE.FindStringSubmatch(match)
		alt, originalURL, title := matches[1], matches[2], matches[3]

		portrait := strings.EqualFold(title, "portrait")
		if title != "" && !portrait {
			err = xerrors.Errorf(`photo %q has title %q, but the only supported title is "portrait"`,
				originalURL, title)
			return match
		}

		var photo *Photo
		photo, err = p.add(originalURL, alt, portrait)
		if err != nil {
			return match
		}

		class := "wide"
		if portrait {
			class = "wide_portrait"
		}

		return fmt.Sprintf(`<img src="%s" alt="%s" class="%s" loading="lazy">`,
			photo.Src(), html.EscapeString(alt), class)
	})
	if err != nil {
		return "", err
	}

	// Any Dropbox image that's left over wasn't converted, probably because of
	// a typo or because it's not on a line of its own. Shown as is, it'd be a
	// broken image (a Dropbox link leads to a page, not to the image), so
	// fail loudly instead.
	if loc := leftoverDropboxImageRE.FindStringIndex(content); loc != nil {
		line := strings.Count(content[:loc[0]], "\n") + 1
		return "", xerrors.Errorf(
			"Dropbox image on line %d of the content isn't on a line of its own in the form "+
				`![Caption](https://...) or ![Caption](https://... "portrait"): %s`,
			line, content[loc[0]:loc[1]])
	}

	return content, nil
}

func isRemoteURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// The longest a photo's name gets. Names cut short end at a word.
const maxSlugLength = 60

var nonSlugCharsRE = regexp.MustCompile(`[^a-z0-9]+`)

// slugify turns text like a caption into a name suitable for a file, like
// "Café de Flore (Paris)" into `cafe-de-flore-paris`.
func slugify(s string) string {
	// Separate accents from their letters, then drop the accents. Drop
	// apostrophes too so that "Apple's" becomes `apples`, not `apple-s`.
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) && r != '\'' && r != '’' {
			b.WriteRune(r)
		}
	}

	slug := strings.Trim(nonSlugCharsRE.ReplaceAllString(b.String(), "-"), "-")
	if len(slug) > maxSlugLength {
		// Cut back to the last whole word, unless the cut already falls
		// between two words.
		cut := slug[:maxSlugLength]
		if i := strings.LastIndex(cut, "-"); slug[maxSlugLength] != '-' && i > 0 {
			cut = cut[:i]
		}
		slug = strings.Trim(cut, "-")
	}
	return slug
}

// Matches a Markdown image with a remote source (on any host) on a line of its
// own, like `![Alt](https://example.com/photo.jpg)`, optionally with a title
// (which must be "portrait").
var remoteImageRE = regexp.MustCompile(`(?m)^!\[([^\]\n]*)\]\((https?://[^\s)]+)(?:[ \t]+"([^"\n]*)")?\)[ \t]*$`)

// Matches a Markdown image or `<img>` tag whose source is on Dropbox.
var leftoverDropboxImageRE = regexp.MustCompile(`!\[[^\]\n]*\]\([^)\n]*dropbox\.com[^)\n]*\)|<img[^>]*dropbox\.com[^>]*>`)
