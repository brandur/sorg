package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDownloadedImage(t *testing.T) {
	t.Parallel()

	render := func(t *testing.T, source string) (*renderRecorder, string, error) {
		t.Helper()

		var rec renderRecorder
		rendered, err := rec.renderMarkdown(source)
		return &rec, rendered, err
	}

	t.Run("Cropped", func(t *testing.T) {
		t.Parallel()

		rec, rendered, err := render(t,
			`<img src="/photographs{{DownloadedImage "/fragments/foo/photo" "https://example.com/photo.jpg" 600}}">`)
		require.NoError(t, err)
		require.Contains(t, rendered,
			`<img src="/photographs/fragments/foo/photo.jpg" srcset="/photographs/fragments/foo/photo@2x.jpg 2x, /photographs/fragments/foo/photo.jpg 1x">`)

		require.Len(t, rec.images, 1)
		require.Equal(t, "/fragments/foo/photo", rec.images[0].Slug)
		require.Equal(t, "https://example.com/photo.jpg", rec.images[0].URL.String())
		require.Equal(t, 600, rec.images[0].Width)
		require.False(t, rec.images[0].Uncropped)
	})

	t.Run("Uncropped", func(t *testing.T) {
		t.Parallel()

		rec, rendered, err := render(t,
			`<img src="/photographs{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650 "uncropped"}}">`)
		require.NoError(t, err)
		require.Contains(t, rendered,
			`<img src="/photographs/fragments/foo/screenshot.png" srcset="/photographs/fragments/foo/screenshot@2x.png 2x, /photographs/fragments/foo/screenshot.png 1x">`)

		require.Len(t, rec.images, 1)
		require.Equal(t, 650, rec.images[0].Width)
		require.True(t, rec.images[0].Uncropped)
	})

	t.Run("UnknownOption", func(t *testing.T) {
		t.Parallel()

		_, _, err := render(t,
			`{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650 "uncroped"}}`)
		require.ErrorContains(t, err, `unknown option "uncroped" for downloaded image "/fragments/foo/screenshot"`)
	})

	t.Run("SameImageTwice", func(t *testing.T) {
		t.Parallel()

		rec, _, err := render(t, `
{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650 "uncropped"}}
{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650 "uncropped"}}`)
		require.NoError(t, err)
		require.Len(t, rec.images, 1)
	})

	t.Run("SameSlugDifferentCrop", func(t *testing.T) {
		t.Parallel()

		_, _, err := render(t, `
{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650}}
{{DownloadedImage "/fragments/foo/screenshot" "https://example.com/screenshot.png" 650 "uncropped"}}`)
		require.ErrorContains(t, err, `downloaded image "/fragments/foo/screenshot" is used for two different images, widths, or crops`)
	})

	t.Run("SameSlugDifferentWidth", func(t *testing.T) {
		t.Parallel()

		_, _, err := render(t, `
{{DownloadedImage "/fragments/foo/photo" "https://example.com/photo.jpg" 600}}
{{DownloadedImage "/fragments/foo/photo" "https://example.com/photo.jpg" 1200}}`)
		require.ErrorContains(t, err, `downloaded image "/fragments/foo/photo" is used for two different images, widths, or crops`)
	})
}
