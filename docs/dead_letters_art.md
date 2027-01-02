# Dead Letters art

How to change the art in the Dead Letters theme: a new outfit for Astrid, the blue of her eyes, the watercolor effect, and the washes behind everything. See "Dead Letters" in `themes.md` for the theme itself.

All of it is painted by `scripts/theme_dead_art.py`, from drawings in `originals/themes/dead/` (Astrid, and the objects at the top of sections). Never edit what's in `content/images/themes/dead/` by hand.

    uv run scripts/theme_dead_art.py                           # everything, which takes more than 10 minutes
    uv run scripts/theme_dead_art.py cobalt cobalt-fine        # only what's named
    uv run scripts/theme_dead_art.py cobalt --out tmp/art      # somewhere else, to compare
    uv run scripts/theme_dead_art.py --measure drawing.png     # a labeled grid over a drawing

* **It's deterministic.** All noise is seeded, so painting something twice gives the same bytes. After changing code that's shared, repaint something that shouldn't have changed and compare it with `cmp`.
* Each name makes a WebP and an AVIF, at full size and as `-small` for phones and other screens that don't need more. An outfit's cover is also made as `-frame`, for photo booths. Commit all of them.
* Add a new outfit to `LEANER` in the script, for files that are about a sixth smaller and look the same.
* `-face` and `-eyes` are cut from the finished `-fine.webp` in `content/images/themes/dead/`, even with `--out`. Paint and install that first.
* Browsers keep the old picture, so do a hard refresh.

| Name | What it is | Painted by |
| --- | --- | --- |
| `<outfit>` | Astrid on the cover | `paint_figure` |
| `<outfit>-fine` | The same from a larger drawing with finer brushes, for `/astrid` | `paint_figure` |
| `<outfit>-full` | That drawing with nothing done to it | `leave_alone` |
| `<outfit>-fog`, `-fog-wide` | The wash behind her, for the cover and `/astrid` | `paint_fog` |
| `<outfit>-face` | Her portrait, for cameos | `cut_face` |
| `<outfit>-eyes` | Her eyes on a torn strip | `tear_eyes` |
| `<object>-goth`, `-cyber` | What's at the top of a section | `paint_thing` |
| `splash-1` to `-3`, `-goth` and `-cyber` | Paint around an article, fragment, or atom | `paint_splash` |

## A new outfit

Each needs two drawings of the same pose, with transparent backgrounds: one 1500 to 2000px tall for the cover (a seated pose can be shorter), and one about 4096px for `/astrid`. Put only those two in `originals/themes/dead/`. Other sizes, traces, and versions stay in Dropbox (`images/sorg/astrid/`). A 4096px WebP is as good as a PNG master, at a tenth of the size. `android` is the only one that isn't the same as in Dropbox: studs and seams on her chest plates were painted out. `photographer` has only the large one, and both of hers are painted from it, since her eye is a smudge in the other.

### 1. Measure both drawings

Places in `PAINTINGS` are fractions of the drawing's width and height, once its empty margins are cropped off (`crop`). `--measure` crops it the same way and writes a grid to `tmp/<drawing>-grid.png`. Start with all of her, and then zoom in on her face, with its left, top, and width:

    uv run scripts/theme_dead_art.py --measure originals/themes/dead/astrid-cybergoth-cobalt.png
    uv run scripts/theme_dead_art.py --measure originals/themes/dead/astrid-cybergoth-cobalt.png --around .54 .07 .22

Read off:

* `eyes`: the center of each iris, to four decimal places, and its radius as a fraction of the drawing's *width* (.0055 to .01 so far). Hers on the left goes first.
* `lips`: the middle of her mouth.
* `face`: the middle of her face.

**Measure the two drawings separately.** They're nearly the same, but in one outfit her eyes are .0075 apart, which is most of an iris's radius.

`girl` and `cyber` came first and don't have `crop`, so their numbers are fractions of the whole image and won't match a grid.

