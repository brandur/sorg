// Package socialcard draws the banners shown when a page that has no image of
// its own is shared somewhere like Twitter.
//
// A piece of writing gets its title over a photo, which is of waves unless it
// has one of its own, and sinks into a minimap: a tiny drawing of the piece
// itself with a bar for each word, like the one in a code editor. An atom,
// which usually has no title, gets its own words in large type.
//
// Cards are described in MVG, ImageMagick's drawing language, so that drawing
// one takes a single quick run of `magick` and no other dependencies.
package socialcard

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed" // for the background
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// Width and Height are a card's size, which is the proportions that
	// Twitter and most other sites show them in.
	Width  = 1200
	Height = 630

	margin = 64
	top    = 350 // of a minimap

	labelBaseline = 84
	labelSize     = 27
)

// Colors are the site's own in dark mode. Code has the colors of its syntax
// highlighting (see content/stylesheets/syntax.css).
var (
	colorBackground = color{0x14, 0x15, 0x1f}
	colorBar        = color{0x5d, 0x62, 0x78}
	colorHeading    = color{0xe5, 0xe7, 0xf0}
	colorImage      = color{0x2d, 0x31, 0x44}
	colorLabel      = color{0x91, 0x96, 0xac}
	colorLabelPhoto = color{0xc4, 0xc8, 0xd6} // brighter, to show up on the photo
	colorText       = color{0xf3, 0xf4, 0xf9}

	colorCode = color{0x81, 0x8c, 0xa1}

	// By the first letter of the class that syntax highlighting gives code.
	colorsCode = map[byte]color{
		'c': {0x5a, 0x66, 0x80}, // comments
		'k': {0x81, 0xa1, 0xc1}, // keywords
		'm': {0xb4, 0x8e, 0xad}, // numbers
		'n': {0x88, 0xc0, 0xd0}, // names
		's': {0xa3, 0xbe, 0x8c}, // strings
	}
)

// backgroundFile is what's behind a piece of writing's card if it has no photo
// of its own. It's made by scripts/make_social_card_background.sh.
const backgroundFile = "background.jpg"

//go:embed background.jpg
var backgroundData []byte

// Products are converted with float64 before they're added to something, which
// looks redundant, but keeps ARM processors from doing both at once with
// different rounding. Otherwise a card's hash, and so its name, could be
// different on a Mac than in CI.

const nonBreakingSpace = "\u00a0"

var shortParensRE = regexp.MustCompile(`\([^()]{1,12}\)`)

// ErrUndrawable is returned for a card with a title that has characters
// that the font doesn't, like kanji.
var ErrUndrawable = errors.New("title has characters that can't be drawn")

// Card is a card that's ready to draw.
type Card struct {
	mvg string

	// background identifies what's behind a card that isn't plain: the
	// contents of backgroundFile or photo, or photo's name.
	background []byte
	photo      *Photo
}

// Photo is a photo to put behind a card.
type Photo struct {
	// Name identifies a photo that may not be on disk until its card is
	// drawn, and is what the card's hash is made from instead of its contents.
	// It's for photos that never change under the same name.
	Name string

	// Path is the path of the photo's file. If Name is set, Path only needs to
	// be by the time that the card is drawn.
	Path string
}

// NewWriting returns the card for a piece of writing, like an article. Label
// is what kind it is, and content is its rendered HTML. photo is
// what to put behind it, or nil for the usual one.
func NewWriting(label, title, content string, photo *Photo) (*Card, error) {
	font, err := loadFont()
	if err != nil {
		return nil, err
	}

	// Titles have Markdown's backticks around code, but aren't rendered.
	title = strings.ReplaceAll(title, "`", "")

	// Keep something short in parentheses, like "(OSC 7577)", on one line.
	title = shortParensRE.ReplaceAllStringFunc(title, func(parens string) string {
		return strings.ReplaceAll(parens, " ", nonBreakingSpace)
	})
	for _, r := range title {
		if !font.has(r) {
			return nil, fmt.Errorf("%w: %q", ErrUndrawable, r)
		}
	}

	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}

	const (
		titleWidth   = 580
		titleTop     = 116
		lineHeight   = 1.1
		titleMaxSize = 84
		titleMinSize = 48
	)

	// The largest type that fits, leaving the bottom clear because Twitter
	// covers the bottom left with the page's title.
	var (
		lines []string
		size  float64
	)
	for size = titleMaxSize; size >= titleMinSize; size -= 4 {
		lines = font.wrapBalanced(title, size, titleWidth)
		if float64(len(lines))*size*lineHeight <= 390 && font.widest(lines, size) <= titleWidth {
			break
		}
	}

	d := &drawing{}
	drawMinimap(d, blocks)
	d.text(margin, labelBaseline, labelSize, colorLabelPhoto, label)
	for i, line := range lines {
		d.text(margin, titleTop+float64(size*(0.85+float64(float64(i)*lineHeight))), size, colorText, line)
	}

	background := backgroundData
	switch {
	case photo == nil:
	case photo.Name != "":
		background = []byte(photo.Name)
	default:
		if background, err = os.ReadFile(photo.Path); err != nil {
			return nil, fmt.Errorf("error reading photo: %w", err)
		}
	}
	return &Card{mvg: d.String(), background: background, photo: photo}, nil
}

