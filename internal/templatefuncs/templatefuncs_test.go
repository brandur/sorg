package templatefuncs

import (
	"html/template"
	"strings"
	"testing"
	"time"

	assert "github.com/stretchr/testify/require"

	_ "github.com/brandur/sorg/internal/testutil"
)

var testTime = time.Date(2016, 7, 3, 12, 34, 0, 0, time.UTC)

func TestCollapseHTML(t *testing.T) {
	assert.Equal(t, "<p><strong>strong</strong></p>", CollapseHTML(`
<p>
  <strong>strong</strong>
</p>`))
}

func TestCollapseParagraphs(t *testing.T) {
	assert.Equal(t, "<strong>strong</strong>", CollapseParagraphs(`
<p>
  <strong>strong</strong>
</p>
<p>
</p>`))
}

func TestDowncase(t *testing.T) {
	assert.Equal(t, "hello", downcase("HeLlO"))
}

func TestFavicon(t *testing.T) {
	s := favicon("custom", "png")
	assert.Contains(t, s,
		`<link rel="shortcut icon" type="image/png" sizes="192x192" href="/assets/images/favicon/custom-192.png">`)
}

func TestFigure(t *testing.T) {
	t.Run("SingleImage", func(t *testing.T) {
		assert.Equal(
			t,
			strings.TrimSpace(`
<figure>
    <img alt="alt" loading="lazy" src="src" srcset="src@2x 2x, src 1x">
    <figcaption>caption</figcaption>
</figure>
			`),
			string(Figure("caption", &HTMLImage{Src: "src", Alt: "alt"})),
		)
	})

	t.Run("MultipleImages", func(t *testing.T) {
		assert.Equal(
			t,
			strings.TrimSpace(`
<figure>
    <img alt="alt0" loading="lazy" src="src0" srcset="src0@2x 2x, src0 1x">
    <img alt="alt1" loading="lazy" src="src1" srcset="src1@2x 2x, src1 1x">
    <img alt="alt2" loading="lazy" src="src2" srcset="src2@2x 2x, src2 1x">
    <figcaption>caption</figcaption>
</figure>
			`),
			string(Figure(
				"caption",
				&HTMLImage{Src: "src0", Alt: "alt0"},
				&HTMLImage{Src: "src1", Alt: "alt1"},
				&HTMLImage{Src: "src2", Alt: "alt2"},
			)),
		)
	})
	t.Run("NoCaption", func(t *testing.T) {
		assert.Equal(
			t,
			strings.TrimSpace(`
<figure>
    <img loading="lazy" src="src" srcset="src@2x 2x, src 1x">
</figure>
			`),
			string(Figure("", &HTMLImage{Src: "src"})),
		)
	})
}

func TestFormatTime(t *testing.T) {
	assert.Equal(t, "July 3, 2016 12:34", FormatTime(testTime, "January 2, 2006 15:04"))
}

func TestFormatTimeLocalShort(t *testing.T) {
	// Still the day before in local time.
	assert.Equal(t, "Dec\u00a028,\u00a02026", formatTimeLocalShort(time.Date(2026, 12, 29, 6, 3, 48, 0, time.UTC)))
}

func TestHTMLImageRender(t *testing.T) {
	t.Run("Basic", func(t *testing.T) {
		img := HTMLImage{Src: "src", Alt: "alt"}
		assert.Equal(
			t,
			`<img alt="alt" loading="lazy" src="src" srcset="src@2x 2x, src 1x">`,
			string(img.render()),
		)
	})

	t.Run("NoSrcsetForSVG", func(t *testing.T) {
		img := HTMLImage{Src: "src.svg", Alt: "alt"}
		assert.Equal(
			t,
			`<img alt="alt" loading="lazy" src="src.svg">`,
			string(img.render()),
		)
	})

	t.Run("WithClass", func(t *testing.T) {
		img := HTMLImage{Src: "src", Alt: "alt", Class: "class"}
		assert.Equal(
			t,
			`<img alt="alt" class="class" loading="lazy" src="src" srcset="src@2x 2x, src 1x">`,
			string(img.render()),
		)
	})
}

func TestHTMLSafePassThrough(t *testing.T) {
	assert.Equal(t, `{{print "x"}}`, string(HTMLSafePassThrough(`{{print "x"}}`)))
}

func TestImgSrcAndAltAndClass(t *testing.T) {
	assert.Equal(
		t,
		HTMLImage{Src: "src", Alt: "alt", Class: "class"},
		*ImgSrcAndAltAndClass("src", "alt", "class"),
	)
}

