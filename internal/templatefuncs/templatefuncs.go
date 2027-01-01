// Package templatefuncs holds the helper functions available in the site's
// templates, both HTML and text (like the Go template step of rendering
// Markdown).
//
// `DownloadedImage` and `IncludeMarkdown` aren't here, because they record what
// they're used for, so are bound to each render instead (see renderRecorder in
// the main package). Without them, a render that isn't bound fails on using
// them rather than quietly not recording.
package templatefuncs

import (
	"bufio"
	"bytes"
	"fmt"
	"html/template"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zone lookups don't depend on the machine having a database
	"unicode"
)

// FuncMap is the helper functions available in templates. html/template's
// FuncMap is an alias of text/template's, so it works for either.
var FuncMap = template.FuncMap{
	"Downcase":                downcase,
	"Favicon":                 favicon,
	"Figure":                  Figure,
	"FigureSingle":            FigureSingle,
	"FigureSingleWithClass":   FigureSingleWithClass,
	"FormatTime":              FormatTime,
	"FormatTimeLocal":         formatTimeLocal,
	"FormatTimeLocalNumeric":  formatTimeLocalNumeric,
	"FormatTimeLocalShort":    formatTimeLocalShort,
	"HTMLSafePassThrough":     HTMLSafePassThrough,
	"ImgSrcAndAltAndClass":    ImgSrcAndAltAndClass,
	"LazyRetinaImage":         lazyRetinaImage,
	"LazyRetinaImageLightbox": lazyRetinaImageLightbox,
	"Map":                     Map,
	"MapVal":                  MapVal,
	"MapValAdd":               MapValAdd,
	"Mod":                     mod,
	"MonthName":               monthName,
	"NanoglyphSignup":         nanoglyphSignup,
	"NumberWithDelimiter":     numberWithDelimiter,
	"RomanNumeral":            RomanNumeral,
	"SmartQuotes":             SmartQuotes,
	"Sub":                     sub,
	"TimeZoneAbbr":            timeZoneAbbr,
	"To2X":                    To2X,
	"ToStars":                 toStars,
	"URLBaseExt":              urlBaseExt,
	"URLBaseFile":             urlBaseFile,
	"WorkHistoryChart":        workHistoryChart,
}

// LocalLocation is the time zone that times are shown in, like by
// FormatTimeLocal.
var LocalLocation = func() *time.Location {
	location, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(err)
	}
	return location
}()

// CollapseParagraphs strips paragraph tags out of rendered HTML. Note that it
// does not handle HTML with any attributes, so is targeted mainly for use with
// HTML generated from Markdown.
func CollapseParagraphs(s string) string {
	sCollapsed := s
	sCollapsed = strings.ReplaceAll(sCollapsed, "<p>", "")
	sCollapsed = strings.ReplaceAll(sCollapsed, "</p>", "")
	return CollapseHTML(sCollapsed)
}

// Figure wraps a number of images into a figure and assigns them a caption as
// well as alt text.
func Figure(figCaption string, imgs ...*HTMLImage) template.HTML {
	var b strings.Builder
	b.WriteString("<figure>\n")

	for _, img := range imgs {
		b.WriteString("    " + string(img.render()) + "\n")
	}

	if figCaption != "" {
		fmt.Fprintf(&b, "    <figcaption>%s</figcaption>\n", figCaption)
	}

	b.WriteString("</figure>")

	return template.HTML(b.String())
}

// FigureSingle is a shortcut for creating a simple figure with a single image
// and with an alt that matches the caption.
func FigureSingle(figCaption, src string) template.HTML {
	return Figure(figCaption, &HTMLImage{Alt: figCaption, Src: src})
}

// FigureSingleWithClass is a shortcut for creating a simple figure with a
// single image and with an alt that matches the caption, and with an HTML
// class..
func FigureSingleWithClass(figCaption, src, class string) template.HTML {
	return Figure(figCaption, &HTMLImage{Alt: figCaption, Class: class, Src: src})
}

// HTMLSafePassThrough passes a string through to the final render. This is
// especially useful for code samples that contain Go template syntax which
// shouldn't be rendered.
func HTMLSafePassThrough(s string) template.HTML {
	return template.HTML(strings.TrimSpace(s))
}

// HTMLImage is a simple struct representing an HTML image to be rendered and
// some of the attributes it might have.
type HTMLImage struct {
	Src   string
	Alt   string
	Class string
}

// htmlElementRenderer is an internal representation of an HTML element to make
// building one with a set of properties easier.
type htmlElementRenderer struct {
	Name  string
	Attrs map[string]string
}

func (r *htmlElementRenderer) render() template.HTML {
	pairs := make([]string, 0, len(r.Attrs))
	for name, val := range r.Attrs {
		pairs = append(pairs, fmt.Sprintf(`%s="%s"`, name, val))
	}

	// Sort the outgoing names so that we have something stable to test against
	sort.Strings(pairs)

	return template.HTML(fmt.Sprintf(
		`<%s %s>`,
		r.Name,
		strings.Join(pairs, " "),
	))
}