// NewQuote returns the card for something that's best represented by its own
// words, like an atom. It returns ErrUndrawable if content has none.
func NewQuote(label, content string) (*Card, error) {
	font, err := loadFont()
	if err != nil {
		return nil, err
	}

	all, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}

	// Emoji and such are left out because the font doesn't have them. It's
	// clear enough without them, unlike a title.
	var blocks []block
	for _, b := range all {
		text := strings.Map(func(r rune) rune {
			if r != ' ' && !font.has(r) {
				return -1
			}
			return r
		}, b.text)
		b.text = strings.Join(strings.Fields(text), " ")
		if strings.ContainsFunc(b.text, unicode.IsLetter) {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("%w: no text", ErrUndrawable)
	}

	const (
		textTop     = 122
		lineHeight  = 1.36
		blockGap    = 0.55 // of a line of text
		quoteIndent = 32
		maxSize     = 68
		minSize     = 42
		fadeTop     = 370
		textBottom  = Height - margin
	)

	type line struct {
		quoted bool
		text   string
		y      float64 // of its top
	}

	// The largest type that everything fits in. If it doesn't at the
	// smallest, it runs off the bottom of the card.
	var (
		lines []line
		size  float64
		y     float64
	)
	for size = maxSize; ; size -= 2 {
		lines, y = nil, textTop
		for i, b := range blocks {
			if i > 0 {
				y += float64(size * blockGap)
			}
			width := float64(Width - 2*margin)
			if b.quoted {
				width -= quoteIndent
			}
			for _, text := range font.wrap(b.text, size, width) {
				lines = append(lines, line{quoted: b.quoted, text: text, y: y})
				y += float64(size * lineHeight)
			}
		}
		if y <= textBottom || size <= minSize {
			break
		}
	}

	d := newDrawing()
	d.text(margin, labelBaseline, labelSize, colorLabel, label)
	for i, l := range lines {
		if l.y > Height {
			break
		}
		x := float64(margin)
		if l.quoted {
			x += quoteIndent
			height := size * lineHeight
			if i+1 < len(lines) && lines[i+1].quoted {
				height = lines[i+1].y - l.y // through the gap between paragraphs
			}
			d.rect(margin, l.y, 4, height, colorBar)
		}
		d.text(x, l.y+size, size, colorText, l.text)
	}
	if y > textBottom {
		d.fade(fadeTop, Height-20)
	}
	return &Card{mvg: d.String()}, nil
}

// Hash identifies what a card looks like. It changes if the card's content or
// the design of cards does.
func (c *Card) Hash() string {
	hash := sha256.New()
	hash.Write([]byte(c.mvg))
	hash.Write(c.background)
	if c.photo != nil {
		hash.Write([]byte(strings.Join(photoArgs(), " ")))
	}
	return hex.EncodeToString(hash.Sum(nil))[:12]
}

// Ext is the extension of the kind of file that the card is drawn to: a JPEG
// for one with a photo, or otherwise a PNG.
func (c *Card) Ext() string {
	if c.background != nil {
		return ".jpg"
	}
	return ".png"
}

// Draw draws a card to target, which should end in Ext, with the given
// `magick` binary. packageDir is the path of this package's source, which has
// the card's font and background.
func (c *Card) Draw(ctx context.Context, magickBin, packageDir, target string) error {
	fontPath, err := filepath.Abs(filepath.Join(packageDir, FontFile))
	if err != nil {
		return fmt.Errorf("error finding font: %w", err)
	}
	// ImageMagick only warns about a missing font, then uses another one.
	if _, err := os.Stat(fontPath); err != nil {
		return fmt.Errorf("error finding font: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("error creating directory: %w", err)
	}

	// Drawn to a temporary file so that a failure doesn't leave behind what
	// looks like a finished card.
	temp := target + ".tmp"
	defer os.Remove(temp) // no-op after a successful rename

	size := fmt.Sprintf("%dx%d", Width, Height)
	args := []string{
		"-size", size, "mvg:-",
		"+dither", "-colors", "128", "-strip", "-define", "png:exclude-chunks=date,time", "png:" + temp,
	}
	if c.background != nil {
		args = []string{filepath.Join(packageDir, backgroundFile)}
		if c.photo != nil {
			args = append([]string{c.photo.Path}, photoArgs()...)
		}

		// Color is kept at full resolution so that it doesn't bleed out of the
		// minimap's tiny bars.
		args = append(args,
			"-background", "none", "-size", size, "mvg:-", "-compose", "over", "-composite",
			"-strip", "-sampling-factor", "4:4:4", "-quality", "85", "jpeg:"+temp)
	}

	var output bytes.Buffer
	cmd := exec.CommandContext(ctx, magickBin, args...) //nolint:gosec // from configuration
	cmd.Stdin = strings.NewReader("font " + quoteMVG(fontPath) + "\n" + c.mvg)
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("error drawing card (out: '%s'): %w", output.String(), err)
	}

	if err := os.Rename(temp, target); err != nil {
		return fmt.Errorf("error moving card into place: %w", err)
	}
	return nil
}

