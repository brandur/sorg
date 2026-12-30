# Themes

A theme dresses up some of the site's pages as a special edition. It's a directory in `views/themes/` that mirrors `views/`. Any view that it has a file for is rendered instead of the normal one, with the same locals, and every other page stays as it is:

    views/index.tmpl.html                      # normal home page
    views/themes/shutter/index.tmpl.html    # home page in the Sequences & Shutter theme

This is how a theme replaces a page's markup. It happens in `themedView` (`theme.go`), which every rendered view goes through, so theming another page needs no Go code. Pages in `pages/` can't be themed.

## Choosing one

Themes are off by default. `THEME` turns one on for the whole site, and is the theme's directory name:

    THEME=shutter make dev

Production uses the default in `main.go`, which is `none`.

## /shutter

The home page in the Sequences & Shutter theme is always at `/shutter`, whatever `THEME` is, like `/feather` is the plain version. It's the edition's cover. `renderHome` (`build.go`) renders it from the theme's view, with the home page's locals. It's in search by a short description (`shutterDescription`).

### The rest of the site

Someone who visits `/shutter` gets the theme on every page from then on, until they leave it with the small × next to its name in the nav. There's only one version of each page, and it's dressed up in the browser:

* `/shutter` puts `shutter` = `on` in local storage. So does a link to any page with `?shutter`, like `/second-wave-api-first?shutter#first-wave`, for sharing the theme's version of it. That's then taken out of the address, so that reloading after leaving the theme doesn't bring it back.
* `views/_shutter_head.tmpl.html` is an inline script at the top of every page's `<head>`. When the theme is on, it adds the class `theme_shutter` to `<html>`, writes a link to `theme_shutter.css` into the page, which the browser waits for so that the normal page is never seen, and preloads the page's art. It also sends `/` to `/shutter`. Everyone else only pays for the script itself.
* The × removes the class and the stylesheet, so the page goes back to normal in place. On `/shutter`, it goes to `/`.

It covers every page with the site's nav, including newsletter issues on the web. Newsletter emails and pages with designs of their own (`/belize`, the quotes, `/feather`) don't have it.

## Sequences & Shutter

