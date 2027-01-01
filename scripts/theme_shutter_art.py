#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = ["imagequant", "numpy", "pillow"]
# ///
"""
Makes the halftone art behind the Sequences & Shutter theme's pages
(content/images/themes/shutter) from the drawings in originals/themes/shutter:
the two characters on the home page, and an object for each section of the
site. See "Remaking the art" in docs/themes.md.

    uv run scripts/theme_shutter_art.py                    # all of it
    uv run scripts/theme_shutter_art.py gentleman          # just one
    uv run scripts/theme_shutter_art.py --out /tmp/art     # elsewhere, to compare

Needs Google Chrome to draw the SVGs (CHROME overrides where it is).

How it works, for the characters:

  1. Separate: every color in the SVG is mapped to an amount of dark ink and an
     amount of red, giving a gray SVG for each, plus a black silhouette (mask).
  2. Draw each at 4 pixels per CSS pixel with Chrome.
  3. Screen: tones become small dots on a 45 degree grid. Solid ink stays solid,
     so lines and faces are sharp.
  4. Color: the figure in the theme's inks, and a field of larger red dots to go
     behind it. They're separate images because only the figure is faded, from
     muted at the top to a ghost behind the lists, which the CSS does.

Objects start as black-and-white photographs (<name>.webp) instead, and are
printed with the field's own grid of dots: see print_thing, and
docs/shutter_objects.md for why, and how to add one.

For each drawing and mode, that makes:

    lady-light.webp         the figure, unfaded
    lady-light-small.webp   and at half the size, for phones
    lady-dots-light.webp    the field behind it
    lady-dots-light-small.webp

There's also "plain", which is only the field, for pages that are mostly text,
and three of all of the lady at a larger size, for /lady: "lady-poster",
"lady-remaster", which is from a more detailed painting of her, and "lady-full",
which is that painting in its own colors, without any of this done to it.
"""

import argparse
import colorsys
import os
import re
import subprocess
import tempfile
from dataclasses import dataclass, replace
from pathlib import Path

import imagequant
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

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
# The same, but so that dots repeat every 13 pixels exactly. It looks no
# different, and lossless WebP stores far less when they're all alike. The
# characters' fields don't use it only because they were made before it.
EVEN_PITCH = 6.5 / 2**.5
EVEN_STEP = .05     # and their sizes go up in steps, in CSS pixels
FIGURE_PITCH = 3.7  # between dots in the figure, finer to keep its features

FIGURE_COLORS = 12  # fewer makes smaller files, but loses the reds below about 10

# Objects are printed with dots that go exactly between the field's, so that the
# two are one screen in two inks. Any other pitch or angle beats against it.
THING_BLUR = 1.2   # in CSS pixels, to lose what's finer than the dots
THING_INK = .8     # the most ink, short of solid so that it's always dots
THING_PAPER = .78  # and the most paper, in dark mode
THING_COVER = (.2, .8)  # how much of the field its shadows and its lights hide, so that the red is in its shadows
THING_REACH = (560, 880)  # where it starts and stops thinning out with the field, from the right edge
THING_THIN = .3    # and what's left of it there
THING_NAV = .3     # and under the nav
THING_STEPS = 3    # shades in the edge of a dot. Most of the file is these
THING_EDGE = 5     # how far in from its outline it fades, in CSS pixels

PLAIN = "plain"   # the name of a field with nothing in front of it
PLAIN_GLOW = 250  # where its red is strongest, from the right edge

# The poster has a shape of its own, which theme_shutter.css also assumes: see
# .shutter_poster.
POSTER = "lady-poster"
REMASTER = "lady-remaster"
FULL = "lady-full"             # goes over the remaster's field
POSTER_SIZE = (1600, 2260)     # in CSS pixels, like WIDTH and HEIGHT
POSTER_FIGURE = (920, 2068)    # the lady, in the drawing's proportions
POSTER_AT = (640, 100)         # her top left corner
REMASTER_SOURCE = "photographer-remaster-master.png"  # already FIGURE_SCALE times its size on the page
REMASTER_AT = (644, 118)       # lines her up with the other one
FULL_SMALL_WIDTH = 2000        # larger than other small art, to be sharp on phones
POSTER_FIGURE_PITCH = 4.6      # between her dots
POSTER_FIELD_PITCH = 7         # and the field's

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

    def separate(self, color):
        return separate(color, self.dark_grays)