### 2. Add it to the script

Add a dictionary with what the two share, like `COBALT`, and `<name>` and `<name>-fine` to `PAINTINGS`:

    "cobalt": Painting("astrid-cybergoth-cobalt.png", lips=(.6390, .1385),
                       eyes=[(.6320, .1049, .0059), (.6779, .1171, .0055)], **COBALT),
    "cobalt-fine": Painting("astrid-cybergoth-cobalt-showcase-4096.webp", lips=(.6390, .1407),
                            eyes=[(.6313, .1066, .0059), (.6786, .1196, .0055)], **COBALT, **LARGE),

* `at`: her top left corner on the canvas (1900 by 3300). Choose it so that all of her fits, and her face is close to where it is in the other standing outfits, around 1000 to 1280 across and 500 to 565 down, because the toggle swaps them in place. Her face is at `at` plus `face` times her size, and she's 2900 tall (`height`).
* `chest`: where to flatten the paint so that skin there isn't brighter than her face. Leave it out for a high collar.
* `lip_red`: how red something has to be to count as lips. `.33` works for most drawings. Lower it if part of her mouth is left gray (`.19` for glacier), and raise it if the skin around it turns red.
* `plum`: for lips so dark that no `lip_red` finds them, and they're left black (`hazard` and `blacklight`).
* `drips`: ink running from her clothes, as x and y on the figure, length, and width. Start them at hems, sleeves, and hands.
* `fringe`: raise it if there's a halo of odd colors around her, which is from a drawing with a bad edge.
* `satin`: paints a wine-colored lining red, everywhere below this height. `nocturne` has one down her sleeves and train.
* `green`: paints anything green red, like a tie (`editor`).
* `lamp`: paints the light in a lantern red, given the center and radii of its glass (`hiker`).
* `scarlet`: does it for satin that's a brighter red too, along with anything else that color, like a cherry or the soles of her shoes (`waitress`). `satin` alone leaves it blotchy.
* `chrome`: paints anything silver below this height as dark metal where only the brightest parts shine (`atomic`). Otherwise it's as pale as her skin, and she looks undressed.
* `armor`: paints gold armor as dark, polished metal (`aurelia`). Gold is too close to blonde hair and tan skin to find by its color, so it's everything but for the outlines given for those, as fractions of the drawing like everything else. A second list has what's metal on top of them, like her collar.
* `velvet`: how much to bring out the sheen of someone who's black all over (`herald`), who'd otherwise be a flat silhouette. She's meant to be nearly one, so what shows her is the paint behind her: `STANDING_HERALD` is brightest along the edges of her wings, she's smaller on the canvas to leave room for it, and `narrow` ends it in ragged edges before the canvas does.
* `fair`: lightens hair above this height, for a drawing where it's a darker blonde (`herald`).
* `brush`: smaller than 1 is a finer brush, on the cover only. The usual one blurred the joints of `android`, so she looked like she was in a catsuit.
* `emblem`: paints a black emblem on her clothes red, given its center and radii (`atomic`).
* `lids`: keeps blue off her eyelids, if there's any skin between her lashes and the top of her irises.
* `folds`: raise it if a plain black dress comes out as one flat shape (2 for `nocturne`, and 1.5 for `lolita` and `rose`, who also have black hair).
* `plain`: paints plain black clothes between two heights as one dark wash, where brushwork would only leave blotches, like leggings (`photographer`). A third number is how light they are, and near 0 they're blacker than the page (`rose`'s tights), so put bright paint behind them in her `STANDING_` plan.
* `lit`: for a suit with lights on it (`light`). Her clothes are painted as silver, with lighter brushwork than the others (`dabs` in `light_up`) and clean edges, and anything on them that's nearly white and cold glows, past her edges too. Anything black, which is only her disc, is left polished, with its own highlights and little of the glow, or its wide panels would turn it teal. It keeps some of the drawing's own color in her skin and hair. What's behind her is trails of light (`TRAILS`) instead of a wash, so she's the one without a `STANDING_` plan. Its inks, `LIGHT`, have no red, violet, or lime in them, and it isn't in either mode.
* `aside`: moves the strip with her eyes along them, for someone whose face ends so close to one that the rest of the strip would be black (`light`).
* `sight`: where to cut her portrait and the strip with her eyes, as a center and the width between her eyes if both could be seen. It's for someone in profile, who only has one in `eyes` (`photographer`).
* `plaid`, `tights`, and `lining` are each for a problem that one outfit had. See their comments in `Painting`.

