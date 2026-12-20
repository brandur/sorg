package stemplate

import (
	"bufio"
	"bytes"
	"fmt"
	"html/template"
	"math"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zone lookups don't depend on the machine having a database

	"github.com/brandur/modulir/modules/mtemplate"
)

// FuncMap is a set of helper functions to make available in templates for the
// project.
var FuncMap = template.FuncMap{
	"Downcase":                downcase,
	"Favicon":                 favicon,
	"FormatTimeLocal":         formatTimeLocal,
	"FormatTimeWithMinute":    formatTimeWithMinute,
	"FormatTimeYearMonth":     formatTimeYearMonth,
	"InKM":                    inKM,
	"LazyRetinaImage":         lazyRetinaImage,
	"LazyRetinaImageLightbox": lazyRetinaImageLightbox,
	"Mod":                     mod,
	"MonthName":               monthName,
	"NanoglyphSignup":         nanoglyphSignup,
	"NumberWithDelimiter":     numberWithDelimiter,
	"Pace":                    pace,
	"RandIntN":                rand.IntN,
	"RenderPublishingInfo":    renderPublishingInfo,
	"RetinaImageAlt":          RetinaImageAlt,
	"Sub":                     sub,
	"ToStars":                 toStars,
	"TimeInLocal":             timeInLocal,
	"TimeZoneAbbr":            timeZoneAbbr,
	"URLBaseExt":              urlBaseExt,
	"URLBaseFile":             urlBaseFile,
	"WorkHistoryChart":        workHistoryChart,
}

// LocalLocation is the location to show times in which use FormatTimeLocal.
var LocalLocation *time.Location

func downcase(s string) string {
	return strings.ToLower(s)
}

func favicon(name, ext string) template.HTML {
	var b strings.Builder

	for _, size := range []int{32, 128, 152, 167, 180, 192, 256} {
		fmt.Fprintf(
			&b,
			`<link rel="shortcut icon" type="image/%s" sizes="%dx%d" href="/assets/images/favicon/%s-%d.%s">`,
			ext, size, size, name, size, ext,
		)
		fmt.Fprint(&b, "\n")
	}

	fmt.Fprint(&b, "\n")

	return template.HTML(b.String())
}

func formatTimeLocal(t time.Time) string {
	if LocalLocation == nil {
		panic("stemplate.LocalLocation must be set")
	}

	return toNonBreakingWhitespace(t.In(LocalLocation).Format("January 2, 2006"))
}

func formatTimeYearMonth(t time.Time) string {
	return toNonBreakingWhitespace(t.Format("January 2006"))
}

func formatTimeWithMinute(t time.Time) string {
	return toNonBreakingWhitespace(t.Format("January 2, 2006 15:04"))
}

// Produces a retina-compatible photograph that's lazy loaded. Largely used for
// the photographs and sequences sets.
func lazyRetinaImage(path, slug, ext string) template.HTML {
	return lazyRetinaImageLightboxMaybe(path, slug, ext, "", false)
}

// Same as the above, but also allows the image to be clicked to get a
// lightbox.
func lazyRetinaImageLightbox(path, slug, ext string, linkOverride string) template.HTML {
	return lazyRetinaImageLightboxMaybe(path, slug, ext, linkOverride, true)
}

func lazyRetinaImageLightboxMaybe(path, slug, ext string, linkOverride string,
	lightbox bool,
) template.HTML {
	slug = mtemplate.QueryEscape(slug)
	fullPath := path + slug + ext
	fullPathRetina := path + slug + "@2x" + ext

	code := fmt.Sprintf(`<img src="%s" data-srcset="%s 2x, %s 1x" loading="lazy">`,
		fullPath, fullPathRetina, fullPath)

	if lightbox {
		if linkOverride == "" {
			linkOverride = fullPathRetina
		}

		code = fmt.Sprintf(`<a href="%s">%s</a>`, linkOverride, code)
	}

	return template.HTML(code)
}

// This is a little tricky, but converts normal spaces to non-breaking spaces
// so that we can guarantee that certain strings will appear entirely on the
// same line. This is useful for a star count for example, because it's easy to
// misread a rating if it's broken up. See here for details:
//
// https://github.com/brandur/sorg/pull/60
func toNonBreakingWhitespace(str string) string {
	return strings.ReplaceAll(str, " ", " ")
}

func inKM(m float64) float64 {
	return m / 1000.0
}

func mod(i, j int) int {
	return i % j
}

func monthName(m time.Month) string {
	return m.String()
}

