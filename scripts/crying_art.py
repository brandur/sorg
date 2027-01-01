#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10,<3.14"
# dependencies = ["numba", "numpy", "pillow", "scipy"]
# ///
"""
Paints the art for /crying (content/images/crying): a city of the future at sunset,
and the quibbles that fly through it. See docs/crying_art.md.

    uv run scripts/crying_art.py                    # all of it, in a couple of minutes
    uv run scripts/crying_art.py near               # just some
    uv run scripts/crying_art.py --out tmp/crying   # elsewhere, to compare
    uv run scripts/crying_art.py --raw --out tmp/crying  # the scene, before it's painted

crying_scene.py renders the scene in 3D, and this paints over it one stroke at a
time, like someone would with the scene in front of them:

  1. Cover the canvas with a very large brush, and then go over it again and again
     with smaller ones, but only where it isn't close enough to the scene yet. Plain
     areas stay as a few large strokes.
  2. Strokes follow the edges of what's there, and go around the sun in the sky.
     Each is one color, a little off from the scene's, laid down by uneven bristles.
  3. Paint is thick, so light rakes across it.

It makes, each as an AVIF, and a WebP for browsers without it (and the city at a
smaller size as -small):

    city      the city, which traffic flies in front of
    near      the towers that are closest, which it flies behind
    city-night, near-night   the same places, late on a night when it's raining
    traffic   quibbles, as a grid: a row for each kind, seen from behind,
              ahead, and the side
    edge      a mask for the bottom of the picture, where the paint runs out
    card@2x.jpg  for Twitter and the like

Everything random is seeded, so it paints the same picture every time.
"""

import argparse
import math
from pathlib import Path

import numpy as np
from numba import njit
from PIL import Image
from scipy import ndimage

import crying_scene as scene

OUT_DIR = Path(__file__).resolve().parent.parent / "content/images/crying"

CITY = (2880, 1800)
SPRITE = (420, 280)

# How wide each is when it's saved, for names that end in what's first. They're painted
# larger than this, because paint hides what's lost, and it's half as much to download.
SIZES = {
    "city": (("", 2160), ("-small", 1280)),
    "near": (("", 2160), ("-small", 1280)),
    "traffic": (("", 630),),
    "edge": (("", 800),),
}

# Each row of the traffic: its kind, paint, and trim. The page's script has the same
# order, for how many there are of each.
TRAFFIC = [
    (scene.CAB, "#e09a1c", "#6a5a54"),
    (scene.SEDAN, "#8a2238", "#b9a48c"),
    (scene.SEDAN, "#3f6f5c", "#b0aaa0"),
    (scene.VAN, "#b8683a", "#8a7a6a"),
    (scene.BEATER, "#8a8a62", "#5a4a40"),   # the hotel clerk's
    (scene.ROLLS, "#2a2348", "#cfcbc4"),    # Heather's
    (scene.CUSTOM, "#d2307e", "#d8c8a8"),   # Jason's, and there's only one
    (scene.POLICE, "#8d929a", "#4a4e58"),
]
# And each column: where it's seen from.
VIEWS = [(176, 14), (4, 10), (90, 6)]