Cybergoth outfits also need inks: `replace(CYBERGOTH, neon=…, acid=…, wash=…)`. `neon` is which color in the drawing to keep as neon (`lime`, `yellow`, `cyan`, `mint`, `cobalt`, or `violet`), and `acid` is what to paint it as. For another color, add a mask for it where `lime` is set in `paint_figure`, by how its channels differ. It shouldn't catch her skin, hair, or eyes. If the neon is close to violet, change `wash` too, or it'll disappear into what's behind her.

Then add a wash for her, like `STANDING_COBALT` (see "The washes behind Astrid"), and both to the list in `main`.

### 3. Paint it, in this order

    uv run scripts/theme_dead_art.py <name> <name>-fine <name>-full <name>-fog <name>-fog-wide
    uv run scripts/theme_dead_art.py <name>-face <name>-eyes

### 4. Put it on the site

`TestDeadOutfits` fails for whatever's missing from most of these:

* `views/_dead_head.tmpl.html`: the list in `pickedOutfit`. Until a visitor picks one, she wears the one whose place in it is the day of the week, from Sunday, so an eighth would need a change there.
* `views/_dead_outfits.tmpl.html`: the toggle, whose order is the order of the buttons. If it's always there, and not a secret, update `--dead-outfits` in `theme_dead.css`, which is how many are in the toggle, and check that the names still fit next to it on `/astrid` on phones.
* `views/themes/dead/index.tmpl.html` and `pages/astrid.tmpl.html`: her pictures, their alt text, and her description.
* `views/_dead_end.tmpl.html`, `_dead_eyes.tmpl.html`, and `_dead_booth.tmpl.html`.
* `content/stylesheets/theme_dead.css`: the list of `data-outfit` rules that hide the others, and under "Where things are in the other outfits", `--dead-pendant-x` and `--dead-pendant-y`. That's the link to `/astrid`, over her moon. **Both** are fractions of the art's *width*: pixels on the 1900px canvas divided by 1900. For something bigger than a pendant, set `--dead-pendant-width` and `--dead-pendant-ratio` too (`light`). If her face isn't about .52 across, set `--dead-face-x` there too, the same way, which keeps it in view on phones.

If she's wide to her left, she can hide the end of the masthead. The rules after those (`--dead-art-left` and `--dead-art-width`) move or shrink her. If a phone cuts her off on `/astrid`, see the ones for `.dead_poster`.

Check `/dead` and `/astrid` at 390, 800, 1024, 1440, and 1920px wide, and switch between outfits to see that her face doesn't jump far.

## Her eyes

They're the one thing on the page that's blue (but for `light`), and should be piercing. They're also only a few pixels across, so every brush loses them. `paint_eyes` runs last and paints them straight from the drawing, on top of everything else:

1. The area around each eye is redrawn clean, from black lashes to bright whites.
2. The iris gets `eyes` from the inks: a dark ring, a saturated middle, and a light spot, lit from below. Pupils, lashes, and glints are left as they were in the drawing.
3. In cybergoth mode, they light up what's around them (`glow`).

When they aren't right:

| Problem | Fix |
| --- | --- |
| One's gray, or there's blue on her eyelid | Its center in `eyes` is off. Measure it again, zoomed in. |
| Blue spills onto the white | The radius is too large. |
| There's a ring of the old color around the blue | The radius is too small. |
| Right in one version and wrong in the other | `<name>` and `<name>-fine` need their own numbers. |
| Not blue enough, or too much | `eyes` in `GOTH` or `CYBERGOTH`. The second and third colors matter most. |
| Lost on the cover, where she's smallest | A lighter third color, or raise `.5` in `glow = .5 + …`. |

On the torn strips, `tear_eyes` makes everything black and white dots except for what's blue near where her eyes are. In cybergoth mode the whole picture is violet, so it takes more blue to count. If an eye there is gray, it's that threshold (`blue`).

After any change to her eyes, repaint `<name>`, `<name>-fine`, and then `-face` and `-eyes`.

## The watercolor effect

`paint_figure` turns a drawing into an ink wash, in this order. Each step is there because it looked wrong without it:

1. **Brush.** `kuwahara` replaces detail with flat dabs that have firm edges. There are three sizes: 21 for plain areas, 11 where there's detail, and 4.5 for her face. This is what makes it a painting instead of a filtered drawing, so change it first. `brush` in `PAINTINGS` scales all three.
2. **Tone.** A curve opens up the shadows, because her clothes are nearly black, and pushes skin toward bare paper.
3. **Wash.** `wash` splits tones into a few layers of diluted ink, with pigment gathered in a darker line at each edge, as it does when watercolor dries. Fewer layers look more like a poster. Part of it is blurred, where the paper was still wet.
4. **Paper.** Grain in the middle tones, and `blooms`, the ragged rings that water leaves.
5. **Pen.** `pen` puts back the drawing's darkest lines. Lines in skin and hair are left out on purpose, because they aged her.
6. **Color.** Everything's black to bone (`paper`), but for her lips, the neon, and her eyes. Red is only allowed where it's expected, because skin is red enough to be caught otherwise.
7. **Water.** Her outline wobbles and frays everywhere but her face, and ink runs from her clothes.

`drips` makes every run, for her and for the washes. It's given about where to start, and looks for the closest edge of real paint for the run to come from. **If a drip is missing, there was no paint near it**, so move the start or the paint. Runs that start anywhere else look pasted on.

### Objects at the top of sections

Each page that gets an object from Sequences & Shutter gets one of this theme's own in its place. `deadObjects` in `views/_dead_head.tmpl.html` is the list, and `TestDeadArt` checks that each has been painted:

| Page | Theirs | Ours |
| --- | --- | --- |
| `/articles` | `rotary-press` | `hand-press`: a Columbian press, with a raven where real ones have an eagle |
| `/atoms` | `teletype` | `typewriter`: its page burns away as it leaves, since atoms have half-lives |
| `/fragments` | `notebook` | `spike`: scraps on an editor's spike, where stories that didn't run went |
| `/john-muir-trail` | `john-muir-trail` | `night-trail`: a dead whitebark pine, and the lantern from the charm at the foot of the page |
| `/newsletter` | `carrier-pigeon` | `raven` |
| `/now` | `airliner` | `night-flight`: in front of the moon that's in the charm's window |
| `/photos`, `/sequences` | `filmstrip` | `view-camera`: with oxblood bellows |
| `/stats` | `mainframe` | `cathedral-mainframe`: its tape reels are rose windows |
| `/uses` | `atomic-laptop` | `hunters-case`: a vampire hunter's case, fitted with a laptop, a camera, and one stake |

Their drawings are in `originals/themes/dead/`, in black, bone, and red. They're lossless, just as they were made. They're also far more detailed than Astrid is once she's painted, so `paint_thing` covers their thin lines, uses wide brushes with firm edges, and lets them come apart at the right and the foot, where there's text on the page.

* `LOOSE` is how far it goes: 0 is close to the drawings, and at 1 they're hard to make out. Compare others with `--loose .5 --out tmp/art`.
* `focus` is the one or two places on each that stay clear, like the raven's head or the camera's lens. They're what makes the rest readable, so the looser the paint, the more they matter.
* More blur isn't looser paint. It was tried, and looks like a photo that's out of focus.