func TestLazyRetinaImage(t *testing.T) {
	assert.Equal(t,
		`<img src="/photographs/other/001.jpg" `+
			`srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy">`,
		string(lazyRetinaImage("/photographs/other/", "001", ".jpg")),
	)
}

func TestLazyRetinaImageLightbox(t *testing.T) {
	assert.Equal(t,
		`<a href="/photographs/other/001@2x.jpg">`+
			`<img src="/photographs/other/001.jpg" `+
			`srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "")),
	)

	// Portrait
	assert.Equal(t,
		`<a href="/photographs/other/001@2x.jpg">`+
			`<img src="/photographs/other/001.jpg" `+
			`srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "")),
	)

	// Link override
	assert.Equal(t,
		`<a href="/photographs/other/001">`+
			`<img src="/photographs/other/001.jpg" `+
			`srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "/photographs/other/001")),
	)
}

func TestMap(t *testing.T) {
	m := Map(MapVal("New", 456))
	assert.Contains(t, m, "New")
}

func TestMapValAdd(t *testing.T) {
	m := map[string]any{
		"Preexisting": 123,
	}

	newM := MapValAdd(m, MapVal("New", 456))

	assert.Contains(t, newM, "Preexisting")
	assert.Contains(t, newM, "New")

	assert.Contains(t, m, "Preexisting")
	assert.NotContains(t, m, "New")
}

func TestMod(t *testing.T) {
	assert.Equal(t, 0, mod(2, 2))
	assert.Equal(t, 1, mod(3, 2))
}

func TestMonthName(t *testing.T) {
	assert.Equal(t, "July", monthName(time.July))
}

func TestNanoglyphSignup(t *testing.T) {
	t.Run("InEmail", func(t *testing.T) {
		str := nanoglyphSignup(true)
		assert.Empty(t, string(str))
	})

	t.Run("NotEmail", func(t *testing.T) {
		str := nanoglyphSignup(false)
		assert.Contains(t, str, "<form")
	})
}

func TestNumberWithDelimiter(t *testing.T) {
	assert.Equal(t, "123", numberWithDelimiter(',', 123))
	assert.Equal(t, "1,234", numberWithDelimiter(',', 1234))
	assert.Equal(t, "12,345", numberWithDelimiter(',', 12345))
	assert.Equal(t, "123,456", numberWithDelimiter(',', 123456))
	assert.Equal(t, "1,234,567", numberWithDelimiter(',', 1234567))
}

func TestRomanNumeral(t *testing.T) {
	assert.Equal(t, "I", RomanNumeral(1))
	assert.Equal(t, "II", RomanNumeral(2))
	assert.Equal(t, "III", RomanNumeral(3))
	assert.Equal(t, "IV", RomanNumeral(4))
	assert.Equal(t, "V", RomanNumeral(5))
	assert.Equal(t, "VI", RomanNumeral(6))
	assert.Equal(t, "VII", RomanNumeral(7))
	assert.Equal(t, "VIII", RomanNumeral(8))
	assert.Equal(t, "IX", RomanNumeral(9))
	assert.Equal(t, "X", RomanNumeral(10))
	assert.Equal(t, "XI", RomanNumeral(11))
	assert.Equal(t, "XII", RomanNumeral(12))
	assert.Equal(t, "XIII", RomanNumeral(13))
	assert.Equal(t, "XIV", RomanNumeral(14))
	assert.Equal(t, "XV", RomanNumeral(15))
	assert.Equal(t, "XVI", RomanNumeral(16))
	assert.Equal(t, "XVII", RomanNumeral(17))
	assert.Equal(t, "XVIII", RomanNumeral(18))
	assert.Equal(t, "XIX", RomanNumeral(19))
	assert.Equal(t, "XX", RomanNumeral(20))
	assert.Equal(t, "XXI", RomanNumeral(21))
	assert.Equal(t, "XL", RomanNumeral(40))
	assert.Equal(t, "L", RomanNumeral(50))
	assert.Equal(t, "LX", RomanNumeral(60))
	assert.Equal(t, "LXI", RomanNumeral(61))
	assert.Equal(t, "XC", RomanNumeral(90))
	assert.Equal(t, "C", RomanNumeral(100))
	assert.Equal(t, "CD", RomanNumeral(400))
	assert.Equal(t, "D", RomanNumeral(500))
	assert.Equal(t, "CM", RomanNumeral(900))
	assert.Equal(t, "M", RomanNumeral(1000))
	assert.Equal(t, "MCMXCIX", RomanNumeral(1999))
	assert.Equal(t, "MMMCMXCIX", RomanNumeral(3999))

	// Out of range
	assert.Equal(t, "0", RomanNumeral(0))
	assert.Equal(t, "4000", RomanNumeral(4000))
}

func TestTimeZoneAbbr(t *testing.T) {
	at := func(value string) time.Time {
		parsed, err := time.Parse(time.RFC3339, value)
		assert.NoError(t, err)
		return parsed
	}

	// US zones, in and out of daylight saving.
	assert.Equal(t, "CST", timeZoneAbbr(at("2026-12-19T09:28:00-06:00")))
	assert.Equal(t, "CDT", timeZoneAbbr(at("2026-07-04T09:28:00-05:00")))
	assert.Equal(t, "EST", timeZoneAbbr(at("2026-12-18T10:52:00-05:00")))
	assert.Equal(t, "EDT", timeZoneAbbr(at("2026-07-04T09:28:00-04:00")))
	assert.Equal(t, "MDT", timeZoneAbbr(at("2026-07-04T09:28:00-06:00")))
	assert.Equal(t, "PST", timeZoneAbbr(at("2021-01-04T09:28:00-08:00")))
	assert.Equal(t, "PDT", timeZoneAbbr(at("2021-07-04T09:28:00-07:00")))

	// European zones.
	assert.Equal(t, "BST", timeZoneAbbr(at("2023-05-10T09:28:00+01:00")))
	assert.Equal(t, "CEST", timeZoneAbbr(at("2024-05-10T09:28:00+02:00")))
	assert.Equal(t, "EEST", timeZoneAbbr(at("2025-06-10T09:28:00+03:00")))

	// Elsewhere, an offset.
	assert.Equal(t, "UTC+8", timeZoneAbbr(at("2026-09-10T09:28:00+08:00")))
	assert.Equal(t, "UTC+12", timeZoneAbbr(at("2024-03-10T09:28:00+12:00")))
	assert.Equal(t, "UTC+5:30", timeZoneAbbr(at("2024-03-10T09:28:00+05:30")))
	assert.Equal(t, "GMT", timeZoneAbbr(at("2024-03-10T09:28:00Z"))) // London in winter
}

func TestSmartQuotes(t *testing.T) {
	assert.Equal(t, "It’s time", SmartQuotes("It's time"))
	assert.Equal(t, "“Somewhere” (2010) review", SmartQuotes(`"Somewhere" (2010) review`))
	assert.Equal(t, "Why does it sound like “wa”?", SmartQuotes(`Why does it sound like "wa"?`))
	assert.Equal(t, "A ‘quoted’ word", SmartQuotes("A 'quoted' word"))
	assert.Equal(t, "Spring ’83", SmartQuotes("Spring '83"))
	assert.Equal(t, `Notes on the new 12" MacBook`, SmartQuotes(`Notes on the new 12" MacBook`))
	assert.Equal(t, "Go’s `'a' + \"b\"`", SmartQuotes("Go's `'a' + \"b\"`"))
}