def smoothstep(a, b, x):
    t = np.clip((x - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


def noise(shape, scale, seed, octaves=3):
    """Cloudy noise from 0 to 1, whose largest features are `scale` pixels."""
    rng = np.random.default_rng(seed)
    total = np.zeros(shape)
    for octave in range(octaves):
        size = max(scale / 2**octave, 1)
        cells = (int(shape[0] / size) + 3, int(shape[1] / size) + 3)
        y, x = np.mgrid[0:shape[0], 0:shape[1]] / size
        total += ndimage.map_coordinates(rng.random(cells), [y, x], order=3, mode="reflect") / 2**octave
    low, high = np.percentile(total, [.5, 99.5])
    return np.clip((total - low) / (high - low), 0, 1)


def blur(image, sigma):
    return ndimage.gaussian_filter(image, (sigma, sigma) + (0,) * (image.ndim - 2))


@njit(cache=True)
def lay(canvas, height, strokes, bristles, load):
    """Lays strokes down in order. Each is: x, y, angle, length, width, bend, how
    opaque it is, which bristles, and its color with alpha."""
    rows, columns = canvas.shape[:2]
    for i in range(strokes.shape[0]):
        x0, y0, angle, length, width, bend, opaque, which = strokes[i, :8]
        c, s = math.cos(angle), math.sin(angle)
        reach = length / 2 + width + abs(bend) * length
        lines = bristles[int(which)]
        for row in range(max(0, int(y0 - reach)), min(rows, int(y0 + reach) + 1)):
            for column in range(max(0, int(x0 - reach)), min(columns, int(x0 + reach) + 1)):
                px, py = column - x0, row - y0
                u, v = (px * c + py * s) / (length / 2), -px * s + py * c
                if abs(u) > 1.15:
                    continue
                v = (v - bend * length * (u * u - .3)) / (width / 2)
                if abs(v) > 1:
                    continue
                at = (v * .5 + .5) * (lines.shape[0] - 1)
                j = int(at)
                bristle = lines[j] + (lines[min(j + 1, lines.shape[0] - 1)] - lines[j]) * (at - j)
                # Each bristle starts and runs out at its own place.
                end = 1.02 - .38 * (1 - bristle) - .12 * v * v
                a = min(max((end - abs(u)) * 7, 0), 1) * min((1 - abs(v)) * width * .45, 1.)
                if u > 0:
                    a *= 1 - .5 * u * (1 - bristle)
                a *= opaque * (.55 + .45 * bristle)
                if a <= .004:
                    continue
                for k in range(4):
                    canvas[row, column, k] += (strokes[i, 8 + k] - canvas[row, column, k]) * a
                thick = (bristle - .5) * load + .22 * load * v * v
                height[row, column] += (thick - height[row, column]) * a


def paint(picture, seed, brushes, swirl, accuracy=.06, detail=None, jitter=.05, thickness=1.):
    """Paints a picture (with premultiplied alpha). `swirl` is the direction of
    strokes where the picture has none, and where `detail` is low, smaller brushes
    aren't used."""
    rng = np.random.default_rng(seed)
    shape = picture.shape[:2]
    canvas = np.zeros_like(picture, np.float32)
    canvas[:] = blur(picture, brushes[0])
    height = np.zeros(shape, np.float32)
    # Rows of bristles, in clumps.
    bristles = np.stack([np.clip(.55 + .6 * ndimage.gaussian_filter1d(rng.standard_normal(48), 1.) * rng.uniform(.6, 1.2), 0, 1)
                         for _ in range(60)]).astype(np.float32)
    broad = np.stack([ndimage.gaussian_filter1d(row, 2.4) for row in bristles])
    if detail is None:
        detail = np.ones(shape)

    for level, size in enumerate(brushes):
        reference = blur(picture, size * .28)
        light = reference[..., :3] @ [.3, .5, .2] + reference[..., 3] * .4 + reference[..., 0] * .2
        gx, gy = ndimage.sobel(light, 1), ndimage.sobel(light, 0)
        spread = max(size * .55, 2)
        xx, yy, xy = (ndimage.gaussian_filter(a, spread) for a in (gx * gx, gy * gy, gx * gy))
        angle = .5 * np.arctan2(2 * xy, xx - yy) + np.pi / 2
        strength = np.sqrt((xx - yy)**2 + 4 * xy**2)
        sure = smoothstep(.0002, .004, strength)
        # Average the two directions as doubled angles, since a stroke has no front.
        angle = .5 * np.arctan2(sure * np.sin(2 * angle) + (1 - sure) * np.sin(2 * swirl),
                                sure * np.cos(2 * angle) + (1 - sure) * np.cos(2 * swirl))

        gap = size * (.42 if level == 0 else .5)
        ys, xs = np.mgrid[0:shape[0] + gap:gap, 0:shape[1] + gap:gap]
        xs = (xs + rng.uniform(-.6, .6, xs.shape) * gap).ravel()
        ys = (ys + rng.uniform(-.6, .6, ys.shape) * gap).ravel()
        iy, ix = np.clip(ys.astype(int), 0, shape[0] - 1), np.clip(xs.astype(int), 0, shape[1] - 1)
        if level:
            off = ndimage.gaussian_filter(np.abs(canvas - reference).sum(-1), size * .3)
            wanted = off[iy, ix] > accuracy * (1 + rng.random(len(ix)))
            wanted &= detail[iy, ix] > level / len(brushes) - .02 + rng.uniform(0, .12, len(ix))
            xs, ys, ix, iy = xs[wanted], ys[wanted], ix[wanted], iy[wanted]
        n = len(xs)
        color = reference[iy, ix].copy()
        alpha = color[:, 3:4]
        # Off in brightness together, and in each color a little by itself.
        loose = jitter * (1 if level < len(brushes) - 1 else .6)
        color[:, :3] *= 1 + rng.normal(0, loose * 1.1, (n, 1))
        color[:, :3] += rng.normal(0, loose * .75, (n, 3)) * alpha
        color[:, :3] = np.clip(color[:, :3], 0, alpha)
        length = size * rng.uniform(2.2, 4.8, n) * (1 - .35 * (level == len(brushes) - 1))
        strokes = np.column_stack([
            xs, ys, angle[iy, ix] + rng.normal(0, .10, n), length, size * rng.uniform(.75, 1.25, n),
            rng.normal(0, .035, n), rng.uniform(.8, 1, n), rng.integers(0, len(bristles), n), color])
        order = rng.permutation(n)
        lay(canvas, height, strokes[order].astype(np.float64), broad if size > 20 else bristles, thickness * min(1., .5 + size / 60))

    return light_up(canvas, height, seed)


def light_up(canvas, height, seed):
    """Light from the upper left, across the ridges of the paint and the weave of
    the canvas under it."""
    shape = height.shape
    rng = np.random.default_rng(seed + 99)
    y, x = np.mgrid[0:shape[0], 0:shape[1]]
    weave = np.sin(x * np.pi / 2.2) * np.sin(y * np.pi / 2.2) * .02 + ndimage.gaussian_filter(rng.standard_normal(shape), .7) * .02
    ridge = ndimage.gaussian_filter(height, .8) + weave
    slope = ndimage.sobel(ridge, 1) + ndimage.sobel(ridge, 0)
    shade = np.clip(slope * .085, -.16, .2)[..., None]
    out = canvas.copy()
    alpha = out[..., 3:4]
    out[..., :3] = np.clip(out[..., :3] * (1 + shade) + np.maximum(shade, 0) * .22 * alpha, 0, alpha)
    return out


def run(canvas, seed, starts, lengths, widths):
    """Wet paint running down, each run in the color of where it starts. It gets
    thinner as it goes, and ends in a bead."""
    rng = np.random.default_rng(seed)
    height, width = canvas.shape[:2]
    for (x, y), length, w in zip(starts, lengths, widths):
        xi, yi = int(np.clip(x, 0, width - 1)), int(np.clip(y, 0, height - 1))
        color = canvas[max(yi - 6, 0):yi + 6, max(xi - 4, 0):xi + 4].reshape(-1, 4).mean(0)
        if color[3] < .4:
            continue
        color = color[:3] / color[3]
        color = np.clip(color * 1.12 + .02, 0, 1)
        wander = ndimage.gaussian_filter1d(rng.standard_normal(int(length) + 40), 26) * 9
        for i in range(int(length)):
            row = yi + i
            if row >= height:
                break
            t = i / length
            half = w * (.55 - .28 * t)
            left = length - i  # to the end, where there's a bead
            if left < w * 2.6:
                bead = math.sqrt(max(0, 1 - ((left - w * 1.05) / (w * 1.05))**2)) if left < w * 2.1 else 0
                half = max(half * min(1, left / w), w * .72 * bead)
            center = x + wander[i]
            a, b = max(int(center - half - 2), 0), min(int(center + half + 3), width)
            if b <= a:
                continue
            across = np.arange(a, b) - center
            cover = np.clip(half - np.abs(across) + .5, 0, 1)[:, None] * min(1, .35 + i / 24)
            shine = np.exp(-((across + half * .35) / (half * .3 + .4))**2)[:, None] * .20
            part = canvas[row, a:b]
            part[:, :3] += (np.clip(color + shine, 0, 1) - part[:, :3]) * cover
            part[:, 3:] += (1 - part[:, 3:]) * cover


def shafts(light, center, reach=.45, steps=60):
    """Light streaming out from a point, past whatever's in its way."""
    height, width = light.shape[:2]
    y, x = np.mgrid[0:height, 0:width].astype(np.float32)
    total, weight = np.zeros_like(light), 0
    for i in range(steps):
        k, w = 1 - reach * i / steps, .965**i
        at = [center[1] + (y - center[1]) * k, center[0] + (x - center[0]) * k]
        for channel in range(3):
            total[..., channel] += ndimage.map_coordinates(light[..., channel], at, order=1, mode="nearest") * w
        weight += w
    return total / weight


def expose(color):
    """Light as it'd be in a photograph: bright things roll off instead of clipping,
    shadows are cool, and what's lit is warm."""
    color = 1 - np.exp(-np.maximum(color, 0) * 1.55)
    grey = (color @ [.3, .55, .15])[..., None]
    color = grey + (color - grey) * 1.22
    color += (1 - smoothstep(0, .4, grey)) * np.array([-.004, .008, .030]) + smoothstep(.35, 1, grey) * np.array([.03, .008, -.03])
    color = np.clip(color, 0, 1)
    return color * .8 + color * color * (3 - 2 * color) * .2


def paint_city(near, night=False):
    width, height = CITY
    solids, lights, atlas = scene.City().build()
    nodes, order = scene.bounds(solids)
    traced, depth, sign = scene.trace_city(solids, nodes, order, lights, atlas, width * 2, height * 2, near, 0. if near else scene.NEAR, night)
    traced = traced.reshape(height, 2, width, 2, 4).mean((1, 3))
    color, alpha = traced[..., :3], traced[..., 3:]

    # Glow around anything bright.
    bright = np.maximum(color - .85, 0)
    glow = sum(blur(bright, size) * k for size, k in ((5, .5), (18, .45), (60, .4), (170, .22)))
    if night:
        # It's raining, so everything's wet, and light runs down whatever it's on.
        on_wall = (depth.reshape(height, 2, width, 2) < 1e8).mean((1, 3))[..., None]
        wet = ndimage.gaussian_filter(np.roll(np.maximum(color - .55, 0) * on_wall, 70, 0), (80, 2.5, 0)) * (.55 + .9 * noise((height, width), 26, 44, 2))[..., None]
        glow = glow * 1.35 + wet * .8
    color = color + glow * (alpha if near else 1)
    if not near:
        # The sun, through the haze.
        open_sky = blur((depth.reshape(height, 2, width, 2) > 1e8).mean((1, 3)).astype(np.float32), 2)[..., None] * color
        sun = ((scene.VANISH[0] + scene.SUN_AT[0]) * width / 4, scene.VANISH[1] * height / 4 - scene.SUN_AT[1] * width / 4)
        y, x = np.mgrid[0:height // 4, 0:width // 4]
        close = np.exp(-(np.hypot(x - sun[0], y - sun[1]) / (width / 4 * .17))**2)[..., None]
        beams = shafts(open_sky[::4, ::4] * close, sun, .8)
        beams = np.stack([ndimage.zoom(blur(beams[..., i], 1), 4, order=1) for i in range(3)], -1)
        color = color + beams * (np.array([.5, .8, .95]) * .16 if night else np.array([1.15, .85, .6]) * .34)
        if night:
            # The moon glows: into the sky around it, and past the edges of what's in
            # front of it. That's what makes it look lit, more than how bright it is.
            y, x = np.mgrid[0:height, 0:width]
            moon = np.hypot(x - sun[0] * 4, y - sun[1] * 4) < scene.SUN_RADIUS * width
            moon = open_sky * moon[..., None]
            # Mostly not onto the moon itself, which stays fairly dark.
            beside = 1 - .75 * np.minimum(moon.max(-1, keepdims=True) * 3, 1)
            color = color + beside * sum(blur(moon, size) * k for size, k in ((10, .10), (38, .20), (110, .30), (260, .34))) * np.array([.72, 1., 1.08])
    # A sign that's brighter than others lights up the air around it too, even past the
    # edge of what it's on.
    sign = sign.reshape(height, 2, width, 2).mean((1, 3))
    lamp = color * np.maximum(sign - 1, 0)[..., None]
    halo = sum(blur(lamp, size) * k for size, k in ((9, .14), (30, .34), (85, .75)))
    color = expose(color + halo)
    picture = np.concatenate([color * alpha, alpha], -1).astype(np.float64)
    if near:
        beyond = 1 - np.exp(-halo * 1.55)
        picture += np.concatenate([beyond, beyond.max(-1, keepdims=True)], -1) * (1 - alpha)
    if RAW:
        return picture

    y, x = np.mgrid[0:height, 0:width] / width
    from_sun = (x - scene.VANISH[0] - scene.SUN_AT[0], y - scene.VANISH[1] * height / width + scene.SUN_AT[1])
    # In the sky, strokes go around the sun. On everything else they go up and down.
    around = np.arctan2(from_sun[1], from_sun[0]) + np.pi / 2 + (noise((height, width), 500, 40, 2) - .5) * .9
    is_sky = blur((depth[::2, ::2] > 1e8).astype(float), 6)
    swirl = np.where(is_sky > .5, around, np.pi / 2)
    detail = np.where(is_sky > .8, .62, 1.)
    if near:
        # Loose where the words go.
        detail = 1 - .36 * (1 - smoothstep(.34, .44, x))
    # The smallest brush is only for signs, so that they can be read.
    detail = np.where(blur(sign, 1.5) > .3, 1.2, detail * .83)
    return paint(picture, 5 + near, (96, 48, 25, 13, 7.4, 4.3, 2.1), swirl, accuracy=.08, detail=detail, jitter=.042, thickness=1.15)


def paint_traffic():
    width, height = SPRITE
    sheet = np.zeros((height * len(TRAFFIC), width * len(VIEWS), 4), np.float32)
    for row, (kind, body, trim) in enumerate(TRAFFIC):
        for column, look in enumerate(VIEWS):
            picture = np.clip(scene.trace_quibble(width, height, kind, scene.quibble_colors(body, trim),
                                                  tuple(map(float, look)), 68., (.5, .56)), 0, 1).astype(np.float64)
            # The sun's behind them, so all but their lights are in shade.
            picture[..., :3] *= .62 + .38 * smoothstep(.8, .97, picture[..., :3].max(-1, keepdims=True))
            if not RAW:
                swirl = np.zeros((height, width))
                picture = paint(picture, 200 + row * 10 + column, (20, 10, 5.5, 3.2), swirl, accuracy=.06, jitter=.035, thickness=.5)
            sheet[row * height:(row + 1) * height, column * width:(column + 1) * width] = picture
    return sheet


def to_image(canvas):
    alpha = np.clip(canvas[..., 3:4], 0, 1)
    color = np.where(alpha > .003, canvas[..., :3] / np.maximum(alpha, .003), 0)
    if alpha.min() > .97:
        return Image.fromarray((np.clip(canvas[..., :3], 0, 1) * 255 + .5).astype(np.uint8))
    return Image.fromarray((np.concatenate([np.clip(color, 0, 1), alpha], -1) * 255 + .5).astype(np.uint8), "RGBA")


def paint_edge():
    """The bottom of the picture, as a mask: ragged strokes, and paint running out of
    them. For phones, where there's text below it."""
    width, height = 1600, 440
    rng = np.random.default_rng(90)
    canvas = np.zeros((height, width, 4), np.float32)
    canvas[:60] = 1
    bristles = np.stack([np.clip(.55 + .8 * ndimage.gaussian_filter1d(rng.standard_normal(48), 1.3), 0, 1) for _ in range(20)]).astype(np.float32)
    strokes = [[x + rng.uniform(-20, 20), rng.uniform(20, 95), np.pi / 2 + rng.normal(0, .12), rng.uniform(80, 190), rng.uniform(26, 60),
                rng.normal(0, .03), 1, rng.integers(20), 1, 1, 1, 1] for x in range(-20, width + 20, 9)]
    lay(canvas, np.zeros((height, width), np.float32), np.array(strokes, np.float64), bristles, 0.)
    xs = np.linspace(20, width - 20, 40) + rng.uniform(-18, 18, 40)
    run(canvas, 91, [(x, 70) for x in xs], 50 + 310 * rng.random(40)**2, rng.uniform(5, 13, 40))
    canvas[..., :3] = canvas[..., 3:4]
    return canvas


def draw_card(city, near, out):
    """What Twitter and the like show, from the finished art. Give it a new name after
    changing it, here and on the page, because they keep an image for as long as its
    address is the same."""
    card = city.convert("RGBA")
    card.alpha_composite(near.convert("RGBA"))
    card = card.crop((620, 40, 2880, 40 + round(2260 * 630 / 1200))).resize((1200, 630), Image.LANCZOS)
    card.convert("RGB").save(out / "card@2x.jpg", quality=88, subsampling=0)


ART = {
    "city": lambda: paint_city(False),
    "near": lambda: paint_city(True),
    "city-night": lambda: paint_city(False, True),
    "near-night": lambda: paint_city(True, True),
    "traffic": paint_traffic,
    "edge": paint_edge,
}
RAW = False


def main():
    global RAW
    parser = argparse.ArgumentParser(description="Paints the art for /crying.")
    parser.add_argument("names", nargs="*", help=" or ".join(ART))
    parser.add_argument("--out", type=Path, default=OUT_DIR)
    parser.add_argument("--raw", action="store_true", help="don't paint it, to see the scene")
    args = parser.parse_args()
    RAW = args.raw
    args.out.mkdir(parents=True, exist_ok=True)
    finished = {}
    for name in args.names or ART:
        image = to_image(ART[name]())
        if name in ("city", "near"):
            finished[name] = image
        for suffix, width in SIZES[name.removesuffix("-night")]:
            version = image.resize((width, round(width * image.height / image.width)), Image.LANCZOS)
            # Slow to make, but a good deal smaller.
            version.save(args.out / f"{name}{suffix}.avif", quality=50, speed=2)
            version.save(args.out / f"{name}{suffix}.webp", quality=72, alpha_quality=80, method=6)
            for kind in ("webp", "avif"):
                path = args.out / f"{name}{suffix}.{kind}"
                print(f"{path.name}: {path.stat().st_size // 1024} KB", flush=True)
    if not args.raw and len(finished) == 2:
        draw_card(finished["city"], finished["near"], args.out)


if __name__ == "__main__":
    main()
