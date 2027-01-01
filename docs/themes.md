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

## Social cards

`/shutter`, `/dead`, and `/sleeper` each have a card for when they're shared on Twitter and the like: a small cover, in `card@2x.jpg` next to the theme's art. Other pages have the same cards whether or not a theme is on, because the sites that show them don't run the scripts that turn it on.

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

The objects were drawings too, whose SVGs and PNGs are still there. Nothing uses them now. Dead Letters has objects of its own (see `dead_letters_art.md`).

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

| Mode | Name | |
| --- | --- | --- |
| Goth | `girl` | Velvet dress, the default |
| Goth | `victorian` | Victorian gown with a train |
| Goth | `nocturne` | Velvet evening gown with moths on its sleeves |
| Goth | `hiker` | Hiking gear, a rucksack, and a lantern, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `academia` | A professor’s coat, tie, and books, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `attendant` | A flight attendant’s uniform and cap, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `operator` | A switchboard operator’s dress, headset, and stool, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `atomic` | A silver catsuit from the atomic age, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `keeper` | A silk blouse, a pencil skirt, and a filing cabinet, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `waitress` | A scarlet uniform, an apron, and a tray, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `herald` | Black velvet and wings, which aren’t in the toggle until they’re found (see "Secret outfits") |
| Goth | `android` | A black shell, with red pistons in it, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `aurelia` | Battle armor and a sword, which isn’t in the toggle until it’s found (see "Secret outfits") |
| Goth | `plaid` | Plaid skirt and Mary Janes |
| Goth | `ballet` | Leotard, sitting on the floor |
| Cybergoth | `cyber` | Lime dreads and goggles, the default |
| Cybergoth | `cyan` | Cyan dreads and a corset |
| Cybergoth | `glacier` | Silver and mint dreads, and a bomber jacket |
| Cybergoth | `cobalt` | Cobalt dreads and torn tights |
| Cybergoth | `ultraviolet` | Violet dreads, vinyl, and glowing platforms |

`views/_dead_head.tmpl.html` puts the current ones on `<html>` as `data-dead-goth` and `data-dead-cyber`, and `theme_dead.css` hides anything whose `data-outfit` is another's. To add one, see "A new outfit" in `dead_letters_art.md`.

#### Secret outfits

Ten goth outfits aren't in the toggle, and nothing says so. Each of nine is put on by a charm, a small drawing under her eyes at the foot of one page:

| Page | Under | Charm | Outfit | In local storage |
| --- | --- | --- | --- | --- |
| `/john-muir-trail` | "She only hikes at night." | A lantern, which lights (`views/_dead_lantern.tmpl.html`) | `hiker` | `dead_lantern` |
| `/stats` | "She doesn't show up in the logs." | A logbook, which opens, and has one name in it in red (`views/_dead_logbook.tmpl.html`) | `academia` | `dead_logbook` |
| `/now` | "You just missed her." | An airplane window, whose shade goes up on a red sky with her moon in it (`views/_dead_window.tmpl.html`) | `attendant` | `dead_window` |
| `/uses` | "She uses black." | A switchboard, which connects a call: a cord between two sockets, whose lamps light red (`views/_dead_switchboard.tmpl.html`) | `operator` | `dead_switchboard` |
| `/atoms` | "Don’t blink." | An atom, whose electrons go around (`views/_dead_atom.tmpl.html`) | `atomic` | `dead_atom` |
| `/articles` | "She’s read every one of these. Twice." | The drawer of a filing cabinet, which opens on its folders, one of them red (`views/_dead_drawer.tmpl.html`) | `keeper` | `dead_drawer` |
| `/fragments` | "She never stays long either." | A cocktail glass, which fills, with a red cherry in it (`views/_dead_martini.tmpl.html`) | `waitress` | `dead_martini` |
| `/newsletter` | "She reads it with the lights off." | A feather, which becomes a quill writing in red (`views/_dead_quill.tmpl.html`) | `herald` | `dead_quill` |
| `/human` | "She says she’s human too." | A fingerprint, whose ridges run into a red circuit (`views/_dead_print.tmpl.html`) | `android` | `dead_print` |

