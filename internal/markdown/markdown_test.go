package markdown

import (
	"testing"
	"text/template"

	assert "github.com/stretchr/testify/require"
)

func TestRender(t *testing.T) {
	assert.Equal(t, "<p><strong>strong</strong></p>\n", must(Render("**strong**", nil)))
}

func TestTransformGoTemplate(t *testing.T) {
	// Functions from the options are available, and override the site's
	// helpers with the same name.

	var calls []string
	s, err := transformGoTemplate(`{{Downcase "A"}} {{Sub 3 1}} {{Record "a"}} {{.Value}}`, &RenderOptions{
		FuncMap: template.FuncMap{
			"Sub": func(_, _ int) string { return "render" },
			"Record": func(s string) string {
				calls = append(calls, s)
				return s
			},
		},
		TemplateData: map[string]any{"Value": "data"},
	})
	assert.NoError(t, err)
	assert.Equal(t, "a render a data", s)
	assert.Equal(t, []string{"a"}, calls)

	// Without options, only the site's helpers are available.
	s, err = transformGoTemplate(`{{Sub 3 1}}`, nil)
	assert.NoError(t, err)
	assert.Equal(t, "2", s)
}

func TestTransformFigures(t *testing.T) {
	assert.Equal(t, `
<figure>
  <p><a href="fig-src"><img src="fig-src" class="overflowing"></a></p>
  <figcaption>fig-caption</figcaption>
</figure>
`,
		must(transformFigures(`!fig src="fig-src" caption="fig-caption"`, nil)),
	)

	// .png links to "@2x" version of the source
	assert.Equal(t, `
<figure>
  <p><a href="fig-src@2x.png"><img src="fig-src.png" class="overflowing"></a></p>
  <figcaption>fig-caption</figcaption>
</figure>
`,
		must(transformFigures(`!fig src="fig-src.png" caption="fig-caption"`, nil)),
	)

	// .svg doesn't link to "@2x"
	assert.Equal(t, `
<figure>
  <p><a href="fig-src.svg"><img src="fig-src.svg" class="overflowing"></a></p>
  <figcaption>fig-caption</figcaption>
</figure>
`,
		must(transformFigures(`!fig src="fig-src.svg" caption="fig-caption"`, nil)),
	)

	assert.Equal(t, `
<figure>
  <p><a href="fig-src"><img src="fig-src" class="overflowing"></a></p>
  <figcaption>Caption with some "" quote.</figcaption>
</figure>
`,
		must(transformFigures(`!fig src="fig-src" caption="Caption with some \"\" quote."`, nil)),
	)
}

func TestRenderFootnotes(t *testing.T) {
	const source = `This is a reference [^1]
to a footnote [^2], and [^1] again.

Not footnote: ` + "`KEYS[^1]`" + `.

[^1]: Footnote one.

[^2]: Footnote two, which has
    a second line.

    And a second paragraph.
`

	assert.Equal(t, `<p>This is a reference <sup id="footnote-1-source"><a href="#footnote-1">1</a></sup>
to a footnote <sup id="footnote-2-source"><a href="#footnote-2">2</a></sup>, and <sup id="footnote-1-source-2"><a href="#footnote-1">1</a></sup> again.</p>
<p>Not footnote: <code>KEYS[^1]</code>.</p>

<div class="footnotes">
<p><sup id="footnote-1"><a href="#footnote-1-source">1</a></sup> Footnote one.</p>
<p><sup id="footnote-2"><a href="#footnote-2-source">2</a></sup> Footnote two, which has
a second line.</p>
<p>And a second paragraph.</p>
</div>
`, must(Render(source, nil)))

	// Without links, for email.
	assert.Equal(t, `<p>This is a reference <sup><strong>1</strong></sup>
to a footnote <sup><strong>2</strong></sup>, and <sup><strong>1</strong></sup> again.</p>
<p>Not footnote: <code>KEYS[^1]</code>.</p>

<div class="footnotes">
<p><sup><strong>1</strong></sup> Footnote one.</p>
<p><sup><strong>2</strong></sup> Footnote two, which has
a second line.</p>
<p>And a second paragraph.</p>
</div>
`, must(Render(source, &RenderOptions{NoFootnoteLinks: true})))

	// Footnotes keep their numbers, and stay in the order they're defined,
	// even when referenced out of order.
	assert.Equal(t, `<p>Second <sup id="footnote-2-source"><a href="#footnote-2">2</a></sup>, then first <sup id="footnote-1-source"><a href="#footnote-1">1</a></sup>.</p>

<div class="footnotes">
<p><sup id="footnote-1"><a href="#footnote-1-source">1</a></sup> One.</p>
<p><sup id="footnote-2"><a href="#footnote-2-source">2</a></sup> Two.</p>
</div>
`, must(Render("Second [^2], then first [^1].\n\n[^1]: One.\n\n[^2]: Two.\n", nil)))

	// A footnote that's never referenced is a mistake.
	_, err := Render("No references.\n\n[^1]: Lonely.\n", nil)
	assert.EqualError(t, err, "error rendering Markdown: footnote [^1] is never referenced")

	// So is one that's defined twice.
	_, err = Render("Reference [^1].\n\n[^1]: One.\n\n[^1]: Also one.\n", nil)
	assert.EqualError(t, err, "error rendering Markdown: footnote [^1] is defined more than once")

	// No footnotes, no footnotes section.
	assert.Equal(t, "<p>Nothing to see.</p>\n", must(Render("Nothing to see.", nil)))
}