Inspired by the 1950s-style ad in [atom `hgsz7nc`](https://brandur.org/atoms/hgsz7nc): two inks on cream paper, and a character made of halftone dots that trail off down the page. Each page has one field of dots, at the top. More halftone than that is overwhelming.

* `layouts/themes/shutter.tmpl.html`: the cover's layout, with the usual nav and search.
* `content/stylesheets/theme_shutter.css`: the pieces that pages are made of (hero, headings, a mounted photo, lists, and so on), and what dresses up the site's other pages, described at the top. It's plain CSS. Colors and art are variables on `.theme_shutter`, with a second set for dark mode.
* `content/images/themes/shutter/`: the art, which is two characters and an object for each section of the site. Each is two images, a figure (`lady-light.webp`) and the field of dots behind it (`lady-dots-light.webp`), for each of light and dark mode, and again at half the size for phones (`-small`). They're full-length drawings of photographers made with an image model, whose colors were separated into the theme's two inks: solid for lines and small dots for tones. They're a background more than a feature, so the figure is a little faded at the top, and a ghost behind the lists, all the way down to their shoes. The art is 1200 by 1644 and drawn at twice that, and the CSS puts it behind the page, where the top goes under the nav and the rest under the hero and lists.
* `originals/themes/shutter/`: the drawings that the characters are made from, which aren't published. See "Remaking the art".
* `content/fonts/sansita/`: the display font, which is under the Open Font License.

The dots' colors are part of the art, so changing the variables in the CSS doesn't change them: change `MODES` in the script that makes it too.

It also dresses up the search popup, mostly by changing the Tailwind color variables that the popup uses, at the end of the stylesheet. 

### Speed

The art is by far the largest thing on the page, so most of what keeps it fast is there:

* The figure is only faded by the CSS (`mask-image` and `opacity`). Unfaded, it's a dozen flat colors, which lossless WebP makes tiny. With the fade in the image, it was over twice the size, and with fewer colors, the fade had visible steps. AVIF and lossy WebP are no smaller, because of all the hard-edged dots.
* Phones get art at half the size.
* `views/_shutter_head.tmpl.html`, before any stylesheets, preloads the two images that the visitor's character, mode, and window need. Browsers otherwise don't find a background until all the stylesheets are in. It has to pick the same ones as the CSS, or both are downloaded. They're not preloaded with high priority, which would hold up the stylesheets and so the first paint.
* The sequence's photo has a `sizes`, so phones don't get the 3000px version.

### Characters

The characters are on the cover, and on pages without art of their own, like `/about`. `THEME_CHARACTER` picks who it is: `lady` (the default, in `main.go`) or `gentleman`:

    THEME_CHARACTER=gentleman make dev

Visitors can switch with the small toggle above the headline, and their browser remembers it (`shutter_character` in local storage). `?character=gentleman` or `?character=lady` in the URL comes before that, but only for that page view. The script for the toggle (`data-shutter-toggle`) is in the cover's view.

To add another, make its art (see below), and add its name to `themeCharacters` in `theme.go`, `views/_shutter_head.tmpl.html`, the toggle on the cover, and rules for it in `theme_shutter.css`.

### /lady

All of the lady, larger than on the cover, not faded, and with dots across the page. It isn't linked from anywhere, but on the cover, clicking her camera (with a flash) or double-clicking her in the toggle goes there, and it's in search, which finds it by the hidden description in `pages/lady.tmpl.html`. That's also the alt text, since she's a background image. Like the cover, it always has the theme, and turns it on for the rest of the site.

A toggle above the headline switches between three versions of her, and isn't remembered:

* `lady-poster`: the drawing that's on the cover.
* `lady-remaster`, the default: a painting of the same pose, in the same two inks. Its colors run into each other, so `separate_painting` in the script turns them into ink and red instead of `separate`.
* `lady-full`: the painting in its own colors, over the remaster's dots, which is meant to be jarring. It's the only art that isn't in two inks, and it's the same in light and dark mode.

The art has a shape of its own: `POSTER_SIZE` in the script, whose proportions (1.4125) are also in the `.shutter_poster` rules in `theme_shutter.css`, so that the page is as tall as she is.

### Remaking the art

`scripts/theme_shutter_art.py` turns the drawings into the finished art. It needs Google Chrome and [uv](https://docs.astral.sh/uv/), which installs its Python packages, and takes a couple of minutes for all of it:

    uv run scripts/theme_shutter_art.py                  # all of it
    uv run scripts/theme_shutter_art.py gentleman        # one of them
    uv run scripts/theme_shutter_art.py --out tmp/art    # somewhere else, to compare

If uv is installed with mise but has no version set ("No version is set for shim"), put `mise x uv --` in front, like `mise x uv -- uv run scripts/theme_shutter_art.py`.

Without changes, it makes the same pixels as the files that are committed. Its opening comment says how it works.

The originals, which were made with an image model and traced to SVG:

| Drawing | Used for |
| --- | --- |
| `photographer-v4.{svg,png}` | `lady`, and `lady-poster` for `/lady` |
| `photographer-remaster-*` | `lady-remaster` and `lady-full` for `/lady`: a more detailed painting of her, whose master is the PNG. The WebPs are smaller copies, which nothing uses |
| `gentleman-action.{svg,png}` | `gentleman`, mirrored so that his camera points at the headline |
| `gentleman.{svg,png}` | Nothing yet: the same man standing, without a camera |
| `rotary-press.{svg,png}` | `/articles` |
| `teletype.{svg,png}` | `/atoms` and old tweets |
| `notebook.{svg,png}` | `/fragments` |
| `carrier-pigeon.{svg,png}` | `/newsletter`, and the lists of Nanoglyph and Passages issues |
| `filmstrip.{svg,png}` | `/sequences` and `/photos` |
| `john-muir-trail.{svg,png}` | `/john-muir-trail` |
| `mainframe.{svg,png}` | `/stats` |
| `airliner.{svg,png}` | `/now` |
| `atomic-laptop.{svg,png}` | `/uses` |

Single articles, fragments, atoms, sequences, and newsletter issues have no drawing, because it was behind their text or hidden by their photo. They have a field of dots by itself (`plain`). It's reddest behind the headline, and fades slowly into small, faint dots beside the start of the story.

The script reads the SVGs. The PNGs are for looking at, or for giving to an image model to make another in the same style.

To change how the art looks:

* **How faded it is:** `--shutter-figure-strength` in the CSS for all of it. Pages other than the cover have a lower one, along with `--shutter-dots-strength` for the red field, and lower still on phones. There the art is only a background: it's as large as the cover's, but no room is left for it, so that the text comes first.
* **How sharp the objects are:** `THING_BLUR` and `THING_PITCH` in the script. They're drawn with hard outlines, which looked like cartoons next to the characters, so they're blurred and then printed only as large dots, with no solid ink or cut-out silhouette. Fading them alone didn't help. A drawing that's then hard to make out, like the mountain, can have its own `blur`, `pitch`, and `colors` in `CHARACTERS`, and `feather` fades out its sides if it's cut off there.
* **Where a character is:** `left`, `top`, and `glow` in `CHARACTERS`. Keep the camera clear of the headline from 768px wide up.
* **The red field:** `draw_dots`. Keep it faint under the nav and behind the lists.

To convert another drawing:

1. Use a full-length SVG with flat colors, a transparent background, and `fill="#rrggbb"` attributes, like the others. Put it in `originals/themes/shutter/`.
2. Add it to `CHARACTERS`. `size` is four times its size on the page, in its own proportions: the lady is 1250px tall, and the gentleman is 1040px, crouching.
3. Run the script with `--colors` to see how much ink and red each color becomes, and adjust `separate` (or `separate_thing`, for objects) if it has colors that the others don't. Check that faces stay light, and that dark things like a camera don't turn gray.
4. Follow "Characters" above for a character, or "Other pages" below for an object. Look at it in light and dark mode, at 390, 800, 1300, and 1440px wide.

A browser may hold on to old art after it's remade, so use a fresh profile or a hard reload when checking.

### Other pages

A new page that uses the `atoms` or `sequences` layout gets the paper, type, and colors without doing anything. To give it the rest:

* **Art:** `{{- define "shutter_art" -}}airliner{{- end -}}` at the top of its template, which ends up in `data-shutter-art` on `<html>`. Without it, it gets the lady (or the gentleman, for anyone who's picked him). Use `plain` for a page that's mostly text. New art also needs rules in `theme_shutter.css`, next to the others, which `TestShutterArt` checks.
* **An introduction over the art:** the class `shutter_hero` around the title and what follows it, and `shutter_headline` on the title, or also `shutter_headline_long` if it's more than a word or two. If they're in a padded box with the page's content, put `shutter_flush` on the box. The art fades from below it, so a page without one has its small text over the strongest part.
* **A line above the title:** `{{template "views/_shutter_kicker.tmpl.html" "Plate I · The press room"}}`. The nav's pages are plates I to IX, in order, and what's under them has the same number.
* **A list by year:** `shutter_index` for articles and fragments, or `shutter_log` for denser ones like `/twitter`.
* **Beside a story:** `shutter_story` around the story and what's next to it, and `shutter_colophon` on its title, date, and so on, for rules with a diamond where they cross.
* **Text:** `shutter_prose` around text that's sans-serif on the normal site but should be set like an article's.
* **Below a story:** `shutter_endnote` on each block, for a rule with a diamond, and `data-shutter-label` on the `container` in it, for a label like "Notes".
* **Photos:** `shutter_print` around one at the top of a piece (with `--shutter-photo-width` in the CSS if it shouldn't fill the window), or `shutter_prints` around a column of them, for a mat and an inked line.

Anything that should only be seen in the theme has Tailwind's `hidden` class, which the theme's CSS overrides, and `data-search-skip`, so that it's not in search. The `hidden` attribute can't be overridden.

Classes that start with `shutter_` do nothing without the theme. Tailwind's utilities are in a cascade layer, so any rule in `theme_shutter.css` beats them, but `tailwind_custom.css` isn't in one, and overriding it takes a selector that starts with `:root.theme_shutter`.

On `/stats`, the series colors are the theme's own, and were checked for color blindness and contrast on both papers, so change them together.

When checking a page, look at it in light and dark mode at 390, 800, 1300, and 1700px wide, and further down the page, where the figure should be gone.
