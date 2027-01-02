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

### The foot

Every page with the site's nav ends with `views/_foot.tmpl.html`: a link home and one to the top, for the end of a long page on a phone. It's in the layouts, and in the few pages that include the nav themselves. Each theme shows its own name there, linked to its own cover, like in the nav, so a new theme needs one too. "Top" is an ordinary link to `#top`, which browsers jump to without animation, as long as nothing sets `scroll-behavior`.

In Soundings, where pages end with a picture, it's under it: the water below the boat goes on down, and the sea floor fades into the dark. Its background has to match the bottom of `.soundings_afloat`. `/soundings` and `/deep` have it under the sea floor too. Newsletter emails don't have one.

## Social cards

`/shutter`, `/dead`, and `/soundings` each have a card for when they're shared on Twitter and the like: a small cover, in `card@2x.jpg` next to the theme's art (`card-2@2x.jpg` for Soundings, since a new one needs a new name: see `scripts/theme_social_cards.py`). Other pages have the same cards whether or not a theme is on, because the sites that show them don't run the scripts that turn it on.

They're drawn from `originals/themes/<theme>/card.html`, with the site's own art, fonts, and colors:

    python3 scripts/theme_social_cards.py

Keep type and dots large, since cards are often shown at 500px wide, and the bottom left clear, which is where Twitter puts the title. Twitter keeps an image for as long as its address is the same, so give a changed one a new name, in the script and in `renderHome`.

## Sequences & Shutter