func TestTo2X(t *testing.T) {
	assert.Equal(t, template.HTML("/path/image@2x.jpg"), To2X("/path/image.jpg"))
	assert.Equal(t, template.HTML("/path/image@2x.png"), To2X("/path/image.png"))
	assert.Equal(t, template.HTML("image@2x.jpg"), To2X("image.jpg"))
	assert.Equal(t, template.HTML("image"), To2X("image"))
	assert.Equal(t, template.HTML("photos/reddit/rd_xxx_01/11%20-%20t9kxD78@2x.jpg"),
		To2X("photos/reddit/rd_xxx_01/11%20-%20t9kxD78.jpg"))
}

func TestToStars(t *testing.T) {
	assert.Empty(t, toStars(0))
	assert.Equal(t, "★ ", toStars(1))
	assert.Equal(t, "★ ★ ★ ★ ★ ", toStars(5))
}

func TestURLBaseExt(t *testing.T) {
	assert.Empty(t, urlBaseExt("https://example.com/video"))
	assert.Equal(t, "jpg", urlBaseExt("https://example.com/image.JPG"))
	assert.Equal(t, "mp4", urlBaseExt("https://example.com/video.mp4"))
	assert.Equal(t, "webm", urlBaseExt("https://example.com/video.webm"))
}

func TestURLBaseFile(t *testing.T) {
	assert.Equal(t, "video", urlBaseFile("https://example.com/video"))
	assert.Equal(t, "image.JPG", urlBaseFile("https://example.com/image.JPG"))
	assert.Equal(t, "video.mp4", urlBaseFile("https://example.com/video.mp4"))
	assert.Equal(t, "video.webm", urlBaseFile("https://example.com/video.webm"))
}
