#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10,<3.14"
# dependencies = ["brotli", "contourpy", "fonttools", "numpy", "pillow>=11.3", "scipy"]
# ///
"""
Makes the art for Soundings (content/images/themes/soundings) from the drawings in
originals/themes/soundings. See "Soundings" in docs/themes.md.

    uv run scripts/theme_soundings_art.py               # all of it
    uv run scripts/theme_soundings_art.py reef sky      # just some
    uv run scripts/theme_soundings_art.py --out tmp/art # elsewhere, to compare

The drawings were made with an image model, each one on its own on a transparent
background, so that the page can put them together at any size and move them. All
that's left to do is to trim them, grade their colors to match each other, and turn
what glows in the dark from a picture on black into light on nothing (`glow`).

Each is an AVIF, and a WebP for browsers without it, with a -small one for phones
where that's worth it, and a -large one for the few that /deep needs it for.

`chart` is the only one that isn't from a drawing. It's a nautical chart of the sea around
the Visayas, in an SVG for each mode, from the GEBCO_2020 grid (visayas.npz), which is in
the public domain: GEBCO Compilation Group, doi:10.5285/a29c5465-b138-234d-e053-6c86abc040b9.
"""

import argparse
import gzip
import io
from pathlib import Path

import contourpy
import numpy as np
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.ttLib import TTFont
from PIL import Image, ImageDraw, ImageFont
from scipy import ndimage

ROOT = Path(__file__).resolve().parent.parent
IN_DIR = ROOT / "originals/themes/soundings"
OUT_DIR = ROOT / "content/images/themes/soundings"

# At the size that they're shown, no one can tell these from twice as large. `tune` is for
# what's seen instead of what's measured, and its slowest speed is the smallest.
OPTIONS = {
    "avif": {"quality": 52, "speed": 1, "advanced": {"tune": "iq"}},
    "webp": {"quality": 80, "method": 6},
}

# Painted on the boat's bow, for anyone who's looking very closely. Cousteau's ship. Set
# this to "" and remake `boat` for one without a name.
BOAT_NAME = "Calypso"


def load(name):
    """A drawing as floats from 0 to 1, with alpha."""
    return np.asarray(Image.open(IN_DIR / f"{name}.webp").convert("RGBA")).astype(np.float32) / 255


def to_image(pixels):
    return Image.fromarray((np.clip(pixels, 0, 1) * 255 + .5).astype(np.uint8), "RGBA")


def trim(pixels, threshold=.04):
    ys, xs = np.where(pixels[..., 3] > threshold)
    return pixels[ys.min():ys.max() + 1, xs.min():xs.max() + 1]


def solid(pixels, low=.05, high=.95):
    """Takes the noise out of a drawing's transparency. What's almost opaque is made opaque,
    and what's almost clear is made clear, which no one can see but takes up space."""
    out = pixels.copy()
    out[..., 3] = np.clip((out[..., 3] - low) / (high - low), 0, 1)
    return out


def wash(pixels, color, strength):
    """Mixes in a color, like a thin coat of gouache. Strength can be an array."""
    out = pixels.copy()
    out[..., :3] += (np.array(color, np.float32) / 255 - out[..., :3]) * strength
    return out


def saturate(pixels, amount):
    out = pixels.copy()
    gray = (out[..., :3] @ np.array([.3, .59, .11], np.float32))[..., None]
    out[..., :3] = gray + (out[..., :3] - gray) * amount
    return out


def down(pixels):
    """How far down each row is, from 0 to 1, shaped to multiply with colors."""
    return np.linspace(0, 1, pixels.shape[0], dtype=np.float32)[:, None, None]


def glow(pixels, black=.045):
    """Turns light on black into the same light on nothing: how bright it is becomes
    how opaque it is, so that the water shows through."""
    color = np.clip((pixels[..., :3] - black) / (1 - black), 0, 1)
    alpha = color.max(axis=2)
    return np.dstack([color / np.maximum(alpha, 1e-4)[..., None], alpha])


def bleed(image):
    """Colors what can't be seen like what's next to it. It's black otherwise, which is an
    edge for an encoder to spend bytes on."""
    pixels = np.asarray(image).astype(np.float32) / 255
    alpha = pixels[..., 3]
    done = alpha > .02
    color = np.where(done[..., None], pixels[..., :3], 0)
    for blur in (2, 6, 18, 54, 160):
        weight = ndimage.gaussian_filter(alpha, blur)
        near = np.dstack([ndimage.gaussian_filter(pixels[..., c] * alpha, blur) for c in range(3)]) / np.maximum(weight, 1e-6)[..., None]
        new = (weight > 1e-3) & ~done
        color[new] = near[new]
        done |= new
    return to_image(np.dstack([color, alpha]))


def sky():
    return wash(load("sky"), (255, 218, 190), .46)


def sea():
    """The sea is drawn as if it's close, and then flattened into the distance."""
    pixels = load("sea")
    return wash(pixels, (178, 140, 160), .42 * (1 - down(pixels)) ** .8)


def sea_night():
    pixels = saturate(load("sea"), .35)
    return wash(pixels * np.array([.62, .74, .98, 1], np.float32), (14, 34, 66), .5)


def whale():
    """A flat shape in the color of the water behind it, so it's only barely there."""
    return trim(load("whale"))


def amphorae():
    """The silt in front of the jars thins out sooner than it was drawn to, so that the
    dunes it's put on show through it, instead of stopping at its edge."""
    pixels = trim(load("amphorae"))
    height, width = pixels.shape[:2]
    y, x = np.mgrid[0:height, 0:width].astype(np.float32) / np.array([height, width])[:, None, None]
    right = np.clip((x - .26) / .08, 0, 1)
    start = .69 + .08 * right * right * (3 - 2 * right) # below the jar at the left, and then the arm
    fade = np.clip((y - start) / .2, 0, 1)
    pixels[..., 3] *= 1 - fade * fade * (3 - 2 * fade)
    return trim(pixels)