// photoArgs returns arguments for `magick` that turn a photo into a card's
// background. The middle of it fills the top of the card, and it's darkened
// behind the title on the left and the minimap at the bottom. Unlike in
// backgroundFile, it keeps its colors.
func photoArgs() []string {
	const photoHeight = 450

	var (
		background = colorBackground.String()
		cardSize   = fmt.Sprintf("%dx%d", Width, Height)
		photoSize  = fmt.Sprintf("%dx%d", Width, photoHeight)
	)

	// Covers what's there with the background color, from not at all where the
	// gradient is black to completely where it's white. Values are clamped
	// because some builds of ImageMagick let them go past white.
	darken := func(direction, gradient, level, amount string) []string {
		return []string{
			"(", "-size", cardSize, "xc:" + background,
			"(", "-size", cardSize, "-define", "gradient:direction=" + direction, "gradient:" + gradient,
			"-level", level, "-clamp", "-evaluate", "multiply", amount, ")",
			"-alpha", "off", "-compose", "copyopacity", "-composite", ")",
			"-compose", "over", "-composite",
		}
	}

	return slices.Concat(
		[]string{
			"-auto-orient", "-colorspace", "sRGB", "-background", background, "-alpha", "remove", "-alpha", "off",
			"-resize", photoSize + "^", "-gravity", "center", "-extent", photoSize,
			"-clamp", "+level-colors", "#0f1018,#e6e8ef",
			"-gravity", "north", "-extent", cardSize,
			"+gravity", // or it'd move the card's text too
		},
		darken("east", "white-black", "15%,85%", "0.82"),
		darken("south", "black-white", "25%,64%", "1"),
	)
}

// drawMinimap draws content at the bottom right of a card, fading out at the bottom
// if there's more of it than fits.
func drawMinimap(d *drawing, blocks []block) {
	const (
		numColumns  = 2
		columnGap   = 28
		columnWidth = 204
		left        = Width - margin - numColumns*columnWidth - columnGap
	)

	// Shorter pieces are drawn larger so that they aren't lost in the space.
	var (
		bars    []minimapBar
		columns int
		scale   float64
	)
	for _, scale = range []float64{1.8, 1.4, 1.15, 1} {
		if bars, columns = layoutMinimap(blocks, columnWidth, scale); columns <= numColumns {
			break
		}
	}

	for _, bar := range bars {
		if bar.column >= numColumns {
			break
		}
		y := top + bar.y
		c := bar.color
		if columns > 1 {
			// Pages of a longer piece run off the bottom of the card.
			c = c.mix(colorBackground, (y-Height*0.68)/(Height*0.31))
		}
		d.rect(left+float64(float64(bar.column)*(columnWidth+columnGap))+bar.x, y, bar.width, bar.height, c)
	}
}

type minimapBar struct {
	color               color
	column              int
	x, y, width, height float64
}

