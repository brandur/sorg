package markdown

import (
	"os"
	"testing"

	assert "github.com/stretchr/testify/require"
)

func TestRenderCodeBlocks(t *testing.T) {
	// A known language is highlighted.
	assert.Equal(t,
		"<pre class=\"chroma\"><code><span class=\"line\"><span class=\"cl\"><span class=\"kd\">var</span> <span class=\"nx\">name</span> <span class=\"kt\">string</span>\n"+
			"</span></span></code></pre>\n",
		must(Render("```go\nvar name string\n```", nil)))

	// An unknown one is plain text in the same style.
	assert.Equal(t,
		"<pre class=\"chroma\"><code><span class=\"line\"><span class=\"cl\">a &lt; b\n"+
			"</span></span></code></pre>\n",
		must(Render("```not-a-language\na < b\n```", nil)))

	// No language, and indented code blocks, get the same colors but aren't
	// highlighted.
	assert.Equal(t, "<pre class=\"chroma\"><code>a &lt; b\n</code></pre>\n", must(Render("```\na < b\n```", nil)))
	assert.Equal(t, "<pre class=\"chroma\"><code>a &lt; b\n</code></pre>\n", must(Render("    a < b", nil)))
}

func TestSyntaxCSS(t *testing.T) {
	const path = "../../content/stylesheets/syntax.css"

	css, err := SyntaxCSS()
	assert.NoError(t, err)

	if os.Getenv("UPDATE_SYNTAX_CSS") == "true" {
		assert.NoError(t, os.WriteFile(path, []byte(css), 0o600))
	}

	existing, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Equal(t, string(existing), css,
		"syntax.css is out of date; update it with `UPDATE_SYNTAX_CSS=true go test ./internal/markdown/`")
}