@dataclass
class Thing:
    """An object, from a photograph. They're big, and go on under the nav and
    behind what's below the introduction, which covers them from about y = 260."""
    width: int          # in CSS pixels. Its height is in proportion
    left: int           # its left edge, from the art's right edge
    top: int            # its top edge, from y = 0
    gamma: float = 1    # over 1 is darker
    feather: tuple = (0, 0, 0, 0)  # how much of its left, top, right, and bottom to fade out, 0 to 1


CHARACTERS = {
    "lady": Character("photographer-v4.svg", (2224, 5000), left=-566, top=-6, glow=226),
    # Mirrored to aim his camera at the headline. His back leg runs off the right.
    "gentleman": Character("gentleman-action.svg", (3796, 4160), left=-612, top=-2, glow=330,
                           mirror=True, dark_grays=True),
}

# Each faces left, toward its page's title.
THINGS = {
    "airliner": Thing(780, left=-745, top=-110),
    "atomic-laptop": Thing(780, left=-770, top=-40),
    "carrier-pigeon": Thing(860, left=-800, top=-60),
    "filmstrip": Thing(700, left=-690, top=-60),
    "john-muir-trail": Thing(1060, left=-985, top=-70, feather=(.15, 0, 0, .2)),
    "mainframe": Thing(700, left=-700, top=-40),
    "microphone": Thing(740, left=-715, top=-30),
    "notebook": Thing(740, left=-745, top=-50, gamma=1.4),
    "rotary-press": Thing(760, left=-765, top=-50),
    "teletype": Thing(740, left=-740, top=-50),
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
        "ink": lambda c: gray(character.separate(c)[0]),
        "red": lambda c: gray(character.separate(c)[1]),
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


def print_thing(name):
    """Prints an object from its photograph: its ink, paper, red, and how much of
    the field it hides, all the size of the finished art.

    In light mode its shadows are ink, and in dark mode its lights are paper, so
    it's the same photograph in both, and never a negative. Whatever isn't
    printed is the page, which is why it looks like it's in the field.
    """
    thing = THINGS[name]
    photo = Image.open(ORIGINALS / f"{name}.webp").convert("RGBA")
    photo = photo.crop(photo.getchannel("A").point(lambda a: 255 * (a > 20)).getbbox())
    size = (thing.width * FIGURE_SCALE, round(thing.width * photo.height / photo.width) * FIGURE_SCALE)
    photo = photo.convert("RGBa").resize(size, Image.LANCZOS)  # premultiplied, or its edges would darken

    canvas = Image.new("RGBa", (WIDTH * FIGURE_SCALE, HEIGHT * FIGURE_SCALE))
    canvas.paste(photo, ((WIDTH + thing.left) * FIGURE_SCALE, (ABOVE + thing.top) * FIGURE_SCALE))
    canvas = canvas.filter(ImageFilter.GaussianBlur(THING_BLUR * FIGURE_SCALE))
    r, g, b, alpha = np.moveaxis(np.asarray(canvas, np.float32) / 255, -1, 0)
    light = (.3 * r + .59 * g + .11 * b) / np.maximum(alpha, .01)
    red = np.clip((r - np.maximum(g, b)) * 2.6, 0, 1)

    # As much range as it has, since a screen this coarse loses a lot of it.
    dark, bright = np.percentile(light[alpha > .9], (2, 98))
    light = np.clip((light - dark) / (bright - dark), 0, 1)**thing.gamma

    # Dots get smaller toward its outline, so that it isn't cut out of the page.
    inside = Image.fromarray((alpha * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(THING_EDGE * FIGURE_SCALE))
    alpha = alpha * smoothstep(.3, .95, np.asarray(inside, np.float32) / 255)

    y, x = np.mgrid[0:HEIGHT * FIGURE_SCALE, 0:WIDTH * FIGURE_SCALE].astype(np.float32) / FIGURE_SCALE
    u, v = (x - WIDTH - thing.left) / thing.width, (y - ABOVE - thing.top) / (size[1] / FIGURE_SCALE)
    for amount, edge in zip(thing.feather, (u, v, 1 - u, 1 - v)):
        if amount:
            alpha = alpha * smoothstep(0, amount, edge)
    # Like the characters, it thins out lower down, and also under the nav and
    # toward the text.
    # It's gone by where the CSS has faded it to almost nothing, which is a lot of
    # dots to not download.
    printed = alpha * (1 - .4 * smoothstep(330, 430, y - ABOVE)) * (1 - smoothstep(420, 540, y - ABOVE))
    printed = printed * (THING_NAV + (1 - THING_NAV) * smoothstep(-70, 50, y - ABOVE))
    printed = printed * (1 - (1 - THING_THIN) * smoothstep(*THING_REACH, WIDTH - x))
    cover = printed * (THING_COVER[0] + (THING_COVER[1] - THING_COVER[0]) * light)

    def dots(tone):
        # Half a dot over from the field's, which are counted from the right.
        return screen(tone * printed, EVEN_PITCH * 2**.5, (WIDTH - EVEN_PITCH / 2**.5, 0))

    return [shrink(layer) for layer in (
        dots((1 - light) * (1 - red) * THING_INK), dots(light * (1 - red) * THING_PAPER), dots(red * THING_INK), cover)]


def shrink(layer):
    """From FIGURE_SCALE to OUT_SCALE."""
    n = FIGURE_SCALE // OUT_SCALE
    return layer.reshape(layer.shape[0] // n, n, layer.shape[1] // n, n).mean((1, 3))


def screen(tone, pitch=FIGURE_PITCH, origin=(0, 0)):
    """Turns tones into dots, leaving solids solid. One of them is at the origin."""
    y, x = np.mgrid[0:tone.shape[0], 0:tone.shape[1]] / FIGURE_SCALE
    x, y = x - origin[0], y - origin[1]
    pitch *= .7071
    a, b = (x + y) / 2**.5 / pitch, (x - y) / 2**.5 / pitch
    threshold = .5 - .25 * (np.cos(2 * np.pi * a) + np.cos(2 * np.pi * b))
    # Ranked, so that a tone of 30% covers 30%.
    ranks = np.sort(threshold[:400, :400].ravel())
    threshold = np.searchsorted(ranks, threshold) / ranks.size
    return np.where(tone > .97, 1, np.where(tone < .02, 0, np.clip((tone - threshold) * 8 + .5, 0, 1)))


def place(layer, x, y, size=(WIDTH, HEIGHT)):
    """Shrinks a layer to the finished size and puts it in the art at x, y."""
    shrink = FIGURE_SCALE // OUT_SCALE
    image = Image.fromarray((np.clip(layer, 0, 1) * 255).astype("uint8"))
    image = image.resize((layer.shape[1] // shrink, layer.shape[0] // shrink), Image.BOX)
    canvas = Image.new("L", (size[0] * OUT_SCALE, size[1] * OUT_SCALE), 0)
    canvas.paste(image, (x * OUT_SCALE, y * OUT_SCALE))
    return np.asarray(canvas, float) / 255


def draw_dots(glow, plain=False, cover=None, pitch=FIELD_PITCH):
    """Draws the red field, and the dots that the figure breaks into lower down.

    glow is how far the red behind the character's head is from the right edge.
    With no figure (plain), the red goes much further down before it thins out.
    cover is how much of it an object hides, which makes whole dots smaller. To
    fade them instead would put a gradient in each, and nearly double the file.
    """
    size = (WIDTH * SUPERSAMPLE, HEIGHT * SUPERSAMPLE)
    field, dissolve = Image.new("L", size, 0), Image.new("L", size, 0)
    field_draw, dissolve_draw = ImageDraw.Draw(field), ImageDraw.Draw(dissolve)

    def dot(d, x, y, r):
        d.ellipse([(x - r) * SUPERSAMPLE, (y - r) * SUPERSAMPLE,
                   (x + r) * SUPERSAMPLE, (y + r) * SUPERSAMPLE], fill=255)

    for j in range(int(HEIGHT / (pitch * .7071)) + 2):
        y = j * pitch * .7071
        u = y - ABOVE
        reach = 980 - 440 * smoothstep(300, 900, u)  # how far left the field goes
        # Faint under the nav, full beside the headline, and faint by the lists.
        down = .09 + .91 * smoothstep(-10, 190, u)
        if plain:
            # Drawn in toward the edge as it does, to keep clear of the text.
            reach = 980 - 620 * smoothstep(100, 400, u)
            down *= (1 - .94 * smoothstep(170, 800, u)) * (1 - smoothstep(600, 1150, u))
        else:
            down *= (1 - .91 * smoothstep(280, 478, u)) * (1 - smoothstep(480, 1000, u))
        remains = 1 - .62 * smoothstep(330, 520, u)
        for i in range(int(WIDTH / (pitch * 1.4142)) + 2):
            x = WIDTH - (i + (j % 2) * .5) * pitch * 1.4142
            if x < 0:
                continue
            dx = WIDTH - x
            tone = .33 * np.clip(1 - (dx - 110) / (reach - 110), 0, 1)**1.7 * down
            tone += .13 * np.exp(-((dx - glow) / 230)**2 - ((u - 170) / 140)**2) * smoothstep(-25, 60, u)
            if cover is not None:
                row, column = (min(round(n * OUT_SCALE), size - 1) for n, size in zip((y, x), cover.shape))
                tone *= 1 - cover[row, column]
            r = pitch * .8 * np.sqrt(max(tone, 0))
            if pitch == EVEN_PITCH:
                r = round(r / EVEN_STEP) * EVEN_STEP
            if r > .12:
                dot(field_draw, x, y, r)
            dot(dissolve_draw, x, y, pitch * .8 * np.sqrt(remains) * 1.08)

    finished = (WIDTH * OUT_SCALE, HEIGHT * OUT_SCALE)
    return [np.asarray(l.resize(finished, Image.BOX), float) / 255 for l in (field, dissolve)]


def separate_painting(image):
    """What separate does, but for every pixel of a painting. Its colors run into
    each other, so the rules do too, or there'd be specks along their edges.
    """
    rgb = np.asarray(image.convert("RGB"), np.float32) / 255
    hue, sat, val = np.moveaxis(np.asarray(image.convert("RGB").convert("HSV"), np.float32) / 255, -1, 0)
    hue = (hue * 360 + 180) % 360 - 180  # so that reds are around 0
    light = rgb @ np.array([.3, .59, .11], np.float32)

    # Skin, stockings, and everything not below.
    ink = np.clip((.42 - light) * 2.3, 0, 1)
    red = np.clip((.74 - light) * 1.05, 0, .62)

    def mix(weight, ink_, red_):
        nonlocal ink, red
        ink, red = ink + (ink_ - ink) * weight, red + (red_ - red) * weight

    hair = smoothstep(26, 31, hue) * (1 - smoothstep(50, 60, hue)) * smoothstep(.4, .55, sat)
    mix(hair, np.clip(.62 - light, 0, 1) * 2.1, np.clip(.78 - light, 0, 1) * .7)
    camera = 1 - smoothstep(.2, .34, sat)
    mix(camera, np.clip(.75 - light, 0, 1) * 1.2, 0)
    dress = smoothstep(130, 155, abs(hue)) * smoothstep(.25, .4, sat)
    mix(dress, np.clip(.98 - 1.35 * light, 0, .9), 0)
    shoes = (1 - smoothstep(11, 17, abs(hue))) * smoothstep(.68, .82, sat) * smoothstep(.2, .35, val)
    mix(shoes, np.clip(.62 - val, 0, 1) * 1.4, 1)
    mix(1 - smoothstep(.1, .19, light), 1, 0)  # linework
    return ink, red


def draw_poster_dots():
    """The poster's field, which goes all the way across and down."""
    width, height = POSTER_SIZE
    pitch, scale = POSTER_FIELD_PITCH, SUPERSAMPLE // 2
    field = Image.new("L", (width * scale, height * scale), 0)
    draw = ImageDraw.Draw(field)

    def glow(x, y, across, down):
        return np.exp(-((x - across) / 420)**2 - ((y - down) / 330)**2)

    for j in range(int(height / (pitch * .7071)) + 2):
        y = j * pitch * .7071
        down = (.1 * smoothstep(0, 60, y) + .9 * smoothstep(40, 330, y)) * (1 - smoothstep(1500, height - 20, y))
        for i in range(int(width / (pitch * 1.4142)) + 2):
            x = width - (i + (j % 2) * .5) * pitch * 1.4142
            tone = .17 * np.clip(x / 1250, 0, 1)**1.2 * down
            tone += (.15 * glow(x, y, 1130, 330) + .07 * glow(x, y, 1180, 1050)) * smoothstep(40, 200, y)
            radius = pitch * .8 * np.sqrt(max(tone, 0))
            if radius > .2:
                draw.ellipse([(x - radius) * scale, (y - radius) * scale,
                              (x + radius) * scale, (y + radius) * scale], fill=255)

    return np.asarray(field.resize((width * OUT_SCALE, height * OUT_SCALE), Image.BOX), float) / 255


def make_poster(name):
    """The layers of a poster: ink, red, mask, and field. Nothing's faded."""
    if name == POSTER:
        lady = replace(CHARACTERS["lady"], size=tuple(n * FIGURE_SCALE for n in POSTER_FIGURE))
        with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
            drawn = draw(lady, Path(tmp))
        ink, red, mask, at = drawn["ink"], drawn["red"], drawn["mask"], POSTER_AT
    else:
        painting = Image.open(ORIGINALS / REMASTER_SOURCE)
        ink, red = separate_painting(painting)
        mask, at = np.asarray(painting.getchannel("A"), float) / 255, REMASTER_AT
    ink, red, mask = (place(layer, *at, POSTER_SIZE) for layer in (
        screen(ink, POSTER_FIGURE_PITCH), screen(red, POSTER_FIGURE_PITCH), mask))
    return ink, red, mask, draw_poster_dots() * (1 - mask)


def save_full(out):
    """The painting as it is, only shrunk and put where the remaster is."""
    painting = Image.open(ORIGINALS / REMASTER_SOURCE).convert("RGBa")  # or its edges would darken
    shrink = FIGURE_SCALE // OUT_SCALE
    painting = painting.resize((painting.width // shrink, painting.height // shrink), Image.LANCZOS)
    width, height = (n * OUT_SCALE for n in POSTER_SIZE)
    full = Image.new("RGBa", (width, height))
    full.paste(painting, tuple(n * OUT_SCALE for n in REMASTER_AT))
    small = full.resize((FULL_SMALL_WIDTH, FULL_SMALL_WIDTH * height // width), Image.LANCZOS)
    for suffix, image in {"": full, "-small": small}.items():
        path = out / f"{FULL}{suffix}.webp"
        image.convert("RGBA").save(path, quality=92, alpha_quality=100, method=6)
        print(f"{path} ({path.stat().st_size // 1000} KB)")


def down():
    """How far down each row of the finished art is from y = 0."""
    return np.arange(HEIGHT * OUT_SCALE)[:, None] / OUT_SCALE - ABOVE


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


def composite_figure(mode, ink, red, mask, colors):
    paper, ink_color, red_color = (np.array(c, float) for c in (mode.paper, mode.ink, mode.red))
    ink, red = ink[..., None], red[..., None]
    figure = paper * (1 - red) + red_color * red
    figure = figure * (1 - ink) + ink_color * ink
    figure = np.where(mask[..., None] > 0, figure, paper)
    image = Image.fromarray(np.dstack([figure, mask * 255]).astype("uint8"), "RGBA")
    # A few inks and the shades between them, which is most of why it's small.
    return imagequant.quantize_pil_image(image, dithering_level=0, max_colors=colors).convert("RGBA")


def composite_thing(mode, printed, red):
    """An object's dots. Each is one flat color, and only its edge is see-through,
    in a few steps, so there are seven colors in all."""
    ink = mode.ink if mode is MODES["light"] else mode.paper
    color = np.where(red[..., None] > printed[..., None] / 2, np.array(mode.red), np.array(ink))
    alpha = np.round(np.clip(printed, 0, 1) * THING_STEPS) / THING_STEPS * 255
    color = np.where(alpha[..., None] > 0, color, 0)
    return Image.fromarray(np.dstack([color, alpha]).astype("uint8"), "RGBA")


def composite_dots(mode, field):
    alpha = np.round(field * 7) / 7 * 255
    color = np.broadcast_to(np.array(mode.red, float), (*field.shape, 3))
    return Image.fromarray(np.dstack([color, alpha]).astype("uint8"), "RGBA")


def halve(layer):
    return layer.reshape(layer.shape[0] // 2, 2, layer.shape[1] // 2, 2).mean((1, 3))


def save(image, path):
    # Lossy WebPs and AVIFs are larger because of all the dots.
    image.save(path, lossless=True, quality=100, method=6)
    print(f"{path} ({path.stat().st_size // 1000} KB)")


def main():
    names = [*CHARACTERS, *THINGS, PLAIN, POSTER, REMASTER, FULL]
    parser = argparse.ArgumentParser(description="Makes the Sequences & Shutter theme's halftone art.")
    parser.add_argument("characters", nargs="*", help=f"any of: {', '.join(names)} (default: all)")
    parser.add_argument("--out", type=Path, default=OUT_DIR, help="directory to write to")
    parser.add_argument("--fade", action="store_true", help="only print the fade as stops of a CSS gradient")
    parser.add_argument("--colors", action="store_true", help="only print what each color becomes")
    args = parser.parse_args()
    for name in args.characters:
        if name not in names:
            parser.error(f"unknown character {name!r} (should be one of: {', '.join(names)})")

    if args.fade:
        print(fade_css())
        return

    args.out.mkdir(parents=True, exist_ok=True)
    for name in args.characters or names:
        if name == PLAIN:
            if not args.colors:
                field, _ = draw_dots(PLAIN_GLOW, plain=True, pitch=EVEN_PITCH)
                for suffix, field_ in {"": field, "-small": halve(field)}.items():
                    for mode_name, mode in MODES.items():
                        save(composite_dots(mode, field_), args.out / f"{name}-dots-{mode_name}{suffix}.webp")
            continue

        if name == FULL:
            if not args.colors:
                save_full(args.out)
            continue

        if name in (POSTER, REMASTER):
            if not args.colors:
                layers = make_poster(name)
                for suffix, (ink, red, mask, field) in {"": layers, "-small": map(halve, layers)}.items():
                    for mode_name, mode in MODES.items():
                        save(composite_figure(mode, ink, red, mask, FIGURE_COLORS), args.out / f"{name}-{mode_name}{suffix}.webp")
                        save(composite_dots(mode, field), args.out / f"{name}-dots-{mode_name}{suffix}.webp")
            continue

        if name in THINGS:
            if args.colors:
                continue
            thing = THINGS[name]
            ink, paper, red, cover = print_thing(name)
            masks = {"light": np.maximum(ink, red), "dark": np.maximum(paper, red)}
            field, _ = draw_dots(-thing.left - thing.width // 2, cover=cover * fade(down()), pitch=EVEN_PITCH)
        else:
            character = CHARACTERS[name]
            if args.colors:
                for color in sorted(set(COLOR.findall((ORIGINALS / character.source).read_text()))):
                    print(name, color, "ink %.2f red %.2f" % character.separate(color))
                continue

            with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
                drawn = draw(character, Path(tmp))
            at = WIDTH + character.left, ABOVE + character.top
            ink, red, cover = (place(layer, *at) for layer in (screen(drawn["ink"]), screen(drawn["red"]), drawn["mask"]))
            field, dissolve = draw_dots(-character.left - character.glow)
            masks = dict.fromkeys(MODES, cover * np.where(down() < 330, 1, dissolve))
            field = field * (1 - cover * fade(down()))

        for mode_name, mode in MODES.items():
            layers = (ink, red, masks[mode_name], field)
            for suffix, (ink_, red_, mask_, field_) in {"": layers, "-small": map(halve, layers)}.items():
                figure = (composite_thing(mode, mask_, red_) if name in THINGS
                          else composite_figure(mode, ink_, red_, mask_, FIGURE_COLORS))
                for path, image in {
                    f"{name}-{mode_name}{suffix}.webp": figure,
                    f"{name}-dots-{mode_name}{suffix}.webp": composite_dots(mode, field_),
                }.items():
                    save(image, args.out / path)


if __name__ == "__main__":
    main()
