package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/brandur/modulir"
	"github.com/brandur/modulir/modules/mtemplate"
)

func TestParseNowEntry(t *testing.T) {
	c := modulir.NewContext(&modulir.Args{Log: logrus.New()})

	write := func(t *testing.T, name, content string) string {
		t.Helper()
		source := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(source, []byte(content), 0o600))
		return source
	}

	t.Run("Defaults", func(t *testing.T) {
		source := write(t, "2026-12-19.md", `+++
title = "Turbopuffer, Wakefield"
image_url = "https://example.com/photo.jpg?dl=1"
image_alt = "The Mill"
+++

Hello.
`)
		ctx, images := mtemplate.DownloadedImageContext(context.Background())
		entry, err := parseNowEntry(ctx, c, source)
		require.NoError(t, err)
		require.Len(t, images.Images, 1)
		require.Equal(t, "/now/2026-dec-19", images.Images[0].Slug)
		require.Equal(t, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), entry.Date)
		require.Equal(t, "2026-12-19", entry.Slug())
		require.Equal(t, "/now/2026-12-19", entry.URL())
		require.Equal(t, "entry", entry.Anchor)
		require.Equal(t, "/now/2026-dec-19", entry.ImageSlug)

		content := string(entry.Content)
		require.Contains(t, content, `<h2 id="entry" class="link"><a href="#entry">December 2026: Turbopuffer, Wakefield</a></h2>`)
		require.Contains(t, content, `src="/photographs/now/2026-dec-19.jpg"`)
		require.Contains(t, content, `alt="The Mill"`)
		require.Contains(t, content, "<p>Hello.</p>")
		// The image comes before the heading.
		require.Less(t, strings.Index(content, "<img"), strings.Index(content, "<h2"))
	})

	t.Run("AnchorAndImageSrc", func(t *testing.T) {
		source := write(t, "2024-07-08.md", `+++
title = "RBAC, Python"
anchor = "rbac"
image_src = "/assets/images/now/photo.jpg"
image_alt = "Photo"
+++

Hello.
`)
		entry, err := parseNowEntry(context.Background(), c, source)
		require.NoError(t, err)
		require.Contains(t, string(entry.Content), `<h2 id="rbac" class="link"><a href="#rbac">July 2024: RBAC, Python</a></h2>`)
		require.Contains(t, string(entry.Content), `src="/assets/images/now/photo.jpg"`)
	})

	t.Run("NoImage", func(t *testing.T) {
		source := write(t, "2024-09-04.md", "+++\ntitle = \"Home from DC\"\n+++\n\nHello.\n")
		entry, err := parseNowEntry(context.Background(), c, source)
		require.NoError(t, err)
		require.NotContains(t, string(entry.Content), "<img")
		require.Empty(t, entry.ImageSlug)
	})

	// Frontmatter parsing trims trailing newlines, which a trailing HTML block
	// like a comment needs to be recognized.
	t.Run("TrailingHTMLComment", func(t *testing.T) {
		source := write(t, "2018-04-20.md", "+++\ntitle = \"Old\"\n+++\n\nHello.\n\n<!--\n\nHidden.\n\n-->\n")
		entry, err := parseNowEntry(context.Background(), c, source)
		require.NoError(t, err)
		require.NotContains(t, string(entry.Content), "<p>Hidden.</p>")
	})

	t.Run("BadName", func(t *testing.T) {
		source := write(t, "berlin.md", "+++\ntitle = \"Berlin\"\n+++\n\nHello.\n")
		_, err := parseNowEntry(context.Background(), c, source)
		require.ErrorContains(t, err, "should be named for its date")
	})

	t.Run("NoTitle", func(t *testing.T) {
		source := write(t, "2026-12-19.md", "+++\n+++\n\nHello.\n")
		_, err := parseNowEntry(context.Background(), c, source)
		require.ErrorContains(t, err, "no title")
	})

	t.Run("BothImages", func(t *testing.T) {
		source := write(t, "2026-12-19.md", `+++
title = "Both"
image_src = "/a.jpg"
image_url = "https://example.com/b.jpg"
image_alt = "Photo"
+++
`)
		_, err := parseNowEntry(context.Background(), c, source)
		require.ErrorContains(t, err, "only one of image_src and image_url")
	})

	t.Run("NoImageAlt", func(t *testing.T) {
		source := write(t, "2026-12-19.md", "+++\ntitle = \"No alt\"\nimage_src = \"/a.jpg\"\n+++\n")
		_, err := parseNowEntry(context.Background(), c, source)
		require.ErrorContains(t, err, "no image_alt")
	})
}

func TestGroupNowEntriesByYear(t *testing.T) {
	entry := func(date string) *NowEntry {
		d, err := time.Parse("2006-01-02", date)
		require.NoError(t, err)
		return &NowEntry{Date: d}
	}

	years := groupNowEntriesByYear([]*NowEntry{
		entry("2026-12-19"), entry("2026-07-25"), entry("2025-10-17"), entry("2019-06-05"),
	})
	require.Len(t, years, 3)
	require.Equal(t, 2026, years[0].Year)
	require.Len(t, years[0].Entries, 2)
	require.Equal(t, 2025, years[1].Year)
	require.Equal(t, 2019, years[2].Year)

	require.Empty(t, groupNowEntriesByYear(nil))
}