Clicking one turns it on: she's dressed in its outfit on every page, and the outfit slides out of the toggle below it and the ones on `/astrid` and the home page, as a translucent box off the end of the others (`.dead_secret`). It isn't in the toggles on other pages. A charm stays on (the book open, the lantern lit) while she's changed into something else and back. Clicking it again turns it off, which takes its outfit out of the toggles, and if she's in it, she goes back to what was last picked of the others. Any number can be on, and their boxes are attached to each other. On `/astrid`, they go on a line of their own when there isn't room for them and a name: from three, or from two on narrow screens. On the home page, they go under the others on small screens. The outfits are all goth, so they're only in goth mode's toggles.

Charms are in cybergoth mode too, in its colors. Clicking one there turns the lights out: the page changes to goth mode, with her in its outfit. One that's already on is never turned off from there, since what it did can't be seen. That's stored as `dead_lights` = `out`, and not in the site's own light and dark setting (`theme`), which stays as it was for the rest of the site. Picking a mode in the nav or leaving the theme clears it.

The tenth, `aurelia`, has a code instead of a charm: the Konami code (↑ ↑ ↓ ↓ ← → ← → B A), entered on any page while the theme's on (`views/_dead_code_js.tmpl.html`, stored as `dead_code`). It works the same way otherwise, so entering it again turns it off. A note at the bottom of the window says which, since she may not be on that part of the page. In cybergoth mode, it turns the lights out like a charm does. It needs a keyboard, so it can't be found on a phone.

`_dead_head.tmpl.html` has the list of them (`deadSecrets`), and what each is stored as: nothing when it's off, `unworn` when it's on but she's in something else, and otherwise (`worn`, or `lit` from before there was a second one) she's in it, which is put over what was picked in the toggle as `data-dead-goth`. While she's in one, nothing's selected in a toggle that doesn't have it, and photo booths have one more frame.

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
* **A photo booth** (`views/_dead_booth.tmpl.html`) under photos and sequences, with a full-length frame for each of the mode's outfits.

The first two are in the outfit she's wearing. A new page should have one of them, unless she's already at its top. `/human` has both, so that there's somewhere for its charm.

### Keeping it fast

The theme is almost all pictures and distressed type, so these keep pages light:

* Every painting has an AVIF next to its WebP, at about a third of the size. Templates only name the WebP, and the build adds the AVIF (`picture.go`). What CSS and scripts ask for has to name both: `views/_dead_head.tmpl.html`, `layouts/themes/dead.tmpl.html` (which only preloads the AVIF), and `--dead-blot` in `theme_dead.css`.
* She's shown at the size of `-small` or less on a screen without extra pixels, unless its window is over 1440 wide, so that's what it gets on the cover and as other pages' art. The rule is in the cover's `<source>`s and `dead_small`, and in `views/_dead_head.tmpl.html`.
* Photo booths have five or six of her, so each is a tiny version made for them (`-frame`).
* Most of a painting is transparent, but an AVIF still stores a color there. For the ones in full color, the script makes that black (`leave_alone`), which makes them about a fifth smaller.
* The textures on every page (`grain.webp` and `wear.webp`) only have a few levels of transparency, which halves them. Don't do that to soft paint, which gets visible bands.
* Each font is in two files, and accents are in the second, which most pages never download. `scripts/theme_dead_fonts.py` makes them from `originals/themes/dead/fonts/`, and prints what to put in `unicode-range`.
* The fonts have stand-ins of the same size (`Stand-In` in `theme_dead.css`), so that text doesn't move when the real ones arrive.
* Only the outfit and mode that are showing are downloaded. Give any new art `loading="lazy"`, and a `width` and `height`.

### Remaking the Dead Letters art

`scripts/theme_dead_art.py` repaints the drawings as ink washes. See `dead_letters_art.md` for how to add an outfit, and change Astrid's eyes, the watercolor effect, and the paint behind everything.

## Night Service

A European sleeper crossing the Alps at 23:14, in pixel art. It's on every page, like the other two: visiting `/sleeper`, or any page with `?sleeper`, turns it on (`sleeper` = `on` in local storage) until the × in the nav. `views/_sleeper_head.tmpl.html` does that, and comes before the other themes' scripts, since only one is ever on. `/sleeper` is in search by a short description (`sleeperDescription`).

