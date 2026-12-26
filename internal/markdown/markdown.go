// Package markdown renders Markdown to HTML, with extras like footnotes,
// header links, and Go template helpers (see templatefuncs).
package markdown

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer/html"

	"github.com/brandur/sorg/internal/templatefuncs"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Public
//
//
//
//////////////////////////////////////////////////////////////////////////////

// RenderOptions describes a rendering operation to be customized.
type RenderOptions struct {
	// FuncMap is a set of helper functions available to Go templates in this
	// render only, in addition to templatefuncs.FuncMap (and overriding
	// any with the same name). Lets helpers be bound to state for a single
	// render, like a list of what it used, instead of carrying that state in
	// template data.
	FuncMap template.FuncMap

	// AbsoluteURL is the absolute URL of the final site. If set, the Markdown
	// renderer replaces the sources of any images or links that pointed to
	// relative URLs with absolute URLs.
	AbsoluteURL string

	// NoFollow adds `rel="nofollow"` to any external links.
	NoFollow bool

	// NoFootnoteLinks disables linking to and from footnotes.
	NoFootnoteLinks bool

	// NoHeaderLinks disables automatic permalinks on headers.
	NoHeaderLinks bool

	// NoRetina disables the Retina.JS rendering attributes.
	NoRetina bool

	// TemplateData is data injected while rendering Go templates.
	TemplateData any
}

// RenderPlain renders Markdown to HTML without any of Render's extensions,
// for short snippets like descriptions and reviews.
func RenderPlain(source string) string {
	s, err := renderGoldmark(source)
	if err != nil {
		// Goldmark only errors when writing fails, which a buffer never does.
		panic(err)
	}
	return s
}

// UnhighlightedLength returns the length of RenderPlain's HTML for source
// without the markup that syntax highlighting adds, for length limits that it
// shouldn't count against.
func UnhighlightedLength(source string) int {
	s, err := renderGoldmarkWith(goldmarkRendererUnhighlighted, source)
	if err != nil {
		// Goldmark only errors when writing fails, which a buffer never does.
		panic(err)
	}
	return len(s)
}