def boat():
    """Its name is worn off as much as the paint around it is, and follows the rail up
    toward the bow."""
    pixels = trim(load("boat"))
    if not BOAT_NAME:
        return pixels

    height, width = pixels.shape[:2]
    font = TTFont(ROOT / "content/fonts/newsreader/latin-italic.woff2")
    font.flavor = None
    file = io.BytesIO()
    font.save(file)
    file.seek(0)
    lettering = ImageFont.truetype(file, round(width * .026))

    name = Image.new("L", (width, height))
    ImageDraw.Draw(name).text((width * .828, height * .805), BOAT_NAME, 255, lettering, anchor="mm")
    name = name.rotate(7.5, Image.BICUBIC, center=(width * .828, height * .805))

    # Thinner where the hull's been rubbed, which is where it's lightest.
    light = pixels[..., :3].mean(axis=2)
    grain = np.clip(1.25 - 2.2 * np.abs(light - ndimage.gaussian_filter(light, 9)) * 6, .25, 1)
    strength = np.asarray(name, np.float32) / 255 * .44 * grain * pixels[..., 3]
    return wash(pixels, (232, 214, 178), strength[..., None])


def bottle():
    """It was drawn at an angle with its neck bent, and straightened by hand while it was
    level, which is how it's saved."""
    image = to_image(load("bottle")).convert("RGBa").rotate(21, Image.BICUBIC, expand=True)
    return trim(np.asarray(image.convert("RGBA")).astype(np.float32) / 255)


def school():
    """A school of fusiliers, put together from drawings of sixteen of them, because an
    image model draws a few big ones instead. They follow a curve, in three layers: the
    far ones are smaller, and have more of the water's color over them."""
    sheet = Image.open(IN_DIR / "fusiliers.webp").convert("RGBA")
    fish = []
    for row in range(4):
        for column in range(4):
            one = sheet.crop((column * 330, row * 110, (column + 1) * 330, (row + 1) * 110))
            fish.append(one.crop(one.getbbox()))

    width, height = 3200, 1500
    random = np.random.default_rng(33)
    canvas = Image.new("RGBA", (width, height))

    def curve(s):
        """The middle of the school, and how wide it is there, from its tail to its head."""
        x = .05 + .9 * s
        y = .78 - .56 * s - .12 * np.sin(s * 2 * np.pi * .95 + .2)
        return x * width, y * height, (np.sin(np.pi * s ** .85) ** .9 * .25 + .01) * height

    placed = []
    for count, length, water, apart in ((40, 190, .5, .74), (26, 268, .24, .84), (13, 372, 0, 1.02)):
        for _ in range(count):
            for _ in range(400):  # somewhere that isn't on top of another in the same layer
                s = random.beta(1.7, 1.5)
                x, y, spread = curve(s)
                y += np.clip(random.normal(0, .55), -1, 1) * spread
                if all(((x - px) / (length * apart)) ** 2 + ((y - py) / (length * apart * .46)) ** 2 > 1
                       for px, py, size in placed if size == length):
                    break
            else:
                continue
            placed.append((x, y, length))

            ahead, behind = curve(min(s + .02, 1)), curve(max(s - .02, 0))
            angle = np.degrees(np.arctan2(behind[1] - ahead[1], ahead[0] - behind[0])) + random.normal(0, 4)
            one = fish[random.integers(len(fish))]
            size = length * random.uniform(.86, 1.12)
            one = one.resize((round(size), round(size * one.height / one.width)), Image.LANCZOS)
            pixels = np.asarray(one).astype(np.float32) / 255
            pixels = wash(pixels, (62, 140, 146), water)
            one = to_image(pixels).convert("RGBa").rotate(angle, Image.BICUBIC, expand=True).convert("RGBA")
            canvas.alpha_composite(one, (round(x - one.width / 2), round(y - one.height / 2)))
    return trim(np.asarray(canvas).astype(np.float32) / 255)


# Inks for marbled paper, from what's darkest to what's lightest. Color goes away with
# depth, and red's the first to, so they go from all of them to only blue. Each is the
# color of a contact sheet's mat in theme_soundings.css too.
MARBLES = [
    ("#35101c", "#a32a14", "#e65a2b", "#f5a850", "#fdeccb"),
    ("#33170a", "#a3480f", "#e8812a", "#f7c368", "#fdf1d3"),
    ("#2c2109", "#8b650f", "#dba72d", "#f3d474", "#fdf5d8"),
    ("#0f2519", "#2c6a3a", "#67a94d", "#d0da88", "#f6f3d5"),
    ("#062a2b", "#0d6b68", "#2eab9f", "#a0dfc9", "#eff6e0"),
    ("#071d3a", "#1a508c", "#3f8dd3", "#a8d3f0", "#eff5ef"),
    ("#0c0e30", "#2c307c", "#5b64bd", "#adb3e7", "#f0eff2"),
]