func TestTransformHeaders(t *testing.T) {
	assert.Equal(t, `
<h2 id="intro" class="link"><a href="#intro">Introduction</a></h2>

Intro here.

<h2 id="section-1" class="link"><a href="#section-1">Body</a></h2>

<h3 id="article" class="link"><a href="#article">Article</a></h3>

Article one.

<h3 id="sub" class="link"><a href="#sub">Subsection</a></h3>

More content.

<h3 id="article-1" class="link"><a href="#article-1">Article</a></h3>

Article two.

<h3 id="section-5" class="link"><a href="#section-5">Subsection</a></h3>

More content.

<h2 id="conclusion" class="link"><a href="#conclusion">Conclusion</a></h2>

Conclusion.
`,
		must(transformHeaders(`
## Introduction (#intro)

Intro here.

## Body

### Article (#article)

Article one.

### Subsection (#sub)

More content.

### Article (#article)

Article two.

### Subsection

More content.

## Conclusion (#conclusion)

Conclusion.
`,
			nil,
		)),
	)

	assert.Equal(t, `
<h2>Introduction</h2>
`,
		must(transformHeaders(`
## Introduction (#intro)
`,
			&RenderOptions{NoHeaderLinks: true},
		)),
	)
}

func TestTransformImagesToRetina(t *testing.T) {
	assert.Equal(t,
		`<img src="/assets/hello.jpg" srcset="/assets/hello@2x.jpg 2x, /assets/hello.jpg 1x">`,
		must(transformImagesToRetina(`<img src="/assets/hello.jpg">`, nil)),
	)

	// No srcset is inserted for resolution agnostic SVGs.
	assert.Equal(t,
		`<img src="/assets/hello.svg">`,
		must(transformImagesToRetina(`<img src="/assets/hello.svg">`, nil)),
	)

	// Don't change images that already have a srcset.
	assert.Equal(t,
		`<img src="/assets/hello.jpg" srcset="pre-existing">`,
		must(transformImagesToRetina(`<img src="/assets/hello.jpg" srcset="pre-existing">`, nil)),
	)

	// Make sure transformation works with other attributes in the <img> tag (I
	// previously introduced a bug relating to this).
	assert.Equal(t,
		`<img src="/assets/hello.svg" class="overflowing">`,
		must(transformImagesToRetina(`<img src="/assets/hello.svg" class="overflowing">`, nil)),
	)

	// No replacement when we've explicitly requested no retina conversion
	assert.Equal(t,
		`<img src="/assets/hello.jpg">`,
		must(transformImagesToRetina(
			`<img src="/assets/hello.jpg">`,
			&RenderOptions{NoRetina: true},
		)),
	)
}

func TestTransformImagesToAbsoluteURLs(t *testing.T) {
	// An image
	assert.Equal(t,
		`<img src="https://brandur.org/assets/hello.jpg">`,
		must(transformImagesAndLinksToAbsoluteURLs(
			`<img src="/assets/hello.jpg">`,
			&RenderOptions{AbsoluteURL: "https://brandur.org"},
		)),
	)

	// A link
	assert.Equal(t,
		`<a href="https://brandur.org/relative">Relative</a>`,
		must(transformImagesAndLinksToAbsoluteURLs(
			`<a href="/relative">Relative</a>`,
			&RenderOptions{AbsoluteURL: "https://brandur.org"},
		)),
	)

	// URLs that are already absolute are left alone.
	assert.Equal(t,
		`<img src="https://example.com/assets/hello.jpg">`,
		must(transformImagesAndLinksToAbsoluteURLs(
			`<img src="https://example.com/assets/hello.jpg">`,
			&RenderOptions{AbsoluteURL: "https://brandur.org"},
		)),
	)

	// Should pass through if options are nil.
	assert.Equal(t,
		`<img src="/assets/hello.jpg">`,
		must(transformImagesAndLinksToAbsoluteURLs(
			`<img src="/assets/hello.jpg">`,
			nil,
		)),
	)
}

func TestTransformLinksToNoFollow(t *testing.T) {
	assert.Equal(t,
		`<a href="https://example.com" rel="nofollow">Example</a>`+
			`<span class="hello">Hello</span>`,
		must(transformLinksToNoFollow(
			`<a href="https://example.com">Example</a>`+
				`<span class="hello">Hello</span>`,
			&RenderOptions{NoFollow: true},
		)),
	)

	// URLs that are relative should be left alone.
	assert.Equal(t,
		`<a href="/relative">Relative link</a>`,
		must(transformLinksToNoFollow(
			`<a href="/relative">Relative link</a>`,
			&RenderOptions{NoFollow: true},
		)),
	)

	// Should pass through if options are nil.
	assert.Equal(t,
		`<a href="https://example.com">Example</a>`,
		must(transformLinksToNoFollow(
			`<a href="https://example.com">Example</a>`,
			nil,
		)),
	)
}

func must(v any, err error) any {
	if err != nil {
		panic(err)
	}
	return v
}
