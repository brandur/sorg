# Lies art

`/lies` is a quote about lying from *Catch-22*, over a painting of B-25s, which are what the squadron in the book flies (and what Joseph Heller did). The page lies too: light mode is "the official version", like a recruiting poster, and dark mode is "what really happened", with the same six planes in the same places.

There's no drawing behind it. `scripts/lies_scene.py` has a 3D model of a B-25J, clouds, a sea, and an island, and `scripts/lies_art.py` paints over what it sees one stroke at a time, with the brushes in `scripts/crying_art.py`. Never edit what's in `content/images/lies/` by hand.

    uv run scripts/lies_art.py                       # everything, in a couple of minutes
    uv run scripts/lies_art.py planes                # only what's named
    uv run scripts/lies_art.py --raw --out tmp/lies  # the scene before it's painted
    uv run scripts/lies_art.py --out tmp/lies        # somewhere else, to compare

It's seeded, so it paints the same picture every time. Browsers keep old pictures, so do a hard refresh. The card for Twitter is only made when `sky` and `planes` both are.

## From the book

* **22** is on every tail.
* **The signatures.** In chapter 9, Major Major signs official papers "Washington Irving", and then "Irving Washington" when that gets monotonous. Both are crossed out for Joseph Heller. Screen readers only get Heller.
* **The airfield.** What's burning at night is the island that the planes are from. In the book, Milo Minderbinder has the squadron bomb its own base, under contract to the Germans.

The plane is as long and wide as a real B-25J. Its finer proportions and markings are by eye, and not those of a real squadron.

## The page

From back to front (`pages/lies.tmpl.html`, `content/stylesheets/lies.css`):

1. `sky` or `sky-night`, as CSS backgrounds, so that a browser only downloads the one it shows. The other is downloaded when a visitor reaches for the toggle, so that one can fade into the other.
2. A canvas with everything that moves. The script draws propellers, searchlights, tracers, and glows itself, and the rest is from `planes`, `planes-night`, `smoke`, and `wisps`.
3. The words. The left of the sky is loosely painted because they go on it. By day, the signatures are in dark ink because they're over clouds.

`lies_art.py` prints `PLANES` and `FIRES`, which are where each plane, propeller, and fire is. After changing `PLANES`, `YAW`, `FOCAL`, `MIDDLE`, or `FIRES` there, paint everything and copy those into the page's script. `FOCAL` and `MIDDLE` are at the top of it too. `LEFT` and `WIDTH` must match `.lies_planes` in the stylesheet.

The propeller that's farther from us is drawn behind the plane, because of the nose, and then its middle again in front, because of the engine.

On tall screens, the words are below the painting, whose bottom edge runs down toward them (`edge`, from `/crying`). Nothing moves for visitors who prefer reduced motion.

The big line is in League Gothic, the rest is in Special Elite, and the signatures are in Mr De Haviland (`content/fonts/mr_de_haviland`), which is cut down to the letters in those names and "John Milton". Changing them to something else may need more letters.

Special Elite's rough edges make every letter large, so the page has its own copy with only the letters on it, `lies.woff2`. After changing the words, make it again, or any new letters will be in another font:

    uvx --from 'fonttools[woff]' pyftsubset content/fonts/special_elite/latin.woff2 \
        --text="He was not really surprised that it was good, for he had observed that people who did lie were, on the whole, more resourceful and ambitious and successful than people who did not lie. Chapter 9, signed, The official version What really happened" \
        --no-hinting --flavor=woff2 --output-file=content/fonts/special_elite/lies.woff2

## Keeping it light

It's kept light in the same ways as `/crying` (see "Keeping it light" in `docs/crying_art.md`): art is saved smaller than it's painted, the script draws less if frames are late (`EFFORTS`), and it stops when the painting is scrolled out of view.
