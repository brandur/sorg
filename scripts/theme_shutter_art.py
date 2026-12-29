#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = ["imagequant", "numpy", "pillow"]
# ///
"""
Makes the halftone characters behind the Sequences & Shutter theme's home page
(content/images/themes/shutter) from the drawings in originals/themes/shutter. See "Remaking the art" in
docs/themes.md.

    uv run scripts/theme_shutter_art.py                    # all characters
    uv run scripts/theme_shutter_art.py gentleman          # just one
    uv run scripts/theme_shutter_art.py --out /tmp/art     # elsewhere, to compare

Needs Google Chrome to draw the SVGs (CHROME overrides where it is).

How it works:

  1. Separate: every color in the SVG is mapped to an amount of dark ink and an
     amount of red, giving a gray SVG for each, plus a black silhouette (mask).
  2. Draw each at 4 pixels per CSS pixel with Chrome.
  3. Screen: tones become small dots on a 45 degree grid. Solid ink stays solid,
     so lines and faces are sharp.
  4. Color: the figure in the theme's inks, and a field of larger red dots to go
     behind it. They're separate images because only the figure is faded, from
     muted at the top to a ghost behind the lists, which the CSS does.

For each character and mode, that makes:

    lady-light.webp         the figure, unfaded
    lady-light-small.webp   and at half the size, for phones
    lady-dots-light.webp    the field behind it
    lady-dots-light-small.webp
"""

import argparse
import colorsys
import os
import re
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

