package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/newsletter"
)

func TestAddPicturesToHTML(t *testing.T) {
	t.Parallel()

	exists := func(file string) bool {
		return strings.HasSuffix(file, ".avif") && !strings.Contains(file, "missing")
	}

	const avif = `<picture><source type="image/avif" srcset=`
	for _, tt := range []struct {
		name, in, want string // want is empty if it's left alone
	}{
		{"Src", `<img src="/photographs/a.jpg" alt="A">`, avif + `"/photographs/a.avif"><img src="/photographs/a.jpg" alt="A"></picture>`},
		{"SrcWebP", `<img src="/photographs/a.webp"/>`, avif + `"/photographs/a.avif"><img src="/photographs/a.webp"/></picture>`},
		{
			"Srcset", "<img src=\"/photographs/a.jpg\"\n srcset=\"/photographs/a@2x.jpg 2x,\n  /photographs/a.jpg 1x\">",
			avif + "\"/photographs/a@2x.avif 2x, /photographs/a.avif 1x\"><img src=\"/photographs/a.jpg\"\n srcset=\"/photographs/a@2x.jpg 2x,\n  /photographs/a.jpg 1x\"></picture>",
		},
		// Nothing loads `data-srcset`, so it shouldn't either.
		{
			"DataSrcset", `<img src="/photographs/a.jpg" data-srcset="/photographs/a@2x.jpg 2x">`,
			avif + `"/photographs/a.avif"><img src="/photographs/a.jpg" data-srcset="/photographs/a@2x.jpg 2x"></picture>`,
		},
		{"Escaped", `<img src="/photographs/a%26b&amp;c.jpg">`, avif + `"/photographs/a%26b&amp;c.avif"><img src="/photographs/a%26b&amp;c.jpg"></picture>`},

		{"Missing", `<img src="/photographs/missing.jpg">`, ""},
		{
			"Sizes", `<img src="/photographs/a.jpg" srcset="/photographs/a@2x.jpg 3000w, /photographs/a.jpg 1500w" sizes="90vw">`,
			avif + `"/photographs/a@2x.avif 3000w, /photographs/a.avif 1500w" sizes="90vw"><img src="/photographs/a.jpg" srcset="/photographs/a@2x.jpg 3000w, /photographs/a.jpg 1500w" sizes="90vw"></picture>`,
		},
		{"MissingOne", `<img src="/photographs/a.jpg" srcset="/photographs/missing@2x.jpg 2x, /photographs/a.jpg 1x">`, ""},
		{"PNG", `<img src="/photographs/a.png">`, avif + `"/photographs/a.avif"><img src="/photographs/a.png"></picture>`},
		{"GIF", `<img src="/photographs/a.gif">`, ""},
		{"SiteImage", `<img src="/assets/images/a.webp">`, avif + `"/assets/images/a.avif"><img src="/assets/images/a.webp"></picture>`},
		{"NotImage", `<img src="/videos/photographs/a.jpg">`, ""},
		{"NoSrc", `<img alt="/photographs/">`, ""},
		{
			"InPicture", `<picture><source media="(max-width: 767px)" srcset="/photographs/b.jpg"><img src="/photographs/a.jpg"></picture>`,
			`<picture><source type="image/avif" srcset="/photographs/b.avif" media="(max-width: 767px)"><source media="(max-width: 767px)" srcset="/photographs/b.jpg">` +
				`<source type="image/avif" srcset="/photographs/a.avif"><img src="/photographs/a.jpg"></picture>`,
		},
		{"InPictureWithTypes", `<picture><source type="image/webp" srcset="/photographs/b.webp"><img src="/photographs/a.jpg"></picture>`, ""},
		{"InVideo", `<video><source src="/photographs/a.jpg"></video>`, ""},
		{
			"AfterVideo", `<video><source src="/videos/a.mp4" type="video/mp4"></video><img src="/photographs/a.jpg">`,
			`<video><source src="/videos/a.mp4" type="video/mp4"></video>` + avif + `"/photographs/a.avif"><img src="/photographs/a.jpg"></picture>`,
		},
		{"InScript", `<script>const s = '<img src="/photographs/a.jpg">'</script>`, ""},
		{"InComment", `<!-- <img src="/photographs/a.jpg"> -->`, ""},
		{"InMeta", `<meta property="og:image" content="/photographs/a.jpg">`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.want == "" {
				tt.want = tt.in
			}

			// Everything around it should be kept exactly.
			const before, after = "<!DOCTYPE html>\n<P Class=x>A &amp; b &nbsp;<br/>\n", "\n</P><a href='/photographs/a.jpg'>"

			got, err := addPicturesToHTML([]byte(before+tt.in+after), exists)
			require.NoError(t, err)
			require.Equal(t, before+tt.want+after, string(got))

			// Doing it again changes nothing.
			again, err := addPicturesToHTML(got, exists)
			require.NoError(t, err)
			require.Equal(t, string(got), string(again))
		})
	}
}

func TestImageExists(t *testing.T) {
	t.Parallel()

	c := &builder.Context{SourceDir: "."}
	require.True(t, imageExists(c, "/assets/images/themes/dead/girl.avif"))
	require.False(t, imageExists(c, "/assets/images/themes/dead/missing.avif"))
	require.False(t, imageExists(c, "/images/themes/dead/girl.avif"))
}

func TestPhotoExists(t *testing.T) { //nolint:paralleltest // uses photoPublished
	oldPublished := photoPublished
	t.Cleanup(func() { photoPublished = oldPublished })

	var (
		c   = &builder.Context{SourceDir: t.TempDir()}
		dir = filepath.Join(c.SourceDir, "content", "photographs", "atoms")
	)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "local.avif"), nil, 0o600))

	photoPublished = nil
	require.True(t, photoExists(c, "atoms/local.avif"))
	require.False(t, photoExists(c, "atoms/published.avif"))

	photoPublished = &publishedAssets{authoritative: true, files: map[string]struct{}{"atoms/published.avif": {}}}
	require.True(t, photoExists(c, "atoms/published.avif"))
	require.False(t, photoExists(c, "atoms/other.avif"))

	// Outside CI, files that are only published aren't here to be shown.
	photoPublished.authoritative = false
	require.False(t, photoExists(c, "atoms/published.avif"))
}

// Many email clients don't support AVIF or `<picture>`, so newsletters are sent
// with JPEGs, even though the same issue on the site has both.
func TestNewsletterEmailHasNoPictures(t *testing.T) { //nolint:paralleltest // uses pagesRendered
	takeRenderedPages()

	for _, path := range []string{"content/nanoglyphs/047-stainless.md", "content/passages/001-portland.md"} {
		info, _ := matchNewsletter("./" + path)
		require.NotNil(t, info)

		issue, err := newsletter.Render(filepath.Dir(path), filepath.Base(path), "https://brandur.org", true)
		require.NoError(t, err)

		var b bytes.Buffer
		require.NoError(t, NewDependencyRegistry().renderGoTemplateWriter(t.Context(), &builder.Context{Forced: true, Log: getLog()},
			info.View, &b, map[string]any{
				"InEmail": true, "Issue": issue, "Title": issue.Title, "URLPrefix": "https://brandur.org",
			}))
		require.Contains(t, b.String(), "https://brandur.org/")
		require.NotContains(t, b.String(), "<picture")
		require.NotContains(t, b.String(), ".avif")
	}

	require.Empty(t, takeRenderedPages())
}
