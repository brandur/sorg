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

JPEGs, PNGs, and WebPs also get an AVIF version, which pages use automatically: write a plain `<img>`, and the end of the build wraps it in a `<picture>` (`picture.go`). Feeds and newsletter emails don't use them. CSS shouldn't assume that a photo's `<img>` is a direct child of its container. See "AVIF" in `docs/photographs.md`.

To have an image open larger when it's clicked, link it to its `@2x` version (`<a href="/photographs/fragments/x/y@2x.png"><img ...></a>`). See "Lightbox" in `docs/images.md`.

An image is only made when its files don't already exist, so changing an existing image's crop or width means deleting its old files first.

Browsers cache photos and videos for 30 days and fonts for a year, so when changing one that's already published, give it a new name rather than replacing it. Images in `content/images` are only cached for a day. CSS and JavaScript get a new URL by themselves when they change (`version.go`). See "Caching" in `docs/deployment.md`.

## Social cards

Articles, fragments, Nanoglyph and Passages issues, and atoms get a banner for Twitter and other sites drawn at build time (`internal/socialcard`, hooked up in `social_card.go`): a title over the image at the top of the piece (or a photo of waves) with a minimap of the text, or an atom's own words. A `card@2x.jpg` in `content/images/<slug>/` (or `fragments/<slug>/`, `nanoglyphs/<slug>/`, or `passages/<slug>/` there) goes behind the title of a piece without an image at its top. A `twitter@2x.jpg` there, or an atom's first photo, takes the banner's place. They're drawn by `make build` but not `make dev`, and published like photographs. See "Social cards" in `docs/photographs.md`.

## Sequences

`/sequences` shows the newest ten entries at full size (`sequencesIndexLarge` in `build.go`), and the rest as contact sheets, one per year, so that it's possible to get to the end of the page. A frame has its entry's first photo, and links to its page. "Enlarge 2024" opens a year's entries at full size. An entry's `id` is only on one of its two copies there (`OnSheet` in `_entry.tmpl.html`), so a link to `/sequences#001` goes to its frame. The styles are in `tailwind_custom.css`, and are the same in every theme but Dead Letters, where each row is a strip of old negatives (`theme_dead.css`; see "Film" in `docs/dead_letters_art.md`).

## Photo descriptions

Every photo on an atom has a `description` in `content/atoms/_meta.toml`:

```toml
[[atoms.photos]]
  description = "Front of the hat, with 'WAL STREET.' in orange letters like a newspaper's masthead."
```

It's the photo's alt text, on the site and in the feed, and is indexed with the atom's text so that search finds the atom by what's in its photos (`atomSearchHTML` in `search_documents.go`). When adding a photo to an atom, look at it and write one: a sentence or two on what it shows, including the place or thing the atom says it is. Copy any prominent text in it exactly, misspellings included, and check small text by zooming in. Nothing fails if it's missing, but the photo has no alt text and can't be searched.

## Footnotes

Footnotes use Goldmark's footnote syntax, with a space before each reference:

```markdown
This is a reference [^1] to a footnote.

[^1]: The footnote. A second paragraph in it is indented four spaces.
```

They're rendered by `internal/markdown/footnotes.go` as superscript numbers linking to a `<div class="footnotes">` at the end of the page. Footnotes keep the numbers they're written with and are listed in the order they're defined, so put them in order. A footnote that's never referenced or is defined twice fails the build. A reference to a footnote that doesn't exist isn't caught, and shows as literal text. Plain-text newsletter emails show them as `[1]`.

## Syntax highlighting

