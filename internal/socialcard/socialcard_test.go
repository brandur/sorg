package socialcard

import (
	"cmp"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseBlocks(t *testing.T) {
	t.Parallel()

	blocks, err := parseBlocks(`
		<h2 id="x"><a href="#x">A   heading</a></h2>
		<p>Some <em>text</em><br>and more.</p>
		<blockquote><p>Quoted.</p></blockquote>
		<ul><li>One</li><li><p>Two</p><ul><li>Three</li></ul></li></ul>
		<figure><img src="/x.jpg"><figcaption>Caption</figcaption></figure>
		<table><tr><td>a</td><td>b</td></tr></table>
		<script>ignored()</script>
		<pre class="chroma"><code><span class="k">if</span> x {
	<span class="s2">&#34;y&#34;</span>
}
</code></pre>
		Loose text`)
	require.NoError(t, err)
	require.Equal(t, []block{
		{kind: blockHeading, text: "A heading"},
		{text: "Some text"},
		{text: "and more."},
		{text: "Quoted.", quoted: true},
		{text: "• One"},
		{text: "• Two"},
		{text: "• Three"},
		{kind: blockImage},
		{text: "Caption"},
		{text: "a b"},
		{kind: blockCode, code: [][]token{
			{{class: "k", text: "if"}, {text: " x {"}},
			{{text: "\t"}, {class: "s2", text: `"y"`}},
			{{text: "}"}},
		}},
		{text: "Loose text"},
	}, blocks)
}

func TestFont(t *testing.T) {
	t.Parallel()

	f, err := loadFont()
	require.NoError(t, err)

	for _, r := range "aZ9é—’•ō `" {
		require.True(t, f.has(r), "%q", r)
	}
	require.False(t, f.has('は'))
	require.False(t, f.has('👀'))

	require.InDelta(t, 2*f.width("width", 50), f.width("width", 100), 0.001)
	require.Greater(t, f.width("mmm", 50), f.width("iii", 50))

	_, err = parseFont(fontData[:1000])
	require.ErrorContains(t, err, "error parsing font")
}

func TestWrap(t *testing.T) {
	t.Parallel()

	f, err := loadFont()
	require.NoError(t, err)

	const text = "one two three four five six seven"
	width := f.width("one two three four five", 50) + 1

	require.Equal(t, []string{"one two three four five", "six seven"}, f.wrap(text, 50, width))
	require.Equal(t, []string{"one two three", "four five six seven"}, f.wrapBalanced(text, 50, width))
	require.Equal(t, []string{"a", "incomprehensibilities", "b"}, f.wrap("a incomprehensibilities b", 50, 60))
}

func TestNewWriting(t *testing.T) {
	t.Parallel()

	card, err := NewWriting("Fragment", "Why `t.Parallel()` isn't slow (OSC 7577)", "<p>Some text.</p>", nil)
	require.NoError(t, err)
	require.Contains(t, card.mvg, "'Fragment'")
	require.Contains(t, card.mvg, `isn\'t`)
	require.Contains(t, card.mvg, "(OSC\u00a07577)")
	require.NotContains(t, card.mvg, "`")

	same, err := NewWriting("Fragment", "Why `t.Parallel()` isn't slow (OSC 7577)", "<p>Some text.</p>", nil)
	require.NoError(t, err)
	require.Equal(t, card.Hash(), same.Hash())

	changed, err := NewWriting("Fragment", "Why `t.Parallel()` isn't slow (OSC 7577)", "<p>Some other text.</p>", nil)
	require.NoError(t, err)
	require.NotEqual(t, card.Hash(), changed.Hash())

	// Its own photo in place of the usual one.
	photo, err := NewWriting("Fragment", "Why `t.Parallel()` isn't slow (OSC 7577)", "<p>Some text.</p>", &Photo{Path: "../imageresize/testdata/landscape.jpg"})
	require.NoError(t, err)
	require.Equal(t, ".jpg", photo.Ext())
	require.NotEqual(t, card.Hash(), photo.Hash())

	// One with a name doesn't need to be there yet.
	named, err := NewWriting("Fragment", "Title", "", &Photo{Name: "a.jpg"})
	require.NoError(t, err)
	otherNamed, err := NewWriting("Fragment", "Title", "", &Photo{Name: "b.jpg"})
	require.NoError(t, err)
	require.NotEqual(t, named.Hash(), otherNamed.Hash())

	_, err = NewWriting("Fragment", "Title", "", &Photo{Path: "missing.jpg"})
	require.ErrorContains(t, err, "error reading photo")

	_, err = NewWriting("Fragment", "The は particle", "", nil)
	require.ErrorIs(t, err, ErrUndrawable)
}

func TestNewQuote(t *testing.T) {
	t.Parallel()

	card, err := NewQuote("Atom", "<p>Short 👀 words.</p><pre>code</pre>")
	require.NoError(t, err)
	require.Equal(t, ".png", card.Ext())
	require.Contains(t, card.mvg, "'Short words.'")
	require.NotContains(t, card.mvg, "code")
	require.NotContains(t, card.mvg, "rgba") // doesn't fade out

	card, err = NewQuote("Atom", "<p>"+strings.Repeat("Many words. ", 200)+"</p>")
	require.NoError(t, err)
	require.Contains(t, card.mvg, "rgba")

	_, err = NewQuote("Atom", "<p>👀</p><pre>code</pre>")
	require.ErrorIs(t, err, ErrUndrawable)
}

func TestLayoutMinimap(t *testing.T) {
	t.Parallel()

	bars, columns := layoutMinimap([]block{{text: "one three"}, {text: "two"}}, 200, 1)
	require.Equal(t, 1, columns)
	require.Len(t, bars, 3)
	require.InDelta(t, 15, bars[1].width, 0.001)
	require.Zero(t, bars[2].x)
	require.Greater(t, bars[2].y, bars[1].y)

	bars, columns = layoutMinimap([]block{{text: strings.Repeat("word ", 5000)}}, 200, 1)
	require.Greater(t, columns, 2)
	for _, bar := range bars {
		require.LessOrEqual(t, bar.x+bar.width, 200.0)
		require.LessOrEqual(t, bar.y+bar.height, float64(Height-top))
	}

	_, columns = layoutMinimap(nil, 200, 1)
	require.Zero(t, columns)
}

func TestDraw(t *testing.T) {
	t.Parallel()

	magick := cmp.Or(os.Getenv("MAGICK_BIN"), "magick")
	if _, err := exec.LookPath(magick); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ImageMagick not found, but CI should have it")
		}
		t.Skip("ImageMagick not found; skipping")
	}

	// Characters that mean something to ImageMagick or in MVG.
	card, err := NewWriting("Article", `100% 'of' "it" \n @x %w`, "<p>Some text.</p>", nil)
	require.NoError(t, err)

	target := filepath.Join(t.TempDir(), "cards", "card"+card.Ext())
	require.NoError(t, card.Draw(t.Context(), magick, ".", target))

	f, err := os.Open(target)
	require.NoError(t, err)
	defer f.Close()
	img, format, err := image.Decode(f)
	require.NoError(t, err)
	require.Equal(t, "jpeg", format)
	require.Equal(t, image.Rect(0, 0, Width, Height), img.Bounds())

	// The photo is at the top, the title's on the left, which is dark, and
	// there's nothing light at the bottom.
	brighterThan := func(threshold uint32, rect image.Rectangle) int {
		var n int
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				if r, _, _, _ := img.At(x, y).RGBA(); r > threshold {
					n++
				}
			}
		}
		return n
	}
	require.Greater(t, brighterThan(0x8000, image.Rect(900, 0, Width, 100)), 10_000)
	require.Greater(t, brighterThan(0xe000, image.Rect(margin, 110, 640, 300)), 1000)
	require.Zero(t, brighterThan(0x8000, image.Rect(0, 560, Width, Height)))

	// A photo of its own, which here is pure red, keeps its color at the top
	// right and is gone at the bottom.
	photoPath := filepath.Join(t.TempDir(), "photo.png")
	cmd := exec.CommandContext(t.Context(), magick, "-size", "300x100", "xc:red", photoPath) //nolint:gosec // from the environment
	require.NoError(t, cmd.Run())
	card, err = NewWriting("Article", "Title", "<p>Some text.</p>", &Photo{Path: photoPath})
	require.NoError(t, err)
	require.NoError(t, card.Draw(t.Context(), magick, ".", target))

	photoFile, err := os.Open(target)
	require.NoError(t, err)
	defer photoFile.Close()
	photoImg, _, err := image.Decode(photoFile)
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, Width, Height), photoImg.Bounds())

	r, g, _, _ := photoImg.At(Width-10, 10).RGBA()
	require.Greater(t, r, uint32(0xc000))
	require.Less(t, g, uint32(0x3000))
	r, g, _, _ = photoImg.At(Width-10, Height-10).RGBA()
	require.Less(t, r, uint32(0x2000))
	require.Less(t, g, uint32(0x2000))

	// Nothing used to place the photo moves the text: there's still a gap
	// between the label and the title.
	for y := 95; y < 118; y++ {
		for x := margin; x < 640; x++ {
			_, g, _, _ := photoImg.At(x, y).RGBA()
			require.Less(t, g, uint32(0x8000), "text at %d,%d", x, y)
		}
	}

	err = card.Draw(t.Context(), magick, "missing", target)
	require.ErrorContains(t, err, "error finding font")
}
