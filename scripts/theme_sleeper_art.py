# /// script
# requires-python = ">=3.11"
# dependencies = ["numpy", "pillow", "scipy"]
# ///
"""Makes the art for the Night Service theme (/sleeper).

    uv run scripts/theme_sleeper_art.py                 # all of it, in a few seconds
    uv run scripts/theme_sleeper_art.py --out tmp/art   # somewhere else, to compare

The drawings in originals/themes/sleeper/ were made with an image model in the
style of pixel art, but their "pixels" are of many sizes and off any grid. This
puts everything on one real grid: the page's scene is 768 by 364 pixels at its
narrowest, and each image here has exactly one of its own pixels for each of
those. The page enlarges the finished scene, never the pieces.

What's drawn on magenta is cut out. Everything's reduced to a few colors, and
saved without loss. See docs/themes.md.
"""

import argparse
from pathlib import Path

import numpy as np
from PIL import Image
from scipy import ndimage

ROOT = Path(__file__).resolve().parent.parent
ORIGINALS = ROOT / "originals/themes/sleeper"
OUT = ROOT / "content/images/themes/sleeper"

# Everything behind the train is cut off here, just below its windows, because
# nobody can see lower than that.
BEHIND = 256

# The inside of each window: left and right. They're all as high. The page's
# script has the same numbers (WINDOWS in views/themes/sleeper/index.tmpl.html).
WINDOWS = [(26, 107), (121, 202), (216, 302), (316, 396), (410, 491), (505, 574), (588, 664), (679, 748)]
WINDOW_TOP, WINDOW_BOTTOM = 193, 252

# Passengers are in a grid with a row for each window, and are already where they
# go in it, so that the page only has to copy a cell to a window.
CELL_WIDTH, CELL_HEIGHT, CELL_COLUMNS = 96, WINDOW_BOTTOM - WINDOW_TOP, 6

WHEELS = [72, 156, 636, 711]
WHEEL_Y, WHEEL_RADIUS = 298, 15

