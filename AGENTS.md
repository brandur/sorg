# sorg

Static site generator for brandur.org.

## Go style

When declaring 3 or more variables on consecutive lines, prefer a `var` block over a run of `:=` declarations:

```go
var (
	numDays  = int(today.Sub(start).Hours()/24) + 1
	numWeeks = (numDays + 6) / 7
	weeks    = make([]ContributionWeek, numWeeks)
)
```

## Downloaded images

Articles, fragments, and pages can download an image at build time with the `DownloadedImage` template function, which takes where to store it under `content/photographs`, the URL of its original, and its width (a `@2x` version is made too):

```html
<img src="/photographs{{DownloadedImage "/fragments/rails-world-2024/evergreen" "https://www.dropbox.com/...&dl=1" 600}}">
```

Images are cropped to 3:2 (or 2:3 if they're portrait) like photos. For a screenshot or anything else that shouldn't be cropped, add the `"uncropped"` option after the width:

```html
<img src="/photographs{{DownloadedImage "/fragments/ten-years-before-noon/go-mod" "https://www.dropbox.com/...&dl=1" 650 "uncropped"}}">
```

An image is only made when its files don't already exist, so changing an existing image's crop or width means deleting its old files first.

## Footnotes

Footnotes use Goldmark's footnote syntax, with a space before each reference:

```markdown
This is a reference [^1] to a footnote.

[^1]: The footnote. A second paragraph in it is indented four spaces.
```

They're rendered by `modules/markdown/footnotes.go` as superscript numbers linking to a `<div class="footnotes">` at the end of the page. Footnotes keep the numbers they're written with and are listed in the order they're defined, so put them in order. A footnote that's never referenced or is defined twice fails the build. A reference to a footnote that doesn't exist isn't caught, and shows as literal text. Plain-text newsletter emails show them as `[1]`.

## Syntax highlighting

Code blocks that name a language are highlighted when the site is built, by Chroma in `modules/markdown/syntax.go`, so pages need no JavaScript for it. Its colors are in `content/stylesheets/syntax.css`, which is generated: after changing the themes or upgrading Chroma, update it with `UPDATE_SYNTAX_CSS=true go test ./modules/markdown/` (a test fails while it's out of date). Their layout (spacing, borders, and full-width blocks on phones) is in `content/stylesheets/tailwind_custom.css`.

## Photos in newsletter issues

Nanoglyph and Passages issues (`content/nanoglyphs/`, `content/passages/`, and their `-drafts` directories) can embed photos by the URL of their original, with no entry in `content/photographs/_other_meta.toml`:

```markdown
![Zlatnite Mostove (Golden Bridges)](https://www.dropbox.com/scl/fi/.../2W4A9053.JPG?rlkey=...&dl=0)

![Gondola](https://www.dropbox.com/scl/fi/.../2W4A9097.JPG?rlkey=...&dl=0 "portrait")
```

How it works (implemented in `modules/newsletter/newsletter.go`, with download jobs registered in `build.go`):

* **What's converted:** any Markdown image with an `http://` or `https://` source **on a line of its own**, from **any host, not just Dropbox**. The build downloads it, resizes it, and replaces it with `<img src="/photographs/..." class="wide">` (or `wide_portrait`), the same HTML that older issues write by hand. A non-Dropbox image on its own line is therefore served from the site, not hotlinked.
* **What's left alone:** images with local paths (like `/assets/images/...`), images inside a paragraph, and raw `<img>` tags. To hotlink a remote image, write it as a raw `<img>` tag.
* **Sizes:** 1200 wide, or 900 wide with the `"portrait"` title (any case), plus `@2x` versions. These match the conventions in `_other_meta.toml`.
* **Mistakes the build catches:** any other title (like a misspelled `"portrait"`), a Dropbox image that's left unconverted (not on a line of its own, indented, or two on one line, which would otherwise show as a broken image), two different photos with the same caption, a URL with no file extension, and a photo that fails to download. Plain Dropbox *links* in text are fine.
* **Mistakes it doesn't catch:** marking a landscape photo `"portrait"` or forgetting it on a portrait one (just the wrong size), and a non-Dropbox remote image that isn't converted (it's simply hotlinked).
* **Header photo:** an issue's `image_url` front matter can also be a remote URL. It's 900 wide when `image_orientation = "portrait"`.
* **Naming:** photos are stored as `content/photographs/<newsletter>/<issue slug>/<name>`. The name comes from the caption (alt text, or `image_alt` for the header photo), slugified with accents dropped and cut to 60 characters at a word, falling back to the original's file name when there's no caption. Two different photos with the same caption in one issue fail the build.
* **Replacing a photo:** a photo is only downloaded when its files don't already exist under its name. Swapping in a different photo with the same caption keeps the old one, so change the caption or delete the old files.
* **Dropbox links:** `dl=0` share links are rewritten to `dl=1` so they download the image rather than a preview page.
* **Email:** the HTML version gets absolute image URLs as before. The plain-text version is the raw Markdown, so it contains the original links.

Older issues still use entries in `_other_meta.toml`, which keep working.