func nanoglyphSignup(inEmail bool) template.HTML {
	if inEmail {
		return template.HTML("")
	}

	const tmplFile = "./views/_nanoglyphs_signup.tmpl.html"
	tmplData, err := os.ReadFile(tmplFile)
	if err != nil {
		panic(err)
	}

	tmpl, err := template.New(tmplFile).Parse(string(tmplData))
	if err != nil {
		panic(err)
	}

	var b bytes.Buffer
	writer := bufio.NewWriter(&b)

	err = tmpl.Execute(writer, nil)
	if err != nil {
		panic(err)
	}

	subscribeText := `<p id="subscribe-encouragement">This post was originally broadcast in email form. ` +
		`Can I interest you in seeing more like it? <em>Nanoglyph</em> is never sent more than once a week.</p>`

	writer.Flush()
	return template.HTML(subscribeText + b.String())
}

// Changes a number to a string and uses a separator for groups of three
// digits. For example, 1000 changes to "1,000".
func numberWithDelimiter(sep rune, n int) string {
	s := strconv.Itoa(n)

	startOffset := 0
	var buff bytes.Buffer

	if n < 0 {
		startOffset = 1
		buff.WriteByte('-')
	}

	l := len(s)

	commaIndex := 3 - ((l - startOffset) % 3)

	if commaIndex == 3 {
		commaIndex = 0
	}

	for i := startOffset; i < l; i++ {
		if commaIndex == 3 {
			buff.WriteRune(sep)
			commaIndex = 0
		}
		commaIndex++

		buff.WriteByte(s[i])
	}

	return buff.String()
}

// pace calculates the pace of a run in time per kilometer. This comes out as a
// "clock" time like 4:52 which translates to "4 minutes and 52 seconds" per
// kilometer.
func pace(distance float64, duration time.Duration) string {
	speed := duration.Seconds() / inKM(distance)
	minutes := int64(speed / 60.0)
	seconds := int64(speed) % 60
	return fmt.Sprintf("%v:%02d", minutes, seconds)
}

func renderPublishingInfo(info map[string]string) template.HTML {
	s := ""

	var infoSB strings.Builder
	for k, v := range info {
		fmt.Fprintf(&infoSB, "<p><strong>%s</strong><br>%s</p>", k, v)
	}
	s += infoSB.String()

	return template.HTML(s)
}

// RetinaImageAlt is a shortcut for creating an image with
// `mtemplate.ImgAndAlt` and rendering it with `mteplate.RenderHTML`. This is
// mostly for backwards compatibility as the interface was changed around a
// bit.
func RetinaImageAlt(src, alt string) template.HTML {
	return mtemplate.HTMLRender(
		mtemplate.ImgSrcAndAlt(src, alt),
	)
}

// There is no "round" function built into Go :/.
func round(f float64) float64 {
	return math.Floor(f + .5)
}

func sub(i, j int) int {
	return i - j
}

func timeInLocal(t time.Time) time.Time {
	return t.In(LocalLocation)
}

func toStars(n int) string {
	var starsSB strings.Builder
	for range n {
		starsSB.WriteString("★ ")
	}
	return toNonBreakingWhitespace(starsSB.String())
}

// Gets the extension of a file at a URL. Also downcases said extension.
// Extension is returned _without_ a dot unlike `filepath.Ext`.
func urlBaseExt(urlStr string) string {
	u, err := url.Parse(urlStr)
	if err != nil {
		panic(err)
	}

	ext := filepath.Ext(u.Path)
	if len(ext) > 0 {
		return strings.ToLower(ext[1:])
	}
	return ""
}

func urlBaseFile(urlStr string) string {
	u, err := url.Parse(urlStr)
	if err != nil {
		panic(err)
	}

	return filepath.Base(u.Path)
}

// abbrZones are zones that might explain a time's UTC offset, in order of
// preference. At any given moment, the US zones all have different offsets
// from each other, as do the European ones, so an offset picks out at most
// one zone of each group, along with whether daylight saving was in effect.
var abbrZones = func() []*time.Location {
	names := []string{
		"America/Los_Angeles",
		"America/Denver",
		"America/Chicago",
		"America/New_York",
		"Europe/London",
		"Europe/Berlin",
		"Europe/Athens",
	}

	zones := make([]*time.Location, len(names))
	for i, name := range names {
		zone, err := time.LoadLocation(name)
		if err != nil {
			panic(err)
		}
		zones[i] = zone
	}
	return zones
}()

// timeZoneAbbr returns an abbreviation for the time zone a time was in, like
// "CST" or "PDT", based on its UTC offset and date. Times with an offset that
// doesn't match a US or European zone at that moment get one like "UTC+8",
// since abbreviations elsewhere are often ambiguous.
func timeZoneAbbr(t time.Time) string {
	_, offset := t.Zone()

	for _, zone := range abbrZones {
		if abbr, zoneOffset := t.In(zone).Zone(); zoneOffset == offset {
			return abbr
		}
	}

	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}

	hours, minutes := offset/3600, offset%3600/60
	if minutes != 0 {
		return fmt.Sprintf("UTC%s%d:%02d", sign, hours, minutes)
	}
	return fmt.Sprintf("UTC%s%d", sign, hours)
}
