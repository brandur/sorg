package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func init() {
	if err := decodeEnv(&conf); err != nil {
		fmt.Fprintf(os.Stderr, "Error decoding conf from env: %v", err)
		os.Exit(1)
	}
}

func TestHTMLToPlainText(t *testing.T) {
	require.Equal(t, "A more elegant way to sort using Go 1.22’s cmp.Or helper.",
		htmlToPlainText("A more elegant way to sort using Go 1.22&rsquo;s <code>cmp.Or</code> helper."))
	require.Equal(t, "Fish & chips, <b> and all.",
		htmlToPlainText("Fish &amp; chips, &lt;b&gt; and\n<em>all</em>."))
	require.Equal(t, "Plain text.", htmlToPlainText("Plain text."))
	require.Empty(t, htmlToPlainText(""))
}

func TestLexicographicBase32(t *testing.T) {
	// Should only incorporate lower case characters.
	require.Equal(t, lexicographicBase32, strings.ToLower(lexicographicBase32))

	// All characters in the encoding set should be lexicographically ordered.
	{
		// This can be replaced with `strings.Clone` come Go 1.20.
		b := make([]byte, len(lexicographicBase32))
		copy(b, lexicographicBase32)

		slices.Sort(b)
		require.Equal(t, lexicographicBase32, string(b))
	}
}

func TestPagePathKey(t *testing.T) {
	require.Equal(t, "about", pagePathKey("./pages/about.tmpl.html"))
	require.Equal(t, "about", pagePathKey("./pages-drafts/about.tmpl.html"))

	require.Equal(t, "deep/about", pagePathKey("./pages/deep/about.tmpl.html"))
	require.Equal(t, "deep/about", pagePathKey("./pages-drafts/deep/about.tmpl.html"))

	require.Equal(t, "really/deep/about", pagePathKey("./pages/really/deep/about.tmpl.html"))
	require.Equal(t, "really/deep/about", pagePathKey("./pages-drafts/really/deep/about.tmpl.html"))
}

func TestTruncateString(t *testing.T) {
	require.Equal(t, "Short string unchanged.", truncateString("Short string unchanged.", 100))

	exactly100Length := strings.Repeat("s", 100)
	require.Equal(t, exactly100Length, truncateString(exactly100Length, 100))

	require.Equal(t,
		"This is a longer string that's going to need truncation and which will be truncated by ending it w …",
		truncateString("This is a longer string that's going to need truncation and which will be truncated by ending it with a space and an ellipsis.", 100),
	)

	// Multi-byte characters count as one and aren't cut in half.
	require.Equal(t, "Go’s cmp …", truncateString("Go’s cmp.Or helper", 10))

	// No double space when the cut falls just after one.
	require.Equal(t, "Go’s …", truncateString("Go’s cmp.Or helper", 7))
}

func TestWrapTables(t *testing.T) {
	require.Equal(t,
		`<p>a</p><div class="table_wrap"><table><tr><td>1</td></tr></table></div>`,
		wrapTables(`<p>a</p><table><tr><td>1</td></tr></table>`))

	// Tables with attributes, written as HTML, are left alone.
	require.Equal(t,
		`<table class="overflowing"><tr><td>1</td></tr></table>`,
		wrapTables(`<table class="overflowing"><tr><td>1</td></tr></table>`))

	require.Equal(t, "<p>no tables</p>", wrapTables("<p>no tables</p>"))
}

func TestFeatherExcerpt(t *testing.T) {
	t.Parallel()

	require.Equal(t, "See iDRex, Doom. Next paragraph & more.",
		featherExcerpt(`<p>See <a href="/x">iDRex</a>, Doom.</p><p>Next paragraph &amp; more.</p>`, 200))
	require.Equal(t, "one two…", featherExcerpt("<p>one two, three four</p>", 12))
}