func (img *HTMLImage) render() template.HTML {
	element := htmlElementRenderer{
		Name: "img",
		Attrs: map[string]string{
			"loading": "lazy",
			"src":     img.Src,
		},
	}

	if img.Alt != "" {
		element.Attrs["alt"] = img.Alt
	}

	if ext := filepath.Ext(img.Src); ext != ".svg" {
		retinaSource := strings.TrimSuffix(img.Src, ext) + "@2x" + ext
		element.Attrs["srcset"] = fmt.Sprintf("%s 2x, %s 1x", retinaSource, img.Src)
	}

	if img.Class != "" {
		element.Attrs["class"] = img.Class
	}

	return element.render()
}

// ImgSrcAndAltAndClass makes an image with a CSS class, for Figure.
func ImgSrcAndAltAndClass(imgSrc, imgAlt, class string) *HTMLImage {
	return &HTMLImage{imgSrc, imgAlt, class}
}

// FormatTime formats time according to the given format string.
func FormatTime(t time.Time, format string) string {
	return toNonBreakingWhitespace(t.Format(format))
}

type mapVal struct {
	key string
	val any
}

func Map(vals ...*mapVal) map[string]any {
	m := make(map[string]any)

	for _, val := range vals {
		m[val.key] = val.val
	}

	return m
}

// MapVal generates a new map key/value for use with MapValAdd.
func MapVal(key string, val any) *mapVal { //nolint:revive
	return &mapVal{key, val}
}

// MapValAdd is a convenience helper for adding a new key and value to a shallow
// copy of the given map and returning it.
func MapValAdd(m map[string]any, vals ...*mapVal) map[string]any {
	mCopy := maps.Clone(m)
	if mCopy == nil {
		mCopy = make(map[string]any, len(vals))
	}

	for _, val := range vals {
		mCopy[val.key] = val.val
	}

	return mCopy
}

func RomanNumeral(num int) string {
	const maxRomanNumber int = 3999

	if num > maxRomanNumber || num < 1 {
		return strconv.Itoa(num)
	}

	conversions := []struct {
		value int
		digit string
	}{
		{1000, "M"},
		{900, "CM"},
		{500, "D"},
		{400, "CD"},
		{100, "C"},
		{90, "XC"},
		{50, "L"},
		{40, "XL"},
		{10, "X"},
		{9, "IX"},
		{5, "V"},
		{4, "IV"},
		{1, "I"},
	}

	var roman strings.Builder
	for _, conversion := range conversions {
		for num >= conversion.value {
			roman.WriteString(conversion.digit)
			num -= conversion.value
		}
	}

	return roman.String()
}

// SmartQuotes makes the straight quotes in plain text like a title curly.
// Those in backticks are left alone because they're code, and so is a double
// quote right after a digit, which is for inches (`12" MacBook`).
func SmartQuotes(s string) string {
	var (
		b      strings.Builder
		inCode bool
		prev   = ' '
	)

	for _, r := range s {
		// A quote opens at the start of a word, and otherwise closes.
		opens := unicode.IsSpace(prev) || strings.ContainsRune("([—“‘", prev)

		curly := r
		switch {
		case r == '`':
			inCode = !inCode
		case inCode:
		case r == '"' && opens:
			curly = '“'
		case r == '"' && !unicode.IsDigit(prev):
			curly = '”'
		case r == '\'' && opens:
			curly = '‘'
		case r == '\'':
			curly = '’'
		}

		b.WriteRune(curly)
		prev = curly
	}

	// An elided year ('83) gets an apostrophe rather than an opening quote.
	return elidedYearRE.ReplaceAllString(b.String(), "’$1")
}

var elidedYearRE = regexp.MustCompile(`‘(\d\ds?\b)`)

// To2X takes a 1x (standad resolution) image path and changes it to a 2x path
// by putting `@2x` into its name right before its extension.
func To2X(imagePath string) template.HTML {
	parts := strings.Split(imagePath, ".")

	if len(parts) < 2 {
		return template.HTML(imagePath)
	}

	parts[len(parts)-2] = parts[len(parts)-2] + "@2x"

	return template.HTML(strings.Join(parts, "."))
}

// Look for any whitespace between HTML tags.
var whitespaceRE = regexp.MustCompile(`>\s+<`)

// CollapseHTML removes newlines and whitespace between tags, which lets HTML
// snippets be written readably as constants, but fit more nicely into rendered
// markup.
func CollapseHTML(html string) string {
	html = strings.ReplaceAll(html, "\n", "")
	html = whitespaceRE.ReplaceAllString(html, "><")
	html = strings.TrimSpace(html)
	return html
}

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
	return toNonBreakingWhitespace(t.In(LocalLocation).Format("January 2, 2006"))
}

// Like formatTimeLocal, but in numbers from largest to smallest, as dates are
// written in Japan, like "2026.12.28".
func formatTimeLocalNumeric(t time.Time) string {
	return t.In(LocalLocation).Format("2006.01.02")
}

// Like formatTimeLocal, but with a short month, like "Dec 28, 2026".
func formatTimeLocalShort(t time.Time) string {
	return toNonBreakingWhitespace(t.In(LocalLocation).Format("Jan 2, 2006"))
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
	slug = url.QueryEscape(slug)
	fullPath := path + slug + ext
	fullPathRetina := path + slug + "@2x" + ext

	code := fmt.Sprintf(`<img src="%s" srcset="%s 2x, %s 1x" loading="lazy">`,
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

func sub(i, j int) int {
	return i - j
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
