#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10,<3.14"
# dependencies = ["numba", "numpy", "pillow", "scipy"]
# ///
"""
Paints the art for /lies (content/images/lies): B-25s in formation as a recruiting
poster would have it, and the same planes in the same places on a night over a burning
airfield. See docs/lies_art.md.

    uv run scripts/lies_art.py                    # all of it, in a couple of minutes
    uv run scripts/lies_art.py planes             # just some
    uv run scripts/lies_art.py --out tmp/lies     # elsewhere, to compare
    uv run scripts/lies_art.py --raw --out tmp/lies  # the scene, before it's painted

lies_scene.py renders the scene in 3D, and crying_art.py's brushes paint over it. It
makes, each as an AVIF, and a WebP for browsers without it:

    sky, sky-night        everything behind the planes (and a smaller size as -small)
    planes, planes-night  each plane, without its propellers, which the page turns
    smoke                 smoke, bursts, and flames
    wisps                 bits of cloud that go by
    card@2x.jpg           for Twitter and the like

It also prints PLANES and FIRES, which are where everything is, for the page's script.
Put them there after changing the formation. Everything random is seeded, so it paints
the same picture every time.
"""

import argparse
import json
import math
from pathlib import Path

import numpy as np
from PIL import Image

import lies_scene as scene
from crying_art import blur, expose, noise, paint, smoothstep, to_image

OUT_DIR = Path(__file__).resolve().parent.parent / "content/images/lies"

SIZE = (2880, 1800)
FOCAL = 1.1         # as a fraction of the picture's width
MIDDLE = (.5, .68)  # straight ahead, which is where the horizon is

# How wide each is when it's saved, as a fraction of how wide it's painted.
SIZES = {
    "sky": (("", .75), ("-small", .4445)),
    "planes": (("", .75),),
    "smoke": (("", .4),),
    "wisps": (("", .35),),
}

# The formation: where each is in the picture, how many meters away, and its roll and
# pitch. They're all headed the same way.
YAW = 214
PLANES = [
    (.675, .475, 56, -19, 1),
    (.880, .255, 82, -23, 1),
    (.560, .190, 106, -21, 2),
    (.755, .095, 152, -25, 1),
    (.925, .535, 132, -17, 0),
    (.485, .375, 220, -20, 1),
]
BURNING = 1  # which one's on fire

DAY = dict(
    sun=(.62, .46, -.64), sunlight=(3.3, 2.5, 1.5), top=(.010, .135, .36), between=(.20, .52, .62), horizon=(1.0, .80, .50), sea=(.004, .105, .165),
    bounce=(.36, .37, .33))
NIGHT = dict(
    sun=(-.50, .60, .62), sunlight=(.40, .58, .76), top=(.005, .010, .024), between=(.020, .024, .040), horizon=(.085, .052, .050), sea=(.003, .008, .014),
    bounce=(.46, .155, .050))

# What's burning on the island: how far to the right and ahead, in kilometers, and how
# brightly.
FIRES = np.array([(1.3, 12.4, 1.), (2.9, 13.4, 1.6), (4.3, 12.8, .9), (2.2, 14.6, .8), (3.6, 11.6, .6)])
RAW = False


def place(plane):
    x, y, far = plane[:3]
    return np.array([(x - MIDDLE[0]) / FOCAL * far, (MIDDLE[1] - y) * SIZE[1] / SIZE[0] / FOCAL * far, far])


def project(point):
    """Where something is, in fractions of the picture's width, and a meter's size."""
    k = FOCAL / point[2]
    return MIDDLE[0] + point[0] * k, MIDDLE[1] * SIZE[1] / SIZE[0] - point[1] * k, k


def puff(shape, x, y, size, seed):
    """A ball of smoke, uneven at its edge: how much of it there is, and its light."""
    yy, xx = np.mgrid[0:shape[0], 0:shape[1]]
    r = np.hypot(xx - x, yy - y) / size
    lumps = noise(shape, max(size * .7, 4), seed, 4)
    cover = smoothstep(.0, .5, 1.02 - r + (lumps - .5) * 1.1)
    light = np.clip(.55 + (lumps - .5) * .9 - (yy - y) / size * .35 + (xx - x) / size * .2, .1, 1.4)
    return cover, light, r, lumps