def marble(inks):
    """Marbled paper, which wraps around at its edges, in some inks. It was drawn in gray."""
    gray = np.asarray(Image.open(IN_DIR / "marble.webp").convert("L")).astype(np.float32) / 255
    gray = gray[:740, :1060]  # an edge is only this wide, so no one sees it repeat
    overlap = 170
    for _ in range(2):  # across, and then down
        # Its ends are laid over each other, and cut along where they're the most alike.
        ends = gray[:, -overlap:], gray[:, :overlap]
        cost = ndimage.gaussian_filter(np.abs(ends[0] - ends[1]), 1.5)
        for y in range(1, len(cost)):
            above = np.pad(cost[y - 1], 1, constant_values=np.inf)
            cost[y] += np.minimum(np.minimum(above[:-2], above[1:-1]), above[2:])
        seam = np.zeros(len(cost), int)
        seam[-1] = cost[-1, 12:-12].argmin() + 12
        for y in range(len(cost) - 2, -1, -1):
            low = max(seam[y + 1] - 1, 8)
            seam[y] = low + cost[y, low:min(seam[y + 1] + 2, overlap - 8)].argmin()
        over = np.clip((np.arange(overlap)[None] - seam[:, None]) / 4 + .5, 0, 1)
        gray = np.hstack([ends[0] * (1 - over) + ends[1] * over, gray[:, overlap:-overlap]]).T

    low, high = np.percentile(gray, (1, 99))
    gray = np.clip((gray - low) / (high - low), 0, 1)
    colors = np.array([[int(ink[i:i + 2], 16) / 255 for i in (1, 3, 5)] for ink in inks])
    at = (0, .3, .52, .74, 1)
    return np.dstack([np.interp(gray, at, colors[:, c]) for c in range(3)] + [np.ones_like(gray)]).astype(np.float32)


def specimen(column, row):
    """One animal from the sheet of them, which are a little transparent as drawn."""
    sheet = load("creatures")
    sheet[..., 3] = np.clip(sheet[..., 3] * 1.6 - .1, 0, 1)
    h, w = sheet.shape[0] // 2, sheet.shape[1] // 3
    return trim(sheet[row * h:(row + 1) * h, column * w:(column + 1) * w])