Inspired by the 1950s-style ad in [atom `hgsz7nc`](https://brandur.org/atoms/hgsz7nc): two inks on cream paper, and a character made of halftone dots that trail off down the page. Each page has one field of dots, at the top. More halftone than that is overwhelming.

* `layouts/themes/shutter.tmpl.html`: the cover's layout, with the usual nav and search.
* `content/stylesheets/theme_shutter.css`: the pieces that pages are made of (hero, headings, a mounted photo, lists, and so on), and what dresses up the site's other pages, described at the top. It's plain CSS. Colors and art are variables on `.theme_shutter`, with a second set for dark mode.
* `content/images/themes/shutter/`: the art, which is two characters and an object for each section of the site. Each is two images, a figure (`lady-light.webp`) and the field of dots behind it (`lady-dots-light.webp`), for each of light and dark mode, and again at half the size for phones (`-small`). The characters are full-length drawings of photographers made with an image model, whose colors were separated into the theme's two inks: solid for lines and small dots for tones. They're a background more than a feature, so the figure is a little faded at the top, and a ghost behind the lists, all the way down to their shoes. The art is 1200 by 1644 and drawn at twice that, and the CSS puts it behind the page, where the top goes under the nav and the rest under the hero and lists.
* `originals/themes/shutter/`: the drawings and photographs that the art is made from, which aren't published. See "Remaking the art".
* `content/fonts/sansita/`: the display font, which is under the Open Font License.
* `content/fonts/courier_prime/`: a typewriter font, cut down to Latin letters, and also under the Open Font License. Atoms are typed in it, and only their pages download it. To have them in the serif again, remove `shutter_typed` in `views/atoms/_atom.tmpl.html`.

The dots' colors are part of the art, so changing the variables in the CSS doesn't change them: change `MODES` in the script that makes it too.

It also dresses up the search popup, mostly by changing the Tailwind color variables that the popup uses, at the end of the stylesheet. 

### Speed

The art is by far the largest thing on the page, so most of what keeps it fast is there:

* The figure is only faded by the CSS (`mask-image` and `opacity`). Unfaded, it's a dozen flat colors, which lossless WebP makes tiny. With the fade in the image, it was over twice the size, and with fewer colors, the fade had visible steps. AVIF and lossy WebP are no smaller, because of all the hard-edged dots.
* Phones get art at half the size.
* Objects and `plain` have dots that repeat every 13 pixels exactly (`EVEN_PITCH`), and that come in steps of size (`EVEN_STEP`), so that WebP finds the same ones again and again. The two together took `plain` from 71 KB to 29, and it looks the same. Keep it that way if the pitch changes.
* Where an object covers the field, whole dots get smaller. Fading them instead puts a gradient in each, which made the field nearly twice as large.
* An object has seven colors (`composite_thing`), and its dots end where the CSS has faded them to almost nothing.
* `views/_shutter_head.tmpl.html`, before any stylesheets, preloads the two images that the visitor's character, mode, and window need. Browsers otherwise don't find a background until all the stylesheets are in. It has to pick the same ones as the CSS, or both are downloaded. They're not preloaded with high priority, which would hold up the stylesheets and so the first paint.
* The sequence's photo has a `sizes`, so phones don't get the 3000px version.

### Characters

The characters are on the cover, and on pages without art of their own, like `/human`. `THEME_CHARACTER` picks who it is: `lady` (the default, in `main.go`) or `gentleman`:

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
| `rotary-press.webp` | `/articles` |
| `teletype.webp` | `/atoms` and old tweets |
| `notebook.webp` | `/fragments` |
| `carrier-pigeon.webp` | `/newsletter`, and the lists of Nanoglyph and Passages issues |
| `filmstrip.webp` | `/sequences` and `/photos` |
| `john-muir-trail.webp` | `/john-muir-trail` |
| `mainframe.webp` | `/stats` |
| `airliner.webp` | `/now` |
| `microphone.webp` | `/about` |
| `atomic-laptop.webp` | `/uses` |

The objects were drawings too, as SVGs and PNGs in the same directory. They were deleted once nothing used them, and are in Git's history (`git show b40edc98:originals/themes/shutter/mainframe.svg`). Dead Letters has objects of its own (see `dead_letters_art.md`).

Single articles, fragments, atoms, sequences, and newsletter issues have no drawing, because it was behind their text or hidden by their photo. They have a field of dots by itself (`plain`). It's reddest behind the headline, and fades slowly into small, faint dots beside the start of the story.

For the characters, the script reads the SVGs. Their PNGs are for looking at, or for giving to an image model to make another in the same style.

To change how the art looks:

* **How faded it is:** `--shutter-figure-strength` in the CSS for all of it. Pages other than the cover have a lower one, along with `--shutter-dots-strength` for the red field, and lower still on phones. There the art is only a background: it's as large as the cover's, but no room is left for it, so that the text comes first.
* **How the objects are printed:** the `THING_` settings in the script. See `shutter_objects.md`.
* **Where a character or object is:** `left` and `top` in `CHARACTERS` and `THINGS`. Keep the camera clear of the headline from 768px wide up.
* **The red field:** `draw_dots`. Keep it faint under the nav and behind the lists.

To convert another drawing of a character:

1. Use a full-length SVG with flat colors, a transparent background, and `fill="#rrggbb"` attributes, like the others. Put it in `originals/themes/shutter/`.
2. Add it to `CHARACTERS`. `size` is four times its size on the page, in its own proportions: the lady is 1250px tall, and the gentleman is 1040px, crouching.
3. Run the script with `--colors` to see how much ink and red each color becomes, and adjust `separate` if it has colors that the others don't. Check that faces stay light, and that dark things like a camera don't turn gray.
4. Follow "Characters" above. Look at it in light and dark mode, at 390, 800, 1300, and 1440px wide.

A browser may hold on to old art after it's remade, so use a fresh profile or a hard reload when checking.

#### Objects

An object is a photograph made with Codex, printed on the same grid of dots as the red field. See `shutter_objects.md` for how they were decided on, what was tried and didn't work, what to ask for to make another that matches, and how to add it.

### Other pages

A new page that uses the `atoms` or `sequences` layout gets the paper, type, and colors without doing anything. To give it the rest:

* **Art:** `{{- define "shutter_art" -}}airliner{{- end -}}` at the top of its template, which ends up in `data-shutter-art` on `<html>`. Without it, it gets the lady (or the gentleman, for anyone who's picked him). Use `plain` for a page that's mostly text. New art also needs rules in `theme_shutter.css`, next to the others, which `TestShutterArt` checks. See `shutter_objects.md` to make some.
* **An introduction over the art:** the class `shutter_hero` around the title and what follows it, and `shutter_headline` on the title, or also `shutter_headline_long` if it's more than a word or two. If they're in a padded box with the page's content, put `shutter_flush` on the box. The art fades from below it, so a page without one has its small text over the strongest part.
* **A line above the title:** `{{template "views/_shutter_kicker.tmpl.html" "Plate I · The press room"}}`. The nav's pages are plates I to IX, in order, and what's under them has the same number.
* **A list by year:** `shutter_index` for articles and fragments, or `shutter_log` for denser ones like `/twitter`.
* **Atoms:** `shutter_wire`. Everything's centered on the page: the text is in a narrow column (38rem) in the middle of it, with the number and date as a note in the margin right beside it. On an atom's own page, the number is in the headline instead, or above it if the atom has a title, which is the same in Dead Letters. The normal site has no headline there, so it stays by the date. Everywhere, what's in the margin is level with the atom's first line (`.shutter_wire` in `tailwind_custom.css`). The normal site has the same centered column. Dead Letters' is a little wider (660px), and is centered together with its date, since they're on a sheet of paper. Code, tables, and images in the text are as wide as it is, and the atom's own photos and videos go all the way across.
* **Beside a story:** `shutter_story` around the story and what's next to it, and `shutter_colophon` on its title, date, and so on, for rules with a diamond where they cross.
* **Text:** `shutter_prose` around text that's sans-serif on the normal site but should be set like an article's.
* **Below a story:** `shutter_endnote` on each block, for a rule with a diamond, and `data-shutter-label` on the `container` in it, for a label like "Notes". Add `data-dead-label` for a different one in Dead Letters, and `data-dead-cyber-label` for one in its cybergoth mode.
* **Photos:** `shutter_print` around one at the top of a piece (with `--shutter-photo-width` in the CSS if it shouldn't fill the window), or `shutter_prints` around a column of them, for a mat and an inked line.

Anything that should only be seen in the theme has Tailwind's `hidden` class, which the theme's CSS overrides, and `data-search-skip`, so that it's not in search. The `hidden` attribute can't be overridden.

Classes that start with `shutter_` do nothing without the theme. Tailwind's utilities are in a cascade layer, so any rule in `theme_shutter.css` beats them, but `tailwind_custom.css` isn't in one, and overriding it takes a selector that starts with `:root.theme_shutter`.

On `/stats`, the series colors are the theme's own, and were checked for color blindness and contrast on both papers, so change them together.

When checking a page, look at it in light and dark mode at 390, 800, 1300, and 1700px wide, and further down the page, where the figure should be gone.

## Dead Letters

A goth and industrial magazine at `/dead`: black, bone, and one red, put together at a photocopier after midnight. Despite the name, it has nothing to do with mail. Visiting it, or `/astrid`, or any page with `?dead` in its URL, turns it on for the rest of the site, like `/shutter` does. It's in search by a short description (`deadDescription`). Some of its better ideas are easy to miss, so they're listed in `dead_letters_quirks.md`.

* `layouts/themes/dead.tmpl.html`: the layout, with the usual nav and search.
* `views/themes/dead/index.tmpl.html`: the page, with the home page's locals.
* `content/stylesheets/theme_dead.css`: everything it's made of, for the covers and every other page, described at the top. It's plain CSS.
* `content/images/themes/dead/`: the art, which is generated. See below.
* `originals/themes/dead/`: the drawings and fonts it's made from, which aren't published: two drawings of each outfit, one for the cover and a much larger one for `/astrid`, and one of each object at the top of a section. Only what a script reads is kept here.
* `content/fonts/`: UnifrakturCook for the masthead, IM Fell DW Pica for text, League Gothic for headings, and Special Elite (Apache License) for typewriting. The rest are under the Open Font License. They're only the Latin subsets, and Special Elite has no †.

### Dead Letters on other pages

`views/_dead_head.tmpl.html` turns the theme on and off in the visitor's browser (`dead` in local storage), and dresses up normal pages by adding `theme_dead` to `<html>` and loading `theme_dead.css`. It's included by `views/_themes_head.tmpl.html`, along with the Sequences & Shutter one. Only one theme is ever on: the last one asked for wins. The × in the nav goes back to the normal site without leaving the page.

* **Markup:** pages are marked up once, for both themes, with the `shutter_` classes described above. The Dead Letters styles for them are in `theme_dead.css` from "The rest of the site" on. What only this theme shows is `hidden` and starts with `dead_`: a kicker over each title (`views/_dead_kicker.tmpl.html`), `dead_dek`, and Astrid (see "Astrid on other pages").
* **Art:** a page's `shutter_art` picks its art here too (or its `dead_page_art`, for one that should be different here, like `/twitter`), as `<name>-goth` and `<name>-cyber`, with a `-small` version of each for phones. A page without one gets Astrid, and `plain`, for single pieces, gets one of three paintings with nothing in them but paint, always the same one for the same URL. It goes across the top of the page and down both margins, and is kept dark enough to read next to. A new `shutter_art` needs an object of this theme's own in its place, in `deadObjects` there and `THINGS` in the art script (`TestDeadArt` checks). See "Objects at the top of sections" in `dead_letters_art.md`.
* **Legibility:** people come to read, so articles, fragments, and newsletters keep the site's own serif, with no paint behind it. Strange type is for titles and labels, and photos keep their own colors, except thumbnails on `/articles` in goth mode, which get theirs when pointed at.
* **Articles and fragments:** the lines beside a story are thin so that it's easy to read, and in pairs, on the columns with `dead_beside`. Two things cross them: a beam under the date in `dead_vitals` (which replaces the rest of `shutter_colophon`), which makes a tall cross of them, and each `<hr>`, a brushstroke that stains the first line for a way down. Stained glass, blackletter dates, and running paint were tried, and were too much. Phones have none of it but the brushstrokes.
* **Atoms:** the list of them is a wall of flyers. Every other one is on a crooked sheet of paper, and its border is more worn the further down it is. There are three: a brushstroke, a mourning border like a funeral card's, and scratches in a negative, made with a pin. In cybergoth mode, the last two are a neon tube and hazard tape. They're all traces of how something was made, and not pictures of goth things: barbed wire and stitches were tried, and were too much. To add one, add a rule like the others' in `theme_dead.css`, and change the `6n` in all of them. Only the paper is tilted, never the text.
* **Stats:** chart colors are separate for each mode, and were checked together for color blindness and contrast.

### Cybergoth mode

There's no light mode. Choosing it in the nav's toggle, where the sun is a radiation warning, gets cybergoth mode instead: the same page under a blacklight, in neon, with Astrid dressed for it. The preference is the same one as on the rest of the site, so someone whose system or toggle is on light sees it without choosing it.

* `views/_dark_mode_js.tmpl.html` puts `cybergoth` on `<html>` wherever the site would be light, along with `dark`, because it's just as dark and needs Tailwind's dark styles.
* The colors are a second set of variables in `theme_dead.css`, and what's more than a color is under "Cybergoth mode" near its end.
* Photos keep their own colors, and are only tinted when hovered over. In goth mode they're black and white, without so much contrast that they lose detail. Keep both easy to look at.
* `dead_only_goth` and `dead_only_cyber` are classes for what's only on the page in one mode, like the art and a few words.
* Both modes' art is in the page, but it's lazy, so what isn't shown isn't downloaded. The script in the layout's `<head>` preloads the right ones, which a page names in `dead_art`.

The cover is in layers, from back to front: a pale wash (`girl-fog.webp`), the masthead, and the figure (`girl.webp`). Being behind her is why the masthead is text and she's a separate image. The wash is what makes someone in black visible on a black page. Check that she doesn't hide too much of the masthead after changing the size or place of either, at 390, 800, 1024, 1440, and 1920px wide.

The nav has the theme's name in place of "brandur.org", and a small × that goes to the normal home page (`data-dead-exit`, like the stamp at the bottom of the cover). It also turns off the Sequences & Shutter theme, which would otherwise send `/` to `/shutter`.

### Outfits

Astrid has a few outfits for each mode. A toggle on the cover, where Sequences & Shutter has its lady and gentleman, and another on `/astrid` switch between them (`views/_dead_outfits.tmpl.html`). What's picked is remembered for each mode in the visitor's browser (`dead_goth` and `dead_cyber` in local storage), and is what she wears everywhere.

Until one's picked, the day of the week decides, in the visitor's time zone, and nothing's stored. Goth has one for each day, in the toggle's order from Sunday: `girl`, `lolita`, `victorian`, `nocturne`, `plaid`, `ballet`, and `rose`. So does cybergoth: `cyber`, `blacklight`, `cyan`, `ultraviolet`, `hazard`, `cobalt`, and `glacier`. That's ordered so that no two alike are next to each other: the two with bobs are apart, and so are lime and yellow, the two violets, and the two that are icy. Picking the one she's already in keeps it. With more than seven in a mode, the ones after the seventh would never have a day (`pickedOutfit` in `_dead_head.tmpl.html`).

| Mode | Name | |
| --- | --- | --- |
| Goth | `girl` | Velvet dress |
| Goth | `lolita` | Gothic lolita, with black hair, a corset, and a cross. In the toggle for now, until there’s a better place for her |
| Goth | `victorian` | Victorian gown with a train |
| Goth | `nocturne` | Velvet evening gown with moths on its sleeves |
| Goth | `hiker` | Hiking gear, a rucksack, and a lantern, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `editor` | An editor’s shirt, tie, and leather skirt, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `attendant` | A flight attendant’s uniform and cap, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `operator` | A switchboard operator’s dress, headset, and stool, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `atomic` | A silver catsuit from the atomic age, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `keeper` | A silk blouse, a pencil skirt, and a filing cabinet, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `waitress` | A scarlet uniform, an apron, and a tray, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `herald` | Black velvet and wings, which aren’t in the toggle until they’re found (see "Secret outfits") |
| Goth | `android` | A black shell, with red pistons in it, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `photographer` | A hooded jacket and a camera, seen from behind, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `aurelia` | Battle armor and a sword, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Both | `light` | A silver suit with lines of light on it, seen from behind, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `plaid` | Plaid skirt and Mary Janes |
| Goth | `ballet` | Leotard, sitting on the floor |
| Goth | `rose` | A velvet dress over a white blouse, the blackest of tights, and a black rose in long black hair |
| Cybergoth | `cyber` | Lime dreads and goggles |
| Cybergoth | `cyan` | Cyan dreads and a corset |
| Cybergoth | `glacier` | Silver and mint dreads, and a bomber jacket |
| Cybergoth | `hazard` | Cyberpunk, with a yellow bob, fishnet sleeves, and a cargo skirt |
| Cybergoth | `cobalt` | Cobalt dreads and torn tights |
| Cybergoth | `ultraviolet` | Violet dreads, vinyl, and glowing platforms |
| Cybergoth | `blacklight` | Cyberpunk, with a violet bob and a translucent jacket (`cyberpunk-ultraviolet` in Dropbox) |

`views/_dead_head.tmpl.html` puts the current ones on `<html>` as `data-dead-goth` and `data-dead-cyber`, and `theme_dead.css` hides anything whose `data-outfit` is another's. To add one, see "A new outfit" in `dead_letters_art.md`.

#### Secret outfits

Twelve outfits aren't in the toggle, and nothing says so. All but the last are goth. Each of ten is put on by a charm, a small drawing under her eyes at the foot of one page:

| Page | Under | Charm | Outfit | In local storage |
| --- | --- | --- | --- | --- |
| `/john-muir-trail` | "She only hikes at night." | A lantern, which lights (`views/_dead_lantern.tmpl.html`) | `hiker` | `dead_lantern` |
| `/stats` | "She doesn't show up in the logs." | A logbook, which opens, and has one name in it in red (`views/_dead_logbook.tmpl.html`) | `editor` | `dead_logbook` |
| `/now` | "You just missed her." | An airplane window, whose shade goes up on a red sky with her moon in it (`views/_dead_window.tmpl.html`) | `attendant` | `dead_window` |
| `/uses` | "She uses black." | A switchboard, which connects a call: a cord between two sockets, whose lamps light red (`views/_dead_switchboard.tmpl.html`) | `operator` | `dead_switchboard` |
| `/atoms` | "Don’t blink." | An atom, whose electrons go around (`views/_dead_atom.tmpl.html`) | `atomic` | `dead_atom` |
| `/articles` | "She’s read every one of these. Twice." | The drawer of a filing cabinet, which opens on its folders, one of them red (`views/_dead_drawer.tmpl.html`) | `keeper` | `dead_drawer` |
| `/fragments` | "She never stays long either." | A cocktail glass, which fills, with a red cherry in it (`views/_dead_martini.tmpl.html`) | `waitress` | `dead_martini` |
| `/newsletter` | "She reads it with the lights off." | A feather, which becomes a quill writing in red (`views/_dead_quill.tmpl.html`) | `herald` | `dead_quill` |
| `/human` | "She says she’s human too." | A fingerprint, whose ridges run into a red circuit (`views/_dead_print.tmpl.html`) | `android` | `dead_print` |
| `/sequences` | "She’s never in any of these." | A camera, whose lens opens red as its flash goes off (`views/_dead_camera.tmpl.html`) | `photographer` | `dead_camera` |

Clicking one turns it on: she's dressed in its outfit on every page, and the outfit slides out of the toggle below it and the ones on `/astrid` and the home page, as a translucent box off the end of the others (`.dead_secret`). It isn't in the toggles on other pages. A charm stays on (the book open, the lantern lit) while she's changed into something else and back. Clicking it again turns it off, which takes its outfit out of the toggles, and if she's in it, she goes back to what was last picked of the others, or the day's. Any number can be on, and their boxes are attached to each other, in rows of up to seven, like the others, which they line up with when they're under them. On `/astrid`, they go on a line of their own when there isn't room for them and a name: from two, or from one on narrow screens. On the home page, they all go under the others when there are more than six, or on small screens. The ones with charms are all goth, so they're only in goth mode's toggles.

Charms are in cybergoth mode too, in its colors. Clicking one there turns the lights out: the page changes to goth mode, with her in its outfit. One that's already on is never turned off from there, since what it did can't be seen. That's stored as `dead_lights` = `out`, and not in the site's own light and dark setting (`theme`), which stays as it was for the rest of the site. Picking a mode in the nav or leaving the theme clears it.

The eleventh, `aurelia`, has a code instead of a charm: the Konami code (↑ ↑ ↓ ↓ ← → ← → B A), entered on any page while the theme's on (`views/_dead_code_js.tmpl.html`, stored as `dead_code`). It works the same way otherwise, so entering it again turns it off. A note at the bottom of the window says which, since she may not be on that part of the page. In cybergoth mode, it turns the lights out like a charm does. It needs a keyboard, so it can't be found on a phone.

The twelfth, `light`, is a suit of light, which the theme otherwise has none of (`views/_dead_light_js.tmpl.html`, stored as `dead_light`). It's meant to look like nothing else on the page: it's crisp where everything else is ink, and its white and blue aren't from either mode, so it looks the same in both, and is in both toggles. Its pictures have `data-outfit`, but not `dead_only_goth` or `dead_only_cyber`. There are two ways to turn it on, and both work on a phone:

* **Overloading the lights:** switching between modes in the nav five times within five seconds, on any page. The page goes black, a line of light goes around the window, and then it goes up her. Doing it again while she's in it turns it off. It stays in whichever mode was last switched to. The page only dips twice on the way to black, to stay under three flashes a second, and with reduced motion, it only fades.
* **Searching for her on `/search`:** "end of line", "the grid", "light cycle", or "light suit". There are no results ("She isn’t in the index."), and the page goes to her, at its foot, in the dark. It only ever turns it on. The hint is a prompt under "Found you." that says "end of" and waits, blinking. `search.js` asks `window.deadSearch` about each search, which is always an ordinary one without the theme. The search box that opens over other pages doesn't do it.

Changing her into anything else in either mode takes it off in both.

`_dead_head.tmpl.html` has the list of them (`deadSecrets`), and what each is stored as: nothing when it's off, `unworn` when it's on but she's in something else, and otherwise (`worn`, or `lit` from before there was a second one) she's in it, which is put over what was picked in the toggle as `data-dead-goth` (and `data-dead-cyber` too, for `light`). While she's in one, nothing's selected in a toggle that doesn't have it, and photo booths have one more frame.

To turn them all off for testing, and the lights back on, visit any page with `?dead=reset`, like `/stats?dead=reset`. It keeps what was picked in the toggle.

Charms share a script (`views/_dead_charm_js.tmpl.html`), and get on a page through the `dead_eyes_extra` block in `views/_dead_eyes.tmpl.html`, which any page can define. It should also define `dead_eyes_outfits`, to have the secret outfits in its toggle.

`TestDeadOutfitsInBrowser` tests all of this on real pages in headless Chrome, with the scenarios in `testdata/dead_outfits.html`. It's part of `make test`, and is skipped with `go test -short`, or if there's no Chrome (`CHROME_BIN` says where it is), except in CI, where that's a failure.

### /astrid

All of Astrid, who's on the cover, larger and with paint across the page. It isn't linked from anywhere, but clicking her moon pendant on the cover goes there (or her cameo or goggles, in the outfits with those), and it's in search. Along with the one for outfits, and like on `/lady`, a toggle switches between three versions of her. Unlike there, it's remembered (`dead_paint`):

* `girl`, the default: the painting that's on the cover.
* `girl-fine`: painted from the larger drawing, with smaller brushes.
* `girl-full`: that drawing in its own colors.

The other outfits have the same three.

All three have the same proportions, with her in the same place, so they swap without moving. Behind them is a wash that's wider than the cover's (`girl-fog-wide`), and each outfit has its own.

### Astrid on other pages

Pages with no art of their own, like `/about`, have her at the top. On the rest, she's only where the reading stops, so that she's never beside what someone's reading. None of them link to `/astrid`, which is meant to be found:

* **A cameo** (`views/_dead_end.tmpl.html`) at the end of an article. Newsletter issues don't have her, and neither do fragments, single atoms, and single sequences, because many are too short for it. A fragment ends with a small dagger after its last word instead.
* **Her eyes** (`views/_dead_eyes.tmpl.html`), on a strip torn from a photocopied flyer, at the foot of a list or a page that has other art. It's given a line of type to go under it, which should be about that page. All of her is below that, and then the toggle for her outfits, which changes what she's wearing everywhere.
* **A photo booth** (`views/_dead_booth.tmpl.html`) under photos, with a full-length frame for each of the mode's outfits.

The first two are in the outfit she's wearing. A new page should have one of them, unless she's already at its top. `/human` has both, so that there's somewhere for its charm.

### Keeping it fast

The theme is almost all pictures and distressed type, so these keep pages light:

* Every painting has an AVIF next to its WebP, at about a third of the size. Templates only name the WebP, and the build adds the AVIF (`picture.go`). What CSS and scripts ask for has to name both: `views/_dead_head.tmpl.html`, `layouts/themes/dead.tmpl.html` (which only preloads the AVIF), and `--dead-blot` in `theme_dead.css`.
* She's shown at the size of `-small` or less on a screen without extra pixels, unless its window is over 1440 wide, so that's what it gets on the cover and as other pages' art. The rule is in the cover's `<source>`s and `dead_small`, and in `views/_dead_head.tmpl.html`.
* Photo booths have seven or eight of her, so each is a tiny version made for them (`-frame`).
* Most of a painting is transparent, but an AVIF still stores a color there. For the ones in full color, the script makes that black (`leave_alone`), which makes them about a fifth smaller.
* The textures on every page (`grain.webp` and `wear.webp`) only have a few levels of transparency, which halves them. Don't do that to soft paint, which gets visible bands.
* Each font is in two files, and accents are in the second, which most pages never download. `scripts/theme_dead_fonts.py` makes them from `originals/themes/dead/fonts/`, and prints what to put in `unicode-range`.
* The fonts have stand-ins of the same size (`Stand-In` in `theme_dead.css`), so that text doesn't move when the real ones arrive.
* Only the outfit and mode that are showing are downloaded. Give any new art `loading="lazy"`, and a `width` and `height`.

### Remaking the Dead Letters art

`scripts/theme_dead_art.py` repaints the drawings as ink washes. See `dead_letters_art.md` for how to add an outfit, and change Astrid's eyes, the watercolor effect, and the paint behind everything.

## Soundings

The archive as a dive, at `/soundings`, in the style of an oceanographic expedition's book from the 1960s. **Depth is time.** It starts at the boat from [Sequence 113](https://brandur.org/sequences/113) just before sunset, and goes down through recent pieces of every kind, and then every article, to the first one on the sea floor.

Like the others, it's on from visiting `/soundings`, or any page with `?soundings` in its URL, until the × in the nav, and turning on another theme turns it off (`views/_soundings_head.tmpl.html`). See [Other pages](#other-pages) for how the rest of the site's dressed up, and how to add a page.

* `soundings.go`: what's on `/soundings`, from the site's own data. The number of recent pieces, and how much water a day is worth, are constants at its top.
* `layouts/themes/soundings.tmpl.html` and `views/themes/soundings/index.tmpl.html`: the page. All of the words and links are HTML, and it works without scripts.
* `content/stylesheets/theme_soundings.css`: how it's composed, described at the top.
* `content/javascripts/soundings.js`: everything that moves. It's served as it's written, because it's meant to be read.
* `content/images/themes/soundings/`: the art, which is made from `originals/themes/soundings/` by `scripts/theme_soundings_art.py`.
* `content/fonts/`: Playfair for the names of pages (only letters and ’, so no numbers), Newsreader, and IBM Plex Mono, made by `scripts/theme_soundings_fonts.py`. All are under the Open Font License.

### The writing

Each piece has its date, what it is, and its title. The date's first, because depth is time, and because in a monospaced font it's always as wide. It's the measure for the rest: the line above is exactly as wide as it is, and what the piece is always starts at the same place after it, in another color instead of after a big space. Pages with a date have the same at their tops (`views/_soundings_meta.tmpl.html`), and indexes have dates first too.

Hooks are always there, in softer ivory than the titles, which fills out the water without competing with them. Pointing anywhere at a piece brings its hook up to full strength, and a red line goes across it from the line over its date, like the one on `/articles`. Only the title's a link, because a link stretched over the rest would keep it from being selected. Sequences don't have hooks, so they have the start of their descriptions (`soundingsSequenceHook`). Writing stays off of the coral and the fish.

### Depth

Each piece has open water above it for every day since the next newer one (`soundingsGapPerDay`), up to a limit. The years on the gauge are evenly spaced, so the script works out where the pointer goes from the dates around the middle of the window. A year that nothing was written in goes to the next older piece.

Scenes are placed by what's written, not by distance, so they stay in the right places as more is (`soundingsStretches`). The whales go by in the longest silence in the archive. On desktops, they're beside or behind their stretch of writing, and on phones, they're after it.

### Other pages

Each page says which of three kinds it is by defining `soundings_page` in its view, which goes in `data-soundings` on `<html>` for the stylesheet to use. `TestSoundingsPages` checks that every page with themes does.

They aren't dives, which would make the real one less special, and be slow to scan. But they're in the same water: a date is as deep everywhere, and so the same color, as it is on `/soundings`. `soundings_depth.go` works that out from when articles were published and about how tall things are on `/soundings` (`soundingsDepthEntry` and the others, which need changing if its layout does), and writes the colors into the page. Its tables of colors have to match `--soundings-water` in the stylesheet, which `TestSoundingsWater` checks.

* **Indexes** (`data-soundings="survey"`) are a list with the gauge beside it. The water gets darker by each year's depth, from the surface to the sea floor. Each has one resident at its top that isn't anywhere else. `_soundings_survey.tmpl.html` and `_soundings_survey_end.tmpl.html` go around the page, with what `newSoundingsSurvey` returns for a list that's in years, or `newSoundingsLog` for one that isn't. What an article's about is in the margin when it's pointed at, on the article's own line, which turns red and goes on across to it, on screens that are wide enough and have a pointer.
* **Anything with a date** (`data-soundings="article"`), like articles, fragments, atoms, sequences, newsletter issues, and old `/now`s, stays at one depth, with who lives there by the title (`soundingsCreatures`). Those at the same depth take turns (see [Who lives where](#who-lives-where)). The line on the left is the sounding line, and the year by the pointer goes to the same place in the dive. Its days down are counted when the site's built. Photos are straight on the water, in their own colors. Pictures with white behind them, like most screenshots, are on paper like plates in a book, and are multiplied with it so that their white is the paper's. That dulls anything else, so it's only done for PNGs, and the stylesheet lists the exceptions: dark or colorful PNGs that go without, and JPEGs on white that don't. SVGs aren't (see [Diagrams](#diagrams)).

* **Anything without one** (`data-soundings="deck"`) is above the water, on a chart, with something from the boat at its top (`_soundings_deck.tmpl.html`) and the boat at its foot, where there's a way into the dive (`_soundings_boat.tmpl.html`). `/now` is one of these until it's replaced, when it sinks to its date.

| Page | Who or what's there |
|---|---|
| `/articles` | Sea turtle |
| `/fragments` | Plankton |
| `/atoms` | Cuttlefish |
| `/sequences` | A camera that fell in |
| `/photos` | Manta ray |
| `/reading` | Octopus, reading |
| `/twitter` | Diving gannet |
| `/nanoglyphs` | Nautilus |
| `/passages` | Whales |
| `/search` | Anglerfish. It has no date, but it's in the deepest water because it's for finding things. |
| `/about` | Diving helmet |
| `/human` | Logbook |
| `/john-muir-trail` | Boots |
| `/newsletter` | Message in a bottle |
| `/now` | Sextant |
| `/runs` | Sanderlings |
| `/stats` | Echo sounder |
| `/talks` | Megaphone |
| `/uses` | Diving gear |

On `/fragments`, plankton drifts in the margin on wide screens, and there's more of it beside years with more fragments, compared to the year with the most (`data-plankton`, and "Plankton" in the script).

The gauge isn't on lists that are too short for it, or beside ones with photos as wide as the page. `/twitter` has years of its own. Those with photos or posts of different heights only have about the right water beside each, since their heights aren't known when the site's built.

The chart is real: it's the sea around the Visayas in the Philippines, with depths in meters, and a small red × at each place there's been diving. `chart` in the art script draws it from a survey of the whole ocean ([GEBCO's](https://www.gebco.net/) grid for 2020, with a cell for each 15 seconds of arc), at a scale that puts Moalboal and Dauin in the left margin, and Sogod Bay in the right. It repeats every 2500px by fading from Mindanao back into Samar, which is the only part that isn't true. It's two SVGs, `chart` (about 130 KB compressed) and `chart-far` (70 KB), which has its sides, and is only downloaded by windows wide enough to see them. Ones under 900px, where there's only writing, get neither, and what's always behind the writing isn't drawn at all. The first chart was of nowhere, and is still there (`chart-invented`). How to go back to it is next to `--soundings-charts` in the stylesheet. It's left off `/stats`, where it'd be confused with what's being charted. Its charts have darker colors in light mode than usual, because its paper's darker, and were checked on it for color blindness and contrast.

The art on these pages is `loading="lazy"` and hidden outside of the theme, so that it's only downloaded in it.

### Searching

Opening the search popup (`views/_search.tmpl.html`) turns out the lights on the page, and `/search`'s anglerfish comes in with its lure over the panel's corner (`soundings_lurker`), or under the panel on phones. It's only downloaded once the popup's opened. Where it goes is in fractions of its picture, so they need changing if it's redrawn. Results are on a sounding line, with the red pointer at the one that's picked.

The popup and `/search` share most of their styles ("What the popup and /search have in common" in the stylesheet). On both, the lure's brighter while a search is running, and goes out when nothing's found or there's an error. That's all CSS, going by which of `search.js`'s elements are showing, so changing how it hides its spinner or messages needs a change there too.

### Who lives where

| Depth | Who |
|---|---|
| The top (to .13) | Leafy seadragon, lionfish, zebra shark, ocean sunfish, Spanish dancer |
| Open water (to .42) | Sperm whale and calf, blanket octopus, thresher shark, paper nautilus, oarfish |
| Midnight (to .77) | Giant squid, barreleye, gulper eel, vampire squid, ghost shark |
| The dark (to .91) | Lanternfish, comb jelly, black dragonfish |
| The bottom | Deep-sea jellyfish, coelacanth, dumbo octopus |

Articles and fragments each take turns in the order that they were published (`soundingsTurns`), so two in a row at the same depth never have the same one. They're counted from the oldest, so publishing something doesn't change who's beside anything else. Adding someone to a depth does, though. Everything else with a date goes by the day, and so do drafts.

They're mostly in the middle because that's where the writing is: before there were more of them, the whale and the squid had 80% of articles and fragments between them.

### The wave

`WAVES` in the script is a sum of five sines, and everything at the surface follows from it: the water's edge, how the boat and buoy float, and the light underneath. Light is bent where the surface is curved, so how bright it is at any depth is worked out from the wave's second derivative above it, in a fragment shader. Nothing about the shafts of light is animated by itself.

The canvas (`.soundings_light`) is over the reef, and adds light to it by writing colors with an alpha of 0. Above the water's edge, it's the painting of the sea, moved around a little, with the boat's reflection. `.soundings_sea` is a still of that for before it's ready, or for browsers without WebGL, whose mask is the wave's first frame. `BAND` in the script has to be the same as `--soundings-band` in the CSS, which `TestSoundingsAssets` checks.

### The torch

At night, the reef is drawn twice: nearly dark, and over it, `reef-night`, the same coral with everything that hides during the day, which is masked to a circle. It follows a pointer or a finger, and wanders otherwise. The yellow frogfish, by the violet sponges, [signs up the crew](#the-crew) in both modes.

### Contact sheets

The years on `/sequences` are plates from the expedition's photo album, strung on two ropes that go down to the sea floor, with prints held by their corners. They're the same markup as in other themes (`.sequences_sheet`), and each is a mat in two pieces, its heading and its frames, with no gap between them. A mat's colored card with an edge of marbled paper. Color goes away with depth, and red's the first to, so the newest year's is vermilion, and they go through orange, gold, green, and teal to indigo, which any past the seventh are too. It's by position (`:nth-child`), so they all sink by one each January. The water beside each is as deep as its year (`newSoundingsSheets`), from about how tall they and the full-size entries above them are, so its constants need changing if either does. The paper was drawn once, in gray, and is printed in each year's inks by `marble` in the art script (`MARBLES`). At night a mat's color only comes back where there's a light on it, and a pointer's a torch: `--soundings-beam` is how wide it is, and the script only says where. Each year's paper is downloaded when its mat's near the window (`is_close`), and is a plain color until then.

### Diagrams

Articles' diagrams are black lines on nothing, made for white paper. Here they're drawn straight on the water in ivory, like the writing, by inverting any `img` whose `src` ends in `.svg`, and then turning its hues halfway around so that its colors are still themselves. They're as wide as the writing, without a sheet of paper behind them like a screenshot's. A new one should be drawn the same way: dark lines, and no background.

A chart that's a PNG with a plain white background can have it too, with the class `plot` on its `img` (`"overflowing plot"` in `ImgSrcAndAltAndClass`). Its white's screened out, which needs everything between it and the water to be without a stacking context. Screenshots of apps and web pages look better on paper, so leave it off of those.

### Loading

It's a lot of art, and some of its visitors are a long way from a server.

* The sky and sea are backgrounds, which a browser doesn't know about until it has the stylesheet, so `views/_soundings_head.tmpl.html` preloads them. It has to pick the same files as the CSS does, or both are downloaded. They're at normal priority, so as not to hold up the stylesheet.
* `First` in `views/_soundings_art.tmpl.html` is for the picture that a page opens on, which goes ahead of other images.
* Anything that's out of view or hidden is lazy, and phones get `-small` files.
* AVIFs are encoded as slowly as possible and tuned for how they look (`OPTIONS` in the art script), which takes about half an hour for all of them. What's transparent is filled with the colors next to it first (`bleed`), since it's stored whether it can be seen or not.

Measure changes with compression and HTTP/2, like CloudFront's. The development server has neither, and so makes anything extra look worse than it is.

### Wrecks

Two things on the sea floor are links to the other themes, and nothing says so. A press camera goes to `/shutter`, and a black iron cross goes to `/dead`. They're as dark as what's around them until they're pointed at, when the camera's bulb sputters and something's alight in the cross's stone. Clicking them ends with a flash, or with the lights going out. There's also a letterbox with a raven on it, which is where dead letters would end up, to use instead of the cross. It's in a comment in the view, and everything else for it is still there.

The boat has a name on its bow, for anyone who's looking very closely. It's painted on by the art script, so to change it or take it off, set `BOAT_NAME` there and run it for `boat`. The original drawing doesn't have one.

### Buddies

Nobody dives alone, so there are two divers: Astrid, on a day off from Dead Letters, and Ned, who's named after the newest member of the crew in *The Life Aquatic*. Ned's the one in the water to begin with, so that finding her is a small discovery. One's in the water with the torch, and the other's on the boat with their arms on its rail. Clicking either swaps them: whoever's on the boat goes over the side, and the other swims up. It's remembered in `soundings_diver` in `localStorage`, and is in `data-soundings-diver` on `<html>` before the page is drawn, so that it never shows the wrong one first. Each has two drawings, `diver-<name>` and `resting-<name>`, and only the two that are showing are downloaded until someone reaches for the button.

There's also a diver in a hood (`diver`), who isn't used.

### The crew

Clicking the frogfish gives every animal a red knit cap, like the ones that Cousteau's divers wore. They fall from the boat, each once its animal is in view, and stay on around the rest of the site (`soundings_crew` in `localStorage`) until it's clicked again. `HATS` in the script has where each animal's head is, in fractions of its picture, so new art of an animal needs an entry there. `TestSoundingsHats` checks that they're for art that exists.

### /deep

A gallery and inventory of all of the art: every animal, the crew, and what's been lost overboard, 72 of them, by how deep they live. It isn't linked from anywhere, but clicking the octopus in the jar at the bottom of `/soundings` goes there, in a cloud of ink (`ink` in the script, under "Wrecks"), and it's in search. Like `/soundings`, it always has the theme, and turns it on for the rest of the site. It can mention the other themes, but doesn't link to them, so that they still have to be found.

* `content/deep/_meta.toml`: who's in it, and everything that's said about them. They're numbered in order, so adding one changes the numbers after it. Don't write one's number in another's note.
* `deep.go`: reads that, and counts how many pieces each has been seen beside, from the same turns that decide who's there (`creature` in `soundings_depth.go`). That's articles, fragments, atoms, and newsletter issues, but not old `/now`s.
* `views/themes/soundings/deep.tmpl.html` and `content/stylesheets/theme_soundings_deep.css`: the page. Its classes start with `deep_`.

The mooring buoy has a drawing of its own here, `buoy-whole`, because everywhere else it's only drawn from the waterline up (`buoy`).

New art has to be added to it, which `TestDeep` checks, or to that test's list of scenery. Zones have four columns on desktops, and a specimen's `shape` is how many it takes up, so make the rows add up. Pictures and labels are separate rows of the grid, which everyone shares (`subgrid`), so that the label of someone `tall` lines up with those of the second row beside it.

The night shift are all in one picture, `reef-night`, and `spot` is where each is in it and how much its porthole enlarges it. Pointing at one puts a torch on it in the picture. If the reef's drawn again, they all need measuring again.

Anything that's stretched here has a `-large` picture too (`LARGE` in the art script, and `large` in `_meta.toml`): the sanderlings, who fill the page, the divers, and whatever's tiny everywhere else, like the press camera, the small fish, and the plankton. The page lists both sizes, and browsers pick. Clicking one always opens the large one. Other pages never use them. The small fish and the plankton were drawn many to a sheet, so theirs were drawn again one at a time (`<name>-large` in `originals`), and `enlarged` in the art script puts each exactly where the small one is.

"All to scale" has everyone with `meters`, which is how wide their whole picture is, and not only the animal. Those with an `x` and `y` are placed by hand, and the rest are in the row underneath. The frogfish on this page signs up the crew too, like the one on the reef.

### The art

To draw more of it in the same style, see [Art for Soundings](soundings_art.md), which has the prompts.

Each drawing was made on its own with an image model (Codex's), on a transparent background, or on black for what glows, which the script turns into light with transparency (`glow`). `reef-night` and `sky-night` are edits of `reef` and `sky`, so they line up, and have to be made again if those are. The jars that the octopus lives in (`amphorae`) come with silt of their own, whose near edge is faded out by `amphorae` in the art script so that the sea floor's dunes show through it.

    uv run scripts/theme_soundings_art.py          # all of it
    uv run scripts/theme_soundings_art.py reef     # just some

When checking a change, look at it in light and dark mode at 390, 820, 1440, and 1920px wide, at the top, the reef's foot, the whales, and the bottom.