For its history, what was tried and turned down, and how to pick it up again, see `night_service/context.md`.

### The design

The cover looks in at the train's windows. Every other page is inside it, or watching it go by. **What isn't a photo or text to read is pixel art**, including the interface, and a new page should be made of the same parts:

* **Colors** are an old sleeping car's: ivory paper and ink by day, midnight blue and ivory at night, and brass and oxblood in both. Brass is for small type and edges, and oxblood for a little emphasis. Flat blocks of bright color look cheap next to the art, so there aren't any. Nothing should be brighter than the lamps in the pictures.
* **The view:** at the top of a section is the compartment that its window on the cover is of, without its passenger, and the same mountains going by outside. On a single piece of writing, the whole train is seen from far away, crossing a viaduct over a village (`drawValley`). Which one a page gets is from its `shutter_art`, in a list in `_sleeper_head.tmpl.html`, or `sleeper_page_art` if that doesn't say. Anything else gets the corridor. A strip of marquetry goes between it and the page.
* **The masthead:** an object from the compartment (`part-icon-*`) next to the kicker (`sleeper_kicker`, which every page has one of in its template), then the page's title and introduction.
* **Lettering:** the titles of sections are drawn a pixel at a time and shaded like metal, by `letter` in `theme_sleeper.js`. The text is still there, only clear, and can be selected. The titles of pieces are ordinary text, to be easy to read.
* **The frame:** photos are in a brass window frame, like the train's. Code and the search box have a thinner one.
* **The line:** a rail with enamel stops, for anything in an order: lists by year, atoms, a table of contents (where a lamp is on at the one being read), and routes.
* **The ticket:** card with a torn edge, for something to fill in or keep: signing up for a newsletter, and getting back to where one left off.
* **The foot:** the train goes past at the bottom of every page, a second after it's reached, and then every half a minute or so. An article ends at a small station.

The parts are `part-*.webp`, drawn by the art script four times as large as they are, so that they're still sharp when the CSS makes them smaller. `--sleeper-dot` is the size of one of their pixels.

Titles and names are in Federo, text in the site's usual serif, and dates, numbers, and the interface in Archivo.

**Atoms' days are a grand hotel**, with a window for each, and a light on in those with something published: brighter, and with the curtains further open, the more there was. Its roof and ground floor are from a drawing, the floors between them and the windows are from the art script, and `theme_sleeper.js` puts them together. The normal page's squares are over the windows, clear, for what they say when they're pointed at. On a phone, it's swiped sideways.

**The charts on `/stats` are mountains** from the same values as the normal page's, with light on their left sides and snow on what's over halfway up.

### Routes

A route is a line of writing to be read in order, like The Postgres Local. They're in `content/routes.toml`, by path, and a piece can be on any number of them. Each stop on one has the line at its top (`views/_sleeper_route.tmpl.html`), with where it crosses others, and the next stop at its end (`_sleeper_end.tmpl.html`). `routes.go` reads them, and `TestRoutesExist` checks that every stop has been published. They're in every version of the page, but only shown in this theme.

### The ticket

Leaving an article or fragment after its first heading and before its end keeps a ticket (`sleeper_ticket` in local storage) for the heading that was being read. The cover then has it above the departures, and it sticks out of the book of the woman in the first window. Reading to the end uses it up. There's only ever one, for whatever was left last.

### Files

* `layouts/themes/sleeper.tmpl.html`: the layout.
* `views/themes/sleeper/index.tmpl.html`: the page, with the home page's locals, and `Departures`, which is recent writing, sequences, and atoms with titles in one list (`sleeperDepartures` in `build.go`).
* `views/_sleeper_scene.tmpl.html`: the script that draws the train.
* `content/javascripts/theme_sleeper.js`: what draws the view and the foot on other pages, and keeps the ticket. Only loaded with the theme on.
* `views/_sleeper_clock.tmpl.html`: a Swiss railway clock, whose second hand waits at the top of each minute like the real ones. It starts at 23:14, or 06:42 in light mode.
* `content/stylesheets/theme_sleeper.css`: everything else.
* `content/fonts/`: Archivo, and the title's and headings', all under the Open Font License, from `scripts/theme_sleeper_fonts.sh`.