import imagequant
import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
ORIGINALS = ROOT / "originals/themes/shutter"
OUT_DIR = ROOT / "content/images/themes/shutter"
CHROME = os.environ.get("CHROME", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")

# All in CSS pixels at the art's full width. The CSS assumes this shape: see
# --shutter-art-width, and the art's `top` and `height`, in theme_shutter.css.
WIDTH = 1200
ABOVE = 384  # part of the art that's above y = 0, for dots to run under the nav
HEIGHT = 1260 + ABOVE

OUT_SCALE = 2     # pixels per CSS pixel in the finished art
FIGURE_SCALE = 4  # and in the drawings it's made from
SUPERSAMPLE = 8   # and when drawing the field's dots

FIELD_PITCH = 4.6   # between dots in the field
FIGURE_PITCH = 3.7  # between dots in the figure, finer to keep its features

FIGURE_COLORS = 12  # fewer makes smaller files, but loses the reds below about 10

GHOST = .263  # the figure's strength behind the lists, relative to the top


@dataclass
class Character:
    source: str        # file in ORIGINALS
    size: tuple        # to draw it at, in pixels (FIGURE_SCALE times CSS pixels)
    left: int          # its left edge, from the art's right edge
    top: int           # its top edge, from y = 0
    glow: int          # from its left edge to the middle of the red behind its head
    mirror: bool = False
    dark_grays: bool = False  # keep dark grays (like a big camera) dark


CHARACTERS = {
    "lady": Character("photographer-v4.svg", (2224, 5000), left=-566, top=-6, glow=226),
    # Mirrored to aim his camera at the headline. His back leg runs off the right.
    "gentleman": Character("gentleman-action.svg", (3796, 4160), left=-612, top=-2, glow=330,
                           mirror=True, dark_grays=True),
}


@dataclass
class Mode:
    paper: tuple
    ink: tuple
    red: tuple


MODES = {
    "light": Mode((251, 240, 217), (29, 49, 47), (209, 34, 30)),
    "dark": Mode((233, 220, 192), (20, 33, 31), (190, 48, 40)),
}


def separate(color, dark_grays):
    """Amounts of ink and red, 0 to 1, for a color like "#1e4045".

    Tuned by eye to the palette that both drawings share. A drawing with other
    colors needs its own rules: --colors prints what each one becomes.
    """
    r, g, b = [int(color[i:i + 2], 16) / 255 for i in (1, 3, 5)]
    hue, sat, val = colorsys.rgb_to_hsv(r, g, b)
    hue *= 360
    light = .3 * r + .59 * g + .11 * b

    if light < .13 and not (sat > .8 and r > .35):  # linework
        return 1, 0
    if (hue < 18 or hue > 345) and sat > .8:  # shoes, belt, lips, tie
        return (.45, 1) if val < .6 else (0, 1) if val < .97 else (0, .8)
    if 150 < hue < 220:  # dress and suit
        return (.86 if light < .2 else .6), 0
    if sat < .3 and light < .25 and dark_grays:
        return .8, 0
    if sat < .3:  # camera, whites
        return max(0, .75 - light) * 1.1, 0
    if 27 < hue < 45 and val > .5 and sat > .6:  # blonde hair
        return max(0, .62 - light) * 1.1, max(0, .78 - light) * .75
    return max(0, .36 - light) * 2.2, max(0, min(.62, (.72 - light) * 1.05))  # skin


COLOR = re.compile(r'#[0-9a-fA-F]{6}(?=")')


def draw(character, tmp):
    """Draws the ink, red, and mask separations, as arrays of 0 to 1."""
    svg = (ORIGINALS / character.source).read_text()
    head, body = re.match(r"(<svg[^>]*>)(.*)</svg>\s*$", svg, re.S).groups()
    width = re.search(r'\bwidth="(\d+)"', head)[1]
    head = re.sub(r'\bwidth="\d+" height="\d+"', 'width="%d" height="%d"' % character.size, head)
    if character.mirror:
        body = f'<g transform="translate({width} 0) scale(-1 1)">{body}</g>'

    def gray(amount):
        return "#%02x%02x%02x" % ((round(255 * (1 - amount)),) * 3)

    layers = {
        "ink": lambda c: gray(separate(c, character.dark_grays)[0]),
        "red": lambda c: gray(separate(c, character.dark_grays)[1]),
        "mask": lambda c: "#000000",
    }
    drawn = {}
    for name, recolor in layers.items():
        source, png = tmp / f"{name}.svg", tmp / f"{name}.png"
        source.write_text(head + COLOR.sub(lambda m: recolor(m[0]), body) + "</svg>")
        subprocess.run([CHROME, "--headless", f"--user-data-dir={tmp / 'chrome'}", "--hide-scrollbars",
                        "--force-device-scale-factor=1", "--window-size=%d,%d" % character.size,
                        f"--screenshot={png}", source.as_uri()],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        image = Image.open(png).convert("L")
        assert image.size == character.size, f"Chrome drew {image.size}, not {character.size}"
        drawn[name] = 1 - np.asarray(image, float) / 255
    return drawn


def smoothstep(a, b, x):
    t = np.clip((x - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


def screen(tone):
    """Turns tones into dots, leaving solids solid."""
    y, x = np.mgrid[0:tone.shape[0], 0:tone.shape[1]] / FIGURE_SCALE
    pitch = FIGURE_PITCH * .7071
    a, b = (x + y) / 2**.5 / pitch, (x - y) / 2**.5 / pitch
    threshold = .5 - .25 * (np.cos(2 * np.pi * a) + np.cos(2 * np.pi * b))
    # Ranked, so that a tone of 30% covers 30%.
    ranks = np.sort(threshold[:400, :400].ravel())
    threshold = np.searchsorted(ranks, threshold) / ranks.size
    return np.where(tone > .97, 1, np.where(tone < .02, 0, np.clip((tone - threshold) * 8 + .5, 0, 1)))


def place(layer, x, y):
    """Shrinks a layer to the finished size and puts it in the art at x, y."""
    shrink = FIGURE_SCALE // OUT_SCALE
    image = Image.fromarray((np.clip(layer, 0, 1) * 255).astype("uint8"))
    image = image.resize((layer.shape[1] // shrink, layer.shape[0] // shrink), Image.BOX)
    canvas = Image.new("L", (WIDTH * OUT_SCALE, HEIGHT * OUT_SCALE), 0)
    canvas.paste(image, (x * OUT_SCALE, y * OUT_SCALE))
    return np.asarray(canvas, float) / 255


def draw_dots(glow):
    """Draws the red field, and the dots that the figure breaks into lower down.

    glow is how far the red behind the character's head is from the right edge.
    """
    size = (WIDTH * SUPERSAMPLE, HEIGHT * SUPERSAMPLE)
    field, dissolve = Image.new("L", size, 0), Image.new("L", size, 0)
    field_draw, dissolve_draw = ImageDraw.Draw(field), ImageDraw.Draw(dissolve)

    def dot(d, x, y, r):
        d.ellipse([(x - r) * SUPERSAMPLE, (y - r) * SUPERSAMPLE,
                   (x + r) * SUPERSAMPLE, (y + r) * SUPERSAMPLE], fill=255)

    for j in range(int(HEIGHT / (FIELD_PITCH * .7071)) + 2):
        y = j * FIELD_PITCH * .7071
        u = y - ABOVE
        reach = 980 - 440 * smoothstep(300, 900, u)  # how far left the field goes
        # Faint under the nav, full beside the headline, and faint by the lists.
        down = ((.09 + .91 * smoothstep(-10, 190, u)) * (1 - .91 * smoothstep(280, 478, u))
                * (1 - smoothstep(480, 1000, u)))
        remains = 1 - .62 * smoothstep(330, 520, u)
        for i in range(int(WIDTH / (FIELD_PITCH * 1.4142)) + 2):
            x = WIDTH - (i + (j % 2) * .5) * FIELD_PITCH * 1.4142
            if x < 0:
                continue
            dx = WIDTH - x
            tone = .33 * np.clip(1 - (dx - 110) / (reach - 110), 0, 1)**1.7 * down
            tone += .13 * np.exp(-((dx - glow) / 230)**2 - ((u - 170) / 140)**2) * smoothstep(-25, 60, u)
            r = FIELD_PITCH * .8 * np.sqrt(max(tone, 0))
            if r > .12:
                dot(field_draw, x, y, r)
            dot(dissolve_draw, x, y, FIELD_PITCH * .8 * np.sqrt(remains) * 1.08)

    finished = (WIDTH * OUT_SCALE, HEIGHT * OUT_SCALE)
    return [np.asarray(l.resize(finished, Image.BOX), float) / 255 for l in (field, dissolve)]


def fade(u):
    """The figure's strength from its head down, relative to the top.

    The CSS does the fading (`mask-image` in theme_shutter.css), because it's
    smooth there, and art without it has few enough colors to be tiny. This is
    only so that the field's dots show through as the figure fades. --fade
    prints it as CSS.
    """
    return (1 - (1 - GHOST) * smoothstep(300, 500, u)) * (1 - .58 * smoothstep(480, 1200, u))


def fade_css():
    stops = [*range(300, 501, 20), *range(560, 1201, 80)]
    return ", ".join("rgb(0 0 0 / %.3g) %.4g%%" % (fade(u), (u + ABOVE) / HEIGHT * 100) for u in stops)


def composite_figure(mode, ink, red, mask):
    paper, ink_color, red_color = (np.array(c, float) for c in (mode.paper, mode.ink, mode.red))
    ink, red = ink[..., None], red[..., None]
    figure = paper * (1 - red) + red_color * red
    figure = figure * (1 - ink) + ink_color * ink
    figure = np.where(mask[..., None] > 0, figure, paper)
    image = Image.fromarray(np.dstack([figure, mask * 255]).astype("uint8"), "RGBA")
    # A few inks and the shades between them, which is most of why it's small.
    return imagequant.quantize_pil_image(image, dithering_level=0, max_colors=FIGURE_COLORS).convert("RGBA")


def composite_dots(mode, field):
    alpha = np.round(field * 7) / 7 * 255
    color = np.broadcast_to(np.array(mode.red, float), (*field.shape, 3))
    return Image.fromarray(np.dstack([color, alpha]).astype("uint8"), "RGBA")


def halve(layer):
    return layer.reshape(layer.shape[0] // 2, 2, layer.shape[1] // 2, 2).mean((1, 3))


def main():
    parser = argparse.ArgumentParser(description="Makes the Sequences & Shutter theme's halftone characters.")
    parser.add_argument("characters", nargs="*", help=f"any of: {', '.join(CHARACTERS)} (default: all)")
    parser.add_argument("--out", type=Path, default=OUT_DIR, help="directory to write to")
    parser.add_argument("--fade", action="store_true", help="only print the fade as stops of a CSS gradient")
    parser.add_argument("--colors", action="store_true", help="only print what each color becomes")
    args = parser.parse_args()
    for name in args.characters:
        if name not in CHARACTERS:
            parser.error(f"unknown character {name!r} (should be one of: {', '.join(CHARACTERS)})")

    if args.fade:
        print(fade_css())
        return

    args.out.mkdir(parents=True, exist_ok=True)
    for name in args.characters or CHARACTERS:
        character = CHARACTERS[name]
        if args.colors:
            for color in sorted(set(COLOR.findall((ORIGINALS / character.source).read_text()))):
                print(name, color, "ink %.2f red %.2f" % separate(color, character.dark_grays))
            continue

        with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
            drawn = draw(character, Path(tmp))
        x, y = WIDTH + character.left, ABOVE + character.top
        ink, red = (place(screen(drawn[n]), x, y) for n in ("ink", "red"))
        mask = place(drawn["mask"], x, y)
        field, dissolve = draw_dots(-character.left - character.glow)
        u = np.arange(HEIGHT * OUT_SCALE)[:, None] / OUT_SCALE - ABOVE
        field = field * (1 - mask * fade(u))
        mask = mask * np.where(u < 330, 1, dissolve)

        layers = (ink, red, mask, field)
        for suffix, (ink, red, mask, field) in {"": layers, "-small": map(halve, layers)}.items():
            for mode_name, mode in MODES.items():
                for path, image in {
                    f"{name}-{mode_name}{suffix}.webp": composite_figure(mode, ink, red, mask),
                    f"{name}-dots-{mode_name}{suffix}.webp": composite_dots(mode, field),
                }.items():
                    # Lossy WebPs and AVIFs are larger because of all the dots.
                    image.save(args.out / path, lossless=True, quality=100, method=6)
                    print(f"{args.out / path} ({(args.out / path).stat().st_size // 1000} KB)")


if __name__ == "__main__":
    main()
