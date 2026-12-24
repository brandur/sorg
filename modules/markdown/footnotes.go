package markdown

import (
	"errors"
	"fmt"
	"io"
	"strconv"

	gast "github.com/yuin/goldmark/v2/ast"
	east "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/renderer"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/util"
)

// footnoteRenderer renders the footnotes that Goldmark's footnote extension
// parses (`[^1]` references and `[^1]: ...` definitions) as this site always
// has: references become superscript numbers, and definitions are moved to a
// `<div class="footnotes">` at the end of the document, each one starting
// with its number.
//
// Goldmark's own renderer writes a numbered list instead, and with different
// IDs, which would break links to existing footnotes like `#footnote-2`.
//
// Footnotes keep the numbers they're written with (`[^3]` shows as 3, even if
// it's referenced before `[^2]`), so that numbers and links to them don't
// change, and they're listed in the order they're defined. A footnote that's
// never referenced or is defined twice is an error.
type footnoteRenderer struct {
	// noLinks leaves out the links between references and footnotes, for
	// email.
	noLinks bool
}

// RendererOptions implements html.Extension.
func (r *footnoteRenderer) RendererOptions(_ *html.Config) []html.Option {
	return []html.Option{
		html.WithNodeRenderers(map[gast.NodeKind]html.NodeRenderer{
			east.KindFootnoteReference: html.NodeRendererFunc(r.renderReference),

			// Definitions are rendered at the end of the document instead.
			east.KindFootnoteDefinition: html.NodeRendererFunc(
				func(io.Writer, []byte, gast.Node, bool, renderer.Context) (gast.WalkStatus, error) {
					return gast.WalkSkipChildren, nil
				},
			),
		}),
		html.WithNodeRendererDecorator(gast.KindDocument, r.decorateDocument),
	}
}

func (r *footnoteRenderer) renderReference(
	writer io.Writer, source []byte, node gast.Node, entering bool, _ renderer.Context,
) (gast.WalkStatus, error) {
	if !entering {
		return gast.WalkContinue, nil
	}

	var (
		ref    = node.(*east.FootnoteReference)
		number = string(util.EscapeHTML(ref.Label.Bytes(source)))
	)

	if r.noLinks {
		_, _ = fmt.Fprintf(writer, `<sup><strong>%s</strong></sup>`, number)
		return gast.WalkContinue, nil
	}

	// A footnote's second reference is `footnote-1-source-2`, and so on. Its
	// number only links back to the first.
	id := "footnote-" + number + "-source"
	if ref.RefIndex > 0 {
		id += "-" + strconv.Itoa(ref.RefIndex+1)
	}

	_, _ = fmt.Fprintf(writer, `<sup id="%s"><a href="#footnote-%s">%s</a></sup>`, id, number, number)
	return gast.WalkContinue, nil
}

// decorateDocument writes the document's footnotes after the rest of it.
func (r *footnoteRenderer) decorateDocument(next html.NodeRenderer) html.NodeRenderer { //nolint:ireturn // Goldmark's decorator signature
	return html.NodeRendererFunc(func(
		writer io.Writer, source []byte, node gast.Node, entering bool, rc renderer.Context,
	) (gast.WalkStatus, error) {
		if !entering {
			if err := r.renderFootnotes(writer, source, node, rc); err != nil {
				return gast.WalkStop, err
			}
		}
		return next.Render(writer, source, node, entering, rc)
	})
}

func (r *footnoteRenderer) renderFootnotes(
	writer io.Writer, source []byte, doc gast.Node, rc renderer.Context,
) error {
	var (
		definitions []*east.FootnoteDefinition
		referenced  = make(map[string]bool)
	)
	_ = gast.Walk(doc, func(node gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *east.FootnoteDefinition:
			definitions = append(definitions, node)
		case *east.FootnoteReference:
			referenced[node.Label.Str(source)] = true
		}
		return gast.WalkContinue, nil
	})

	if len(definitions) == 0 {
		return nil
	}

	var (
		errs    []error
		defined = make(map[string]bool, len(definitions))
	)
	for _, definition := range definitions {
		label := definition.Label.Str(source)
		switch {
		case defined[label]:
			errs = append(errs, fmt.Errorf("footnote [^%s] is defined more than once", label))
		case !referenced[label]:
			errs = append(errs, fmt.Errorf("footnote [^%s] is never referenced", label))
		}
		defined[label] = true
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	w := writer.(util.BufWriter)
	_, _ = w.WriteString("\n<div class=\"footnotes\">\n")
	for _, definition := range definitions {
		if err := r.renderFootnote(w, source, definition, rc); err != nil {
			return err
		}
	}
	_, _ = w.WriteString("</div>\n")

	return nil
}

// renderFootnote renders one footnote, starting its first paragraph with its
// number.
func (r *footnoteRenderer) renderFootnote(
	w util.BufWriter, source []byte, definition *east.FootnoteDefinition, rc renderer.Context,
) error {
	var (
		first  = definition.FirstChild()
		label  = string(util.EscapeHTML(definition.Label.Bytes(source)))
		anchor = fmt.Sprintf(`<sup id="footnote-%s"><a href="#footnote-%s-source">%s</a></sup>`, label, label, label)
	)
	if r.noLinks {
		anchor = fmt.Sprintf(`<sup><strong>%s</strong></sup>`, label)
	}

	if first == nil || !gast.IsParagraph(first) {
		_, _ = w.WriteString("<p>" + anchor + "</p>\n")
	} else {
		_, _ = w.WriteString("<p>" + anchor + " ")
		for child := first.FirstChild(); child != nil; child = child.NextSibling() {
			if err := rc.Render(w, source, child); err != nil {
				return fmt.Errorf("error rendering footnote: %w", err)
			}
		}
		_, _ = w.WriteString("</p>\n")
		first = first.NextSibling()
	}

	for child := first; child != nil; child = child.NextSibling() {
		if err := rc.Render(w, source, child); err != nil {
			return fmt.Errorf("error rendering footnote: %w", err)
		}
	}

	return nil
}
