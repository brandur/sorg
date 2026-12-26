package socialcard

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type blockKind int

const (
	blockText blockKind = iota
	blockCode
	blockHeading
	blockImage
)

// block is a piece of content that starts on its own line.
type block struct {
	// code is the lines of a code block, each split up into tokens.
	code [][]token

	kind blockKind

	// quoted is whether a block of text is in a blockquote.
	quoted bool

	// text is the text of anything but code and images, with its whitespace
	// collapsed.
	text string
}

// token is part of a line of code.
type token struct {
	// class is the class that syntax highlighting gave it, like "s2" for a
	// string, or empty for none.
	class string

	text string
}

// Elements that start on their own line.
var blockElements = []atom.Atom{
	atom.Blockquote, atom.Details, atom.Div, atom.Dl, atom.Dt, atom.Dd, atom.Figcaption, atom.Figure,
	atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Hr, atom.Li, atom.Ol, atom.P, atom.Pre,
	atom.Section, atom.Summary, atom.Table, atom.Tbody, atom.Thead, atom.Tr, atom.Ul,
}

// parseBlocks splits rendered content into blocks.
func parseBlocks(content string) ([]block, error) {
	nodes, err := html.ParseFragment(strings.NewReader(content),
		&html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return nil, fmt.Errorf("error parsing content: %w", err)
	}

	var p blockParser
	for _, node := range nodes {
		p.walk(node, block{})
	}
	p.flush(block{})
	return p.blocks, nil
}

type blockParser struct {
	blocks []block

	// bullet is whether the next text starts a list item.
	bullet bool

	text strings.Builder
}

// flush ends the current block of text, which has the kind and quoting of
// style.
func (p *blockParser) flush(style block) {
	text := strings.Join(strings.Fields(p.text.String()), " ")
	p.text.Reset()
	if text == "" {
		return
	}
	if p.bullet {
		text = "• " + text
		p.bullet = false
	}
	p.blocks = append(p.blocks, block{kind: style.kind, quoted: style.quoted, text: text})
}

func (p *blockParser) walk(n *html.Node, style block) {
	if n.Type == html.TextNode {
		p.text.WriteString(n.Data)
		return
	}
	if n.Type != html.ElementNode {
		return
	}

	switch n.Data {
	case "script", "style", "template", "noscript":
		return
	case "br":
		p.flush(style)
		return
	case "img", "video", "svg", "iframe":
		p.flush(style)
		p.blocks = append(p.blocks, block{kind: blockImage})
		return
	case "pre":
		p.flush(style)
		p.blocks = append(p.blocks, block{kind: blockCode, code: codeLines(n)})
		return
	}

	isBlock := slices.Contains(blockElements, n.DataAtom)
	if isBlock {
		p.flush(style)
	}

	inner := style
	switch n.Data {
	case "blockquote":
		inner.quoted = true
	case "h1", "h2", "h3", "h4", "h5", "h6":
		inner.kind = blockHeading
	case "li":
		p.bullet = true
	}

	for child := range n.ChildNodes() {
		p.walk(child, inner)
	}

	switch {
	case isBlock:
		p.flush(inner)
	case n.DataAtom == atom.Td || n.DataAtom == atom.Th:
		p.text.WriteString(" ")
	}
	if n.DataAtom == atom.Li {
		p.bullet = false
	}
}

// codeLines splits a code block into lines of tokens.
func codeLines(pre *html.Node) [][]token {
	lines := [][]token{nil}

	var walk func(n *html.Node, class string)
	walk = func(n *html.Node, class string) {
		if n.Type == html.TextNode {
			for i, text := range strings.Split(n.Data, "\n") {
				if i > 0 {
					lines = append(lines, nil)
				}
				if text != "" {
					lines[len(lines)-1] = append(lines[len(lines)-1], token{class: class, text: text})
				}
			}
			return
		}
		if n.DataAtom == atom.Span {
			for _, attr := range n.Attr {
				if attr.Key == "class" {
					class = attr.Val
				}
			}
		}
		for child := range n.ChildNodes() {
			walk(child, class)
		}
	}
	walk(pre, "")

	// The last line is normally empty because code ends in a newline.
	for len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}
