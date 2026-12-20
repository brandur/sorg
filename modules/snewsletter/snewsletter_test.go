package snewsletter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/modules/stesting"
)

func TestIssuePhotosTransformMarkdown(t *testing.T) {
	t.Run("Landscape", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		content, err := photos.transformMarkdown(
			"Before.\n\n![Sofia & co](https://www.dropbox.com/scl/fi/abc/2W4A8936-Crop.JPG?rlkey=xyz&dl=0)\n\nAfter.\n")
		require.NoError(t, err)
		require.Equal(t,
			"Before.\n\n"+
				`<img src="/photographs/nanoglyphs/053-example/sofia-co@2x.jpg" alt="Sofia &amp; co" class="wide" loading="lazy">`+
				"\n\nAfter.\n",
			content)

		require.Equal(t, []*Photo{{
			OriginalImageURL: "https://www.dropbox.com/scl/fi/abc/2W4A8936-Crop.JPG?dl=1&rlkey=xyz",
			Slug:             "nanoglyphs/053-example/sofia-co",
			TargetExt:        ".jpg",
			Width:            photoWidthLandscape,
		}}, photos.photos)
	})

	t.Run("Portrait", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		content, err := photos.transformMarkdown(`![Gondola up Vitosha](https://example.com/IMG_1234.heic "portrait")`)
		require.NoError(t, err)
		require.Equal(t,
			`<img src="/photographs/nanoglyphs/053-example/gondola-up-vitosha@2x.webp" alt="Gondola up Vitosha" class="wide_portrait" loading="lazy">`,
			content)
		require.Equal(t, photoWidthPortrait, photos.photos[0].Width)

		// Non-Dropbox URLs are left as they are.
		require.Equal(t, "https://example.com/IMG_1234.heic", photos.photos[0].OriginalImageURL)
	})

	t.Run("LeavesOtherImagesAlone", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		for _, content := range []string{
			"![Local](/assets/images/nanoglyphs/053-example/local@2x.jpg)",
			"Inline ![Remote](https://example.com/photo.jpg) in a paragraph.",
		} {
			transformed, err := photos.transformMarkdown(content)
			require.NoError(t, err)
			require.Equal(t, content, transformed)
		}
		require.Empty(t, photos.photos)
	})

	t.Run("NoCaption", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		content, err := photos.transformMarkdown("![](https://example.com/2W4A9041-Rotated.jpg)")
		require.NoError(t, err)
		require.Equal(t,
			`<img src="/photographs/nanoglyphs/053-example/2w4a9041-rotated@2x.jpg" alt="" class="wide" loading="lazy">`,
			content)
	})

	t.Run("SamePhotoTwice", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		_, err := photos.transformMarkdown(
			"![Lake](https://example.com/photo.jpg)\n\n![Lake](https://example.com/photo.jpg)")
		require.NoError(t, err)
		require.Len(t, photos.photos, 1)
	})

	t.Run("CaptionConflict", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		_, err := photos.transformMarkdown(
			"![Lake](https://example.com/one.jpg)\n\n![Lake!](https://example.com/two.jpg)")
		require.ErrorContains(t, err, `two different photos would be stored as "nanoglyphs/053-example/lake"`)
	})

	t.Run("PortraitAnyCase", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		_, err := photos.transformMarkdown(`![Gondola](https://example.com/gondola.jpg "Portrait")`)
		require.NoError(t, err)
		require.Equal(t, photoWidthPortrait, photos.photos[0].Width)
	})

	t.Run("UnsupportedTitle", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		_, err := photos.transformMarkdown(`![Gondola](https://example.com/gondola.jpg "tall")`)
		require.ErrorContains(t, err, `has title "tall", but the only supported title is "portrait"`)
	})

	t.Run("LeftoverDropboxImage", func(t *testing.T) {
		for _, content := range []string{
			"Intro.\n\nSee ![Lake](https://www.dropbox.com/scl/fi/abc/lake.jpg?dl=0) here.",
			"Intro.\n\n  ![Lake](https://www.dropbox.com/scl/fi/abc/lake.jpg?dl=0)",
			"Intro.\n\n![Lake](https://www.dropbox.com/scl/fi/abc/lake.jpg?dl=0) ![Hill](https://www.dropbox.com/scl/fi/abc/hill.jpg?dl=0)",
			`Intro.` + "\n\n" + `<img src="https://www.dropbox.com/scl/fi/abc/lake.jpg?dl=1" alt="Lake">`,
		} {
			photos := &issuePhotos{dir: "nanoglyphs/053-example"}

			_, err := photos.transformMarkdown(content)
			require.ErrorContains(t, err, "Dropbox image on line 3 of the content isn't on a line of its own", content)
		}
	})

	t.Run("DropboxLinkAllowed", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		content := "Download [the slides](https://www.dropbox.com/scl/fi/abc/slides.pdf?dl=0)."
		transformed, err := photos.transformMarkdown(content)
		require.NoError(t, err)
		require.Equal(t, content, transformed)
	})

	t.Run("NoExtension", func(t *testing.T) {
		photos := &issuePhotos{dir: "nanoglyphs/053-example"}

		_, err := photos.transformMarkdown("![Photo](https://example.com/photo)")
		require.ErrorContains(t, err, "needs to end in a file name with an extension")
	})
}