The title is in a font of its own, `content/fonts/night_service/`, which only has the letters in it. They're Federo's capitals, which headings are in too, except for the C, which is a crescent moon drawn by `scripts/theme_sleeper_title.py`, so the title is still ordinary text. The same thing, smaller, is the name in the nav (`.sleeper_wordmark`). There's no other moon in the sky. The rest of the nav is the site's usual one.

### The scene

The whole scene is a picture that's 768 pixels wide, drawn again for every frame and then enlarged, so that everything's on one grid of pixels. Nothing is ever placed between two of them.

* **Distance:** `distance` is how far the train's gone, and everything that moves outside it is from that: wheels, and each layer of scenery at its own fraction of the speed (`SCENERY`, `MASTS`, `FENCE`). The train stays still. Add `?distance=2850` to an address to start from there, which is the first tunnel.
* **The photographer's window** is a hole in the train's picture, so what's seen through it is the same scenery that's above the roof. In a tunnel, he's drawn again, mirrored and faint, behind the train's picture. The near hills have a pass in them (`PASS` in the art script) so that there are mountains in it when the page opens.
* **Passengers** are generators (`scripts`) that change what's in `cast` and yield how many seconds to wait. They stop when the train does. Pointing at a window or its link in the nav hurries its passenger along.
* **The other themes** are only linked to by things to be found, so don't name them anywhere else on the page. The main site's in the line at the bottom.
    * **The blind** is a button. Lifting it finds Astrid, and a link to `/dead`.
    * **The lady** comes up through the roof every ten seconds or so, smiles, and takes a photo. Clicking her, or the vent she comes out of, gets the photo (`takePhoto`), which links to `/shutter`. It's of the village and the mountains as they were then, printed in Sequences & Shutter's two inks. She ducks for tunnels, and stays up for visitors who prefer reduced motion. She's at `LADY`, in the passengers' row for the luggage, which has nobody in it. Escape or a click anywhere else puts the photo away.
* **Size:** a pixel is a whole number of the screen's own where there's one that fits. The ground and some of the sky are cut off on short screens, to keep the first departure in view. Below 1024px, where the nav is in rows, there's more sky instead, to fit the title under it. Narrower than about 1200px, the train is wider than the screen, and its links scroll sideways in `.sleeper_corridor`, which the picture follows.
* **Stopping:** there's a pause button, and it stops when it's out of view, in a hidden tab, or for visitors who prefer reduced motion. Only the current mode's art is downloaded, which is about 250 KB, until a visitor reaches for the toggle.

### Remaking the Night Service art

    uv run scripts/theme_sleeper_art.py                 # all of it, in a few seconds
    uv run scripts/theme_sleeper_art.py --out tmp/art   # somewhere else, to compare

The drawings in `originals/themes/sleeper/` were made with an image model (Codex's) in the style of pixel art, on magenta to be cut out. The day's were made by asking it to edit the night's without moving anything, and the script uses the night's outlines for both where they have to match. It puts them all on the scene's grid, makes their ends meet so they can repeat, and limits their colors. The sky and the tunnel are drawn by the script, and the wheels, wires, rails, and light on the ground by the page.

The insides of compartments (`in-*`) were drawn empty, with magenta for window glass, and are the same by day and night. `INTERIORS` in the script says where each is cut off at the bottom, and `FOCUS` in `theme_sleeper.js` is the middle of what a phone sees of it. On a screen that's wider than one, its mirror image goes on each side. To add one, ask for the same strict side elevation as the others, and give the model one of them for reference.

The viaduct (`valley-*`) goes in front of its train (`express-*`), which is a drawing of a locomotive and four of the cover's cars, so the parapet hides its wheels and the hills at each end hide where it comes from. Its ends meet, for wide screens. `RIVER` in `theme_sleeper.js` is where the water is, for light on it.

`grade` is the last thing done to most of it: it turns bright orange into oxblood and brass, and in the morning, makes grass and sky as soft as they are just after dawn. Change that before asking for a drawing again because its colors are too strong.

Passengers are in one image, in a grid with a row for each window and a column for each pose, already where they go in it. To add a pose, draw it next to the others so that it's at the same scale, and `put` it in a free cell.