def buoy():
    """What floats above the water, without a scrap of its neighbor on the sheet that's at
    its right edge. All of it is `buoy-whole`, which is only for /deep."""
    pixels = specimen(0, 1)
    pixels[:, round(pixels.shape[1] * .95):][:pixels.shape[0] // 2, :, 3] = 0
    return pixels


def lanternfish():
    """Without the tips of its neighbor's tail, which are at its right edge. Their space is
    still there, since pages are laid out around it."""
    pixels = specimen(1, 1)
    pixels[:, round(pixels.shape[1] * .96):, 3] = 0
    return pixels


def plankton(index):
    """One of the drifters from the sheet of them, from left to right. Their feelers go
    past each other, so they're cut out by what's connected instead of by a box."""
    sheet = load("plankton")
    labels, count = ndimage.label(ndimage.binary_dilation(sheet[..., 3] > .12, iterations=4))
    sizes = ndimage.sum_labels(np.ones(labels.shape), labels, range(1, count + 1))
    drifters = [i + 1 for i in np.flatnonzero(sizes > 4000)]
    drifters.sort(key=lambda label: ndimage.center_of_mass(labels == label)[1])
    sheet[..., 3] *= labels == drifters[index]
    return trim(sheet)


def simplify(line, tolerance):
    """Douglas-Peucker: leaves out points that are within a distance of a straight line."""
    keep = np.zeros(len(line), bool)
    keep[[0, -1]] = True
    stack = [(0, len(line) - 1)]
    while stack:
        a, b = stack.pop()
        if b - a < 2:
            continue
        ab, ap = line[b] - line[a], line[a + 1:b] - line[a]
        length = np.hypot(*ab)
        far = np.hypot(*ap.T) if length < 1e-9 else np.abs(ab[0] * ap[:, 1] - ab[1] * ap[:, 0]) / length
        if far.max() > tolerance:
            middle = a + 1 + int(far.argmax())
            keep[middle] = True
            stack += [(a, middle), (middle, b)]
    return line[keep]


def to_path(line, closed=False):
    """A line in relative coordinates, in quarters of a pixel, so that they're all whole
    numbers, which is as small as it gets."""
    quarters = np.round(np.asarray(line) * 4).astype(int)
    steps = [(x, y) for x, y in np.diff(quarters, axis=0) if x or y]
    parts = [f"M{quarters[0][0]} {quarters[0][1]}l"]
    for k, (x, y) in enumerate(steps):
        parts.append(("" if k == 0 or x < 0 else " ") + str(x) + ("" if y < 0 else " ") + str(y))
    return "".join(parts) + ("z" if closed else "")


class Lettering:
    """Newsreader as outlines, because a picture in a stylesheet can't use the page's fonts."""

    def __init__(self, name):
        font = TTFont(ROOT / f"content/fonts/newsreader/{name}.woff2")
        self.glyphs, self.names = font.getGlyphSet(), font.getBestCmap()
        self.em, self.id, self.used = font["head"].unitsPerEm, name[0] + name[-1], {}

    def width(self, text, size, spacing=0):
        return sum(self.glyphs[self.names[ord(c)]].width for c in text) * size / self.em + spacing * (len(text) - 1)

    def draw(self, text, x, y, size, angle=0, spacing=0, halo=""):
        """Centered on x, y. A halo's a class for what it's outlined in, to be over lines."""
        scale = size / self.em
        at, parts = -self.width(text, size, spacing) / 2 / scale, []
        for c in text:
            name = self.names[ord(c)]
            if c != " ":
                if name not in self.used:
                    pen = SVGPathPen(self.glyphs, lambda v: f"{v:.0f}")
                    self.glyphs[name].draw(pen)
                    self.used[name] = pen.getCommands()
                parts.append(f'<use href="#{self.id}{name}" x="{at:.0f}"/>')
            at += self.glyphs[name].width + spacing / scale
        turn = f" rotate({angle:.1f})" if angle else ""
        place = f'transform="translate({x:.1f} {y:.1f}){turn} scale({scale:.5f} {-scale:.5f}) translate(0 {-.33 * self.em:.0f})"'
        behind = f'<g class="{halo}" stroke-width="{4.5 / scale:.0f}" {place}>{"".join(parts)}</g>' if halo else ""
        return f'{behind}<g {place}>{"".join(parts)}</g>'


def compass(x, y, size):
    """A compass rose: degrees around the outside, and a star of 16 points."""
    line = lambda r1, r2, a: (f"M{x + r1 * np.sin(a):.1f} {y - r1 * np.cos(a):.1f}"
                              f"L{x + r2 * np.sin(a):.1f} {y - r2 * np.cos(a):.1f}")
    ticks = "".join(line(size * (.93 if d % 10 else .89 if d % 30 else .85), size, np.radians(d)) for d in range(0, 360, 2))
    inner = "".join(line(size * .62, size * (.66 if d % 45 else .7), np.radians(d + 2)) for d in range(0, 360, 5))
    out = [f'<circle cx="{x}" cy="{y}" r="{r * size:.1f}"/>' for r in (1, .975, .8, .62)]
    out.append(f'<path d="{ticks}{inner}"/>')
    points = []
    for turn, long, wide in ((22.5, .4, .07), (45, .55, .1), (0, .78, .13)):
        for k in range(8 if turn == 22.5 else 4):
            a = np.radians(turn + k * (45 if turn == 22.5 else 90))
            tip = (x + long * size * np.sin(a), y - long * size * np.cos(a))
            for side in (-1, 1):
                b = a + side * np.pi / (8 if turn == 22.5 else 4)
                corner = (x + wide * size * np.sin(b), y - wide * size * np.cos(b))
                points.append(f'<path class="{"k" if side < 0 else "p"}" d="M{x} {y}L{corner[0]:.1f} {corner[1]:.1f}L{tip[0]:.1f} {tip[1]:.1f}z"/>')
    return "".join(out) + "".join(points)


CHART_COLORS = {
    "chart": {"ink": "#1f5f6b", "land": "#efdfbb", "hill": "#b39a68", "shoal": "#e3e6d1", "sheet": "#f8ead0"},
    "chart-night": {"ink": "#7fb0bf", "land": "#1a2c48", "hill": "#4d6076", "shoal": "#12294a", "sheet": "#0d1d36"},
}


def chart(out):
    """The sea around the Visayas in the Philippines, from the survey of it in GEBCO's grid
    for 2020, like a chart from the 1960s: curves of depth, and depths in meters. It goes
    beside what's written on a page, so it's at a scale that puts Moalboal and Dauin on the
    left and Sogod Bay on the right, and starts a little north of those.

    It repeats after the far south fades into the far north, which is the only part that
    isn't true.

    What's always behind the writing isn't drawn, and what's only in very wide windows is
    in a file of its own (chart-far), because a third of it is all that most people see.
    SVGs aren't always compressed on their way to them, so its size before that matters."""
    survey = np.load(IN_DIR / "visayas.npz")
    north, west, step = (float(survey[name]) for name in ("north", "west", "step"))
    ground = survey["elevation"].astype(np.float32)

    # As pixels, and wrapped around in both directions by fading from each edge to the other.
    scale, start, fine = 640, 11.18, 2
    zoom = scale * step * fine
    ground = ndimage.zoom(ndimage.gaussian_filter(ground, .7), (zoom * 1.0165, zoom), order=3)
    for axis, fade in ((0, 300 * fine), (1, 150 * fine)):
        ground = np.moveaxis(ground, axis, 0)
        along = np.linspace(0, 1, fade, dtype=np.float32)[:, None]
        along = along * along * (3 - 2 * along)
        ground[:fade] = ground[-fade:] * (1 - along) + ground[:fade] * along
        ground = np.moveaxis(ground[:-fade], 0, axis)
    height, width = (v // fine for v in ground.shape)
    ground = ground[:height * fine, :width * fine]
    row = lambda latitude: (north - latitude) * scale * 1.0165
    top = round(row(start) * fine)
    ground = np.roll(ground, -top, axis=0)
    place = lambda latitude, longitude: ((longitude - west) * scale, (row(latitude) - top / fine) % height)
    middle = place(0, 124.17)[0]  # of the page

    wrapped = np.pad(ground, (0, 1), mode="wrap")
    ys, xs = np.arange(wrapped.shape[0]) / fine, np.arange(wrapped.shape[1]) / fine
    land = ground > 0
    shore = ndimage.distance_transform_edt(~np.pad(land, 60, mode="wrap"))[60:-60, 60:-60] / fine
    shore = ndimage.gaussian_filter(shore, 1.4, mode="wrap")
    steep = np.hypot(*np.gradient(ndimage.gaussian_filter(ground, 3, mode="wrap"))) * fine  # meters a pixel

    # The columns that each file has.
    hidden = round(middle) - 396, round(middle) + 396
    near = round(middle) - 1000, round(middle) + 1000
    spans = {"": ((near[0], hidden[0]), (hidden[1], near[1])), "-far": ((0, near[0]), (near[1], width))}
    svg = {part: [] for part in spans}

    def strips(field, part):
        wrapped = np.pad(field, (0, 1), mode="wrap")
        for left, right in spans[part]:
            columns = slice(left * fine, right * fine + 1)
            yield xs[columns], wrapped[:, columns]

    def lines(field, level, least, part, tolerance=.35):
        for columns, strip in strips(field, part):
            for line in contourpy.contour_generator(columns, ys, strip).lines(level):
                if np.hypot(*np.diff(line, axis=0).T).sum() >= least:
                    yield simplify(line, tolerance)

    def area(field, low, high, least, part):
        d = []
        for columns, strip in strips(field, part):
            filled = contourpy.contour_generator(columns, ys, strip, fill_type="OuterOffset").filled(low, high)
            for points, offsets in zip(*filled):
                rings = [points[a:b] for a, b in zip(offsets[:-1], offsets[1:])]
                if np.ptp(rings[0], axis=0).max() >= least:
                    d += [to_path(simplify(ring, .3), True) for ring in rings if np.ptp(ring, axis=0).max() > 1.6]
        return "".join(d)

    # What numbers have to stay off of.
    taken = Image.new("L", (width, height))
    pen = ImageDraw.Draw(taken)
    roman, italic = Lettering("latin"), Lettering("latin-italic")
    names = []  # with where each is

    # Strokes are four times as wide as they look, because of to_path's quarters.
    sea = np.where(land, 50, ground)
    for part, paths in svg.items():
        paths.append(f'<path class="s" d="{area(ground, -100, 1e5, 3, part)}"/>')
        paths.append(f'<path class="l" fill-rule="evenodd" d="{area(ground, 0, 1e5, 2.4, part)}"/>')
        hills = "".join(to_path(line) for level in (200, 400, 700, 1000, 1400, 1800, 2300) for line in lines(ground, level, 36, part, .6))
        paths.append(f'<path class="h" d="{hills}"/>')
        for k, away in enumerate((2.6, 5.4, 8.7, 12.6, 17.2)):  # water-lining
            d = "".join(to_path(line) for line in lines(shore, away, 22, part, .5))
            paths.append(f'<path stroke-width="2" opacity="{.62 - k * .11:.2f}" d="{d}"/>')

    labels = []
    curves = ((20, .55, "5 8"), (50, .55, "20 8"), (100, .6, ""), (200, 1.05, ""), (300, .5, ""), (400, .5, ""), (500, .9, ""),
              (600, .5, ""), (700, .5, ""), (800, .5, ""), (1000, 1.05, ""), (1200, .5, ""), (1400, .5, ""), (1600, .5, ""),
              (1800, .5, ""), (2000, 1.05, ""), (2500, .5, ""), (3000, .95, ""), (3500, .5, ""), (4000, .95, ""), (4500, .5, ""),
              (5000, .95, ""), (6000, .6, ""), (7000, .6, ""), (8000, .6, ""), (9000, .6, ""))
    for depth, weight, dashes, part in ((*curve, part) for curve in curves for part in spans):
        d = []
        for line in lines(sea, -depth, 46 if depth > 50 else 30, part):
            d.append(to_path(line))
            pen.line([tuple(p) for p in line], fill=255, width=2)
            # Say how deep it is, every so often, where it's nearly straight.
            if weight < .85:
                continue
            along = np.r_[0, np.cumsum(np.hypot(*np.diff(line, axis=0).T))]
            for at in np.arange(130, along[-1] - 60, 470):
                best = None
                for s in np.arange(at - 90, at + 91, 15):
                    if s < 20 or s > along[-1] - 20:
                        continue
                    p = [np.array([np.interp(s + o, along, line[:, k]) for k in (0, 1)]) for o in (-15, 0, 15)]
                    bend = np.hypot(*(p[0] + p[2] - 2 * p[1]))
                    if best is None or bend < best[0]:
                        best = (bend, p)
                if best and best[0] < 2.2:
                    a, b, c = best[1]
                    angle = (np.degrees(np.arctan2(c[1] - a[1], c[0] - a[0])) + 90) % 180 - 90
                    labels.append((b[0], b[1], str(depth), angle))
        svg[part].append(f'<path stroke-width="{weight * 4:g}"{f""" stroke-dasharray="{dashes}" """ if dashes else ""} d="{"".join(d)}"/>')
    for part, paths in svg.items():
        paths.append(f'<path stroke-width="4.6" d="{"".join(to_path(line) for line in lines(ground, 0, 9, part))}"/>')

    # The lines of latitude and longitude, and compasses, which are where there's sea beside a page.
    for part, paths in svg.items():
        grid = ""
        for left, right in spans[part]:
            at = [place(0, longitude)[0] for longitude in np.arange(122.5, 126.4, .5)]
            grid += "".join(f"M{x * 4:.0f} 0v{height * 4}" for x in at if left <= x < right)
            grid += "".join(f"M{left * 4} {place(latitude, 0)[1] * 4:.0f}h{(right - left) * 4}" for latitude in np.arange(8.5, 11.9, .5))
        paths.append(f'<path stroke-width="1.6" opacity=".55" d="{grid}"/>')

    lettered = Image.new("L", taken.size)  # what the numbers on lines have to stay off of too
    letters = ImageDraw.Draw(lettered)
    compasses = []

    def clear(x, y, w, h):
        for each in (pen, letters):
            each.rectangle((x - w / 2, y - h / 2, x + w / 2, y + h / 2), fill=255)

    for latitude, longitude, size in ((9.5, 125.1, 62), (8.86, 122.84, 88), (11.62, 123.52, 58), (10.86, 126.06, 66)):
        x, y = place(latitude, longitude)
        compasses.append((x, f'<g class="c"><circle class="b" cx="{x:.1f}" cy="{y:.1f}" r="{size * 1.05:.1f}"/>{compass(round(x, 1), round(y, 1), size)}</g>'))
        for each in (pen, letters):
            each.ellipse((x - size - 8, y - size - 8, x + size + 8, y + size + 8), fill=255)

    def name(text, latitude, longitude, size, angle=0, spacing=0, font=italic, halo="o"):
        x, y = place(latitude, longitude)
        w, turn = font.width(text, size, spacing), np.radians(angle)
        names.append((x, font.draw(text, x, y, size, angle, spacing, halo)))
        for o in np.arange(-w / 2, w / 2 + 4, 6):
            clear(x + o * np.cos(turn), y + o * np.sin(turn), size * 1.1, size * 1.25)

    name("BOHOL SEA", 9.27, 125.1, 15, 0, 6)
    name("SULU SEA", 8.52, 122.66, 30, 0, 17)
    name("PHILIPPINE SEA", 10.12, 126.03, 22, 76, 11)
    name("VISAYAN SEA", 11.42, 123.62, 21, 0, 9, halo="e")
    name("CAMOTES SEA", 10.5, 124.47, 15, 0, 5)
    # Down their islands, or they're partly behind the writing, or off the side of a laptop.
    name("LEYTE", 10.68, 124.95, 18, 72, 11, roman, "")
    name("SAMAR", 11.85, 125.14, 21, 68, 13, roman, "")
    name("MINDANAO", 8.37, 125.14, 24, 72, 15, roman, "")
    name("Tañon Strait", 9.93, 123.262, 14, -70, 2.5)
    name("Cebu Strait", 9.78, 123.66, 13, -58, 2)
    name("Leyte Gulf", 10.78, 125.5, 19, 0, 4)
    name("Sogod Bay", 10.2, 125.036, 11.5, 76, 1.2)
    name("Surigao Strait", 10.1, 125.395, 11, 79, 1)
    for text, latitude, longitude, size, spacing in (("CEBU", 10.36, 123.77, 17, 9), ("BOHOL", 9.86, 124.2, 20, 11),
                                                     ("NEGROS", 9.75, 122.86, 21, 13), ("PANAY", 11.13, 122.5, 21, 13),
                                                     ("SIQUIJOR", 9.19, 123.59, 7.5, 1.4), ("CAMIGUIN", 9.17, 124.72, 6.5, .8)):
        name(text, latitude, longitude, size, 0, spacing, roman, "")
    # Where there's been diving.
    for text, latitude, longitude, dx, dy in (("Moalboal", 9.945, 123.372, 30, 0), ("Dauin", 9.19, 123.27, -22, 0),
                                              ("Malapascua", 11.335, 124.115, 38, 0), ("Padre Burgos", 10.035, 125.012, -30, -13)):
        x, y = place(latitude, longitude)
        names.append((x, f'<path class="x" d="M{x - 2.6:.1f} {y - 2.6:.1f}l5.2 5.2m0-5.2l-5.2 5.2"/>' + italic.draw(text, x + dx, y + dy, 11, 0, .2, "e" if text == "Malapascua" else "")))
        clear(x + dx, y + dy, italic.width(text, 11) + 10, 14)
        clear(x, y, 10, 10)

    for x, y, text, angle in labels:
        w = italic.width(text, 9) + 5
        box = (int(x - w / 2), int(y - 6), int(x + w / 2), int(y + 6))
        if land[int(y * fine) % land.shape[0], int(x * fine) % land.shape[1]] or x < 20 or y < 20 or x > width - 20 or y > height - 20:
            continue
        if np.asarray(lettered)[box[1]:box[3], box[0]:box[2]].any():
            continue
        names.append((x, f'<rect class="b" x="{-w / 2:.1f}" y="-4" width="{w:.1f}" height="8" transform="translate({x:.1f} {y:.1f}) rotate({angle:.1f})"/>' + italic.draw(text, x, y, 9, angle)))
        pen.rectangle(box, fill=255)

    # Depths, closer together where it's shallow, which is where anyone needs them.
    random = np.random.default_rng(1872)  # when the Challenger left
    full = np.asarray(taken).copy() > 0
    full |= land[::fine, ::fine] | (shore[::fine, ::fine] < 6)
    placed, soundings = np.zeros((0, 3)), []
    for x, y in random.uniform((16, 10), (width - 16, height - 10), (26000, 2)):
        depth = -ground[int(y * fine), int(x * fine)]
        text = f"{depth:.0f}" if depth < 31 else f"{round(depth / (1 if depth < 200 else 5 if depth < 1000 else 10)) * (1 if depth < 200 else 5 if depth < 1000 else 10):.0f}"
        size = 8.6
        w = italic.width(text, size) / 2 + 2.5
        if depth < 2 or full[int(y - 5):int(y + 6), int(x - w):int(x + w + 1)].any():
            continue
        apart = np.interp(depth, (0, 60, 400, 3000), (23, 29, 40, 56))
        if len(placed) and (((placed[:, 0] - x) / 1.25) ** 2 + (placed[:, 1] - y) ** 2 < np.minimum(placed[:, 2], apart) ** 2).any():
            continue
        placed = np.vstack([placed, (x, y, apart)])
        soundings.append((x, italic.draw(text, x, y, size)))
    names = compasses + names
    print(f"{width}x{height}, {len(soundings)} soundings, middle at {middle:.0f}")

    def within(things, part):
        """Names are in the file that their middle is in, unless they're behind the writing."""
        return "".join(thing for x, thing in things if any(left - (part == "" and 20) <= x < right for left, right in spans[part]))

    for (name_, color), part in ((each, part) for each in CHART_COLORS.items() for part in spans):
        style = (f'.a{{fill:none;stroke:{color["ink"]};stroke-linejoin:round}}.s{{fill:{color["shoal"]};stroke:none}}.l{{fill:{color["land"]};stroke:none}}'
                 f'.h{{stroke:{color["hill"]};stroke-width:2;opacity:.75}}.b{{fill:{color["sheet"]};stroke:none}}'
                 f'.o,.e{{stroke:{color["sheet"]};fill:none;stroke-linejoin:round}}.e{{stroke:{color["shoal"]}}}.c{{fill:none;stroke:{color["ink"]};stroke-width:.55}}'
                 f'.k{{fill:{color["ink"]}}}.p{{fill:{color["sheet"]}}}.n{{fill:{color["ink"]}}}.x{{stroke:#c23f1b;stroke-width:1.3;fill:none}}')
        path = out / f"{name_}{part}.svg"
        lettering = f'<g class="n" opacity=".85">{within(soundings, part)}</g><g class="n">{within(names, part)}</g>'
        letters_ = "".join(f'<path id="{font.id}{glyph}" d="{d}"/>' for font in (roman, italic) for glyph, d in font.used.items()
                           if f'#{font.id}{glyph}"' in lettering)
        path.write_text(
            f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="{height}" viewBox="0 0 {width} {height}"><style>{style}</style>'
            f'<defs>{letters_}</defs><g class="a" transform="scale(.25)">{"".join(svg[part])}</g>{lettering}</svg>\n')
        print(f"{path.stem}: {path.stat().st_size // 1024} KB, {len(gzip.compress(path.read_bytes())) // 1024} KB compressed")


def chart_invented(out):
    """The first chart, of somewhere that doesn't exist, which is smaller and simpler. To go
    back to it, see --soundings-charts in theme_soundings.css."""
    size, step = 1100, 10
    n = size // step
    random = np.random.default_rng(1872)  # when the Challenger left
    fy, fx = np.meshgrid(np.fft.fftfreq(n) * n, np.fft.fftfreq(n) * n, indexing="ij")
    ground = np.fft.ifft2(np.fft.fft2(random.normal(size=(n, n))) * np.exp(-(fx ** 2 + fy ** 2) / 14)).real
    ground = (ground - ground.min()) / np.ptp(ground)
    wrapped = np.pad(ground, (0, 1), mode="wrap")
    at = np.arange(n + 1) * step
    contours = contourpy.contour_generator(at, at, wrapped)

    paths = []
    for i, level in enumerate(np.linspace(.08, .92, 13)):
        d = "".join("M" + "L".join(f"{x:.0f} {y:.0f}" for x, y in line) for line in contours.lines(level))
        paths.append(f'<path stroke-width="{1.5 if i % 4 == 0 else .7}" d="{d}"/>')
    numbers = []
    for y in range(60, size, 118):
        for x in range(40, size - 40, 131):
            px, py = (int(v + random.integers(-26, 27)) for v in (x, y))
            depth = ground[py // step % n, px // step % n]
            numbers.append(f'<text x="{px}" y="{py}">{round(4 + depth ** 1.6 * 180)}</text>')

    for name, color in (("chart-invented", "#1f5f6b"), ("chart-invented-night", "#7fb0bf")):
        path = out / f"{name}.svg"
        path.write_text(
            f'<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="0 0 {size} {size}">'
            f'<g fill="none" stroke="{color}">{"".join(paths)}</g>'
            f'<g fill="{color}" font-family="Georgia, serif" font-size="13" font-style="italic">{"".join(numbers)}</g></svg>\n')
        print(f"{name}: {path.stat().st_size // 1024} KB")


def paper():
    """A tile of specks for the grain of the paper, which wraps around at its edges."""
    size = 256
    noise = np.random.default_rng(1969).normal(size=(size, size))
    # Blurred by half a pixel or so, in frequencies so that it tiles.
    fy, fx = np.meshgrid(np.fft.fftfreq(size), np.fft.fftfreq(size), indexing="ij")
    noise = np.fft.ifft2(np.fft.fft2(noise) * np.exp(-(fx ** 2 + fy ** 2) * 5)).real
    noise /= noise.std()
    out = np.zeros((size, size, 4), np.float32)
    out[..., :3] = np.where(noise[..., None] > 0, np.float32([1, .93, .82]), np.float32([.05, .04, .1]))
    out[..., 3] = np.clip(np.abs(noise) - .35, 0, 2.2) * np.where(noise > 0, .024, .034)
    return out


# Each piece, and how wide to save it, and how wide for phones if that's different.
ART = {
    "amphorae": (amphorae, 1500, 900),
    "anglerfish": (lambda: trim(glow(load("anglerfish"), .02)), 1100, 700),
    "anthias": (lambda: specimen(1, 0), 360, None),
    "anthias-2": (lambda: specimen(2, 0), 360, None),
    "argonaut": (lambda: trim(load("argonaut")), 1000, 640),
    "barreleye": (lambda: trim(glow(load("barreleye"), .05)), 1100, 700),
    "beanie": (lambda: trim(load("beanie")), 300, None),
    "blanket": (lambda: trim(load("blanket")), 1100, 700),
    "boat": (boat, 1300, 700),
    "bottle": (bottle, 900, 600),
    "buoy": (buoy, 160, None),
    "buoy-whole": (lambda: trim(saturate(solid(load("buoy-whole")), .92)), 700, 360),
    "camera": (lambda: trim(load("camera")), 1100, 700),
    "coelacanth": (lambda: trim(load("coelacanth")), 1100, 700),
    "combjelly": (lambda: trim(glow(load("combjelly"), .05)), 1100, 700),
    "cuttlefish": (lambda: trim(load("cuttlefish")), 1400, 800),
    "dancer": (lambda: trim(load("dancer")), 1100, 700),
    "diver": (lambda: trim(load("diver")), 1000, 560),
    "diver-astrid": (lambda: trim(load("diver-astrid")), 1000, 560),
    "diver-ned": (lambda: trim(load("diver-ned")), 1000, 560),
    "dragonfish": (lambda: trim(glow(load("dragonfish"), .05)), 1200, 760),
    "dumbo": (lambda: trim(load("dumbo")), 1000, 640),
    "echosounder": (lambda: trim(load("echosounder")), 900, 600),
    "frogfish": (lambda: trim(load("frogfish")), 360, None),
    "gannet": (lambda: trim(load("gannet")), 900, 600),
    "gear": (lambda: trim(load("gear")), 900, 600),
    "ghostshark": (lambda: trim(glow(load("ghostshark"), .05)), 1100, 700),
    "gulper": (lambda: trim(glow(load("gulper"), .05)), 1100, 700),
    "hatchetfish": (lambda: specimen(2, 1), 320, None),
    "helmet": (lambda: trim(load("helmet")), 760, 520),
    "jellyfish": (lambda: trim(glow(load("jellyfish"))), 1024, 640),
    "jellyfish-far": (lambda: trim(glow(load("jellyfish"))), 300, None),
    "lanternfish": (lanternfish, 360, None),
    "lionfish": (lambda: trim(load("lionfish")), 1000, 640),
    "manta": (lambda: trim(load("manta")), 1400, 800),
    "marmot": (lambda: trim(solid(load("marmot"))), 1056, 660),
    "megaphone": (lambda: trim(load("megaphone")), 900, 600),
    **{f"marble-{i + 1}": (lambda inks=inks: marble(inks), 652, None) for i, inks in enumerate(MARBLES)},
    "moray": (lambda: trim(solid(load("moray"))), 1152, 660),
    "nautilus": (lambda: trim(load("nautilus")), 1200, 700),
    "oarfish": (lambda: trim(load("oarfish")), 1200, 760),
    "paper": (paper, 256, None),
    **{f"plankton-{i + 1}": (lambda i=i: plankton(i), 260, None) for i in range(13) if i + 1 not in (6, 9, 11)},
    "reader": (lambda: trim(load("reader")), 1200, 720),
    "reef": (lambda: load("reef"), 1254, 800),
    "reef-night": (lambda: load("reef-night"), 1254, 800),
    "resting-astrid": (lambda: trim(load("resting-astrid")), 260, None),
    "resting-ned": (lambda: trim(load("resting-ned")), 260, None),
    "sanderlings": (lambda: trim(load("sanderlings")), 1100, 720),
    "school": (school, 1600, 900),
    "sea": (sea, 2048, 1024),
    "sea-night": (sea_night, 2048, 1024),
    "seabed": (lambda: load("seabed"), 3072, 1700),
    "seadragon": (lambda: trim(load("seadragon")), 1100, 700),
    "sextant": (lambda: trim(load("sextant")), 900, 600),
    "shark": (lambda: trim(load("shark")), 1100, 700),
    "sky": (sky, 2172, 1280),
    "sky-night": (lambda: load("sky-night"), 2172, 1280),
    "squid": (lambda: trim(glow(load("squid"))), 620, 420),
    "sunfish": (lambda: trim(load("sunfish")), 900, 560),
    "sunk-camera": (lambda: trim(load("sunk-camera")), 320, None),
    "sunk-cross": (lambda: trim(load("sunk-cross")), 280, None),
    "sunk-letterbox": (lambda: trim(load("sunk-letterbox")), 220, None),
    "thresher": (lambda: trim(load("thresher")), 1200, 760),
    "turtle": (lambda: trim(load("turtle")), 1300, 760),
    "vampire": (lambda: trim(wash(saturate(solid(load("vampire")), .95), (44, 40, 96), .07)), 1100, 700),
    "wall": (lambda: load("wall"), 1024, 680),
    "whale": (whale, 1400, 800),
}

CHARTS = {"chart": chart, "chart-invented": chart_invented}

# Flatter than they're drawn, as a fraction of their width.
HEIGHTS = {"sea": .125, "sea-night": .125}


# A -large one, and how wide, for what's shown larger on /deep than anywhere else.
LARGE = {
    "anthias": 1100,
    "anthias-2": 1100,
    "beanie": 990,
    "diver-astrid": 2172,
    "diver-ned": 2172,
    "frogfish": 700,
    "hatchetfish": 1100,
    "lanternfish": 1200,
    **{name: 1100 if name in ("plankton-3", "plankton-7") else 900 for name in ART if name.startswith("plankton-")},
    "resting-astrid": 1000,
    "resting-ned": 1000,
    "sanderlings": 2172,
    "school": 2800,
    "sunk-camera": 1300,
    "sunk-cross": 800,
    "sunk-letterbox": 760,
}


def enlarged(name, image):
    """The picture that a -large one is made from. It's the same one, unless it was drawn on
    a sheet with others and is tiny, in which case it's been drawn again by itself, as
    <name>-large in originals. That has to line up with the small one, since browsers pick
    between them, so it's put in exactly the same place."""
    if not (IN_DIR / f"{name}-large.webp").exists():
        return image

    scale = LARGE[name] / image.width
    large = Image.new("RGBA", (LARGE[name], round(image.height * scale)))
    box = [round(edge * scale) for edge in image.getchannel("A").point(lambda a: 255 if a > 20 else 0).getbbox()]
    drawn = to_image(trim(solid(load(f"{name}-large")))).resize((box[2] - box[0], box[3] - box[1]), Image.LANCZOS)
    large.paste(drawn, box[:2])
    return large


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("names", nargs="*", metavar="name", help=", ".join([*ART, *CHARTS]))
    parser.add_argument("--out", type=Path, default=OUT_DIR, help="directory to put them in")
    args = parser.parse_args()
    for name in args.names:
        if name not in ART and name not in CHARTS:
            parser.error(f"no art called {name}")

    args.out.mkdir(parents=True, exist_ok=True)
    for name in args.names or [*ART, *CHARTS]:
        if name in CHARTS:
            CHARTS[name](args.out)
            continue
        draw, width, small = ART[name]
        original = to_image(draw())
        for suffix, width in (("", width), ("-small", small), ("-large", LARGE.get(name))):
            if not width:
                continue
            image = enlarged(name, original) if suffix == "-large" else original
            width = min(width, image.width)
            height = round(width * HEIGHTS.get(name, image.height / image.width))
            resized = image.resize((width, height), Image.LANCZOS)
            if resized.getextrema()[3][0] == 255:
                resized = resized.convert("RGB")
            elif resized.getextrema()[3][1] > 128:  # or it's paper, which is faint all over
                resized = bleed(resized)
            sizes = []
            for extension, options in OPTIONS.items():
                path = args.out / f"{name}{suffix}.{extension}"
                resized.save(path, **options)
                sizes.append(f"{path.stat().st_size // 1024} KB")
            print(f"{name}{suffix}: {width}x{height}, {' / '.join(sizes)}")


if __name__ == "__main__":
    main()
