package socialcard

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
)

// FontFile is the font that cards are drawn with, relative to this package.
// It's all of Cardo. The site's own copies are split up by alphabet, which
// suits browsers, but not ImageMagick. See Cardo-OFL.txt for its license.
const FontFile = "Cardo-Regular.ttf"

//go:embed Cardo-Regular.ttf
var fontData []byte

// loadFont parses the embedded font once.
var loadFont = sync.OnceValues(func() (*font, error) { return parseFont(fontData) })

// font is just enough of a TrueType font to know which characters it has and
// how wide they are, for wrapping text.
type font struct {
	advances   []uint16
	glyphs     map[rune]uint16
	unitsPerEm float64
}

// has returns whether the font can draw a character.
func (f *font) has(r rune) bool {
	_, ok := f.glyphs[r]
	return ok
}

// width returns how wide text is at a size. It doesn't include kerning, which
// makes text slightly narrower than this.
func (f *font) width(text string, size float64) float64 {
	var units float64
	for _, r := range text {
		if glyph, ok := f.glyphs[r]; ok {
			// Glyphs past the end of the table have the last one's advance.
			units += float64(f.advances[min(int(glyph), len(f.advances)-1)])
		}
	}
	return units * size / f.unitsPerEm
}

// parseFont reads a font's character map and horizontal metrics.
//
// See: https://learn.microsoft.com/en-us/typography/opentype/spec/otff
func parseFont(data []byte) (f *font, err error) { //nolint:nonamedreturns // set on panic
	// Reads past the end of a truncated font panic.
	defer func() {
		if r := recover(); r != nil {
			f, err = nil, fmt.Errorf("error parsing font: %v", r)
		}
	}()

	var (
		u16 = func(b []byte, offset int) int { return int(binary.BigEndian.Uint16(b[offset:])) }
		u32 = func(b []byte, offset int) int { return int(binary.BigEndian.Uint32(b[offset:])) }
	)

	tables := make(map[string][]byte)
	for i := range u16(data, 4) {
		record := data[12+16*i:]
		tables[string(record[:4])] = data[u32(record, 8):][:u32(record, 12)]
	}
	for _, name := range []string{"cmap", "head", "hhea", "hmtx"} {
		if tables[name] == nil {
			return nil, fmt.Errorf("font has no %q table", name)
		}
	}

	f = &font{glyphs: make(map[rune]uint16), unitsPerEm: float64(u16(tables["head"], 18))}

	for i := range u16(tables["hhea"], 34) {
		f.advances = append(f.advances, uint16(u16(tables["hmtx"], 4*i))) //nolint:gosec // was a uint16
	}

	// Format 12 is a list of ranges covering all of Unicode.
	cmap := tables["cmap"]
	for i := range u16(cmap, 2) {
		subtable := cmap[u32(cmap, 4+8*i+4):]
		if u16(subtable, 0) != 12 {
			continue
		}
		for j := range u32(subtable, 12) {
			group := subtable[16+12*j:]
			start, end, glyph := u32(group, 0), u32(group, 4), u32(group, 8)
			for r := start; r <= end; r++ {
				f.glyphs[rune(r)] = uint16(glyph + r - start) //nolint:gosec // fonts have at most 65,535 glyphs
			}
		}
		return f, nil
	}
	return nil, errors.New("font has no format 12 character map")
}