Red is found by its color, and becomes pink in cybergoth mode. Behind each is a pale wash, which is what shows the outline of something black, and a puddle.

`THINGS` has each one's size and place on the canvas, where its puddles go, and `light`, which opens up the shadows of a dark one. Keep the foot of an object above about .75 of the canvas, or it'll be behind what's below the introduction, like the calendar on `/atoms`.

#### Going back to the sharper version

The objects were first painted much closer to their drawings, with engraving, rivets, and handwriting still in them. That looked great too, and was only changed to make them less distinct. It's `LOOSE = 0`:

1. To see it first, without touching the site's:

       uv run scripts/theme_dead_art.py hand-press-goth night-flight-goth --loose 0 --out tmp/art

2. Set `LOOSE = 0` in `scripts/theme_dead_art.py`, so that it isn't undone the next time something's repainted.
3. In `avif_quality`, give what's in `THINGS` 60 again instead of 45, which was chosen for the looser paint.
4. Repaint all of them, which takes a few minutes, and commit what changed in `content/images/themes/dead/`:

       uv run scripts/theme_dead_art.py {cathedral-mainframe,hand-press,hunters-case,night-flight,night-trail,raven,spike,typewriter,view-camera}-{goth,cyber}

Anything between works too, and .6 was a good middle. Keep `if k:` in `paint_thing`, which is what makes 0 the same as the first version. The CSS that fades objects on phones, and ends the one on `/john-muir-trail` early, was made for the sharper version, so it's right for both.

#### Adding one

1. Draw it. These were made with Codex (`codex exec`, with its image tool), with `raven.webp` attached for the style, a description of the object, and this:

   > a sumptuous gothic ink and gouache painting, like a master engraver's plate reworked with a brush: confident linework, rich blacks with visible detail inside them, crisp bone-white and cold silver-gray rim light from the upper left that separates every edge from a black page, fine physical texture of iron, leather, paper, and velvet. Strictly limited palette: black, violet-tinged charcoal, bone, and one single accent of deep blood red, only where it's described. No other color at all: no blue, no brown, no gold. Match the level of detail and the finish of the attached raven, which is from the same set, but without its purple. Melancholy, elegant, slightly dangerous, never cute or kitsch: no skulls, no crosses, no bats, no cobwebs. It'll be shown on a nearly black page, so its silhouette must read there. Entirely inside the frame with a margin all around, on a genuinely TRANSPARENT background: no floor, no shadow on the ground, no halo, no glow around it. Absolutely no text, letters, numbers, labels, borders, or signatures. Not a cartoon, not a photo, not a 3D render, not clip art.

   Asking it to edit a drawing spoils its transparent edges, so describe what should be different and make a new one. Save it as a lossless WebP (`magick drawing.png -quality 100 -define webp:lossless=true -define webp:exact=true <name>.webp`), and give it a `focus`.
2. Add it to the **end** of `THINGS`. Each one's seed comes from its place in the list, so adding it anywhere else repaints the ones after it.
3. Add it to `deadObjects`, and paint `<name>-goth` and `<name>-cyber`.
4. Check its page at 390, 820, 1024, 1440, and 1920px wide, in both modes. On phones it's behind the text, so it's fainter there, and most of all on the left.

## The washes behind Astrid

Someone dressed in black is invisible on a black page, so there's pale paint behind her. Where it goes is in `STANDING` and the others like it, in pixels on the 1900 by 3300 canvas:

| Key | What it is | Each is |
| --- | --- | --- |
| `pale` | The wash that shows her outline | center x, y, radius x, y, strength |
| `halo` | A brighter part, behind her head and wherever black clothes would be lost | the same |
| `stain` | Red, or pink in cybergoth mode | the same |
| `acid` | The neon, in cybergoth mode only | the same |
| `…_runs` | Drips from each of those | x, y, length, width |
| `…_flecks` | Spatter | center, spread, count, largest size |
| `…_wide` | More, only on `/astrid` | the same as the one it's added to |

