# Themes

A theme dresses up some of the site's pages as a special edition. It's a directory in `views/themes/` that mirrors `views/`. Any view that it has a file for is rendered instead of the normal one, with the same locals, and every other page stays as it is:

    views/index.tmpl.html                      # normal home page
    views/themes/shutter/index.tmpl.html    # home page in the Sequences & Shutter theme

This happens in `themedView` (`theme.go`), which every rendered view goes through, so theming another page needs no Go code. Pages in `pages/` can't be themed.

## Choosing one

Themes are off by default. `THEME` turns one on for the whole site, and is the theme's directory name:

    THEME=shutter make dev

Production uses the default in `main.go`, which is `none`.

## /shutter

The home page in the Sequences & Shutter theme is always at `/shutter`, whatever `THEME` is, like `/feather` is the plain version. `renderHome` (`build.go`) renders it from the theme's view, with the home page's locals. It's in search by a short description (`shutterDescription`). It's an ordinary page otherwise: its links go to the normal site.

In the nav, the theme's layout replaces "brandur.org" with the edition's name, linked to `/shutter`, and a small × that goes back to `/` (the `nav_name` block in `views/_nav.tmpl.html`).

Following links from there and staying in the theme isn't supported yet. It'd need themed versions of the pages it links to.

## Sequences & Shutter

Inspired by the 1950s-style ad in [atom `hgsz7nc`](https://brandur.org/atoms/hgsz7nc): two inks on cream paper, and a character made of halftone dots that trail off down the page. Only the home page has it so far, which is at `/shutter`. That one field of dots is the only halftone, because more of it is overwhelming.

* `layouts/themes/shutter.tmpl.html`: the layout, with the usual nav and search. Pages define `shutter_content`.
* `content/stylesheets/theme_shutter.css`: the pieces that pages are made of (hero, headings, a mounted photo, lists, and so on), listed at the top. It's plain CSS and only loaded by the layout. Colors and art are variables on `.theme_shutter`, with a second set for dark mode.
* `content/images/themes/shutter/`: the characters. Each is two images, a figure (`lady-light.webp`) and the field of dots behind it (`lady-dots-light.webp`), for each of light and dark mode, and again at half the size for phones (`-small`). They're full-length drawings of photographers made with an image model, whose colors were separated into the theme's two inks: solid for lines and small dots for tones. They're a background more than a feature, so the figure is a little faded at the top, and a ghost behind the lists, all the way down to their shoes. The art is 1200 by 1644 and drawn at twice that, and the CSS puts it behind the page, where the top goes under the nav and the rest under the hero and lists.
* `originals/themes/shutter/`: the drawings that the characters are made from, which aren't published. See "Remaking the art".
* `content/fonts/sansita/`: the display font, which is under the Open Font License.

The dots' colors are part of the art, so changing the variables in the CSS doesn't change them: change `MODES` in the script that makes it too.

It also dresses up the search popup, mostly by changing the Tailwind color variables that the popup uses, at the end of the stylesheet. The /search page isn't themed.

### Speed

The art is by far the largest thing on the page, so most of what keeps it fast is there:

* The figure is only faded by the CSS (`mask-image` and `opacity`). Unfaded, it's a dozen flat colors, which lossless WebP makes tiny. With the fade in the image, it was over twice the size, and with fewer colors, the fade had visible steps. AVIF and lossy WebP are no smaller, because of all the hard-edged dots.
* Phones get art at half the size.
* A script at the top of the layout, before any stylesheets, preloads the two images that the visitor's character, mode, and window need. Browsers otherwise don't find a background until all the stylesheets are in. It has to pick the same ones as the CSS, or both are downloaded. They're not preloaded with high priority, which would hold up the stylesheets and so the first paint.
* The sequence's photo has a `sizes`, so phones don't get the 3000px version.

### Characters

`THEME_CHARACTER` picks who's on the page: `lady` (the default, in `main.go`) or `gentleman`:

    THEME_CHARACTER=gentleman make dev

Visitors can switch with the small toggle above the headline, and their browser remembers it (`shutter_character` in local storage). `?character=gentleman` or `?character=lady` in the URL comes before that, but only for that page view. The script for the toggle (`data-shutter-toggle`) is in the layout.

To add another, make its art (see below), and add its name to `themeCharacters` in `theme.go`, the script in the layout, the toggle in the home page, and rules for it in `theme_shutter.css`.

### Remaking the art

`scripts/theme_shutter_art.py` turns the drawings into the finished art. It needs Google Chrome and [uv](https://docs.astral.sh/uv/), which installs its Python packages, and takes about half a minute:

    uv run scripts/theme_shutter_art.py                  # all characters
    uv run scripts/theme_shutter_art.py gentleman        # one of them
    uv run scripts/theme_shutter_art.py --out tmp/art    # somewhere else, to compare

If uv is installed with mise but has no version set ("No version is set for shim"), put `mise x uv --` in front, like `mise x uv -- uv run scripts/theme_shutter_art.py`.

Without changes, it makes the same pixels as the files that are committed. Its opening comment says how it works.

The originals, which were made with an image model and traced to SVG:

| Drawing | Used for |
| --- | --- |
| `photographer-v4.{svg,png}` | `lady` |
| `gentleman-action.{svg,png}` | `gentleman`, mirrored so that his camera points at the headline |
| `gentleman.{svg,png}` | Nothing yet: the same man standing, without a camera |

The script reads the SVGs. The PNGs are for looking at, or for giving to an image model to make another in the same style.

To change how the art looks:

* **How faded it is:** `--shutter-figure-strength` in the CSS for all of it. For the fade down to the lists, change `GHOST` or `fade` in the script, run it, and paste what it prints with `--fade` into the CSS's `mask-image`, since the dots behind the figure allow for it. This took a few rounds to get right. The feet should never fade out entirely, and the text over them has to be easy to read in both modes.
* **Where a character is:** `left`, `top`, and `glow` in `CHARACTERS`. Keep the camera clear of the headline from 768px wide up.
* **The red field:** `draw_dots`. Keep it faint under the nav and behind the lists.

To convert another drawing:

1. Use a full-length SVG with flat colors, a transparent background, and `fill="#rrggbb"` attributes, like the others. Put it in `originals/themes/shutter/`.
2. Add it to `CHARACTERS`. `size` is four times its size on the page, in its own proportions: the lady is 1250px tall, and the gentleman is 1040px, crouching.
3. Run the script with `--colors` to see how much ink and red each color becomes, and adjust `separate` if it has colors that the others don't. Check that faces stay light, and that dark things like a camera don't turn gray.
4. Follow "Characters" above to add it to the page. Look at it in light and dark mode, at 390, 800, 1300, and 1440px wide.

A browser may hold on to old art after it's remade, so use a fresh profile or a hard reload when checking.

### Other pages

To theme another page, like the list of articles, add `views/themes/shutter/articles/index.tmpl.html`:

    {{- template "layouts/themes/shutter.tmpl.html" . -}}

    {{- define "title" -}}Articles{{.TitleSuffix}}{{- end -}}

    {{- define "shutter_content" -}}
    <h1 class="shutter_headline">Articles</h1>
    ...
    {{- end -}}

A running `make dev` notices changes to a themed view, but needs a restart to notice a new one.
