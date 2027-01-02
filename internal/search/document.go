package search

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Content types that are indexed.
const (
	TypeArticle   = "article"
	TypeAtom      = "atom"
	TypeFragment  = "fragment"
	TypeNanoglyph = "nanoglyph"
	TypePassage   = "passage"
	TypeSequence  = "sequence"
	TypePage      = "page"
)

// AllTypes is every indexed content type in display order.
var AllTypes = []string{TypeArticle, TypeFragment, TypeAtom, TypeNanoglyph, TypePassage, TypeSequence, TypePage}

// Source is a single piece of site content (an article, an atom, a sequence entry)
// before it's been broken into chunks for indexing.
type Source struct {
	Type        string
	Slug        string
	Title       string
	URL         string
	ImageURL    string
	PublishedAt time.Time

	// Keywords is a comma-separated list of searches that should show this
	// source before anything else. A search has to be the whole keyword, in any
	// case ("goth", but not "got" or "goth music"). It's a string rather than a
	// slice so that a Source can be a map key.
	Keywords string

	// HTML is the rendered content. Exactly one of HTML or Text should be set.
	HTML string

	// Text is plain text content for sources that don't have HTML.
	Text string
}

// Document is a single indexable chunk, mapping one-to-one with a row in the
// Turbopuffer namespace.
type Document struct {
	ID          string    `json:"id"`
	DocID       string    `json:"doc_id"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Heading     string    `json:"heading"`
	URL         string    `json:"url"`
	ImageURL    string    `json:"image_url"`
	PublishedAt time.Time `json:"published_at"`
	Year        int       `json:"year"`
	Chunk       int       `json:"chunk"`

	// Body is the chunk's plain text. It's BM25 indexed and used for
	// highlighting.
	Body string `json:"body"`

	// CodeRanges marks the parts of Body that are code (from <code> and <pre>
	// elements) so search results can show them in a monospace font. It's a
	// flat list of [start, end) pairs of UTF-16 offsets, because Turbopuffer
	// doesn't support nested arrays.
	CodeRanges []int `json:"code_ranges,omitempty"`

	// Keywords are searches that this document is listed first for, in lowercase.
	// Only a source's first chunk has them. See Source.Keywords.
	Keywords []string `json:"keywords,omitempty"`

	// ContextText is the body prefixed with the document's title and section
	// heading. It's what gets embedded and what's sent to the reranker, so that
	// a chunk deep in an article still "knows" what the article is about.
	ContextText string `json:"context_text"`

	// ContentHash is a hash of every other field. The indexer compares it
	// against the hash stored in Turbopuffer to skip rewriting (and more
	// importantly, re-embedding) chunks that haven't changed.
	ContentHash string `json:"content_hash"`
}

// MaxChunkChars is the soft limit on the size of a single chunk. Sections are
// split on paragraph boundaries to stay under it.
const MaxChunkChars = 2000

// maxIDBytes is Turbopuffer's limit on the length of string IDs.
const maxIDBytes = 64

// ChunkSource breaks a source into documents, one per section (split on h2
// and h3 headings) and further split on paragraph boundaries for long
// sections.
func ChunkSource(src *Source) []*Document {
	var sections []section
	if src.HTML != "" {
		sections = sectionsFromHTML(src.HTML)
	} else {
		sections = []section{{paragraphs: splitParagraphs(src.Text)}}
	}

	// Content often opens by repeating its title (e.g. a page's <h1>), which
	// is already indexed and shown separately, so drop it from the body.
	if len(sections) > 0 && len(sections[0].paragraphs) > 0 && src.Title != "" &&
		stripCodeMarkers(sections[0].paragraphs[0]) == normalizeSpace(src.Title) {
		sections[0].paragraphs = sections[0].paragraphs[1:]
	}

	docID := src.Type + ":" + src.Slug

	var docs []*Document
	for _, sec := range sections {
		for _, packed := range packParagraphs(sec.paragraphs, MaxChunkChars) {
			body, codeRanges := extractCodeRanges(packed)

			url := src.URL
			if sec.anchor != "" {
				url += "#" + sec.anchor
			}

			doc := &Document{
				DocID:       docID,
				Type:        src.Type,
				Title:       src.Title,
				Heading:     sec.heading,
				URL:         url,
				ImageURL:    src.ImageURL,
				PublishedAt: src.PublishedAt.UTC(),
				Year:        yearOf(src.PublishedAt),
				Chunk:       len(docs),
				Body:        body,
				CodeRanges:  codeRanges,
			}
			if len(docs) == 0 {
				doc.Keywords = splitKeywords(src.Keywords)
			}
			doc.ID = chunkID(docID, doc.Chunk)
			doc.ContextText = contextText(doc)
			doc.ContentHash = doc.hash()
			docs = append(docs, doc)
		}
	}

	// Make sure that even content without any text (e.g. an untitled atom)
	// isn't silently dropped if it has a title.
	if len(docs) == 0 && src.Title != "" {
		doc := &Document{
			DocID:       docID,
			Type:        src.Type,
			Title:       src.Title,
			URL:         src.URL,
			ImageURL:    src.ImageURL,
			PublishedAt: src.PublishedAt.UTC(),
			Year:        yearOf(src.PublishedAt),
			Keywords:    splitKeywords(src.Keywords),
		}
		doc.ID = chunkID(docID, 0)
		doc.ContextText = contextText(doc)
		doc.ContentHash = doc.hash()
		docs = append(docs, doc)
	}

	return docs
}

// splitKeywords parses Source.Keywords, normalizing each like a query is by
// keywordFromQuery so that they can be compared.
func splitKeywords(s string) []string {
	var keywords []string
	for keyword := range strings.SplitSeq(s, ",") {
		if keyword = keywordFromQuery(keyword); keyword != "" {
			keywords = append(keywords, keyword)
		}
	}
	return keywords
}

// keywordFromQuery is the keyword that a query would have to match.
func keywordFromQuery(query string) string {
	return strings.ToLower(normalizeSpace(query))
}

// yearOf returns t's year, or 0 for content without a date (like a static
// page).
func yearOf(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return t.Year()
}

func chunkID(docID string, chunk int) string {
	id := fmt.Sprintf("%s:%d", docID, chunk)
	if len(id) <= maxIDBytes {
		return id
	}

	// Too long, so keep a readable prefix and make it unique with a hash.
	var (
		sum    = sha256.Sum256([]byte(id))
		suffix = ":" + hex.EncodeToString(sum[:])[:16]
		prefix = id[:maxIDBytes-len(suffix)]
	)

	for !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix + suffix
}

func contextText(doc *Document) string {
	var sb strings.Builder
	if doc.Title != "" {
		sb.WriteString(doc.Title)
		sb.WriteString("\n")
	}
	if doc.Heading != "" {
		sb.WriteString(doc.Heading)
		sb.WriteString("\n")
	}
	if sb.Len() > 0 && doc.Body != "" {
		sb.WriteString("\n")
	}
	sb.WriteString(doc.Body)
	return strings.TrimSpace(sb.String())
}

func (d *Document) hash() string {
	// Hash the date as it's stored so that changing how undated content is
	// stored (see UndatedPublishedAt) causes it to be reindexed.
	publishedAt := UndatedPublishedAt
	if !d.PublishedAt.IsZero() {
		publishedAt = d.PublishedAt.Format(time.RFC3339)
	}

	h := sha256.New()
	for _, s := range []string{
		d.DocID, d.Type, d.Title, d.Heading, d.URL, d.ImageURL,
		publishedAt, d.Body, d.ContextText,
	} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	// Only hashed when present, so that adding code ranges didn't change the
	// hash of (and force reindexing) chunks without any code.
	if len(d.CodeRanges) > 0 {
		h.Write(fmt.Appendf(nil, "code_ranges:%v", d.CodeRanges))
		h.Write([]byte{0})
	}
	// Likewise for keywords, which few documents have.
	if len(d.Keywords) > 0 {
		h.Write(fmt.Appendf(nil, "keywords:%q", d.Keywords))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

//
// HTML sectioning
//

type section struct {
	anchor     string
	heading    string
	paragraphs []string
}

// Elements whose content is not useful for search.
var skippedElements = map[atom.Atom]bool{
	atom.Script: true,
	atom.Style:  true,
	atom.Svg:    true,
	atom.Video:  true,
	atom.Iframe: true,
	atom.Img:    true,

	// For whole rendered pages (see Source.HTML).
	atom.Title:    true,
	atom.Noscript: true,
}

// SkipAttr marks an element whose content shouldn't be indexed, like site
// navigation in a rendered page.
const SkipAttr = "data-search-skip"

// Elements whose text is code.
var codeElements = map[atom.Atom]bool{
	atom.Code: true, atom.Pre: true, atom.Kbd: true, atom.Samp: true,
}

// Markers wrapped around code in extracted text. They're characters from
// Unicode's private use area so they can't collide with real content, and
// extractCodeRanges removes them and records where they were.
const (
	codeStart = '\uE000'
	codeEnd   = '\uE001'
)

// Block-level elements that produce a paragraph break.
var blockElements = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Li: true, atom.Ul: true, atom.Ol: true,
	atom.Blockquote: true, atom.Pre: true, atom.Figure: true, atom.Figcaption: true,
	atom.Table: true, atom.Tr: true, atom.H1: true, atom.H2: true, atom.H3: true,
	atom.H4: true, atom.H5: true, atom.H6: true, atom.Dl: true, atom.Dt: true,
	atom.Dd: true, atom.Section: true, atom.Br: true, atom.Hr: true,
}

func sectionsFromHTML(content string) []section {
	nodes, err := html.ParseFragment(strings.NewReader(content), &html.Node{
		Type:     html.ElementNode,
		Data:     "body",
		DataAtom: atom.Body,
	})
	if err != nil {
		// x/net/html is very forgiving, so this is unlikely. Fall back to
		// treating the content as text.
		return []section{{paragraphs: splitParagraphs(content)}}
	}

	sections := []section{{}}
	current := &sections[0]

	var walk func(n *html.Node)
	var buf strings.Builder

	// Depth of nested code elements, so that only the outermost (like the
	// <pre> around a <code>) is marked.
	var codeDepth int

	flush := func() {
		// A paragraph break inside code (like a <br> in a <pre>) closes the
		// code at the end of the paragraph and reopens it in the next.
		if codeDepth > 0 {
			buf.WriteRune(codeEnd)
		}
		text := normalizeSpace(buf.String())
		if stripCodeMarkers(text) != "" {
			current.paragraphs = append(current.paragraphs, text)
		}
		buf.Reset()
		if codeDepth > 0 {
			buf.WriteRune(codeStart)
		}
	}

	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			buf.WriteString(n.Data)
			return
		case html.ElementNode:
			if skippedElements[n.DataAtom] || hasAttr(n, SkipAttr) {
				return
			}

			if n.DataAtom == atom.H2 || n.DataAtom == atom.H3 {
				flush()
				sections = append(sections, section{
					anchor:  attr(n, "id"),
					heading: normalizeSpace(textContent(n)),
				})
				current = &sections[len(sections)-1]
				return
			}

			// Footnote reference markers are just noise.
			if n.DataAtom == atom.Sup {
				return
			}

			if blockElements[n.DataAtom] {
				flush()
			}

			if codeElements[n.DataAtom] {
				if codeDepth == 0 {
					buf.WriteRune(codeStart)
				}
				codeDepth++
			}
		case html.CommentNode:
			return
		case html.ErrorNode, html.DocumentNode, html.DoctypeNode, html.RawNode:
		}

		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}

		if n.Type == html.ElementNode && codeElements[n.DataAtom] {
			codeDepth--
			if codeDepth == 0 {
				buf.WriteRune(codeEnd)
			}
		}

		if n.Type == html.ElementNode && blockElements[n.DataAtom] {
			flush()
		}
	}

	for _, n := range nodes {
		walk(n)
	}
	flush()

	// Drop sections that ended up with no content (e.g. a leading empty
	// section when content starts with a heading).
	var out []section
	for _, sec := range sections {
		if len(sec.paragraphs) > 0 {
			out = append(out, sec)
		}
	}
	return out
}

// extractCodeRanges removes code markers from text, returning the plain text
// and the ranges (as flat [start, end) pairs of UTF-16 offsets) that were
// code. Markers can be unbalanced in a chunk that was split in the middle of
// code, so a lone end marker is treated as code running from the start of the
// text and a lone start marker as code running to its end. Whitespace at the
// edges of a range is left out of it, and empty ranges are dropped.
func extractCodeRanges(text string) (string, []int) {
	if !strings.ContainsAny(text, string(codeStart)+string(codeEnd)) {
		return text, nil
	}

	var (
		sb     strings.Builder
		ranges []int
		pos    int // UTF-16 offset in the output
		start  = -1
	)

	// The text before a lone end marker is code too.
	if i, j := strings.IndexRune(text, codeEnd), strings.IndexRune(text, codeStart); i >= 0 && (j < 0 || i < j) {
		start = 0
	}

	out := []rune{}
	closeRange := func() {
		s, e := start, pos
		for s < e && unicode.IsSpace(out[s]) {
			s++
		}
		for e > s && unicode.IsSpace(out[e-1]) {
			e--
		}
		if s < e {
			ranges = append(ranges, s, e)
		}
		start = -1
	}

	for _, r := range text {
		switch r {
		case codeStart:
			if start < 0 {
				start = pos
			}
		case codeEnd:
			if start >= 0 {
				closeRange()
			}
		default:
			sb.WriteRune(r)
			// Track runes in UTF-16 units so offsets match what the frontend
			// and Turbopuffer's highlight use. Astral characters take two.
			out = append(out, r)
			if r >= 0x10000 {
				out = append(out, 0)
			}
			pos = len(out)
		}
	}
	if start >= 0 {
		closeRange()
	}

	return sb.String(), ranges
}

// stripCodeMarkers removes code markers from text.
func stripCodeMarkers(text string) string {
	return strings.NewReplacer(string(codeStart), "", string(codeEnd), "").Replace(text)
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	var sb strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func splitParagraphs(text string) []string {
	var out []string
	for p := range strings.SplitSeq(text, "\n\n") {
		if p = normalizeSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// packParagraphs combines paragraphs into chunks of at most maxChars,
// splitting at paragraph boundaries where possible and at word boundaries for
// paragraphs that are too long by themselves.
func packParagraphs(paragraphs []string, maxChars int) []string {
	var chunks []string
	var sb strings.Builder

	flush := func() {
		if sb.Len() > 0 {
			chunks = append(chunks, sb.String())
			sb.Reset()
		}
	}

	for _, p := range paragraphs {
		for _, piece := range splitLong(p, maxChars) {
			if sb.Len() > 0 && sb.Len()+2+len(piece) > maxChars {
				flush()
			}
			if sb.Len() > 0 {
				sb.WriteString("\n\n")
			}
			sb.WriteString(piece)
		}
	}
	flush()

	return chunks
}

func splitLong(p string, maxChars int) []string {
	if len(p) <= maxChars {
		return []string{p}
	}

	var out []string
	var sb strings.Builder
	for word := range strings.FieldsSeq(p) {
		if sb.Len() > 0 && sb.Len()+1+len(word) > maxChars {
			out = append(out, sb.String())
			sb.Reset()
		}
		if sb.Len() > 0 {
			sb.WriteString(" ")
		}
		sb.WriteString(word)
	}
	if sb.Len() > 0 {
		out = append(out, sb.String())
	}
	return out
}

//
// Documents file
//

// WriteDocumentsFile writes documents to a JSON file, which is produced by the
// site build and later consumed by the indexer.
func WriteDocumentsFile(path string, docs []*Document) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("error creating directory: %w", err)
	}

	data, err := json.Marshal(docs)
	if err != nil {
		return fmt.Errorf("error marshaling documents: %w", err)
	}

	// Write atomically so that the indexer never reads a partial file. The
	// temporary file's name is unique so that two builds writing at once
	// (like two build loops) don't clobber each other's.
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("error creating documents file: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op once renamed

	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("error writing documents: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("error renaming documents file: %w", err)
	}
	return nil
}

// ReadDocumentsFile reads documents written by WriteDocumentsFile.
func ReadDocumentsFile(path string) ([]*Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("error reading documents: %w", err)
	}

	var docs []*Document
	if err := json.Unmarshal(data, &docs); err != nil {
		return nil, fmt.Errorf("error decoding %s: %w", path, err)
	}
	return docs, nil
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}