Code blocks that name a language are highlighted when the site is built, by Chroma in `internal/markdown/syntax.go`, so pages need no JavaScript for it. Its colors are in `content/stylesheets/syntax.css`, which is generated: after changing the themes or upgrading Chroma, update it with `UPDATE_SYNTAX_CSS=true go test ./internal/markdown/` (a test fails while it's out of date). Their layout (spacing, borders, and full-width blocks on phones) is in `content/stylesheets/tailwind_custom.css`.

## Photos in newsletter issues

Nanoglyph and Passages issues (`content/nanoglyphs/`, `content/passages/`, and their `-drafts` directories) can embed photos by the URL of their original, with no entry in `content/photographs/_other_meta.toml`:

```markdown
![Zlatnite Mostove (Golden Bridges)](https://www.dropbox.com/scl/fi/.../2W4A9053.JPG?rlkey=...&dl=0)

![Gondola](https://www.dropbox.com/scl/fi/.../2W4A9097.JPG?rlkey=...&dl=0 "portrait")
```

How it works (implemented in `internal/newsletter/newsletter.go`, with download jobs registered in `build.go`):

* **What's converted:** any Markdown image with an `http://` or `https://` source **on a line of its own**, from **any host, not just Dropbox**. The build downloads it, resizes it, and replaces it with `<img src="/photographs/..." class="wide">` (or `wide_portrait`), the same HTML that older issues write by hand. A non-Dropbox image on its own line is therefore served from the site, not hotlinked.
* **What's left alone:** images with local paths (like `/assets/images/...`), images inside a paragraph, and raw `<img>` tags. Any of these that are remote fail the build (see "Third parties").
* **Sizes:** 1200 wide, or 900 wide with the `"portrait"` title (any case), plus `@2x` versions. These match the conventions in `_other_meta.toml`.
* **Mistakes the build catches:** any other title (like a misspelled `"portrait"`), a Dropbox image that's left unconverted (not on a line of its own, indented, or two on one line, which would otherwise show as a broken image), two different photos with the same caption, a URL with no file extension, a photo that fails to download, and any other remote image that isn't converted (only `make build` catches that one, not the development loop). Plain Dropbox *links* in text are fine.
* **Mistakes it doesn't catch:** marking a landscape photo `"portrait"` or forgetting it on a portrait one (just the wrong size).
* **Header photo:** an issue's `image_url` front matter can also be a remote URL. It's 900 wide when `image_orientation = "portrait"`.
* **Naming:** photos are stored as `content/photographs/<newsletter>/<issue slug>/<name>`. The name comes from the caption (alt text, or `image_alt` for the header photo), slugified with accents dropped and cut to 60 characters at a word, falling back to the original's file name when there's no caption. Two different photos with the same caption in one issue fail the build.
* **Replacing a photo:** a photo is only downloaded when its files don't already exist under its name. Swapping in a different photo with the same caption keeps the old one, so change the caption or delete the old files.
* **Dropbox links:** `dl=0` share links are rewritten to `dl=1` so they download the image rather than a preview page.
* **Email:** the HTML version gets absolute image URLs as before. The plain-text version is the raw Markdown, so it contains the original links.

Older issues still use entries in `_other_meta.toml`, which keep working.

## CI

`.github/workflows/ci.yaml` builds the site at the same time as it runs the checks, and deploys once they've all succeeded (`scripts/wait_for_jobs.sh`). In the deploy jobs, anything that writes to S3 or elsewhere has to go after "Wait for checks", and a new check job has to be added to what it waits for. The lint and Tailwind jobs only check out the files they need. See "CI" in `docs/deployment.md`.

## Themes

A theme is a special edition of some of the site's pages, in `views/themes/<theme>/`, which mirrors `views/`: a file there is rendered in place of the view with the same path, with the same locals (`themedView` in `theme.go`). `THEME` turns one on for the whole site (default `none`). The themes are `shutter` (Sequences & Shutter), `dead` (Dead Letters), and `soundings` (Soundings), whose home pages are also always rendered at `/shutter`, `/dead`, and `/soundings`, whatever `THEME` is (`renderHome` in `build.go`). The four home page views are separate, so a change to a page's content or locals must be made in all of them.

Every other page has one version. Visiting `/shutter`, or any page with `?shutter` in its URL, turns the theme on in the visitor's browser until they click the × in the nav, and `views/_shutter_head.tmpl.html` then dresses each page up with `content/stylesheets/theme_shutter.css`. Classes that start with `shutter_` in ordinary templates are for it, and do nothing otherwise. A new page should have `shutter_hero` around its introduction and `shutter_headline` on its title, and look right both with and without the theme. See `docs/themes.md`.

The Sequences & Shutter theme's characters (`THEME_CHARACTER`, `lady` or `gentleman`, which visitors can also switch between) are generated: `scripts/theme_shutter_art.py` makes `content/images/themes/shutter/` from the drawings in `originals/themes/shutter/`. Don't edit the WebPs by hand. See "Remaking the art" in `docs/themes.md`. The objects at the top of its sections (the press, the typewriter, and so on) are photographs made with Codex: read `docs/shutter_objects.md` before changing or adding one.

Dead Letters works the same way, with `/dead`, `/astrid`, or `?dead`, `views/_dead_head.tmpl.html`, and `content/stylesheets/theme_dead.css`. It uses the same `shutter_` classes, so check a new page in both themes; only one is ever on. It's always dark: choosing light mode there gets cybergoth mode instead (`.cybergoth` on `<html>`), which has colors and art of its own, so check a change in both. Its art in `content/images/themes/dead/` is also generated, by `scripts/theme_dead_art.py`. Read `docs/dead_letters_art.md` before changing it. Visitors can switch Astrid's outfit in each mode (`data-outfit`), and every page that shows her uses it. One secret outfit, `light`, is in both modes. Where she isn't at the top of a page, she's at its end: a cameo after an article, or her eyes or a photo booth at the foot of others (`views/_dead_end.tmpl.html`, `_dead_eyes.tmpl.html`, and `_dead_booth.tmpl.html`), so give a new page one of them. Newsletter issues, fragments, single atoms, and single sequences are the exceptions. See "Dead Letters" in `docs/themes.md`.

Soundings, at `/soundings`, is the whole archive as a dive, where depth is time: a reef at the top, the sea floor under the first article, and a day's worth of water for each day between pieces. It works like the others, with `/soundings` or `?soundings` and `views/_soundings_head.tmpl.html`. Pages with a date are at its depth, in the same color as it is in the dive (`soundings_depth.go`), and ones without are on deck, above the water. A new page has to define `soundings_page` as `survey` (an index), `article` (anything with a date), or `deck` (anything without), which a test checks, and use the matching `views/_soundings_*.tmpl.html` partials. Newsletter emails have none of it. `soundings.go` puts together what's on it, `content/javascripts/soundings.js` has everything that moves, and its art in `content/images/themes/soundings/` is made from `originals/themes/soundings/` by `scripts/theme_soundings_art.py`. Read `docs/soundings_art.md` before drawing more, for the prompts and references that keep it in one style. All of the art is also on a secret page, `/deep`, so add anything new to `content/deep/_meta.toml` (a test checks). Dark mode is a night dive with a torch, so check a change in both modes, and on a phone, where it's composed differently. See "Soundings" in `docs/themes.md`.

## Crying

`/crying` has a design of its own: a painted city with flying cars, in layers, with traffic drawn on a canvas between them. It's at sunset in light mode and on a rainy night in dark mode, so check a change in both. Its art in `content/images/crying/` is generated by `scripts/crying_art.py` from a 3D scene in `scripts/crying_scene.py`, so don't edit it by hand. The camera's numbers are in both the scene and the page's script, and must match. See `docs/crying_art.md`.

## Lies

`/lies` is made like `/crying`: B-25s from a 3D model (`scripts/lies_scene.py`), painted by `scripts/lies_art.py` into `content/images/lies/`, and moved on a canvas. Light mode is "the official version", like a recruiting poster, and dark mode is what really happened, with the same planes in the same places, so check a change in both. It borrows brushes from `scripts/crying_art.py` and `/crying`'s `edge` image, so check `/lies` after changing those. After changing the formation, copy what the script prints into the page's script. See `docs/lies_art.md`.

## Third parties

Pages don't load anything from other domains: no scripts, stylesheets, fonts, images, or embeds. `make build` fails if one does, naming the page and URL, so CI can't deploy it (`checkThirdParty` in `third_party.go`). `brandur.org` and its subdomains are allowed, and so are ordinary links. The development loop doesn't check. A URL that a script puts together as it runs isn't caught, and neither are feeds or emails, which aren't checked.

## Stats

`/stats` shows who visits the site, from CloudFront's standard logs (in `s3://logs-brandur/brandur.org/`, deleted after a year). It's built from daily summaries of them, which aren't in the repo. See `docs/stats.md` for the full picture:

* **Summaries:** `YYYY-MM-DD.json`, one per UTC day, made by `internal/stats`, in the private, versioned `s3://brandur.org-stats/` bucket. They hold only totals, site paths, and short names (bots, browsers, referring hostnames, edge locations), including things `/stats` doesn't show yet, since they can't be added once logs expire. A visitor is an IP address and user agent on one day, which is only held in memory while summarizing. Summaries are the only record once a day's logs expire, so the bucket has no expiry.
* **Local copy:** builds read summaries from `STATS_DIR` (default `./tmp/stats`) and never touch the network. `make stats-sync` copies them from S3, fetching only new ones. Without them, `/stats` says there are no stats yet.
* **Updating:** sorg CI runs daily at 04:10 UTC as well as on pushes. Its production job does what `make stats-update` does: it syncs summaries, downloads logs only for days in the last week that have none, and summarizes them before building (`make stats-summarize`), then uploads the new ones once checks have passed (`make stats-upload`). A day is summarized 4 hours after it ends so that late logs have arrived (`statsLogDelay`), and a summary is never redone, so delete one (in S3 and locally) to redo it. `STATS_DAYS=365 make stats-update` backfills.
* **Right now:** `make stats-now` prints traffic over the last 6 hours (`STATS_HOURS` for up to 24) in the terminal, straight from the logs, compared to the same hours yesterday and a week ago (`site_stats_now.go`).
* **Kinds of visitor:** humans are deliberately undercounted. A browser only counts as human if it viewed a page, loaded an asset or used search, used HTTP/2 or HTTP/3, and viewed no more than 50 pages. Other browser user agents are "suspicious" (`unverified` in summaries) and shown as bots. Feed readers must say so in their user agent. The rules are in `visitor.kind` and tested in `internal/stats/stats_test.go`.
* **Rendering:** `renderStats` in `site_stats.go` reads every summary and renders `views/stats/index.tmpl.html`, with charts drawn as SVG at build time. Each chart is a 100 by 100 viewBox stretched to the page's width, with HTML axis labels, and carries its daily values in `data-values` for the tooltip script at the end of the page. The top six pieces in each "most read writing" table get a small chart, marked with when they were published. The series colors were checked for color blindness and contrast against the page's light and dark backgrounds, so change them together.
