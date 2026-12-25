package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckThirdParty(t *testing.T) {
	var (
		dir   = t.TempDir()
		write = func(path, content string) {
			t.Helper()
			path = filepath.Join(dir, path)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
	)

	write("about", `<!DOCTYPE html><a href="https://example.com">Link</a><img src="/me.jpg">`)
	write("articles.atom", `<?xml version="1.0"?><img src="https://example.com/feed.jpg"/>`)
	write("assets/"+Release+"/stylesheets/ok.css", `a { background: url(/a.png); }`)
	require.NoError(t, checkThirdParty(dir))

	write("articles/bad", "\n<!doctype html><img src=\"https://example.com/a.jpg\"><img src=\"https://example.com/a.jpg\">")
	write("assets/"+Release+"/javascripts/bad.js", `fetch("https://example.com/js")`)
	write("assets/"+Release+"/stylesheets/bad.css", `@import "https://example.com/css";`)
	err := checkThirdParty(dir)
	require.ErrorContains(t, err, "articles/bad loads https://example.com/a.jpg")
	require.ErrorContains(t, err, "assets/"+Release+"/javascripts/bad.js loads https://example.com/js")
	require.ErrorContains(t, err, "assets/"+Release+"/stylesheets/bad.css loads https://example.com/css")

	joined, ok := err.(interface{ Unwrap() []error })
	require.True(t, ok)
	require.Len(t, joined.Unwrap(), 3)
}

func TestThirdPartyInHTML(t *testing.T) {
	const bad = "https://example.com/x"

	for _, page := range []string{
		`<script async src="` + bad + `"></script>`,
		`<SCRIPT SRC=` + bad + `></SCRIPT>`,
		`<img alt="a > b" src='` + bad + `'>`,
		`<img srcset="/a.jpg, ` + bad + ` 2x">`,
		`<picture><source srcset="` + bad + ` 100w,/b.jpg 200w"></picture>`,
		`<iframe src="` + bad + `"></iframe>`,
		`<video poster="` + bad + `"></video>`,
		`<link rel="stylesheet" href="` + bad + `">`,
		`<link rel="shortcut icon" href="` + bad + `">`,
		`<link rel="preconnect" href="` + bad + `">`,
		`<svg><image xlink:href="` + bad + `"/></svg>`,
		`<style>@font-face { src: local("A"), url("` + bad + `"); }</style>`,
		`<div style="background: url(` + bad + `)"></div>`,
		`<div style="background: url(&quot;` + bad + `&quot;)"></div>`,
		`<noscript><img src="` + bad + `"></noscript>`,
		`<script>const s = document.createElement("script"); s.src = "` + bad + `";</script>`,
		`<script type="module">import a from "` + bad + `";</script>`,
	} {
		require.Equal(t, []string{bad}, thirdPartyInHTML([]byte(page)), page)
	}
	require.Equal(t, []string{"//example.com/x"}, thirdPartyInHTML([]byte(`<script src="//example.com/x"></script>`)))

	for _, page := range []string{
		`<a href="` + bad + `">Link</a>`,
		`<link rel="alternate" href="` + bad + `"><link rel="canonical" href="` + bad + `"><link rel="me" href="` + bad + `">`,
		`<meta property="og:image" content="` + bad + `">`,
		`<!-- <script src="` + bad + `"></script> -->`,
		`<pre><code>&lt;script src="` + bad + `"&gt;</code></pre>`,
		`<style>/* url(` + bad + `) */</style>`,
		`<script>const link = "` + bad + `"; location.href = "` + bad + `";</script>`,
		`<img src="/a.jpg"><img src="a.jpg"><img src="data:image/png;base64,AAAA"><img>`,
		`<img src="https://brandur.org/a.jpg"><img src="https://nanoglyph-signup.brandur.org/a.jpg">`,
	} {
		require.Empty(t, thirdPartyInHTML([]byte(page)), page)
	}
}

func TestIsThirdParty(t *testing.T) {
	require.True(t, isThirdParty("https://notbrandur.org/a.jpg"))
	require.True(t, isThirdParty("https://brandur.org.example.com/a.jpg"))
	require.True(t, isThirdParty("https://example.com/%zz"))
	require.False(t, isThirdParty("https://BRANDUR.org:443/a.jpg"))
	require.False(t, isThirdParty("/%zz"))
}