BAYER = np.array([[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]) / 16


def load(name):
    return np.array(Image.open(ORIGINALS / f"{name}.webp").convert("RGB")).astype(float)


def cut_out(image):
    """Adds an alpha channel, which is 0 wherever it's magenta."""
    r, g, b = image[..., 0], image[..., 1], image[..., 2]
    solid = ~((np.minimum(r, b) - g > 95) & (abs(r - b) < 110))
    # Its edges are blended with the magenta a little.
    inner = solid.copy()
    for axis in (0, 1):
        for step in (1, -1):
            inner &= np.roll(solid, step, axis)
    inner = np.where(solid & ~inner & (np.minimum(r, b) - g > 40), False, solid)
    return np.dstack([image, inner * 255.0])


def shrink(image, width, height):
    """Averages down to a size, and leaves every pixel either solid or empty."""
    alpha = image[..., 3:] / 255
    def scale(channel):
        return np.array(Image.fromarray(channel.astype(np.float32)).resize((width, height), Image.BOX))
    cover = scale(alpha[..., 0])
    color = np.dstack([scale(image[..., i] * alpha[..., 0]) for i in range(3)]) / np.maximum(cover, 1e-6)[..., None]
    return np.dstack([np.clip(color, 0, 255), (cover >= .5) * 255.0])


def sharpen(image, amount):
    """Puts back some of the edges that shrinking a drawing many times over takes."""
    solid = image[..., 3] > 0
    total = np.zeros(image.shape[:2] + (3,))
    count = np.zeros(image.shape[:2])
    for axis in (0, 1):
        for step in (1, -1):
            near = np.roll(solid, step, axis) & solid
            total += np.roll(image[..., :3], step, axis) * near[..., None]
            count += near
    mean = np.where(count[..., None] > 0, total / np.maximum(count, 1)[..., None], image[..., :3])
    out = image.copy()
    out[..., :3] = np.clip(image[..., :3] + (image[..., :3] - mean) * amount, 0, 255)
    return out


def limit(image, colors):
    """Reduces an image to a number of colors, chosen from its solid pixels."""
    solid = image[..., 3] > 0
    pixels = Image.fromarray(image[..., :3][solid].astype(np.uint8)[None])
    reduced = pixels.quantize(colors, Image.Quantize.MEDIANCUT, kmeans=3, dither=Image.Dither.NONE).convert("RGB")
    out = np.zeros_like(image)
    out[solid, :3] = np.array(reduced)[0]
    out[solid, 3] = 255
    return out


def loop(image, blend):
    """Joins an image's ends, so that it can repeat forever.

    They overlap by blend columns, and are cut along the crooked line from top to
    bottom where the two are the most alike, which is hard to see.
    """
    height, width = image.shape[:2]
    left, right = image[:, :blend], image[:, width - blend:]
    cost = (abs(left - right) * [1, 1, 1, 3]).sum(2)
    for y in range(1, height):
        above = np.pad(cost[y - 1], 1, constant_values=np.inf)
        cost[y] += np.minimum(np.minimum(above[:-2], above[1:-1]), above[2:])
    joined = right.copy()
    x = int(cost[-1, 4:-4].argmin()) + 4
    for y in range(height - 1, -1, -1):
        joined[y, x:] = left[y, x:]
        if y:
            near = range(max(1, x - 1), min(blend - 1, x + 1) + 1)
            x = min(near, key=lambda n: cost[y - 1, n])
    return np.hstack([joined, image[:, blend:width - blend]])


def place(canvas, image, x, y):
    """Draws an image onto another, around its sides if it's cut off there."""
    height, width = canvas.shape[:2]
    for row in range(image.shape[0]):
        if not 0 <= y + row < height:
            continue
        columns = np.nonzero(image[row, :, 3])[0]
        canvas[y + row, (x + columns) % width] = image[row, columns]


def bottom(image, top, height):
    """Moves an image down by top, in a canvas that's height tall."""
    canvas = np.zeros((height, image.shape[1], 4))
    for y in range(height):
        if 0 <= y - top < image.shape[0]:
            canvas[y] = image[y - top]
        elif y - top >= image.shape[0]:
            canvas[y] = image[-1]
    return canvas


def noise(width, height, cell, rng):
    """Smooth noise from 0 to 1, in which features are about cell wide."""
    total, weight = np.zeros((height, width)), 0
    for octave in range(4):
        size = (max(2, int(width / cell[0] * 2**octave) + 2), max(2, int(height / cell[1] * 2**octave) + 2))
        grid = Image.fromarray(rng.random((size[1], size[0])).astype(np.float32))
        total += np.array(grid.resize((width, height), Image.BICUBIC)) * .5**octave
        weight += .5**octave
    return total / weight


def ramp(values, colors):
    """Turns values from 0 to 1 into steps between colors, dithered."""
    height, width = values.shape
    pattern = np.tile(BAYER, (height // 4 + 1, width // 4 + 1))[:height, :width]
    steps = np.clip(np.floor(values * (len(colors) - 1) + pattern), 0, len(colors) - 1).astype(int)
    return np.array(colors, float)[steps]


def grade(image, morning=False):
    """Turns down what the drawings have too much of, after everything else.

    Bright orange becomes the oxblood and brass of an old carriage. In the morning,
    grass and sky are as soft as they are just after dawn, and lit by a low sun.
    """
    rgb = image[..., :3] / 255
    high, low = rgb.max(-1), rgb.min(-1)
    spread = np.maximum(high - low, 1e-6)
    r, g, b = (rgb[..., i] for i in range(3))
    hue = np.select([high == r, high == g], [(g - b) / spread % 6, (b - r) / spread + 2], (r - g) / spread + 4) * 60
    full = spread / np.maximum(high, 1e-6)  # saturation
    bright = high.copy()

    near = lambda middle, width: np.clip(1 - abs((hue - middle + 180) % 360 - 180) / width, 0, 1) ** .5
    red = near(10, 17) * np.clip((full - .6) * 4, 0, 1) * np.clip((bright - .35) * 3, 0, 1)
    hue = hue - red * 5
    full = full * (1 - red * .12)
    bright = bright * (1 - red * .3)
    if morning:
        green = near(105, 62)
        hue = hue + green * (88 - hue) * .32
        full = full * (1 - green * .56)
        bright = bright * (1 - green * .04)
        blue = near(215, 40)
        full = full * (1 - blue * .42)

    hue = hue % 360 / 60
    chroma = bright * full
    other = chroma * (1 - abs(hue % 2 - 1))
    zero = np.zeros_like(hue)
    parts = [(chroma, other, zero), (other, chroma, zero), (zero, chroma, other), (zero, other, chroma), (other, zero, chroma), (chroma, zero, other)]
    out = np.select([hue.astype(int)[..., None] == i for i in range(6)], [np.dstack(part) for part in parts])
    out = (out + (bright - chroma)[..., None]) * 255
    if morning:
        out = out * (1 - np.clip(bright - .55, 0, 1)[..., None] * [0, .07, .2])
    return np.dstack([np.clip(out, 0, 255), image[..., 3]])


def color(text):
    return [int(text[i:i + 2], 16) for i in (0, 2, 4)]


SKY_WIDTH, SKY_LEFT = 1536, 384  # SKY_LEFT is where the car starts


def sky(mode):
    """The sky doesn't move. It's the only thing that isn't from a drawing.

    There's no moon in it because it's the C in the page's title.
    """
    rng = np.random.default_rng(2314)
    down = np.tile((np.arange(BEHIND) / 190)[:, None], (1, SKY_WIDTH)).clip(0, 1)

    if mode == "night":
        out = ramp(down, [color(c) for c in ("03041a", "05061f", "080827", "0c0a32", "120e40", "1a144f", "241a60", "30226f")])
        for _ in range(620):
            x, y = int(rng.integers(SKY_WIDTH)), int(rng.integers(170))
            out[y, x] = color(str(rng.choice(["4b4690", "6a63b4", "9f98dc", "e6e2ff"], p=[.42, .33, .18, .07])))
        for _ in range(16):  # brighter, with four points
            x, y = int(rng.integers(2, SKY_WIDTH - 2)), int(rng.integers(6, 120))
            out[y, x - 1:x + 2] = out[y - 1:y + 2, x] = color("6a63b4")
            out[y, x] = color("fff8e6")
        clouds = noise(SKY_WIDTH, BEHIND, (150, 20), rng)
        across = np.arange(SKY_WIDTH)[None] - SKY_LEFT
        height = np.arange(BEHIND)[:, None]
        bank = np.exp(-((height - 96 - 10 * np.sin(across / 90)) / 22.0) ** 2)
        thick = (clouds * bank - .46) * 5
        pattern = np.tile(BAYER, (BEHIND // 4, SKY_WIDTH // 4))
        for depth, shade in ((.0, "1d1650"), (.35, "2f2372"), (.75, "4a3697")):
            out[thick > depth + pattern * .4] = color(shade)
    else:
        out = ramp(down, [color(c) for c in ("7f9fc4", "93afcd", "a9bfd5", "bfcdd9", "d6d8d6", "e9dccb", "f4dbbd", "f8d5ae")])
        clouds = noise(SKY_WIDTH, BEHIND, (120, 30), rng)
        height = np.arange(BEHIND)[:, None]
        across = np.arange(SKY_WIDTH)[None] - SKY_LEFT
        bank = np.exp(-((height - 104 - 12 * np.sin(across / 120)) / 30.0) ** 2)
        thick = (clouds * bank - .44) * 5
        pattern = np.tile(BAYER, (BEHIND // 4, SKY_WIDTH // 4))
        for depth, shade in ((.0, "e6dfd8"), (.25, "f5e8d9"), (.6, "fff6e6")):
            out[thick > depth + pattern * .25] = color(shade)
        # Shade under each cloud.
        under = (thick > .3) & (np.roll(thick, -5, 0) < .15)
        out[under] = color("c3bfc9")
    return np.dstack([out, np.full(out.shape[:2], 255.0)])


def peaks(mode):
    """The drawing's range, with a lower one behind it that fills in its ends.

    It starts with a long stretch of only the low one, because that's what's behind
    the page's title for a visitor's first twenty minutes or so.
    """
    image = shrink(cut_out(load(f"peaks-{mode}")), 1086, 362)
    out = np.zeros((BEHIND, 1536, 4))
    low = loop(image[:, ::-1], 96)
    place(out, np.hstack([low, low, low])[:BEHIND - 66, 560:560 + 1536], 0, 66)
    # The drawing is cut in two at its lowest valley, which is behind the train.
    valley, top = 455, image[18:18 + BEHIND]
    place(out, top[:, valley:], 345, 0)
    place(out, top[:, :valley], 345 + image.shape[1] - valley, 0)
    return limit(out, 28)


PASS, PASS_WIDTH, PASS_DEPTH = 402, 150, 132


def hills(mode):
    """Hills with a village, and a pass between two of them.

    The pass is behind the photographer when the page opens, so that the mountain
    past it can be seen both over the train's roof and through his window.
    """
    image = shrink(cut_out(load(f"hills-{mode}")), 912, 304)
    image = bottom(loop(image, 60), -62, BEHIND)
    width = image.shape[1]
    for x in range(width):
        t = max(0, 1 - abs(x - PASS) / PASS_WIDTH)
        drop = round(PASS_DEPTH * t * t * (3 - 2 * t))
        if drop:
            image[drop:, x] = image[:BEHIND - drop, x].copy()
            image[:drop, x] = 0

    # The valley's floor, which is the same ground as beside the track.
    ground = shrink(cut_out(load(f"fence-{mode}")), 1086, 362)[306:362, :width + 60]
    ground = loop(ground, 60)
    edge = 224 + 5 * np.sin(np.arange(width) / width * np.pi * 6) + 3 * np.sin(np.arange(width) / width * np.pi * 22)
    for x in range(width):
        top = round(edge[x])
        image[top:, x, :3] = ground[:BEHIND - top, x, :3] * (.8 if mode == "night" else .96)
        image[top:, x, 3] = 255
    return limit(image, 40)


def trees(mode):
    """Each clump of trees in the drawing, and the ground under them."""
    image = shrink(cut_out(load(f"firs-{mode}")), 543, 181)
    shape = shrink(cut_out(load("firs-night")), 543, 181)  # so that both modes have the same trees
    image[..., 3] = np.minimum(image[..., 3], shape[..., 3])
    ground = 173
    trees = image[:ground + 2]
    return {
        "grove": np.hstack([trees[:, 428:], trees[:, :120]]),  # the two ends of the drawing meet
        "lone": trees[:, 163:216],
        "three": trees[:, 222:350],
        "small": trees[:, 397:427],
        "sapling": trees[:, 136:150],
    }, image[ground - 2:]


def firs(mode):
    """Trees are planted in an order of their own, with gaps to see mountains through."""
    clumps, bank = trees(mode)
    out = np.zeros((BEHIND, 1500, 4))

    def plant(name, x, size=1.0, flip=False):
        clump = clumps[name]
        if size != 1:
            clump = shrink(clump, round(clump.shape[1] * size), round(clump.shape[0] * size))
        place(out, clump[:, ::-1] if flip else clump, x, BEHIND - 4 - clump.shape[0])

    rng = np.random.default_rng(7)
    for x in range(0, 1500, 15):  # a low line of them behind
        if 350 < x < 540 or rng.random() < .55:  # the photographer starts with a view
            continue
        plant(str(rng.choice(["lone", "sapling", "small"])), x + int(rng.integers(12)), float(rng.uniform(.5, .66)), bool(rng.integers(2)))
    for name, x, size, flip in (
        ("grove", 1434, .84, False), ("lone", 128, 1, True), ("lone", 196, .92, False), ("three", 244, .8, True), ("lone", 352, .74, True),
        ("small", 560, 1, True), ("lone", 708, .8, False), ("three", 752, .9, False),
        ("small", 930, 1, False), ("lone", 1010, .72, True), ("grove", 1090, .9, True), ("lone", 1352, .7, False),
    ):
        plant(name, x, size, flip)

    place(out, np.tile(bank, (1, 3, 1))[:, :1500], 0, BEHIND - 8)
    return limit(out, 20)


def bed(mode):
    """The ground that the track is on, from under the fence in the same drawing."""
    image = cut_out(load(f"fence-{mode}"))
    image = shrink(image, 1086, 362)[306:362]
    image[..., 3] = 255
    return limit(loop(image, 90), 14)


def fence(mode):
    image = cut_out(load(f"fence-{mode}"))
    image = shrink(image, 434, 145)[74:, 9:421]
    # Its ends are mirrored, so they always meet.
    return limit(sharpen(np.hstack([image, image[:, ::-1]]), .3), 24)


TUNNEL_WIDTH, TUNNEL_TOP, TUNNEL_HEIGHT = 1240, 76, 288  # down to the bottom of the scene
TUNNEL_FACE = 84  # where its walls start, from each end


def tunnel(mode):
    """A mountain that the train goes through, cut open so that it can be seen inside."""
    rng = np.random.default_rng(1882)
    night = mode == "night"
    y, x = np.mgrid[:TUNNEL_HEIGHT, :TUNNEL_WIDTH]
    end = np.minimum(x[0], TUNNEL_WIDTH - 1 - x[0])
    rough = noise(TUNNEL_WIDTH, 2, (90, 2), rng)[0]
    rise = np.clip(end / (TUNNEL_FACE + 46), 0, 1)
    top = (168 * (1 - rise) ** 1.7 + 26 + rough * 22).round()

    rock = noise(TUNNEL_WIDTH, TUNNEL_HEIGHT, (46, 11), rng)
    rock = np.clip((rock - .5) * 2.2 + .42 - (y - top) / 900, 0, 1)
    out = np.zeros((TUNNEL_HEIGHT, TUNNEL_WIDTH, 4))
    out[..., :3] = ramp(rock, [color(c) for c in (("04040f", "080719", "0d0b24", "141031", "1c1741") if night else ("14131f", "1b1a2a", "242235", "2e2b42", "3a3650"))])
    out[..., 3] = (y >= top) * 255.0

    # Its outside, which is all there is before the portals.
    outside = ramp(np.clip(rock * .8 + .25, 0, 1), [color(c) for c in (("1b1747", "2b2566", "453d92", "6a60c0", "8f84dc") if night else ("22443f", "35594a", "4f7152", "73895a", "a3a869"))])
    skin = (y >= top) & ((end[None] < TUNNEL_FACE) | (y < top + 5 + rough * 6))
    out[skin, :3] = outside[skin]
    edge = (y >= top) & (y < top + 2)
    out[edge, :3] = color("b5a9f2" if night else "c9c489")

    # Trees on top.
    clumps = {name: limit(clump, 12) for name, clump in trees(mode)[0].items()}
    for left in range(100, TUNNEL_WIDTH - 100, 9):
        if rng.random() < .55:
            continue
        clump = clumps[str(rng.choice(["lone", "small", "sapling", "three"]))]
        size = float(rng.uniform(.14, .26)) * (1 if clump.shape[1] > 20 else 1.6)
        small = shrink(clump, max(3, round(clump.shape[1] * size)), round(clump.shape[0] * size))
        filled = np.nonzero(small[..., 3].any(1))[0]
        small = small[filled[0]:filled[-1] + 1]
        place(out, small, left, int(top[min(left + small.shape[1] // 2, TUNNEL_WIDTH - 1)]) + 3 - small.shape[0])

    # Portals of cut stone.
    stone = [color(c) for c in (("2a2547", "443c6b", "5b5288", "8379b8") if night else ("5b5a66", "7d7a80", "9a958f", "c0b8a6"))]
    for side in (0, 1):
        left = TUNNEL_FACE if side == 0 else TUNNEL_WIDTH - TUNNEL_FACE - 13
        for row in range(48, TUNNEL_HEIGHT):
            for column in range(13):
                course, joint = row // 8, (column + (row // 8 % 2) * 6) % 13 == 0
                shade = 0 if row % 8 == 0 or joint else 1 + (course * 7 + side) % 2
                if row < 51 or column in (0, 12) and shade:
                    shade = 3 if row < 51 or column == 0 else 1
                out[row, left + column] = stone[shade] + [255]
        out[48:54, left - 2:left + 15] = stone[3] + [255]
        out[53, left - 2:left + 15] = stone[0] + [255]

    # The ground's in front of its slopes.
    out[(y > 232) & (end[None] < TUNNEL_FACE - 2), 3] = 0

    # Lamps.
    for lamp in range(TUNNEL_FACE + 70, TUNNEL_WIDTH - TUNNEL_FACE - 40, 138):
        away = np.hypot((x - lamp) * .8, y - 64)
        pattern = np.tile(BAYER, (TUNNEL_HEIGHT // 4 + 1, TUNNEL_WIDTH // 4))[:TUNNEL_HEIGHT]
        for reach, shade in ((24, "2a1a33"), (15, "4d2a33"), (8, "8a4a2c")):
            glow = (away < reach - pattern * 6) & ~skin & (y > top + 10)
            out[glow, :3] = color(shade)
        out[62:65, lamp - 1:lamp + 2, :3] = color("ffd27a")
        out[63, lamp, :3] = color("fff6dc")
    return out


def mast(mode):
    image = cut_out(load(f"mast-{mode}"))
    image = shrink(image[:, 170:850], 58, 150)
    return limit(image, 12)


def car(mode):
    image = cut_out(load(f"car-{mode}"))
    shape = shrink(cut_out(load("car-night")), 768, 512)
    image = shrink(image, 768, 512)
    image[..., 3] = np.minimum(shape[..., 3], image[..., 3])

    # The top of the roof has picked up some of the magenta.
    r, g, b = (image[..., i] for i in range(3))
    tinted = (np.minimum(r, b) - g > 60) if mode == "night" else ((r > g - 6) & (b > g + 14)) | (b > g + 80)
    for row in range(176, 150, -1):
        image[row, tinted[row], :3] = image[row + 1, tinted[row], :3]

    # Its stripes came out a little too orange.
    stripe = (image[..., 0] > 190) & (image[..., 1] > 60) & (image[..., 1] < 140) & (image[..., 2] < 60)
    stripe[192:256] = False
    image[stripe, 0] = np.minimum(image[stripe, 0], 242)
    image[stripe, 1] *= .74

    # Wheels are drawn by the page, behind this, and show through the gaps in the
    # bogies: what's too dark to be anything, or round and at the bottom.
    y, x = np.mgrid[:512, :768]
    dark = shape[..., :3].max(2) < 46
    for wheel in WHEELS:
        inside = np.hypot(x - wheel, y - WHEEL_Y) < WHEEL_RADIUS
        image[inside & dark & (y > 284), 3] = 0
        image[(abs(x - wheel) < 30) & (y > 303), 3] = 0
    image = limit(image, 96)
    return image[150:320]


def sprites(name, count):
    """Splits a drawing of several figures into each of them, from left to right."""
    image = cut_out(load(name))
    solid = image[..., 3] > 0
    labels, _ = ndimage.label(ndimage.binary_dilation(solid, iterations=4))  # with their loose hairs
    sizes = np.bincount(labels[solid])
    found = [(ndimage.find_objects((labels == label).astype(int))[0], label) for label in np.argsort(-sizes)[:count]]
    out = []
    for (rows, columns), label in sorted(found, key=lambda f: f[0][1].start):
        part = image[rows, columns].copy()
        part[labels[rows, columns] != label] = 0
        part = part[4:-4, 4:-4] if rows.start > 4 else part
        out.append(part)
    return out


def passengers():
    grid = np.zeros((CELL_HEIGHT * len(WINDOWS), CELL_WIDTH * CELL_COLUMNS, 4))

    def put(row, column, sprite, scale, left=None, right=None, base=CELL_HEIGHT, change=None):
        """Draws a figure in a cell, by its left or right side and where it ends."""
        height, width = round(sprite.shape[0] * scale), round(sprite.shape[1] * scale)
        small = limit(sharpen(shrink(sprite, width, height), .35), 32)
        if change:
            small = change(small)
        x = left if left is not None else right - width
        cell = np.zeros((CELL_HEIGHT, CELL_WIDTH, 4))
        for dy in range(small.shape[0]):
            for dx in range(width):
                if 0 <= base - small.shape[0] + dy < CELL_HEIGHT and 0 <= x + dx < CELL_WIDTH and small[dy, dx, 3]:
                    cell[base - small.shape[0] + dy, x + dx] = small[dy, dx]
        area = grid[row * CELL_HEIGHT:(row + 1) * CELL_HEIGHT, column * CELL_WIDTH:(column + 1) * CELL_WIDTH]
        solid = cell[..., 3] > 0
        area[solid] = cell[solid]

    # 0: reading, turning a page.
    reading, turning = sprites("reader", 2)
    scale = 45 / reading.shape[0]
    put(0, 0, reading, scale, left=7)
    put(0, 1, turning, scale, left=7)

    # 1: typing with hands down and up, pushing the lever, the typewriter, and its
    # carriage, which moves by itself.
    typing, pushing, machine = sprites("typist", 3)
    scale = 43 / typing.shape[0]

    def tap(small):
        out = small.copy()
        hands = slice(round(small.shape[1] * .72), None)
        rows = slice(round(small.shape[0] * .8), None)
        out[rows, hands] = 0
        out[rows.start - 1:-1, hands] = small[rows, hands]
        return out

    put(1, 0, typing, scale, left=9)
    put(1, 1, typing, scale, left=9, change=tap)
    put(1, 2, pushing, scale, left=9)
    split = round(machine.shape[0] * .44)
    machine_scale = 25 / machine.shape[0]
    lower, upper = machine.copy(), machine.copy()
    lower[:split] = 0
    upper[split:] = 0
    put(1, 3, lower, machine_scale, left=47, base=CELL_HEIGHT)
    put(1, 4, upper, machine_scale, left=47, base=CELL_HEIGHT)

    # 2: a waiter with drinks, and with a letter, and two people having dinner.
    drinks, letter, man, woman = sprites("waiter", 4)
    scale = 53 / drinks.shape[0]
    put(2, 0, drinks, scale, left=28, base=CELL_HEIGHT)
    put(2, 1, letter, scale, left=28, base=CELL_HEIGHT)
    put(2, 2, man, 24 / man.shape[0], left=1, base=52)
    put(2, 2, woman, 23 / woman.shape[0], right=86, base=52)

    # 3: a couple, each listening or not.
    upright, leaning, listening, talking = sprites("couple", 4)
    scale = 42 / upright.shape[0]
    put(3, 0, upright, scale, left=8)
    put(3, 1, leaning, scale, left=8)
    put(3, 2, listening, scale, right=74)
    put(3, 3, talking, scale, right=74)

    # 4: a photographer, looking and taking a photo.
    looking, taking = sprites("photographer", 2)
    scale = 46 / looking.shape[0]
    put(4, 0, looking, scale, left=10)
    put(4, 1, taking, scale, left=10)

    # 5: Astrid, behind her newspaper and not, and the blind in front of her.
    hiding, hushing = sprites("astrid", 2)
    scale = 54 / hiding.shape[0]
    put(5, 0, hiding, scale, left=14)
    put(5, 1, hushing, 54 / hushing.shape[0], left=14)
    blind = load("blind")[6:124, 8:146]
    blind = np.dstack([blind, np.full(blind.shape[:2], 255.0)])
    blind = limit(shrink(blind, WINDOWS[5][1] - WINDOWS[5][0], CELL_HEIGHT), 20)
    grid[5 * CELL_HEIGHT:6 * CELL_HEIGHT, 2 * CELL_WIDTH:2 * CELL_WIDTH + blind.shape[1]] = blind

    # 6: nobody's in with the luggage, so it has who's on the roof: smiling, and
    # taking a photo.
    smiling, snapping = sprites("lady", 2)
    scale = 46 / smiling.shape[0]
    put(6, 0, smiling, scale, left=0)
    put(6, 1, snapping, scale, left=0)

    # 7: someone asleep, breathing in by up to two pixels of their blanket.
    asleep, = sprites("sleeper", 1)
    for breath in range(3):
        def breathe(small, breath=breath):
            out = np.zeros((small.shape[0] + 2, small.shape[1], 4))
            out[2:] = small
            for x in range(round(small.shape[1] * .5), small.shape[1]):
                # Most in the middle of the blanket, and none where it's tucked in.
                across = (x / small.shape[1] - .5) / .5
                rise = round(breath * max(0, np.sin(np.pi * across)) ** .6)
                if rise:
                    middle = round(small.shape[0] * .62)
                    out[2 - rise:2 + middle - rise, x] = small[:middle, x]
                    out[2 + middle - rise:2 + middle, x] = small[middle, x]
            return out
        put(7, breath, asleep, 69 / asleep.shape[1], left=0, base=CELL_HEIGHT, change=breathe)

    return grid


# The inside of the train, for the tops of the site's other pages, and the row that
# each is cut off at, just below what everything in it stands on.
INTERIORS = {
    "reading": 222, "writing": 201, "dining": 236, "mail": 209, "camera": 239,
    "luggage": 245, "berth": 236, "cab": 250, "corridor": 217,
}


def interior(name):
    """A compartment, seen from inside, with holes for windows. Day and night are the
    same but for what's outside."""
    image = shrink(cut_out(load(f"in-{name}")), 768, 256)
    return limit(sharpen(image, .25), 72)[:INTERIORS[name]]


VALLEY_TOP = 262  # of the drawing, at half its size. The viaduct's parapet is 66 below it.


def valley(mode):
    """A viaduct with a village under it, for the top of a single piece of writing.
    The train goes past behind it, so there's nothing in place of the sky."""
    shape = shrink(cut_out(load("valley-night")), 768, 512)
    image = shrink(cut_out(load(f"valley-{mode}")), 768, 512)
    image[..., 3] = np.minimum(image[..., 3], shape[..., 3])
    image[345:, :, 3] = 255
    return limit(sharpen(loop(image[VALLEY_TOP:490], 44), .3), 72)


def express(mode, grid):
    """A whole train from far away: a locomotive, and four of the cover's cars."""
    loco = cut_out(load(f"loco-{mode}"))
    rows, columns = np.nonzero(loco[..., 3])
    loco = loco[rows.min():rows.max() + 1, columns.min():columns.max() + 1]
    scale = .0525
    loco = shrink(loco, round(loco.shape[1] * scale), round(loco.shape[0] * scale))
    whole = occupied(mode, grid)
    # From this far away, a window is mostly its light.
    light, much = (color("ffbe5c"), .5) if mode == "night" else (color("f6e6bd"), .52)
    for i, (left, right) in enumerate(WINDOWS):
        if i != 5:  # whose blind is down
            pane = whole[WINDOW_TOP - 150:WINDOW_BOTTOM - 150, left:right, :3]
            pane[:] = pane * (1 - much) + np.array(light) * much
    small = shrink(whole, 92, 20)
    out = np.zeros((loco.shape[0], small.shape[1] * 4 + loco.shape[1] - 1, 4))
    for i in range(4):
        out[-20:, i * 92:(i + 1) * 92] = small[:, ::-1] if i % 2 else small
    out[:, -loco.shape[1]:][loco[..., 3] > 0] = loco[loco[..., 3] > 0]
    return limit(sharpen(out, .5), 48)


def occupied(mode, grid):
    """The whole car, with its wheels and everyone in it."""
    image = car(mode)
    for i, (left, right) in enumerate(WINDOWS):
        behind = image[WINDOW_TOP - 150:WINDOW_BOTTOM - 150, left:right]
        if i == 4:
            behind[behind[..., 3] == 0] = [20, 16, 40, 255]
        for column in {3: (0, 2), 5: (2,)}.get(i, (0,)):
            cell = grid[i * CELL_HEIGHT:(i + 1) * CELL_HEIGHT, column * CELL_WIDTH:column * CELL_WIDTH + right - left]
            solid = cell[..., 3] > 0
            behind[solid] = cell[solid]
    y, x = np.mgrid[:image.shape[0], :image.shape[1]]
    for wheel in WHEELS:
        disc = (np.hypot(x - wheel, y + 150 - WHEEL_Y) < WHEEL_RADIUS) & (image[..., 3] == 0)
        image[disc] = [24, 21, 40, 255]
    return image


def train(mode, grid):
    """The car at half its size, for going past at the foot of a page."""
    return limit(sharpen(shrink(occupied(mode, grid), 384, 85), .4), 64)


# The pieces that pages are made of, as tiny pictures. The CSS stretches or repeats
# their middles (border-image), and enlarges them, by PART_SCALE less than they
# already are here.
PART_SCALE = 4
BRASS = [color(c) for c in ("2a1710", "6d4220", "a56f2f", "d9a552", "f7dc98", "8a5626", "3a2014")]


def frame(size=27, radius=7, shades=BRASS):
    """A window's brass frame, lit from above, like the train's."""
    y, x = np.mgrid[:size, :size]
    dx, dy = np.minimum(x, size - 1 - x), np.minimum(y, size - 1 - y)
    corner = (dx < radius) & (dy < radius)
    depth = np.where(corner, radius - np.hypot(radius - dx, radius - dy), np.minimum(dx, dy))
    depth = np.floor(depth + .35).astype(int)
    out = np.zeros((size, size, 4))
    for i, shade in enumerate(shades):
        out[depth == i] = shade + [255]
    # Less light on its lower half.
    below = (y > size // 2) & (out[..., 3] > 0)
    out[below, :3] *= .84
    return out


def fine_frame(mode, size=17):
    """A thin double line with stepped corners, for what's printed."""
    line, faint = ("b98a4a", "5a452f") if mode == "night" else ("9a6d2e", "d3bd93")
    out = np.zeros((size, size, 4))
    end = size - 1
    for a, shade in ((0, line), (2, faint)):
        step = 3
        for i in range(a + step, size - a - step):
            for y, x in ((a, i), (end - a, i), (i, a), (i, end - a)):
                out[y, x] = color(shade) + [255]
        for i in range(step + 1):
            for y, x in ((a + step, a + i), (a + i, a + step)):
                for row, column in ((y, x), (end - y, x), (y, end - x), (end - y, end - x)):
                    out[row, column] = color(shade) + [255]
    return out


def ticket(size=32):
    """A card, with an edge that it was torn along on each side."""
    card, edge, red = color("ead8b0"), color("b99b68"), color("8c2f28")
    out = np.zeros((size, size, 4))
    out[:] = card + [255]
    rng = np.random.default_rng(3)
    out[rng.random((size, size)) < .05, :3] = color("e2cd9f")
    out[0], out[-1] = edge + [255], edge + [255]
    for a in (3, 5):
        out[a, a:size - a, :3] = out[size - 1 - a, a:size - a, :3] = red if a == 3 else color("c98d6c")
        out[a:size - a, a, :3] = out[a:size - a, size - 1 - a, :3] = red if a == 3 else color("c98d6c")
    for y in range(size):  # bites
        if y % 4 in (1, 2):
            out[y, 0, 3] = out[y, -1, 3] = 0
            out[y, 1, :3] = out[y, -2, :3] = edge
        else:
            out[y, 0, :3] = out[y, -1, :3] = edge
    return out


def rail():
    """The line that things in order are on: oxblood enamel between two brass edges."""
    out = np.zeros((8, 7, 4))
    for x, shade in enumerate(("3a1512", "b98a4a", "7c2a24", "b04a3a", "7c2a24", "8a5626", "2a100e")):
        out[:, x] = color(shade) + [255]
    return out


def stop(kind):
    """A stop on it, of brass and enamel. Or a lamp, where someone is."""
    size = {"station": 17, "minor": 7}.get(kind, 13)
    y, x = np.mgrid[:size, :size] - size // 2
    away = np.hypot(x, y)
    light = (-x - y) / size  # from the upper left
    edge = size / 2
    out = np.zeros((size, size, 4))
    inside = {"stop": ("d8c9a8", "fbf3e0", "ffffff"), "station": ("1c2350", "2c3673", "5a67ad"), "here": ("e08a26", "ffc65c", "fff3cf"),
              "passed": ("5e1d1a", "8c2f28", "c05a48"), "minor": ("5e1d1a", "8c2f28", "c05a48")}[kind]
    out[away < edge] = color("2a1710") + [255]
    ring = away < edge - 1
    for reach, shade in ((-9, "8a5626"), (-.25, "b98a4a"), (.25, "f0cf8a")):
        out[ring & (light > reach)] = color(shade) + [255]
    face = away < edge - (2 if kind == "minor" else 3)
    for reach, shade in zip((-9, -.2, .22), inside):
        out[face & (light > reach)] = color(shade) + [255]
    if kind == "station":
        out[away < 2] = color("f7dc98") + [255]
    return out


def inlay():
    """A strip of marquetry, for where the train's wall meets the page."""
    out = np.zeros((7, 32, 4))
    out[:] = color("1d0f0e") + [255]
    for y, tone in ((0, "6d4220"), (1, "d9a552"), (5, "8a5626"), (6, "2a1710")):
        out[y] = color(tone) + [255]
    y, x = np.mgrid[:7, :32]
    for middle, tone in ((8, "b98a4a"), (24, "8c2f28")):
        out[(abs(x - middle) + abs(y - 3)) <= 1] = color(tone) + [255]
    return out


def shade(mode, width=64, height=30):
    """The light under it, which fades into the page."""
    y = np.mgrid[:height, :width][0]
    amount = np.clip(1 - y / height, 0, 1) ** 1.6
    pattern = np.tile(BAYER, (height // 4 + 1, width // 4))[:height]
    steps = [color(c) for c in (("06081d", "0d0b20", "160f23", "211325") if mode == "night" else ("f6efe0", "eee4d1", "e4d6bd", "d6c3a3"))]
    level = np.floor(amount * 3 + pattern).astype(int).clip(0, 3)
    out = np.zeros((height, width, 4))
    out[..., :3] = np.array(steps, float)[level]
    out[..., 3] = (level > 0) * 255
    return out


def initial(size=44):
    """The ground that a story's first letter is on: rays, in a brass frame."""
    y, x = np.mgrid[:size, :size]
    angle = np.arctan2(size + 6 - y, x - size / 2)
    rays = (np.floor(angle / np.pi * 22) % 2).astype(bool)
    out = np.zeros((size, size, 4))
    out[:] = color("5e1d1a") + [255]
    out[rays, :3] = color("73261f")
    edge = np.minimum(np.minimum(x, size - 1 - x), np.minimum(y, size - 1 - y))
    for depth, tone in enumerate(("2a1710", "b98a4a", "f0cf8a", "8a5626", "2a1710")):
        out[edge == depth, :3] = color(tone)
    return out


def divider(mode, width=61):
    """An ornament in the middle of a line that gets fainter on each side."""
    out = np.zeros((9, width, 4))
    y, x = np.mgrid[:9, :width]
    middle = width // 2
    away = abs(x - middle)
    line = "b98a4a" if mode == "night" else "9a6d2e"
    out[(y == 4) & (away > 8) & ((away < 20) | (away % 2 == 0) & (away < 30))] = color(line) + [255]
    for reach, shade_ in ((4, "2a1710"), (3, "b98a4a"), (1, "f7dc98")):
        out[away + abs(y - 4) <= reach] = color(shade_) + [255]
    for side in (-7, 7):
        out[(abs(x - middle - side) + abs(y - 4)) <= 1] = color("8c2f28") + [255]
    return out


# The grand hotel, which has a window for every day (ContributionGrid in the Go code).
# Theirs are this far apart. The page draws them, from the sheet below.
HOTEL_WIDTH, HOTEL_ROOF, HOTEL_DOOR, HOTEL_WALL = 608, 81, 125, 92
WINDOW_WIDTH, WINDOW_HEIGHT = 11, 12


def hotel(mode):
    """Its roof and ground floor are from a drawing, with seven floors between them."""
    image = shrink(cut_out(load("hotel")), HOTEL_WIDTH, 203)
    image = sharpen(image, .3)
    wall = image[90:118]
    out = np.vstack([image[:HOTEL_ROOF], np.vstack([wall, wall[::-1]] * 2)[:HOTEL_WALL], image[HOTEL_DOOR:]])
    rgb = out[..., :3]
    stone = (rgb[..., 2] > rgb[..., 1] + 14) & (rgb[..., 0] > rgb[..., 1] - 4) & (rgb[..., 0] < rgb[..., 2] + 6)
    light = rgb.mean(-1, keepdims=True) / 255
    if mode == "night":
        cool = np.array([74, 72, 134]) * light ** .95 * 1.2
        rgb[stone] = (rgb * .25 + cool * .75)[stone]
    else:
        warm = np.array([246, 228, 200]) * light ** .75 * 1.08
        rgb[stone] = (rgb * .12 + warm * .88)[stone]
    roof = (rgb[..., 2] > rgb[..., 0] + 40) & ~stone
    rgb[roof] = (rgb * .62 + rgb.mean(-1, keepdims=True) * .38)[roof]
    return limit(out.clip(0, 255), 64)


def hotel_windows(mode):
    """A row for each kind of day, from nothing published to the most, and a few of
    each, so that they aren't all the same."""
    night = mode == "night"
    out = np.zeros((5 * WINDOW_HEIGHT, 4 * WINDOW_WIDTH, 4))
    stone, sill, snow = ("433a78", "2a2450", "cfc6f5") if night else ("cdb48d", "9c8262", "fffaf0")
    bar = "1a1636" if night else "5b4a44"
    glass = [("0d1030", "141a44", "26306a"), ("0d1030", "10153a", "1b2354")] if night else [("46546e", "5f7390", "93a8bd"), ("46546e", "566a86", "7b92aa")]
    glows = [("4a241c", "7a3d22", "a85f2c"), ("8a4a22", "c47a2c", "e6a544"), ("b86a24", "eda83c", "ffd477"), ("e09030", "ffcf6b", "fff4cf")]
    for level in range(5):
        for kind in range(4):
            cell = out[level * WINDOW_HEIGHT:(level + 1) * WINDOW_HEIGHT, kind * WINDOW_WIDTH:(kind + 1) * WINDOW_WIDTH]

            def dot(y, x, shade):
                cell[y, x] = color(shade) + [255]

            for y in range(1, 10):  # a stone surround
                for x in range(2, 9):
                    dot(y, x, stone)
            shades = glows[level - 1] if level else glass[kind % 2]
            for y in range(2, 10):
                for x in range(3, 8):
                    dot(y, x, shades[1] if y < 7 else shades[0])
            if level:
                for y, x in ((3, 4), (3, 5), (3, 6), (4, 5), (5, 5)):  # a lamp
                    dot(y, x, shades[2])
                if level >= 3:
                    for y in range(3, 7):
                        for x in range(4, 7):
                            dot(y, x, shades[2])
                # Curtains, more open the more there is going on.
                red, dark = ("8c2f28", "5e1d1a") if level > 1 else ("5e1d1a", "40130f")
                for y in range(2, 10):
                    dot(y, 3, red)
                    dot(y, 7, dark)
                    if level == 1 and kind != 2 and y < 9:
                        dot(y, 4 if kind % 2 else 6, dark)
                if kind == 3 and level > 1:  # someone's in
                    for y, x in ((6, 5), (7, 4), (7, 5), (7, 6), (8, 4), (8, 5), (8, 6), (9, 4), (9, 5), (9, 6)):
                        dot(y, x, "2a1710")
            else:
                for i in range(3):  # the sky in the glass
                    dot(3 + i, 6 - i, shades[2])
                if kind == 3:
                    for y in range(2, 6):
                        for x in range(3, 8):
                            dot(y, x, bar if y % 2 else shades[0])
            if not (kind == 3 and level > 1):
                for y in range(2, 10):
                    if level < 3:
                        dot(y, 5, bar)
            for x in range(1, 10):
                dot(10, x, sill)
            for x in range(2, 9):
                if (x + kind) % 4:
                    dot(9, x, snow if night else sill)
                    dot(10, x, "9c90d8" if night else stone)
    return out


def halt():
    """The end of the line, for the end of a piece of writing."""
    image = load("halt")
    r, g, b = (image[..., i] for i in range(3))
    image[(r > 150) & (b > 120) & (g < 130) & (np.minimum(r, b) - g > 42)] = [255, 0, 255]  # the lamp's glow
    image = cut_out(image)
    rows, columns = np.nonzero(image[..., 3].any(1))[0], np.nonzero(image[..., 3].any(0))[0]
    image = image[rows[0]:rows[-1] + 1, columns[0]:columns[-1] + 1]
    width = 208
    return grade(limit(sharpen(shrink(image, width, round(image.shape[0] * width / image.shape[1])), .4), 48))


ICONS = ["book", "typewriter", "wine", "letter", "camera", "case", "lamp", "gauge", "punch", "bell", "paper", "glasses"]
ICON = 28


def icons():
    image = cut_out(load("icons"))
    found = {}
    for i, name in enumerate(ICONS):
        row, column = i // 4, i % 4
        height, width = image.shape[0] // 3, image.shape[1] // 4
        cell = image[row * height:(row + 1) * height, column * width:(column + 1) * width]
        rows, columns = np.nonzero(cell[..., 3].any(1))[0], np.nonzero(cell[..., 3].any(0))[0]
        cell = cell[rows[0]:rows[-1] + 1, columns[0]:columns[-1] + 1]
        size = ICON / max(cell.shape[:2])
        small = limit(sharpen(shrink(cell, round(cell.shape[1] * size), round(cell.shape[0] * size)), .5), 16)
        out = np.zeros((ICON, ICON, 4))
        out[ICON - small.shape[0]:, (ICON - small.shape[1]) // 2:][:, :small.shape[1]] = small
        found[f"icon-{name}"] = grade(out)
    return found


def parts():
    small = icons() | {"halt": halt(), "frame": frame(), "ticket": ticket(), "rail": rail(), "rail-across": rail().transpose(1, 0, 2), "inlay": inlay(), "initial": initial()}
    for kind in ("stop", "station", "here", "passed", "minor"):
        small[f"stop-{kind}"] = stop(kind)
    for mode in ("night", "day"):
        small[f"fine-{mode}"] = fine_frame(mode)
        small[f"shade-{mode}"] = shade(mode)
        small[f"divider-{mode}"] = divider(mode)
    return {f"part-{name}": image.repeat(PART_SCALE, 0).repeat(PART_SCALE, 1) for name, image in small.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--out", type=Path, default=OUT)
    args = parser.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)

    grid = passengers()
    images = {"passengers": grid}
    for name in INTERIORS:
        images[f"in-{name}"] = grade(interior(name))
    for mode in ("night", "day"):
        for make in (sky, peaks, hills, firs, bed, fence, mast, tunnel, car):
            images[f"{make.__name__}-{mode}"] = make(mode)
        images[f"valley-{mode}"] = valley(mode)
        images[f"express-{mode}"] = express(mode, grid)
        images[f"hotel-{mode}"] = hotel(mode)
        images[f"hotel-windows-{mode}"] = hotel_windows(mode)
        images[f"train-{mode}"] = train(mode, grid)
        for name in ("peaks", "hills", "firs", "bed", "fence", "mast", "valley"):
            images[f"{name}-{mode}"] = grade(images[f"{name}-{mode}"], mode == "day")
        for name in ("car", "train", "express"):
            images[f"{name}-{mode}"] = grade(images[f"{name}-{mode}"])
    images |= parts()

    for name, image in images.items():
        file = args.out / f"{name}.webp"
        mode = "RGBA" if (image[..., 3] == 0).any() else "RGB"
        Image.fromarray(image.astype(np.uint8), "RGBA").convert(mode).save(file, lossless=True, quality=100, method=6)
        size = file.stat().st_size
        print(f"{name:14} {image.shape[1]:5} x {image.shape[0]:3} {size / 1000:7.1f} KB")


main()