def add_puff(picture, x, y, size, seed, color, thick):
    """Smoke that's part of the sky, and so doesn't move."""
    height, width = picture.shape[:2]
    reach = int(size * 1.7)
    x0, x1, y0, y1 = max(int(x) - reach, 0), min(int(x) + reach, width), max(int(y) - reach, 0), min(int(y) + reach, height)
    if x1 - x0 < 4 or y1 - y0 < 4:
        return
    cover, light, _, _ = puff((y1 - y0, x1 - x0), x - x0, y - y0, size, seed)
    cover = (cover * thick)[..., None]
    picture[y0:y1, x0:x1] = picture[y0:y1, x0:x1] * (1 - cover) + np.array(color) * light[..., None] * cover


def paint_sky(night):
    width, height = SIZE
    mood = NIGHT if night else DAY
    sun = np.array(mood["sun"]) / np.linalg.norm(mood["sun"])
    colors = [np.array(mood[k], float) for k in ("sunlight", "top", "between", "horizon", "sea")]
    half = blur(scene.background(width // 2, height // 2, FOCAL, np.array(MIDDLE), sun, *colors, FIRES, night), 1.1)
    picture = np.stack([np.asarray(Image.fromarray(half[..., i].astype(np.float32)).resize(SIZE, Image.BICUBIC)) for i in range(3)], -1).astype(np.float64)
    if night:
        rng = np.random.default_rng(22)
        for x, z, bright in FIRES:
            sx, sy, _ = project(np.array([x, -1.5, z]))
            for i in range(26):
                t = i / 26
                color = np.array([.035, .026, .026]) * (1 - t * .3) + np.array([.42, .12, .03]) * bright * math.exp(-t * 7)
                add_puff(picture, sx * width + t * 190 + rng.normal(0, 8), sy * width - 10 - t * 300, 12 + t * 62, 300 + i, color, .75 - .55 * t)
        # What's left of flak from before.
        for i in range(26):
            add_puff(picture, rng.uniform(.42, 1) * width, rng.uniform(.03, .66) * height, rng.uniform(10, 34), 400 + i, (.030, .027, .030), .8)
    bright = np.maximum(picture - .8, 0)
    picture = expose((picture + sum(blur(bright, size) * k for size, k in ((6, .35), (24, .35), (90, .35)))) * (1.25 if night else 1.))
    picture = np.concatenate([picture, np.ones((height, width, 1))], -1)
    if RAW:
        return picture
    y, x = np.mgrid[0:height, 0:width] / np.array([height, width])[:, None, None]
    swirl = np.where(y < MIDDLE[1], -.35 + (noise((height, width), 700, 41, 2) - .5) * 1.5, 0.)
    # Loose where the words go.
    detail = np.where(y > .60, .9, np.where(x < .42, .66, .75))
    return paint(picture, 22, (96, 48, 25, 13, 7.4, 4.3), swirl, accuracy=.045 if night else .055, detail=detail, jitter=.018 if night else .034, thickness=1.25)


def paint_planes(night):
    """Each plane below the last, on one sheet. Also returns where they all are."""
    width, height = SIZE
    mood = NIGHT if night else DAY
    sun = np.array(mood["sun"]) / np.linalg.norm(mood["sun"])
    corners, normals, kinds = scene.b25()
    nodes, boxes, order = scene.bounds(corners)
    light = np.array([sun, mood["sunlight"], mood["top"], mood["horizon"], mood["bounce"]], float)
    light[2] *= 2.2 if night else 1.7
    ahead = scene.rotation(YAW, 0, 0) @ np.array([0, 0, 1.])
    sprites, numbers = [], []
    for i, plane in enumerate(PLANES):
        turn, at = scene.rotation(YAW, plane[4], plane[3]), place(plane)
        lamps = []
        if night:
            # Shells bursting near it, a searchlight that's found the first, and fire.
            lamps = [(-8, -5, 9, 3.6, 1.45, .42, 7), (11, 5, 3, 1.9, .76, .22, 7)]
            if i == 0:
                lamps.append((5, -9, 12, 3.0, 3.6, 3.9, 9))
            if i == BURNING:
                lamps.append((2.92, .9, -.6, 9, 3.1, .6, 2.2))
        # Only the part of the picture that it's in, which is the same for both.
        edge = np.array([project(turn @ p + at)[:2] for p in corners[::7, 0]]) * width
        x0, y0 = np.floor(edge.min(0) - 10).astype(int)
        x1, y1 = np.ceil(edge.max(0) + 10).astype(int)
        window = np.array([x0, y0, x1 - x0, y1 - y0])
        traced = scene.trace(window, width, height, corners, normals, kinds, nodes, boxes, order, turn, at, FOCAL, np.array(MIDDLE), light, np.array(lamps, float).reshape(-1, 7), 3)
        haze = 1 - math.exp(-plane[2] / (900 if night else 1100))
        alpha = traced[..., 3:]
        color = traced[..., :3] * (1 - haze) + np.array(mood["horizon"]) * haze * alpha
        color = expose(color / np.maximum(alpha, .01) * (1.25 if night else 1.)) * alpha
        picture = np.concatenate([color, alpha], -1)
        if not RAW:
            picture = paint(picture, 50 + i, (16, 8, 4.3, 2.3), np.zeros(picture.shape[:2]), accuracy=.045, jitter=.018 if night else .03, thickness=.7)
        sprites.append(picture)

        middle = project(at)
        props = []
        for side in (-1, 1):  # the farther one first
            hub = np.array([scene.PROP_AT[0] * side, *scene.PROP_AT[1:]])
            center = project(turn @ hub + at)
            tips = [project(turn @ (hub + np.array(tip) * scene.PROP_RADIUS) + at) for tip in ((1, 0, 0), (0, 1, 0))]
            props.append([round(v, 5) for v in (center[0] - middle[0], center[1] - middle[1], tips[0][0] - center[0], tips[0][1] - center[1], tips[1][0] - center[0], tips[1][1] - center[1])])
        numbers.append(dict(x=round(middle[0], 4), y=round(middle[1], 4), far=plane[2], left=round(x0 / width - middle[0], 5), top=round(y0 / width - middle[1], 5),
                            width=round((x1 - x0) / width, 5), height=round((y1 - y0) / width, 5), props=props))
        if i == BURNING:
            engine = turn @ np.array([scene.PROP_AT[0], .45, .6]) + at
            numbers[-1]["fire"] = [round(float(v), 3) for v in (*engine, *-ahead)]
    sheet = np.zeros((sum(s.shape[0] for s in sprites), max(s.shape[1] for s in sprites), 4))
    y = 0
    for sprite, where in zip(sprites, numbers):
        sheet[y:y + sprite.shape[0], :sprite.shape[1]] = sprite
        where["sheet"] = round(y / width, 5)  # how far down it is, in the same units
        y += sprite.shape[0]
    return sheet, numbers


def paint_smoke():
    """A row of smoke, and a row of what's burning in it: two bursts and two flames."""
    cell = 300
    sheet = np.zeros((cell * 2, cell * 4, 4))
    for i in range(8):
        cover, light, r, lumps = puff((cell, cell), cell / 2, cell / 2, cell * .33, 700 + i)
        edge = smoothstep(1.5, 1.2, r)
        if i < 4:
            color, alpha = np.array([.105, .092, .100]) * light[..., None], cover * edge * .94
        else:
            heat = smoothstep(.1, .9, (1.2 if i < 6 else 1.05) - r * 1.25 + (lumps - .5) * (2.2 if i < 6 else 1.5)) * edge
            color = np.stack([np.minimum(heat * 1.9, 1), heat**1.5 * .84, heat**3.4 * .55], -1)
            alpha = np.minimum(heat * 1.6, 1)
        picture = np.concatenate([np.clip(color, 0, 1) * alpha[..., None], alpha[..., None]], -1)
        if not RAW:
            picture = paint(picture, 720 + i, (24, 12, 6.5, 3.6), noise((cell, cell), 90, 740 + i) * np.pi, accuracy=.05, jitter=.02, thickness=.7)
        sheet[i // 4 * cell:(i // 4 + 1) * cell, i % 4 * cell:(i % 4 + 1) * cell] = picture
    return sheet


def paint_wisps():
    """Bits of cloud, for the page to move past the planes."""
    width, height = 1100, 340
    sheet = np.zeros((height * 3, width, 4))
    y, x = np.mgrid[0:height, 0:width].astype(float)
    for i in range(3):
        lumps, fine = noise((height, width), 170, 800 + i, 4), noise((height, width), 60, 810 + i, 3)
        r = np.hypot((x - width / 2) / (width * .44), (y - height * .55) / (height * .36))
        thick = smoothstep(.0, .75, 1 - r + (lumps - .5) * 1.0 + (fine - .5) * .25) * smoothstep(1.35, 1., r)
        light = np.clip(.80 + (lumps - .5) * .35 - (y / height - .5) * .45, 0, 1)
        color = np.array([.62, .70, .74]) * (1 - light[..., None]) + np.array([1., .95, .84]) * light[..., None]
        picture = np.concatenate([color * thick[..., None], thick[..., None]], -1) * .92
        if not RAW:
            picture = paint(picture, 820 + i, (48, 25, 13, 7.4), (noise((height, width), 300, 830 + i) - .5) * 1.2, accuracy=.05, jitter=.02, thickness=.9)
        sheet[i * height:(i + 1) * height] = picture
    return sheet


def draw_card(sky, planes, numbers, out):
    """What Twitter and the like show. Give it a new name after changing it, here and on
    the page, because they keep an image for as long as its address is the same."""
    width = SIZE[0]
    card = sky.convert("RGBA")
    for plane in sorted(numbers, key=lambda plane: -plane["far"]):
        left, top, w, h, y = (round(v * width) for v in (plane["x"] + plane["left"], plane["y"] + plane["top"], plane["width"], plane["height"], plane["sheet"]))
        card.paste(planes.crop((0, y, w, y + h)), (left, top), planes.crop((0, y, w, y + h)))
    high = round(2360 * 630 / 1200)
    card.crop((520, 110, 2880, 110 + high)).resize((1200, 630), Image.LANCZOS).convert("RGB").save(out / "card@2x.jpg", quality=88, subsampling=0)


ART = ["sky", "sky-night", "planes", "planes-night", "smoke", "wisps"]


def main():
    global RAW
    parser = argparse.ArgumentParser(description="Paints the art for /lies.")
    parser.add_argument("names", nargs="*", help=" or ".join(ART))
    parser.add_argument("--out", type=Path, default=OUT_DIR)
    parser.add_argument("--raw", action="store_true", help="don't paint it, to see the scene")
    args = parser.parse_args()
    RAW = args.raw
    args.out.mkdir(parents=True, exist_ok=True)
    finished, numbers = {}, None
    for name in args.names or ART:
        night = name.endswith("-night")
        kind = name.removesuffix("-night")
        if kind == "sky":
            canvas = paint_sky(night)
        elif kind == "planes":
            canvas, numbers = paint_planes(night)
        else:
            canvas = {"smoke": paint_smoke, "wisps": paint_wisps}[kind]()
        image = finished[name] = to_image(canvas)
        for suffix, scale in SIZES[kind]:
            version = image.resize((round(image.width * scale), round(image.height * scale)), Image.LANCZOS)
            # Paint hides what's lost, so they can be compressed a lot.
            version.save(args.out / f"{name}{suffix}.avif", quality=42 if kind == "sky" else 45, speed=1)
            version.save(args.out / f"{name}{suffix}.webp", quality=72, alpha_quality=80, method=6)
            print(f"{name}{suffix}: {version.size}", *((args.out / f"{name}{suffix}.{k}").stat().st_size // 1024 for k in ("avif", "webp")), "KB", flush=True)
    if numbers:
        fires = [[round(v, 4) for v in project(np.array([x, -1.5, z]))[:2]] + [bright] for x, z, bright in FIRES.tolist()]
        print("const PLANES =", json.dumps(numbers))
        print("const FIRES =", json.dumps(fires))
    if not args.raw and "sky" in finished and "planes" in finished:
        draw_card(finished["sky"], finished["planes"], numbers, args.out)


if __name__ == "__main__":
    main()