// Render a Markdown string to HTML while applying all custom project-specific
// filters including footnotes and stable header links.
func Render(s string, options *RenderOptions) (string, error) {
	var err error
	for _, f := range renderStack {
		s, err = f(s, options)
		if err != nil {
			return "", err
		}
	}
	return s, nil
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private
//
//
//
//////////////////////////////////////////////////////////////////////////////

// renderStack is the full set of functions that we'll run on an input string
// to get our fully rendered Markdown. This includes the rendering itself, but
// also a number of custom transformation options.
var renderStack = []func(string, *RenderOptions) (string, error){
	//
	// Pre-transformation functions
	//

	transformGoTemplate,
	transformHeaders,

	// DEPRECATED: Use Go template helpers instead.
	transformFigures,

	// The actual Markdown rendering
	func(source string, options *RenderOptions) (string, error) {
		if options != nil && options.NoFootnoteLinks {
			return renderGoldmarkWith(goldmarkRendererNoFootnoteLinks, source)
		}
		return renderGoldmark(source)
	},

	//
	// Post-transformation functions
	//

	// Should come before `transformImagesAndLinksToAbsoluteURLs` so that
	// relative links that are later converted to absolute aren't tagged with
	// `rel="nofollow"`.
	transformLinksToNoFollow,

	transformImagesAndLinksToAbsoluteURLs,
	transformImagesToRetina,
}

// goldmarkParser parses CommonMark with GitHub-flavored extensions (tables,
// strikethrough, and links from bare URLs), definition lists, and typographic
// quotes and dashes. It's safe for concurrent use.
var goldmarkParser = parser.New(parser.WithExtensions(
	extension.NewTableParser(),
	extension.NewStrikethroughParser(),
	extension.NewLinkifyParser(),
	extension.NewDefinitionListParser(),
	extension.NewFootnoteParser(),
	// `<<` and `>>` stay as they are, because content uses them for things
	// like "much less than" rather than guillemets. An empty substitution
	// turns one off.
	extension.NewTypographerParser(extension.WithTypographicSubstitutions(map[extension.TypographicPunctuation]string{
		extension.LeftAngleQuote:  "",
		extension.RightAngleQuote: "",
	})),
))

// goldmarkRenderer renders what goldmarkParser parses. Raw HTML is passed
// through, because content is full of it.
var goldmarkRenderer = html.New(goldmarkRendererOptions(&footnoteRenderer{}, &syntaxRenderer{})...)

// goldmarkRendererNoFootnoteLinks is goldmarkRenderer without links between
// footnotes and their references, for email.
var goldmarkRendererNoFootnoteLinks = html.New(goldmarkRendererOptions(&footnoteRenderer{noLinks: true}, &syntaxRenderer{})...)

// goldmarkRendererUnhighlighted is goldmarkRenderer without syntax
// highlighting, for UnhighlightedLength.
var goldmarkRendererUnhighlighted = html.New(goldmarkRendererOptions(&footnoteRenderer{})...)

func goldmarkRendererOptions(extensions ...html.Extension) []html.Option {
	return []html.Option{
		html.WithUnsafe(),
		html.WithXHTML(),
		html.WithExtensions(
			extension.NewTableHTMLRenderer(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
			extension.NewStrikethroughHTMLRenderer(),
			extension.NewDefinitionListHTMLRenderer(),
		),
		html.WithExtensions(extensions...),
	}
}

func renderGoldmark(source string) (string, error) {
	return renderGoldmarkWith(goldmarkRenderer, source)
}

func renderGoldmarkWith(r html.Renderer, source string) (string, error) {
	var b bytes.Buffer
	doc := goldmarkParser.ParseStringSource(source)
	if err := r.RenderStringSource(&b, source, doc); err != nil {
		return "", fmt.Errorf("error rendering Markdown: %w", err)
	}
	return b.String(), nil
}

const figureHTML = `
<figure>
  <p><a href="%s"><img src="%s" class="overflowing"></a></p>
  <figcaption>%s</figcaption>
</figure>
`

var figureRE = regexp.MustCompile(`!fig src="(.*)" caption="(.*)"`)

func transformFigures(source string, _ *RenderOptions) (string, error) {
	return figureRE.ReplaceAllStringFunc(source, func(figure string) string {
		matches := figureRE.FindStringSubmatch(figure)
		src := matches[1]

		link := src
		extension := filepath.Ext(link)
		if extension != "" && extension != ".svg" {
			link = link[0:len(src)-len(extension)] + "@2x" + extension
		}

		// This is a really ugly hack in that it relies on the regex above
		// being greedy about quotes, but meh, I'll make it better when there's
		// a good reason to.
		caption := strings.ReplaceAll(matches[2], `\"`, `"`)

		return fmt.Sprintf(figureHTML, link, src, caption)
	}), nil
}

// Note that this should come early as we currently rely on a later step to
// give images a retina srcset.
func transformGoTemplate(source string, options *RenderOptions) (string, error) {
	// Skip this step if it doesn't look like there's any Go template code
	// contained in the source. (This may be a premature optimization.)
	if !strings.Contains(source, "{{") {
		return source, nil
	}

	tmpl := template.New("markdown").Funcs(templatefuncs.FuncMap)
	if options != nil && options.FuncMap != nil {
		tmpl = tmpl.Funcs(options.FuncMap)
	}

	tmpl, err := tmpl.Parse(source)
	if err != nil {
		return "", fmt.Errorf("error parsing template: %w", err)
	}

	var templateData any
	if options != nil {
		templateData = options.TemplateData
	}

	// Run the template to verify the output.
	var b bytes.Buffer
	err = tmpl.Execute(&b, templateData)
	if err != nil {
		return "", fmt.Errorf("error executing template: %w", err)
	}

	// fmt.Printf("output in = %v ...\n", b.String())
	return b.String(), nil
}

const headerHTML = `
<h%v id="%s" class="link">
	<a href="#%s">%s</a>
</h%v>
`

const headerHTMLNoLink = `
<h%v>%s</h%v>
`

// Matches one of the following:
//
//	# header
//	# header (#header-id)
//
// For now, only match ## or more so as to remove code comments from
// matches. We need a better way of doing that though.
var headerRE = regexp.MustCompile(`(?m:^(#{2,})\s+(.*?)(\s+\(#(.*)\))?$)`)

func transformHeaders(source string, options *RenderOptions) (string, error) {
	headerNum := 0

	// Tracks previously assigned headers so that we can detect duplicates.
	headers := make(map[string]int)

	source = headerRE.ReplaceAllStringFunc(source, func(header string) string {
		matches := headerRE.FindStringSubmatch(header)

		var (
			level = len(matches[1])
			title = matches[2]
			id    = matches[4]
		)

		var newID string

		if id == "" {
			// Header with no name, assign a prefixed number.
			newID = fmt.Sprintf("section-%v", headerNum)
		} else {
			occurrence, ok := headers[id]

			if ok {
				// Give duplicate IDs a suffix.
				newID = fmt.Sprintf("%s-%d", id, occurrence)
				headers[id]++
			} else {
				// Otherwise this is the first such ID we've seen.
				newID = id
				headers[id] = 1
			}
		}

		headerNum++

		// Replace the Markdown header with HTML equivalent.
		if options != nil && options.NoHeaderLinks {
			return templatefuncs.CollapseHTML(fmt.Sprintf(headerHTMLNoLink, level, title, level))
		}

		return templatefuncs.CollapseHTML(fmt.Sprintf(headerHTML, level, newID, newID, title, level))
	})

	return source, nil
}

var imageRE = regexp.MustCompile(`<img src="([^"]+)"([^>]*)`)

func transformImagesToRetina(source string, options *RenderOptions) (string, error) {
	if options != nil && options.NoRetina {
		return source, nil
	}

	// The basic idea here is that we give every image a `srcset` that includes
	// 2x so that browsers will replace it with a retina version.
	return imageRE.ReplaceAllStringFunc(source, func(img string) string {
		matches := imageRE.FindStringSubmatch(img)

		// SVGs are resolution-agnostic and don't need replacing.
		if filepath.Ext(matches[1]) == ".svg" {
			return fmt.Sprintf(`<img src="%s"%s`, matches[1], matches[2])
		}

		// If the image already has a srcset, do nothing.
		if strings.Contains(matches[2], "srcset") {
			return fmt.Sprintf(`<img src="%s"%s`, matches[1], matches[2])
		}

		return fmt.Sprintf(`<img src="%s" srcset="%s 2x, %s 1x"%s`,
			matches[1],
			templatefuncs.To2X(matches[1]),
			matches[1],
			matches[2],
		)
	}), nil
}

var relativeImageRE = regexp.MustCompile(`<img src="/`)

var relativeLinkRE = regexp.MustCompile(`<a href="/`)

func transformImagesAndLinksToAbsoluteURLs(source string, options *RenderOptions) (string, error) {
	if options == nil || options.AbsoluteURL == "" {
		return source, nil
	}

	source = relativeImageRE.ReplaceAllString(source, `<img src="`+options.AbsoluteURL+`/`)

	source = relativeLinkRE.ReplaceAllString(source, `<a href="`+options.AbsoluteURL+`/`)

	return source, nil
}

var absoluteLinkRE = regexp.MustCompile(`<a href="http[^"]+"`)

func transformLinksToNoFollow(source string, options *RenderOptions) (string, error) {
	if options == nil || !options.NoFollow {
		return source, nil
	}

	return absoluteLinkRE.ReplaceAllStringFunc(source, func(link string) string {
		return link + " rel=\"nofollow\""
	}), nil
}
