package stemplate

import (
	"testing"
	"time"

	assert "github.com/stretchr/testify/require"

	_ "github.com/brandur/sorg/modules/stesting"
)

var testTime time.Time

func init() {
	const longForm = "2006/01/02 15:04"
	var err error
	testTime, err = time.Parse(longForm, "2016/07/03 12:34")
	if err != nil {
		panic(err)
	}
}

func TestDowncase(t *testing.T) {
	assert.Equal(t, "hello", downcase("HeLlO"))
}

func TestFavicon(t *testing.T) {
	s := favicon("custom", "png")
	assert.Contains(t, s,
		`<link rel="shortcut icon" type="image/png" sizes="192x192" href="/assets/images/favicon/custom-192.png">`)
}

func TestFormatTimeWithMinute(t *testing.T) {
	assert.Equal(t, "July 3, 2016 12:34", formatTimeWithMinute(testTime))
}

func TestFormatTimeYearMonth(t *testing.T) {
	assert.Equal(t, "July 2016", formatTimeYearMonth(testTime))
}

func TestInKM(t *testing.T) {
	assert.Equal(t, 2.342, inKM(2342.0)) //nolint:testifylint
}

func TestLazyRetinaImage(t *testing.T) {
	assert.Equal(t,
		`<img src="/photographs/other/001.jpg" `+
			`data-srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy">`,
		string(lazyRetinaImage("/photographs/other/", "001", ".jpg")),
	)
}

func TestLazyRetinaImageLightbox(t *testing.T) {
	assert.Equal(t,
		`<a href="/photographs/other/001@2x.jpg">`+
			`<img src="/photographs/other/001.jpg" `+
			`data-srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "")),
	)

	// Portrait
	assert.Equal(t,
		`<a href="/photographs/other/001@2x.jpg">`+
			`<img src="/photographs/other/001.jpg" `+
			`data-srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "")),
	)

	// Link override
	assert.Equal(t,
		`<a href="/photographs/other/001">`+
			`<img src="/photographs/other/001.jpg" `+
			`data-srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x" loading="lazy"></a>`,
		string(lazyRetinaImageLightbox("/photographs/other/", "001", ".jpg", "/photographs/other/001")),
	)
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

func TestPace(t *testing.T) {
	d := 60 * time.Second

	// Easiest case: 1000 m ran in 60 seconds which is 1:00 per km.
	assert.Equal(t, "1:00", pace(1000.0, d))

	// Fast: 2000 m ran in 60 seconds which is 0:30 per km.
	assert.Equal(t, "0:30", pace(2000.0, d))

	// Slow: 133 m ran in 60 seconds which is 7:31 per km.
	assert.Equal(t, "7:31", pace(133.0, d))
}

func TestRetinaImageAlt(t *testing.T) {
	assert.Equal(t,
		`<img alt="alt text" loading="lazy" src="/photographs/other/001.jpg" `+
			`srcset="/photographs/other/001@2x.jpg 2x, /photographs/other/001.jpg 1x">`,
		string(RetinaImageAlt("/photographs/other/001.jpg", "alt text")),
	)
}

func TestRound(t *testing.T) {
	assert.Equal(t, 0.0, round(0.2)) //nolint:testifylint
	assert.Equal(t, 1.0, round(0.8)) //nolint:testifylint
	assert.Equal(t, 1.0, round(0.5)) //nolint:testifylint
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