// layoutMinimap lays out content in columns, and returns how many it took.
func layoutMinimap(blocks []block, columnWidth, scale float64) ([]minimapBar, int) {
	const (
		columnHeight = Height - top
		tabWidth     = 4
	)
	var (
		charWidth  = 3 * scale
		barHeight  = 3.6 * scale
		lineHeight = 7.2 * scale

		bars   []minimapBar
		column int
		x, y   float64
	)

	newLine := func() {
		x, y = 0, y+lineHeight
		if y+barHeight > columnHeight {
			column, y = column+1, 0
		}
	}
	bar := func(chars int, indent float64, c color) {
		width := min(float64(chars)*charWidth, columnWidth-indent-x)
		if width > 0 {
			bars = append(bars, minimapBar{color: c, column: column, x: indent + x, y: y, width: width, height: barHeight})
		}
	}

	for i, b := range blocks {
		// A blank line between blocks, except at the top of a column.
		if i > 0 && y > 0 {
			newLine()
		}
		switch b.kind {
		case blockCode:
			indent := 2 * charWidth
			for j, line := range b.code {
				if j > 0 {
					newLine()
				}
				for _, t := range line {
					c := colorCode
					if t.class != "" {
						if classColor, ok := colorsCode[t.class[0]]; ok {
							c = classColor
						}
					}
					// Each run of characters that isn't whitespace is a bar.
					var chars int
					for _, r := range t.text + " " {
						if !unicode.IsSpace(r) {
							chars++
							continue
						}
						bar(chars, indent, c)
						x += float64(float64(chars) * charWidth)
						chars = 0
						if r == '\t' {
							x += float64(tabWidth * charWidth)
						} else {
							x += charWidth
						}
					}
					x -= charWidth // the space added to the end
				}
			}

		case blockImage:
			height := 9 * lineHeight
			if y+height > columnHeight {
				column, y = column+1, 0
			}
			bars = append(bars, minimapBar{color: colorImage, column: column, y: y, width: columnWidth, height: height})
			y += height - lineHeight

		case blockHeading, blockText:
			c, indent := colorBar, 0.0
			if b.kind == blockHeading {
				c = colorHeading
			}
			if b.quoted {
				indent = 4 * charWidth
			}
			for word := range strings.FieldsSeq(b.text) {
				chars := len([]rune(word))
				if x > 0 && indent+x+float64(float64(chars)*charWidth) > columnWidth {
					newLine()
				}
				bar(chars, indent, c)
				x += float64(float64(chars+1) * charWidth)
			}
		}
		newLine()
	}

	if len(bars) == 0 {
		return nil, 0
	}
	return bars, bars[len(bars)-1].column + 1
}

// wrap breaks text into lines no wider than width, except for a word that's
// wider than that by itself.
func (f *font) wrap(text string, size, width float64) []string {
	var (
		line  string
		lines []string
	)
	for word := range strings.SplitSeq(text, " ") {
		if line != "" && f.width(line+" "+word, size) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// wrapBalanced is like wrap, but makes lines about as wide as each other
// instead of leaving a short one at the end.
func (f *font) wrapBalanced(text string, size, width float64) []string {
	lines := f.wrap(text, size, width)
	for narrower := width - 10; narrower > width/3; narrower -= 10 {
		balanced := f.wrap(text, size, narrower)
		if len(balanced) > len(lines) || f.widest(balanced, size) > narrower {
			break
		}
		lines = balanced
	}
	return lines
}

func (f *font) widest(lines []string, size float64) float64 {
	var widest float64
	for _, line := range lines {
		widest = max(widest, f.width(line, size))
	}
	return widest
}

type color struct{ r, g, b uint8 }

func (c color) String() string { return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b) }

// mix mixes in some of another color, from 0 for none to 1 for all of it.
func (c color) mix(other color, amount float64) color {
	amount = min(max(amount, 0), 1)
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + float64((float64(b)-float64(a))*amount)))
	}
	return color{channel(c.r, other.r), channel(c.g, other.g), channel(c.b, other.b)}
}

// drawing builds up MVG.
//
// See: https://imagemagick.org/script/magick-vector-graphics.php
type drawing struct {
	strings.Builder
}

func newDrawing() *drawing {
	d := &drawing{}
	d.rect(0, 0, Width, Height, colorBackground)
	return d
}

func (d *drawing) rect(x, y, width, height float64, c color) {
	fmt.Fprintf(d, "fill '%s' rectangle %s,%s %s,%s\n", c,
		number(x), number(y), number(x+width), number(y+height))
}

// text draws one line of text, whose baseline is at y.
func (d *drawing) text(x, y, size float64, c color, text string) {
	fmt.Fprintf(d, "fill '%s' font-size %s text %s,%s %s\n", c,
		number(size), number(x), number(y), quoteMVG(text))
}

// fade fades everything drawn so far into the background, from none of it at
// start to all of it at end.
func (d *drawing) fade(start, end float64) {
	// A rectangle includes the row of pixels that it ends on, so each of these
	// is two rows tall.
	for y := start; y < Height; y += 2 {
		alpha := min((y-start)/(end-start), 1)
		fmt.Fprintf(d, "fill 'rgba(%d,%d,%d,%.3f)' rectangle 0,%s %d,%s\n",
			colorBackground.r, colorBackground.g, colorBackground.b, alpha, number(y), Width, number(y+1))
	}
}

func number(n float64) string {
	return strconv.FormatFloat(math.Round(n*10)/10, 'f', -1, 64)
}

// quoteMVG quotes a string for MVG.
func quoteMVG(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