For a new outfit, start with `STANDING | {…}` and change what's different: a new `seed`, `pale` under her head and widest clothes, a `halo` wherever she's hard to see, and `stain` and `acid` in the empty space beside her. Move the `…_runs` and `…_flecks` along with the puddles they come from.

A puddle's shape comes from `stain`: noise pushed through a threshold, with a crisp rim where paint gathered. A lower threshold in `paint_fog` makes puddles larger, and changing `seed` gives different ones in the same places.

## The paint around articles, fragments, and atoms

`SPLASHES` has three, and each page always gets the same one, by its URL. They go across the top and down both margins, with the story between them. Places are center x, y, and radii, as fractions of the *width*, on a canvas that's 1 wide and 1.5 tall:

* `pale`: the smoke. Keep it away from the middle, below the headline.
* `blooms`: where water pushed it out into a ring (center and size).
* `stain` and `acid`: small accents. Keep them clear of the headline at the top left.

They're painted as many thin glazes (`glaze`), each a little smaller and off to one side. That's what makes them look like paint and not blurry circles, so add layers before adding contrast.

### When it looks like outer space

This happened several times. Pale clouds, wispy veins, bright rings, and white flecks on black are a nebula. Splashes have their own inks for this reason (`GOTH_SPLASH` and `CYBERGOTH_SPLASH`), and objects do in cybergoth mode (`CYBERGOTH_THING`):

* `smoke`: how light the paint can get. Lower the last two colors first.
* `flecks`: how much spatter there is. Few is best, since they're the stars.
* `veins`: how strong the veins and rings are.
* `bare`: how much of the thinnest paint is left off, for more plain black.
* `glow`: how much color spills onto what's around it, in cybergoth mode.

Keep violet and blue out of `smoke`, and lean toward gray and black.

## How strong the paint is on a page

That's CSS, and doesn't need anything repainted. In `theme_dead.css`, from "The rest of the site" on:

* `.shutter_page::before` is the art at the top of a page: its `opacity`, its size (`--dead-page-art-width`), and a `mask` that fades it out before there's text over it. There are more rules for `[data-dead-art="splash"]` and `[data-dead-art="astrid"]`.
* The black behind what there is to read is on `.shutter_story`, `.shutter_wire`, and `.shutter_mount_caption`. If paint makes text harder to read, change this and not the art.
* The colors of text and labels are variables at the top, and aren't connected to the inks in the script. Change them together.

## Film

The contact sheets on `/sequences` are strips of old negatives. CSS turns the photos into negatives (`--dead-negative` in `theme_dead.css`), so they're the same files as in the other themes, and it draws the holes. The wear on top is from two pictures made with Codex, in `originals/themes/dead/`:

* `film-wear.webp`: scratches, dust, and a fingerprint on black, which becomes a texture that tiles.
* `film-strip.webp`: a whole strip of negatives. Only its worn top and bottom edges are used, but it's also what the sheets are meant to look like, so compare them to it after a change.

To remake the textures:

    uv run scripts/theme_dead_art.py film-wear film-top film-bottom

They're as long as six frames. Each frame shows its own part of them, from its number (`--frame`, set in the template), so scratches run on from one to the next however many are in a row. `--columns` has to match the grid in `tailwind_custom.css`.

A photo taken in the dark makes a pale negative, which is why they're made darker toward the corners.

The light through the holes in goth mode is dim, so that the photos are brighter than it is. To change it, replace the two colors in `.theme_dead`'s `--dead-film-hole`, the middle of a hole and its edge:

| | Middle | Edge |
| --- | --- | --- |
| Dim, as it is | `5f4630` | `35241a` |
| Between the two | `8a6039` | `54351b` |
| Bright, as it was at first | `c98a4c` | `8a5424` |