func TestSlugify(t *testing.T) {
	require.Equal(t, "zlatnite-mostove-golden-bridges", slugify("Zlatnite Mostove (Golden Bridges)"))
	require.Equal(t, "cafe-de-flore-paris", slugify("Café de Flore, Paris"))
	require.Equal(t, "apples-crush-ad", slugify("Apple's Crush! ad"))
	require.Equal(t, "dont-go-to-manchester", slugify("Don’t go to Manchester"))
	require.Equal(t, "olgas-ruhe-am-mussensee", slugify("Ölgas Ruhe am Müssensee"))
	require.Empty(t, slugify("!!!"))

	// Long captions are cut at a word.
	require.Equal(t,
		"the-view-from-the-top-of-the-gondola-looking-down-over-sofia",
		slugify("The view from the top of the gondola looking down over Sofia on a hazy afternoon"))
	require.Equal(t,
		"the-view-from-the-top-of-the-gondola-looking-down-over",
		slugify("The view from the top of the gondola looking down over Sofias hazy afternoon"))
}

func TestRenderRemotePhotos(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nanoglyphs-drafts")
	require.NoError(t, os.Mkdir(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "053-example.md"), []byte(`+++
image_alt = "Vitosha forest"
image_url = "https://www.dropbox.com/scl/fi/abc/header.jpg?rlkey=xyz&dl=0"
image_orientation = "portrait"
published_at = 2026-12-20T12:00:00Z
title = "Example"
+++

![Body](https://www.dropbox.com/scl/fi/def/body.jpg?rlkey=xyz&dl=0)
`), 0o600))

	issue, err := Render(stesting.NewContext(), dir, "053-example.md", "https://brandur.org", true)
	require.NoError(t, err)

	require.Equal(t, "/photographs/nanoglyphs/053-example/vitosha-forest@2x.jpg", issue.ImageURL)
	require.Contains(t, string(issue.Content),
		`<img src="https://brandur.org/photographs/nanoglyphs/053-example/body@2x.jpg" alt="Body" class="wide" loading="lazy">`)
	require.Len(t, issue.Photos, 2)
	require.Equal(t, photoWidthPortrait, issue.Photos[0].Width)
	require.Equal(t, photoWidthLandscape, issue.Photos[1].Width)

	// The raw content, which is sent as an email's plain text version, keeps
	// its original Markdown.
	require.Contains(t, issue.ContentRaw, "![Body](https://www.dropbox.com/")
}
