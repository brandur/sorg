"""
The 3D scene behind /crying, for crying_art.py to paint: a canyon of towers with
the sun at the end of it, and quibbles, which are what flying cars are called in
"Flow My Tears, the Policeman Said".

It's a small ray tracer. What makes the city look large is that everything on it is
small: floors, ledges, pipes, and signs, thousands of them, each with light and
shadow of its own. What makes it look deep is the haze between one block and the next.

Numba compiles it, which takes most of a minute the first time.
"""

import math
from pathlib import Path

import numpy as np
from numba import njit, prange
from PIL import Image, ImageDraw, ImageFont

# The camera hovers in the middle of the canyon at the origin, looking along z, with
# y up. One unit is a floor of a building, or about three meters. The same numbers are
# in pages/crying.tmpl.html, which flies traffic through the painting.
FOCAL = .72             # as a fraction of the picture's width
VANISH = (.63, .43)     # where the canyon ends, as fractions of its width and height
NEAR = 70               # towers closer than this are a layer of their own, in front of traffic

SUN_AT = (.012, .115)   # from the vanishing point, as fractions of the width; up is positive
SUN_RADIUS = .108

BOX, CYLINDER, SPHERE = 0, 1, 2

# What a surface is made of.
PUNCHED, GLASS, RIBBON, PANEL, PLAIN, SIGN, NEON, PARKED = range(8)

ROOT = Path(__file__).resolve().parent.parent
LATIN = ROOT / "content/fonts/league_gothic/latin.woff2"
JAPANESE = ROOT / "originals/crying/zen_maru_gothic.woff2"


def rgb(value):
    return tuple(int(value[i:i + 2], 16) / 255 for i in (1, 3, 5))


# What towers are made of, before there's any light on them: concrete, rust, slate,
# oxidized copper, and brick. The color in the picture is mostly from its light.
WALLS = [rgb(c) for c in ("#6f6a72", "#8a5a48", "#3f5a78", "#4f8580", "#7a3c48", "#a08466", "#46466e", "#2f6f86")]
WINDOWS = [rgb(c) for c in ("#ffb757", "#ffd08a", "#ff9a3c", "#ffe2b0", "#8fe6ff")]
# Parked quibbles, which are the same as those in TRAFFIC in crying_art.py.
PARKED_PAINT = [rgb(c) for c in ("#e09a1c", "#8a2238", "#3f6f5c", "#b8683a", "#8a8a62", "#d8d0c0", "#3a5a8a", "#8d929a")]
NEONS = [rgb(c) for c in ("#ff2f7d", "#23e0ee", "#ff6a1f", "#ffc02e", "#c04cff", "#ff3a3a")]

# Signs. The first few are for things in Dick's books, and the rest are businesses of
# the future (docs/crying_art.md says more about them). They're read downward, so leave out "ー", which would have to be turned.
# A new character has to be added to the font: see docs/crying_art.md.
SIGN_WORDS = [
    "TAVERNER", "UBIK", "POL", "QUIBBLES", "HEATHER HART",
    "わが涙",    # "my tears", from the book's title in Japanese
    "夢電機",    # Dream Electric
    "星雲重工",  # Nebula Heavy Industries
    None,        # an eye, instead of words
    "電脳薬局",  # Cyberbrain Pharmacy
    "月面銀行",  # Bank of the Moon
    "記憶屋",    # The Memory Shop
    None,
    "火星航空",  # Mars Airlines
    "量子酒場",  # Quantum Bar
    "人造羊",    # Artificial Sheep
    "未来交通",  # Future Transit
    "ネオン湯",  # Neon Baths
]
SIGN_WIDTH, SIGN_HEIGHT = 128, 512
SIGNS = len(SIGN_WORDS)
# The order they're put up in, so that none is next to another like it.
SIGN_ORDER = [1, 13, 10, 5, 16, 15, 7, 11, 8, 14, 6, 17, 2, 9, 3, 12, 4]


def signs():
    """A picture of every sign, side by side, each twice: brighter for the letters,
    and dim for what's behind them."""
    rng = np.random.default_rng(3)
    atlas = np.zeros((SIGN_HEIGHT, SIGN_WIDTH * SIGNS, 3))
    for i in range(SIGNS):
        image = Image.new("RGB", (SIGN_WIDTH, SIGN_HEIGHT))
        draw = ImageDraw.Draw(image)
        light, other = (NEONS[j] for j in rng.permutation(len(NEONS))[:2])
        light, other = (tuple(int(v * 255) for v in c) for c in (light, other))
        solid = rng.random() < .35
        ground = tuple(int(v * (.34 if solid else .10)) for v in other)
        ink = (255, 240, 214) if solid else light
        draw.rectangle((0, 0, SIGN_WIDTH, SIGN_HEIGHT), fill=ground)
        draw.rectangle((5, 5, SIGN_WIDTH - 6, SIGN_HEIGHT - 6), outline=ink, width=4)
        word = SIGN_WORDS[i]
        if word:
            step = (SIGN_HEIGHT - 40) / len(word)
            size, font = (min(step * 1.12, 150), LATIN) if word.isascii() else (min(step, 110), JAPANESE)
            font = ImageFont.truetype(str(font), int(size))
            for j, letter in enumerate(word):
                draw.text((SIGN_WIDTH / 2, 20 + step * (j + .5)), letter, font=font, fill=ink, anchor="mm")
        else:
            # They're watching.
            for y in range(70, SIGN_HEIGHT - 60, 125):
                draw.ellipse((18, y - 32, 110, y + 32), outline=ink, width=8)
                draw.ellipse((48, y - 16, 80, y + 16), fill=light)
        atlas[:, i * SIGN_WIDTH:(i + 1) * SIGN_WIDTH] = np.asarray(image) / 255
    return atlas


class City:
    """Every solid in the city, as rows of: kind, center, half size, what it's made
    of, its color, the color of its lights, a random number, and which sign it is."""

    def __init__(self, seed=11):
        self.rng = np.random.default_rng(seed)
        self.solids = []
        self.dealt = 0
        self.lights = []  # rows of: position, color, reach
        self.pads = []

    def add(self, kind, x0, x1, y0, y1, z0, z1, wall, surface=PLAIN, light=(1, 1, 1), which=0):
        self.solids.append((kind, (x0 + x1) / 2, (y0 + y1) / 2, (z0 + z1) / 2, abs(x1 - x0) / 2, abs(y1 - y0) / 2, abs(z1 - z0) / 2,
                            surface, *wall, *light, self.rng.random(), which))

    def shade(self, wall, amount):
        return tuple(min(c * amount, 1) for c in wall)

    def tower(self, side, inner, width, z0, z1, top, fine, base=-420, wall=None, surface=None, blade=.5):
        """A tower beside the canyon. `side` is -1 for the left. `fine` is how much
        there is on it, from 0 to 1, for less where it's too far away to see."""
        rng = self.rng
        wall = wall or WALLS[rng.integers(len(WALLS))]
        wall = self.shade(wall, rng.uniform(.75, 1.15))
        trim = self.shade(wall, rng.uniform(.5, .8) if rng.random() < .6 else 1.35)
        surface = int(rng.choice([PUNCHED, PUNCHED, GLASS, RIBBON, PANEL])) if surface is None else surface
        light = WINDOWS[rng.choice(5, p=[.34, .28, .2, .12, .06])]
        near, far = inner, inner + width
        steps = int(rng.integers(2, 6))
        heights = np.sort(rng.uniform(.45, .96, steps - 1)) if steps > 1 else []
        tops = [base + (top - base) * h for h in heights] + [top]
        for y1 in tops:
            if y1 - base < 5:
                continue
            a, b = sorted((side * near, side * far))
            self.add(BOX, a, b, base, y1, z0, z1, wall, surface, light)
            self.dress(side, near, far, max(base, -150), y1, z0, z1, wall, trim, light, fine)
            self.roof(a, b, y1, z0, z1, wall, trim, fine, y1 == top)
            base = y1
            cut = rng.uniform(.05, .2, 4) * max(min(far - near, z1 - z0) - 4, 0)
            near, far, z0, z1 = near + cut[0] * (rng.random() < .8), far - cut[1], z0 + cut[2], z1 - cut[3]
            if rng.random() < .3:
                surface = int(rng.choice([PUNCHED, GLASS, RIBBON, PANEL]))

        if rng.random() < blade:
            # Signs that stick out over the canyon, facing down it.
            y = min(top * .8, rng.uniform(5, 60))
            for _ in range(int(rng.integers(1, 4))):
                tall = rng.uniform(6, 21)
                y -= tall + rng.uniform(1, 16)
                self.sign(side, inner, z0 + rng.uniform(-3, 5), y, tall)

    def sign(self, side, wall_at, z, y, tall, wide=None, which=None, bright=1.):
        rng = self.rng
        wide = wide or tall * rng.uniform(.18, .27)
        if which is None:
            which = SIGN_ORDER[self.dealt % len(SIGN_ORDER)]
            self.dealt += 1
        a, b = sorted((side * (wall_at - .5), side * (wall_at - .5 - wide)))
        self.add(BOX, a, b, y, y + tall, z, z + .7, (.1, .1, .13), SIGN, (bright,) * 3, which)
        for at in (.15, .85):
            self.add(BOX, *sorted((side * wall_at, side * (wall_at - .7))), y + tall * at, y + tall * at + .25, z + .2, z + .5, (.2, .2, .22))
        color = self.atlas_color(which)
        self.lights.append(((a + b) / 2, y + tall / 2, z - 1.5, *(c * bright for c in color), tall))

    def atlas_color(self, which):
        if not hasattr(self, "atlas"):
            self.atlas = signs()
        part = self.atlas[:, which * SIGN_WIDTH:(which + 1) * SIGN_WIDTH].reshape(-1, 3)
        color = part[part.sum(1) > .8].mean(0)
        return tuple(color / color.max())

    def dress(self, side, near, far, y0, y1, z0, z1, wall, trim, light, fine, neon=.22):
        """Everything that sticks out of the two walls that can be seen: the one along
        the canyon, and the one that faces us."""
        rng = self.rng
        tall = y1 - y0
        if tall < 3:
            return

        def on_side(out, y, h, z, d, *rest):
            self.add(BOX, *sorted((side * (near + .1), side * (near - out))), y, y + h, z, z + d, *rest)

        def on_front(out, y, h, at, w, *rest):
            self.add(BOX, *sorted((side * at, side * (at + w))), y, y + h, z0 - out, z0 + .1, *rest)

        # Piers from top to bottom, evenly spaced.
        if rng.random() < .65:
            gap, thick, out = rng.uniform(3, 7), rng.uniform(.3, .8), rng.uniform(.25, .8)
            for z in np.arange(z0, z1, gap):
                on_side(out, y0, tall, z, thick, trim)
            for at in np.arange(near, far, gap):
                on_front(out, y0, tall, at, thick, trim)
        # Ledges all the way around.
        y = y1 - .8
        while y > y0:
            out, thick = rng.uniform(.4, 1.3), rng.uniform(.25, .7)
            self.add(BOX, *sorted((side * (near - out), side * (far + out))), y, y + thick, z0 - out, z1 + out, trim)
            y -= rng.uniform(5, 26) / max(fine, .4)
        # Bays, balconies, and machinery.
        for _ in range(int(tall * (z1 - z0) / 60 * fine)):
            kind, y, z = rng.random(), rng.uniform(y0, y1), rng.uniform(z0, z1 - 2)
            if kind < .25:
                h = min(rng.uniform(6, 30), y1 - y)
                on_side(rng.uniform(.6, 1.8), y, h, z, rng.uniform(1.6, 4), wall, int(rng.choice([PUNCHED, GLASS, RIBBON])), light)
            elif kind < .5:
                for i in range(int(rng.integers(2, 9))):
                    on_side(1.1, y + i, .16, z, 2.4, trim)
                    on_side(1.1, y + i + .16, .3, z, .1, trim)
            elif kind < .85:
                on_side(rng.uniform(.3, 1.2), y, rng.uniform(.5, 2.2), z, rng.uniform(.6, 2.6), self.shade(trim, rng.uniform(.6, 1.3)))
            else:
                r = rng.uniform(.15, .4)
                h = min(rng.uniform(10, 60), y1 - y)
                self.add(CYLINDER, side * (near - r) - r, side * (near - r) + r, y, y + h, z - r, z + r, self.shade(trim, .8))
        for _ in range(int(tall * (far - near) / 75 * fine)):
            kind, y, at = rng.random(), rng.uniform(y0, y1), rng.uniform(near, far - 2)
            if kind < .3:
                h = min(rng.uniform(6, 30), y1 - y)
                on_front(rng.uniform(.6, 1.8), y, h, at, rng.uniform(1.6, 4), wall, int(rng.choice([PUNCHED, GLASS, RIBBON])), light)
            elif kind < .5:
                for i in range(int(rng.integers(2, 9))):
                    on_front(1.1, y + i, .16, at, 2.4, trim)
            else:
                on_front(rng.uniform(.3, 1.2), y, rng.uniform(.5, 2.2), at, rng.uniform(.6, 2.6), self.shade(trim, rng.uniform(.6, 1.3)))
        # A tube of light up a corner.
        if rng.random() < neon * fine:
            color = NEONS[rng.integers(len(NEONS))]
            y = max(y0, y1 - rng.uniform(15, 60))
            on_side(.5, y, y1 - y - 1, z0 - .3, .28, (.1, .1, .1), NEON, color)
            for at in np.arange(y + 4, y1, 12):
                self.lights.append((side * (near - 1.2), at, z0 - 1, *(c * .6 for c in color), 5))

    def roof(self, a, b, y, z0, z1, wall, trim, fine, highest):
        rng = self.rng
        wide, deep = b - a, z1 - z0
        self.add(BOX, a - .2, b + .2, y, y + .7, z0 - .2, z0 + .2, trim)
        for x in (a, b):
            self.add(BOX, x - .2, x + .2, y, y + .7, z0, z1, trim)
        for _ in range(int((4 + wide * deep / 90) * fine)):
            x, z, h = rng.uniform(a + 1, b - 1), rng.uniform(z0 + 1, z1 - 1), rng.uniform(.8, 4)
            w = rng.uniform(.5, 2.4)
            kind = BOX if rng.random() < .6 else CYLINDER
            self.add(kind, x - w, x + w, y, y + h, z - w, z + w, self.shade(trim, rng.uniform(.7, 1.3)))
        if highest:
            x, z = (a + b) / 2, (z0 + z1) / 2
            for _ in range(int(rng.integers(1, 5))):
                mx, mz, h, r = x + rng.uniform(-.4, .4) * wide, z + rng.uniform(-.4, .4) * deep, rng.uniform(5, 26), rng.uniform(.1, .28)
                self.add(CYLINDER, mx - r, mx + r, y, y + h, mz - r, mz + r, (.2, .18, .22))
                for at in (.5, .75):
                    self.add(BOX, mx - h * .07, mx + h * .07, y + h * at, y + h * at + .15, mz - .1, mz + .1, (.2, .18, .22))

    def bridge(self, reach, y, z, tall, wall):
        """A walkway over the canyon, with a truss."""
        light = WINDOWS[1]
        self.add(BOX, -reach, reach, y, y + tall * .55, z, z + 3, wall, RIBBON, light)
        for at in (y - .35, y + tall * .55, y + tall):
            self.add(BOX, -reach, reach, at, at + .3, z - .3, z + 3.3, self.shade(wall, .7))
        for x in np.arange(-reach, reach, 2.2):
            self.add(BOX, x, x + .22, y - .3, y + tall, z - .25, z, self.shade(wall, .6))

    def platform(self, side, x, y, z, r):
        """Somewhere to land."""
        dark = (.24, .22, .27)
        self.add(CYLINDER, x - r, x + r, y, y + .5, z - r, z + r, (.42, .38, .40))
        self.add(CYLINDER, x - r * .8, x + r * .8, y - .9, y, z - r * .8, z + r * .8, dark)
        self.add(CYLINDER, x - r * .3, x + r * .3, y - 5, y - .9, z - r * .3, z + r * .3, dark)
        self.add(BOX, *sorted((x, side * (abs(x) + r * 2.2))), y - 1.4, y - .2, z - 1, z + 1, dark)
        for i in range(16):
            t = i / 16 * math.tau
            px, pz = x + math.cos(t) * r * .94, z + math.sin(t) * r * .94
            self.add(BOX, px - .1, px + .1, y + .5, y + .75, pz - .1, pz + .1, (.1, .1, .1), NEON, NEONS[2])
        self.lights.append((x, y + 3, z, 1., .5, .2, r))
        self.pads.append((x, y + .5, z, r))

    def park(self, rng, x, y, z, across):
        """A parked quibble, with its rotors folded back along its roof. It's as big as
        those that fly: half a unit to a meter. `across` is if it's seen from the side."""
        paint = self.shade(PARKED_PAINT[rng.choice(8, p=[.12, .17, .16, .12, .13, .11, .11, .08])], rng.uniform(.5, .85))
        van = rng.random() < .15
        ahead = 1 if rng.random() < .5 else -1

        def part(a0, a1, y0, y1, b0, b1, wall, surface=PARKED, light=(1, 1, 1)):
            a, b = sorted((a0 * ahead, a1 * ahead)), (b0, b1)
            (x0, x1), (z0, z1) = (a, b) if across else (b, a)
            self.add(BOX, x + x0, x + x1, y + y0, y + y1, z + z0, z + z1, wall, surface, light)

        dark = (.05, .05, .08)
        part(-1.18, 1.18, .14, .72 if van else .42, -.46, .46, paint)
        if not van:
            part(-.70, .38, .42, .62, -.38, .38, dark)
            part(-.62, .26, .62, .68, -.36, .36, self.shade(paint, 1.15))
        for at in (-.70, .70):
            part(at - .16, at + .16, 0, .30, -.48, .48, dark)
        for side in (-1, 1):
            top = .84 if van else .78
            part(-1.35, .10, top, top + .05, side * .44 - .05, side * .44 + .05, (.62, .60, .58))
        if rng.random() < .16:
            # About to leave.
            part(1.17, 1.22, .24, .36, -.42, .42, dark, NEON, (1., .86, .55))
            part(-1.22, -1.17, .24, .36, -.42, .42, dark, NEON, (1., .10, .08))

    def garage(self, rng, x0, x1, top, z0, z1, wall):
        """A building with a field of parked quibbles on its roof, low enough to be
        looked down on."""
        concrete, trim = (.27, .25, .29), self.shade(wall, .7)
        self.add(BOX, x0, x1, -420, top - .6, z0, z1, wall, RIBBON, WINDOWS[1])
        self.add(BOX, x0 - .5, x1 + .5, top - .6, top, z0 - .5, z1 + .5, concrete)
        for y in np.arange(top - 5, top - 60, -5):
            self.add(BOX, x0 - .4, x1 + .4, y, y + .4, z0 - .4, z1 + .4, trim)
        # A wall around it, with a light along the front.
        for a, b, c, d in ((x0 - .5, x1 + .5, z0 - .5, z0 - .3), (x0 - .5, x0 - .3, z0, z1), (x1 + .3, x1 + .5, z0, z1), (x0 - .5, x1 + .5, z1 + .3, z1 + .5)):
            self.add(BOX, a, b, top, top + .45, c, d, trim)
        self.add(BOX, x0 - .5, x1 + .5, top - .35, top - .15, z0 - .62, z0 - .5, trim, NEON, self.shade(NEONS[1], .5))

        # Somewhere to land, at the back, and rows of spaces in front of it.
        r = min((x1 - x0) * .24, 3.6)
        px, pz = x1 - r - 1, z1 - r - 1
        self.add(CYLINDER, px - r, px + r, top, top + .12, pz - r, pz + r, (.62, .56, .50))
        for i in range(18):
            t = i / 18 * math.tau
            a, b = px + math.cos(t) * r * .92, pz + math.sin(t) * r * .92
            self.add(BOX, a - .13, a + .13, top + .1, top + .3, b - .13, b + .13, (.1, .1, .1), NEON, NEONS[2])
        self.park(rng, px, top + .12, pz, True)
        columns = max(int((x1 - x0) / 3.6), 1)
        gap = (x1 - x0) / columns
        for column in range(columns):
            x = x0 + gap * (column + .5)
            for z in np.arange(z0 + 1.2, z1 - 1, 1.75):
                self.add(BOX, x - 1.35, x + 1.35, top, top + .03, z - .90, z - .83, (.95, .92, .80))
                if math.hypot(x - px, z - pz) < r + 1.6 or rng.random() < .2:
                    continue
                self.park(rng, x + rng.uniform(-.12, .12), top, z, True)
        for x in np.arange(x0 + gap, x1 - 1, gap):
            for z in np.arange(z0 + 4, z1, 9):
                self.add(BOX, x - .06, x + .06, top, top + 3, z - .06, z + .06, (.3, .3, .32))
                self.add(BOX, x - .5, x + .5, top + 3, top + 3.12, z - .12, z + .12, (.3, .3, .3), NEON, (1., .85, .55))
                self.lights.append((x, top + 2.8, z, 1., .78, .48, 2.2))

    def parking(self):
        """Last, and with random numbers of its own, so that all the rest stays as it is."""
        rng = np.random.default_rng(22)
        self.garage(rng, -2.5, 12.5, -39, 90, 119, WALLS[6])
        self.garage(rng, -15, -5, -57, 124, 152, WALLS[1])
        self.garage(rng, 4, 20, -72, 178, 214, WALLS[3])
        self.garage(rng, -26, -8, -84, 236, 280, WALLS[4])
        for x, y, z, r in self.pads:
            self.park(rng, x - r * .3, y, z - r * .35, True)
            self.park(rng, x + r * .3, y, z + r * .3, True)

    def build(self):
        rng = self.rng
        # In front of traffic: a wide dark one for the words to go on, and one to frame
        # the other side.
        for x0, x1, z0, wall, surface in ((-17.5, -15, 57, 2, RIBBON), (-27, -17.5, 53, 6, PUNCHED), (-40, -27, 50, 2, PUNCHED), (-75, -40, 46, 6, PUNCHED)):
            self.add(BOX, x0, x1, -60, 60, z0, 66, WALLS[wall], surface, WINDOWS[0])
            self.dress(-1, -x1, -x0, -40, 40, z0, 66, WALLS[wall], self.shade(WALLS[wall], .8), WINDOWS[0], 1., 0)
        for x0, x1, z0, wall, surface in ((17.5, 20.5, 55, 4, PUNCHED), (20.5, 60, 49, 1, RIBBON)):
            self.add(BOX, x0, x1, -60, 60, z0, 66, WALLS[wall], surface, WINDOWS[0])
            self.dress(1, x0, x1, -40, 40, z0, 66, WALLS[wall], self.shade(WALLS[wall], .7), WINDOWS[0], 1., 0)
        self.sign(1, 17.6, 54, 3, 14, 2.5, 0)
        self.sign(1, 17.6, 56, -17, 11, 2.7, 9, 1.6)

        # Block after block, in rows out from the canyon. It opens up toward the sun.
        z = 92
        for block in range(13):
            depth = 44 + block * 13
            fine = max(0., 1.05 - block * .13)
            for side in (-1, 1):
                at = z
                while at < z + depth - 8:
                    # Along the canyon, several narrow ones to a block.
                    deep = min(rng.uniform(12, 26) + block * 3, z + depth - at)
                    inner = 18 + block * 12 + rng.uniform(-2, 5)
                    top = rng.uniform(4, 58) + at * rng.uniform(.03, .15) + (26 if block == 0 else 0)
                    self.tower(side, inner, rng.uniform(12, 24) + block * 2, at, at + deep - rng.uniform(.5, 3), top, fine, blade=.75 if block < 5 else .2)
                    at += deep
                outer = 18 + block * 12 + 26 + block * 2
                for row in range(4):
                    width = rng.uniform(18, 36) + block * 3
                    top = rng.uniform(30, 90) + z * rng.uniform(.10, .30) + row * 22
                    self.tower(side, outer, width, z + rng.uniform(0, 9), z + depth * rng.uniform(.6, .9), top, fine * .5, blade=0)
                    outer += width + rng.uniform(2, 10)
            for _ in range((1, 2, 1, 1, 2, 1, 0, 1, 0, 0, 0, 0, 0)[block]):
                self.bridge(26 + block * 14, rng.uniform(-55, 26 if block else 8), z + depth * rng.uniform(.1, .95), rng.uniform(2, 4), WALLS[rng.integers(len(WALLS))])
            if block < 5:
                side = -1 if block % 2 else 1
                r = rng.uniform(3.4, 5) + block * 1.2
                self.platform(side, side * (16 + block * 12 - r * .2), rng.uniform(-24, 12), z + depth * .3, r)
            # Lower ones that fill the bottom of the canyon.
            if block:
                reach = 14 + block * 12
                for _ in range(16 + block * 2):
                    side = 1 if rng.random() < .5 else -1
                    zz = z + rng.uniform(0, depth)
                    self.tower(side, rng.uniform(-6, reach - 6), rng.uniform(5, 13) + block, zz, zz + rng.uniform(5, 13) + block, rng.uniform(-150, -42) - block * 2, fine * .5, blade=0)
            z += depth + 13 + block * 2

        # Spires in front of the sun.
        for x, zz, top, r in ((-62, 1500, 300, 20), (74, 1700, 235, 26), (150, 1600, 350, 18), (-150, 1800, 260, 30)):
            wall = WALLS[4]
            for low, high, wide in ((-400, .45, 1), (.45, .66, .74), (.66, .82, .5), (.82, .92, .26), (.92, 1.25, .06)):
                self.add(CYLINDER, x - r * wide, x + r * wide, low if low < 0 else top * low, top * high, zz - r * wide, zz + r * wide, wall, RIBBON, WINDOWS[0])
                self.add(CYLINDER, x - r * wide * 1.15, x + r * wide * 1.15, top * high - 3, top * high, zz - r * wide * 1.15, zz + r * wide * 1.15, wall)
        self.parking()
        self.atlas_color(0)
        return np.array(self.solids, np.float64), np.array(self.lights, np.float64), self.atlas


def bounds(solids):
    """A tree of boxes around the solids, so that a ray only tries those it's near.
    Rows are: low corner, high corner, first child or solid, and how many solids."""
    low, high = solids[:, 1:4] - solids[:, 4:7], solids[:, 1:4] + solids[:, 4:7]
    middle = solids[:, 1:4]
    order = np.arange(len(solids))
    nodes = [None]
    stack = [(0, 0, len(solids))]
    while stack:
        node, start, end = stack.pop()
        some = order[start:end]
        box = [*low[some].min(0), *high[some].max(0)]
        if end - start <= 4:
            nodes[node] = (*box, start, end - start)
            continue
        axis = np.ptp(middle[some], 0).argmax()
        order[start:end] = some[np.argsort(middle[some, axis], kind="stable")]
        half = (start + end) // 2
        nodes[node] = (*box, len(nodes), 0)
        stack += [(len(nodes), start, half), (len(nodes) + 1, half, end)]
        nodes += [None, None]
    return np.array(nodes, np.float64), order


@njit(cache=True)
def hash2(a, b, c):
    v = math.sin(a * 127.1 + b * 311.7 + c * 74.7) * 43758.5453
    return v - math.floor(v)


@njit(cache=True)
def cloud(x, y, seed):
    """Smooth noise."""
    i, j = math.floor(x), math.floor(y)
    fx, fy = x - i, y - j
    fx, fy = fx * fx * (3 - 2 * fx), fy * fy * (3 - 2 * fy)
    a = hash2(i, j, seed) + (hash2(i + 1, j, seed) - hash2(i, j, seed)) * fx
    b = hash2(i, j + 1, seed) + (hash2(i + 1, j + 1, seed) - hash2(i, j + 1, seed)) * fx
    return a + (b - a) * fy


@njit(cache=True)
def step(a, b, x):
    t = min(max((x - a) / (b - a), 0.), 1.)
    return t * t * (3 - 2 * t)


@njit(cache=True)
def mix(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t)


@njit(cache=True)
def put(out, row, column, r, g, b, a):
    out[row, column, 0], out[row, column, 1], out[row, column, 2], out[row, column, 3] = r, g, b, a


@njit(cache=True)
def sky(dx, dy, night):
    """The color of the air at a place in the picture, from the sun and in widths.
    At night, there's a moon where the sun was."""
    far = math.sqrt((dx * .8)**2 + (dy * 1.05)**2)
    if night:
        c = mix((.095, .20, .27), (.036, .105, .18), step(.06, .26, far))
        c = mix(c, (.014, .036, .10), step(.2, .55, far))
        # Neon from the streets, on the underside of the haze.
        c = mix(c, (.17, .035, .18), .85 * step(.06, .30, -dy))
        return mix(c, (.05, .02, .10), .8 * step(.26, .56, -dy))
    c = mix((1.15, .80, .36), (1., .50, .24), step(.05, .24, far))
    c = mix(c, (.72, .27, .27), step(.18, .42, far))
    c = mix(c, (.27, .20, .38), step(.34, .72, far))
    if dy > 0:
        c = mix(c, (.10, .33, .44), .8 * step(.12, .42, dy))
    else:
        c = mix(c, (.40, .13, .22), .8 * step(.10, .34, -dy))
        c = mix(c, (.10, .10, .22), .75 * step(.26, .56, -dy))
    return c


@njit(cache=True, fastmath=True)
def trace(solids, nodes, order, ox, oy, oz, dx, dy, dz, longest, near_only, start, any_hit):
    """What a ray hits first: how far away it is, which solid, and its normal."""
    dx = dx if abs(dx) > 1e-9 else 1e-9
    dy = dy if abs(dy) > 1e-9 else 1e-9
    dz = dz if abs(dz) > 1e-9 else 1e-9
    ix, iy, iz = 1 / dx, 1 / dy, 1 / dz
    best, which, nx, ny, nz = longest, -1, 0., 0., 0.
    stack = np.empty(64, np.int64)
    stack[0], top = 0, 1
    while top:
        top -= 1
        n = nodes[stack[top]]
        a, b = (n[0] - ox) * ix, (n[3] - ox) * ix
        t0, t1 = min(a, b), max(a, b)
        a, b = (n[1] - oy) * iy, (n[4] - oy) * iy
        t0, t1 = max(t0, min(a, b)), min(t1, max(a, b))
        a, b = (n[2] - oz) * iz, (n[5] - oz) * iz
        t0, t1 = max(t0, min(a, b)), min(t1, max(a, b))
        if t0 > t1 or t1 < 0 or t0 > best:
            continue
        if n[7] == 0:
            stack[top], stack[top + 1] = int(n[6]), int(n[6]) + 1
            top += 2
            continue
        for k in range(int(n[6]), int(n[6]) + int(n[7])):
            i = order[k]
            s = solids[i]
            if s[3] - s[6] < start or (near_only and s[3] - s[6] > NEAR):
                continue
            px, py, pz = ox - s[1], oy - s[2], oz - s[3]
            if s[0] == BOX:
                a, b = (-s[4] - px) * ix, (s[4] - px) * ix
                x0, x1 = min(a, b), max(a, b)
                a, b = (-s[5] - py) * iy, (s[5] - py) * iy
                y0, y1 = min(a, b), max(a, b)
                a, b = (-s[6] - pz) * iz, (s[6] - pz) * iz
                z0, z1 = min(a, b), max(a, b)
                t = max(x0, max(y0, z0))
                if t < min(x1, min(y1, z1)) and 1e-4 < t < best:
                    best, which = t, i
                    nx = ny = nz = 0.
                    if t == x0:
                        nx = -1. if dx > 0 else 1.
                    elif t == y0:
                        ny = -1. if dy > 0 else 1.
                    else:
                        nz = -1. if dz > 0 else 1.
            else:
                flat = 0. if s[0] == CYLINDER else 1.
                a = dx * dx + dz * dz + dy * dy * flat
                b = px * dx + pz * dz + py * dy * flat
                c = px * px + pz * pz + py * py * flat - s[4] * s[4]
                root = b * b - a * c
                if root <= 0:
                    continue
                t = (-b - math.sqrt(root)) / a
                y = py + dy * t
                if 1e-4 < t < best and (flat or abs(y) < s[5]):
                    best, which = t, i
                    nx, ny, nz = (px + dx * t) / s[4], y / s[4] * flat, (pz + dz * t) / s[4]
                elif not flat:
                    t = ((-s[5] if dy > 0 else s[5]) - py) * iy
                    if 1e-4 < t < best and (px + dx * t)**2 + (pz + dz * t)**2 < s[4] * s[4]:
                        best, which = t, i
                        nx, ny, nz = 0., (-1. if dy > 0 else 1.), 0.
            if any_hit and which >= 0:
                return best, which, nx, ny, nz
    return best, which, nx, ny, nz


@njit(cache=True)
def facade(surface, u, v, seed, night):
    """A wall at u across and v up: how much of it is glass, how brightly a room
    behind that is lit, and how dark the wall is."""
    floor = math.floor(v)
    fv = v - floor
    if surface == PLAIN:
        return 0., 0., 1.
    if hash2(math.floor(v / 13), 5, seed) > .8 and v % 13 < 2:
        # A floor of machinery, behind louvers.
        return 0., 0., .35 + .4 * (v * 5 % 1 > .5)
    wide = (.8, .62, 1.9, 1.3)[surface]
    bay = math.floor(u / wide)
    fu = u / wide - bay
    # Rooms are lit in runs, with whole floors dark.
    busy = hash2(floor, math.floor(bay / 7), seed)
    lit = hash2(bay, floor, seed + 2)
    lit = (.35 + .9 * hash2(bay, floor, seed + 4)) if lit < (.17 + .50 * step(.3, 1., busy) if night else .07 + .34 * step(.45, 1., busy)) else 0.
    if surface == PUNCHED:
        inside = .24 < fu < .78 and .26 < fv < .80
        return (1., lit, 1.) if inside else (0., 0., .55 if .24 < fu < .78 and .18 < fv < .26 else 1.)
    if surface == GLASS:
        if fu < .09 or fv < .10:
            return 0., 0., .55
        return (.8 if fv > .34 else .5), lit * (.7 if fv > .34 else 0.), .5
    if surface == RIBBON:
        if .36 < fv < .82:
            return (1., lit, 1.) if u / .48 % 1 > .12 else (0., 0., .5)
        return 0., 0., .62 if fv > .28 and fv < .36 else 1.
    # Panels.
    seam = u / 2.6 % 1 < .05 or v / 3 % 1 < .05
    shade = .8 + .4 * hash2(math.floor(u / 2.6), math.floor(v / 3), seed)
    inside = .3 < fu < .62 and .35 < fv < .72 and hash2(bay, 3, seed) > .45
    return (1., lit, 1.) if inside else (0., 0., .5 if seam else shade)


@njit(cache=True, parallel=True, fastmath=True)
def trace_city(solids, nodes, order, lights, atlas, width, height, near_only, start, night):
    """The color of every point, brighter than 1 where it's a light, how far away
    it is, and how bright a sign it is, or 0."""
    out = np.zeros((height, width, 4), np.float32)
    depth = np.zeros((height, width), np.float32)
    sign = np.zeros((height, width), np.float32)
    focal = FOCAL * width
    for row in prange(height):
        for column in range(width):
            px, py = column + .5 - VANISH[0] * width, VANISH[1] * height - row - .5
            dx, dy = px / focal, py / focal
            # `t` is distance along z, because the direction's z is 1.
            t, which, nx, ny, nz = trace(solids, nodes, order, 0., 0., 0., dx, dy, 1., 1e9, near_only, start, False)

            sx, sy = px / width - SUN_AT[0], py / width - SUN_AT[1]
            air = sky(sx, sy, night)
            if which < 0:
                depth[row, column] = 1e9
                if near_only:
                    continue
                r = math.sqrt(sx * sx + sy * sy)
                if night:
                    # Thin clouds, in front of the moon and lit by it.
                    wisp = step(.45, .95, .65 * cloud(sx * 5 + 40, sy * 26, 3.) + .35 * cloud(sx * 14 + 9, sy * 60, 4.))
                    if r < SUN_RADIUS:
                        # Its seas are in soft patches, and it's darker at its edge.
                        seas = step(.42, .72, .6 * cloud(sx * 24 + 7, sy * 24 + 2, 1.) + .4 * cloud(sx * 58, sy * 58, 2.))
                        k = (.70 - .25 * seas) * (.94 + .06 * math.sqrt(1 - (r / SUN_RADIUS)**2)) * (1 - .3 * wisp)
                        air = (k * .86, k * 1.04, k * 1.10)
                    else:
                        air = mix(air, (.24, .39, .46), .55 * math.exp(-(r - SUN_RADIUS) * 24) + .22 * wisp * math.exp(-r * 4))
                elif r < SUN_RADIUS:
                    air = mix((1.5, 1.38, .92), (1.25, .74, .34), step(-SUN_RADIUS, SUN_RADIUS, -sy))
                else:
                    air = mix(air, (1.2, .90, .46), .6 * math.exp(-(r - SUN_RADIUS) * 22))
                put(out, row, column, air[0], air[1], air[2], 1)
                continue
            depth[row, column] = t

            s = solids[which]
            x, y, z = dx * t, dy * t, t
            length = math.sqrt(dx * dx + dy * dy + 1)
            vx, vy, vz = dx / length, dy / length, 1 / length
            if s[0] == BOX:
                u, v = (z if nx != 0 else x), (z if ny != 0 else y)
            else:
                u, v = math.atan2(nx, -nz) * s[4], y
            surface = int(s[7])
            # The closest have smaller floors, or they'd look like a model's.
            fine = 1.55 if z < NEAR else 1.
            glass = lit = 0.
            dark = 1.
            glow = (0., 0., 0.)
            if surface == NEON:
                k = 2.3 if night else 1.6
                glow = (s[11] * k, s[12] * k, s[13] * k)
            elif surface == PARKED:
                sign[row, column] = .9  # not a sign, but it needs small brushes too
            elif surface == SIGN and nz != 0:
                a = (x - s[1] + s[4]) / (2 * s[4])
                b = (s[2] + s[5] - y) / (2 * s[5])
                i = min(int(b * SIGN_HEIGHT), SIGN_HEIGHT - 1)
                j = int(s[15]) * SIGN_WIDTH + min(int(a * SIGN_WIDTH), SIGN_WIDTH - 1)
                sign[row, column] = s[11]
                worn = (.7 + .5 * cloud(x * 1.3, y * .8, s[14])) * s[11] * (1.12 if night else 1.)
                glow = (atlas[i, j, 0] * 1.2 * worn, atlas[i, j, 1] * 1.2 * worn, atlas[i, j, 2] * 1.2 * worn)
            elif surface < PLAIN and ny == 0:
                glass, lit, dark = facade(surface, u * fine, v * fine, s[14], night)

            if x < 0 and z < NEAR:
                # Quieter where the words go.
                lit = lit * .5 if hash2(math.floor(v * fine), math.floor(u / 9), s[14] + 8) > (.76 if night else .55) else 0.

            # Weather: streaks down the walls, and stains.
            stain = .62 + .5 * cloud(u * 1.7, v * .11, s[14]) * (.5 + .7 * cloud(u * .35, v * .3, s[14] + 1)) + .16 * cloud(u * 6, v * 5, s[14])
            wall = (s[8] * dark * stain, s[9] * dark * stain, s[10] * dark * stain)

            ex, ey, ez = x + nx * .01, y + ny * .01, z + nz * .01
            # How much of what's around it is open.
            open_ = 0.
            for k in range(6):
                a, b = hash2(column, row, k) * 6.2832, hash2(row, column, k + .5)
                r, h = math.sqrt(b), math.sqrt(1 - b)
                if abs(nx) > .5:
                    rx, ry, rz = math.copysign(h, nx), r * math.cos(a), r * math.sin(a)
                elif abs(ny) > .5:
                    rx, ry, rz = r * math.cos(a), math.copysign(h, ny), r * math.sin(a)
                else:
                    rx, ry, rz = r * math.cos(a), r * math.sin(a), math.copysign(h, nz)
                far = trace(solids, nodes, order, ex, ey, ez, rx, ry, rz, 9., near_only, start, True)
                open_ += 1. if far[1] < 0 else far[0] / 9 * .6
            open_ /= 6

            up = .5 + .5 * ny
            cool = (.16 + .24 * up, .27 + .34 * up, .42 + .44 * up)
            # Light from the streets comes up from far below.
            deep = step(30, -110, y) * (1.2 - up)
            if night:
                cool = (cool[0] * .20, cool[1] * .28, cool[2] * .42)
                deep *= .5
            r = cool[0] * open_ + deep * .62
            g = cool[1] * open_ + deep * .20
            b = cool[2] * open_ + deep * .24

            # The sun's at the end of the canyon, so it rakes along the walls. It's
            # wider than a real one, or it'd barely touch them.
            lx, ly, lz = .05 + .62 * nx, .20, 1.
            n = math.sqrt(lx * lx + ly * ly + lz * lz)
            facing = (nx * lx + ny * ly + nz * lz) / n
            if facing > 0:
                shadow = trace(solids, nodes, order, ex, ey, ez, lx / n, ly / n, lz / n, 34., near_only, start, True)
                if shadow[1] < 0:
                    k = facing * (4.6 if ny == 0 else 3.) * (.6 + .4 * step(60, 300, z))
                    if night:
                        r, g, b = r + k * .11, g + k * .25, b + k * .35
                    else:
                        r, g, b = r + k * 1.15, g + k * .62, b + k * .24
            for i in range(lights.shape[0]):
                l = lights[i]
                qx, qy, qz = l[0] - x, l[1] - y, l[2] - z
                q = qx * qx + qy * qy + qz * qz
                if q < 900:
                    k = max(nx * qx + ny * qy + nz * qz, 0.) / math.sqrt(q) * l[6] * 1.5 / (q + 6) * (1 - q / 900) * (2.2 if night else 1.)
                    r, g, b = r + k * l[3], g + k * l[4], b + k * l[5]
            c = (wall[0] * r * 1.25, wall[1] * g * 1.25, wall[2] * b * 1.25)

            if glass > 0:
                # Glass has the sky in it: the sunset if it's along the canyon, and
                # evening if it faces us.
                along = vx * nx + vy * ny + vz * nz
                rx, ry, rz = vx - 2 * along * nx, vy - 2 * along * ny, vz - 2 * along * nz
                if rz > .15:
                    back = sky(rx / rz * FOCAL - SUN_AT[0], ry / rz * FOCAL - SUN_AT[1], night)
                else:
                    back = mix((.12, .13, .26), (.24, .44, .58), step(-.5, .7, ry))
                    if night:
                        back = (back[0] * .35, back[1] * .4, back[2] * .5)
                shine = .14 + .8 * (1 - abs(along))**3
                wavy = .65 + .7 * hash2(math.floor(u * fine / .8), math.floor(v * fine), s[14] + 6)
                pane = (.02 + back[0] * shine * wavy * (.4 + .6 * open_), .03 + back[1] * shine * wavy * (.4 + .6 * open_), .05 + back[2] * shine * wavy * (.4 + .6 * open_))
                if night:
                    lit *= .8
                if lit > 0:
                    pane = (pane[0] + s[11] * lit * 1.35, pane[1] + s[12] * lit * 1.35, pane[2] + s[13] * lit * 1.35)
                c = mix(c, pane, glass)
            c = (c[0] + glow[0], c[1] + glow[1], c[2] + glow[2])
            haze = 1 - math.exp(-(max(z - 75, 0) / 560)**.92)
            haze = min(haze + (.42 * step(-20, -170, y) if not near_only else 0.), .95)
            c = mix(c, air, haze)
            put(out, row, column, c[0], c[1], c[2], 1)
    return out, depth, sign


# --- Quibbles ---------------------------------------------------------------------
#
# x is forward, y is up, and z is to the car's right. It's a signed distance field,
# where smin() melts shapes together, so everything's a little soft already.
#
# The book never quite says what one looks like, but it has bucket seats, a steering
# wheel, an engine that misfires, and rotors that adjust. It drives on streets, and goes
# straight up from them. Wrecked, one's like a "wounded, half-dissolved insect". So
# they're sedans from the seventies, wheels and all, with rotors held up on jointed
# arms, and only that, their eyes, and their ribbed engines are a bit like an insect.

PAINT, TRIM, DARK, HEADLIGHT, TAILLIGHT, RED, BLUE, WINDOW = range(8)
POLICE, CAB, SEDAN, VAN, ROLLS, BEATER, CUSTOM = range(7)


@njit(cache=True)
def smin(a, b, k):
    h = max(k - abs(a - b), 0.) / k
    return min(a, b) - h * h * k * .25


@njit(cache=True)
def ellipsoid(x, y, z, a, b, c):
    k0 = math.sqrt((x / a)**2 + (y / b)**2 + (z / c)**2)
    k1 = math.sqrt((x / a**2)**2 + (y / b**2)**2 + (z / c**2)**2)
    return k0 * (k0 - 1) / max(k1, 1e-6)


@njit(cache=True)
def roundbox(x, y, z, a, b, c, r):
    qx, qy, qz = abs(x) - a + r, abs(y) - b + r, abs(z) - c + r
    out = math.sqrt(max(qx, 0)**2 + max(qy, 0)**2 + max(qz, 0)**2)
    return out + min(max(qx, max(qy, qz)), 0.) - r


@njit(cache=True)
def capsule(x, y, z, ax, ay, az, bx, by, bz, r0, r1):
    px, py, pz, dx, dy, dz = x - ax, y - ay, z - az, bx - ax, by - ay, bz - az
    t = min(max((px * dx + py * dy + pz * dz) / (dx * dx + dy * dy + dz * dz), 0.), 1.)
    return math.sqrt((px - dx * t)**2 + (py - dy * t)**2 + (pz - dz * t)**2) - (r0 + (r1 - r0) * t)


@njit(cache=True)
def rotor(kind, which):
    """Where one of its rotors is, on its right, and how far it reaches. Vans have two
    on each side."""
    if kind == VAN or kind == POLICE:
        return (1.02 if which else -1.18), 1.12, 1.34, .84
    return -.46, 1.08, 1.34, 1.12


@njit(cache=True)
def quibble(x, y, z, kind):
    """Distance to a quibble and what's there."""
    material = PAINT
    van, side = kind == VAN or kind == POLICE, abs(z)
    long = 2.7 if kind == ROLLS or kind == CUSTOM else 2.35
    t = min(max(x / long, -1.), 1.)
    if van:
        h, c, w = .62 - .12 * step(.5, 1, t), .20 - .1 * step(.5, 1, t), .92
    elif kind == CUSTOM:
        h = .35 - .15 * step(.15, 1., t) - .08 * step(-.3, -1., t)
        c = .02 - .06 * step(.1, 1., t) + .08 * step(-.2, -1., t)
        w = 1.0 - .20 * step(.2, .8, t) - .22 * step(.75, 1., t) - .42 * step(-.35, -1., t)
    else:
        # Square, with a long hood and a trunk.
        h = .36 - .05 * step(.3, 1., t) - .05 * step(-.4, -1., t)
        c, w = .02, .95 - .05 * step(.7, 1., t) - .16 * step(-.45, -1., t)
    body = roundbox(x, y - c, z, long, h, w, .26 if van else .19 if kind == CUSTOM else .11) * .7
    if not van:
        body = smin(body, ellipsoid(x - long * .52, y - c - h * .80, z, .95, .13, .34) * .8, .10)
    # A crease along each side.
    body = max(body, -(capsule(x, y, side, -1.9, .10, 1.06, 1.9, .10, 1.04, .12, .12)) * .72)
    # An engine at the back, with ribs to cool it.
    if x < -1.35 and y > -.2:
        body += .020 * step(-1.35, -1.5, x) * (1 - abs(math.sin((x + 1.35) * 11)))**2
    # Wheels, for streets.
    axle = 1.42 if x > 0 else -1.36
    flat = math.sqrt((x - axle)**2 + (y + .27)**2)
    body = max(body, -max(flat - .39, .62 - side) * .8)

    d = body
    if kind == CUSTOM:
        roof = max(ellipsoid(x + .25, y - .28, z, 1.6, .60, .78), y - .92)
        pillar = min(abs(x + .15), abs(x + 1.05))
    elif not van:
        rise = min(max((y - .30) / .55, 0.), 1.)
        back = .16 if kind == ROLLS else 0.
        roof = roundbox(x + .30 + back + .05 * rise, y - .56, z, 1.12 + back - .36 * rise, .33, .80 - .15 * rise, .10) * .78
        pillar = min(abs(x + .22), min(abs(x - .80 + back + .42 * rise), abs(x + 1.30 + back * 2 - .28 * rise)))
        if side < .70 - .15 * rise:
            pillar = 1.  # the windshield, or the one at the back
    if not van and roof < d:
        d = roof
        material = WINDOW if .42 < y < .77 and pillar > .055 else PAINT
    if van and .34 < y < .66 and (x > 1.5 or (.75 < x < 1.38)):
        material = WINDOW

    wheel = max(flat - .31, abs(side - .80) - .11) * .9
    if wheel < d:
        d, material = wheel, (TRIM if flat < .16 else DARK)

    # Arms that hold the rotors, with elbows. They fold down to drive.
    for which in range(2 if van else 1):
        hx, hy, hz, _ = rotor(kind, which)
        arm = min(capsule(x, y, side, hx - .26, .30, .74, hx - .16, .92, .98, .085, .06),
                  capsule(x, y, side, hx - .16, .92, .98, hx, hy - .09, hz, .06, .05))
        arm = min(arm, ellipsoid(x - hx, y - hy + .07, side - hz, .15, .09, .13))
        if arm < d:
            d, material = arm, TRIM

    nose = long - .07
    lamp = ellipsoid(x - nose + .07, y - c - .06, side - .60, .17, .145, .18)
    if lamp < d:
        # One of the old one's is out.
        d, material = lamp, (DARK if kind == BEATER and z > 0 else HEADLIGHT)
    if kind == ROLLS:
        grille = roundbox(x - nose + .02, y - c - .10, z, .10, .32, .27, .03)
        if grille < d:
            d, material = grille, (TRIM if side > .22 or y > c + .34 or math.sin(z * 70) > -.2 else DARK)
    else:
        grille = roundbox(x - nose - .02, y - c - .04, z, .08, .075, .36, .03)
        if grille < d:
            d, material = grille, DARK
    if kind != CUSTOM:
        for end in (nose + .05, -long - .02):
            bumper = roundbox(x - end, y - c + .22, z, .07, .055, .86 if end > 0 else .76, .04)
            if bumper < d:
                d, material = bumper, TRIM
    tail = roundbox(x + long - .03, y - c - .05, side - .48, .06, .07, .20, .04)
    if tail < d:
        d, material = tail, TAILLIGHT

    if kind == POLICE:
        for lit in (-1, 1):
            lamp = roundbox(x - .60, y - .88, z - lit * .22, .11, .09, .19, .05)
            if lamp < d:
                d, material = lamp, (RED if lit < 0 else BLUE)
    elif kind == CAB:
        sign = roundbox(x + .15, y - .95, z, .10, .10, .34, .04)
        if sign < d:
            d, material = sign, HEADLIGHT
    return d, material


@njit(cache=True)
def painted(x, y, z, kind, c, trim):
    """What color its paint is in a place."""
    side = abs(z)
    if kind == CAB and side > .6 and .06 < y < .17:
        return (.08, .06, .10) if (math.floor(x / .13) + math.floor(y / .055)) % 2 == 0 else (1., .95, .8)
    if kind == POLICE and (y < .08 or y > .74):
        return trim
    if kind == SEDAN and y > .72:
        return (.10, .08, .10)  # a vinyl roof
    if kind == ROLLS and (y > .30 or (side < .62 and y > .2)):
        return (.80, .76, .68)
    if kind == CUSTOM:
        return mix(c, (1., .62, .16), step(.4, 2.4, x))
    if kind == BEATER:
        if side > .6 and -.2 < x < .72 and y < .36:
            return (.34, .40, .42)  # a door from another one
        rust = math.sin(x * 5.1 + z * 3) * math.sin(y * 9 + x * 2.3) + .5 * math.sin(x * 13 + y * 7)
        return mix(c, (.34, .13, .05), step(.25, .6, rust + .5 * step(.1, -.3, y)))
    return c


@njit(cache=True)
def around(x, y, z):
    """The color of the city in a direction, for reflections. The sun's at +z."""
    c = mix((.98, .42, .30), (.16, .34, .72), step(-.02, .65, y)) if y > 0 else mix((.98, .42, .30), (.36, .05, .40), step(0, .5, -y))
    sun = max(0., z * .94 + y * .3)
    c = mix(c, (1., .86, .50), sun**6 * .9)
    # Towers on both sides.
    if abs(z) < .55 and y < .5 and math.sin(math.atan2(x, z) * 23) > .2:
        c = mix(c, (.14, .08, .34), .6)
    return c


@njit(cache=True)
def spin(ox, oy, oz, dx, dy, dz, kind, side, which):
    """Where a ray goes through one of its rotors, which turn too fast to see as more
    than a blur: how far, how bright, and how solid it is."""
    hx, hy, hz, reach = rotor(kind, which)
    nx, ny, nz = .05, 1., .10 * side
    facing = nx * dx + ny * dy + nz * dz
    if abs(facing) < 1e-4:
        return 1e9, 0., 0.
    t = ((hx - ox) * nx + (hy - oy) * ny + (hz * side - oz) * nz) / facing
    x, z = ox + dx * t - hx, oz + dz * t - hz * side
    out = math.sqrt(x * x + z * z) / reach
    if out > 1:
        return 1e9, 0., 0.
    # Three blades, each with a smear behind it.
    turn = (math.atan2(z * side, x) + .5 + which) / (2 * math.pi) * 3
    behind = turn - math.floor(turn)
    blade = math.exp(-behind * 5) * step(1., .9, out)
    rim = step(.90, .97, out)
    return t, .70 + .30 * max(blade, rim), .36 + .52 * blade + .36 * rim


@njit(cache=True, parallel=True, fastmath=True)
def trace_quibble(width, height, kind, colors, look, scale, center):
    """A quibble from a direction. `look` is where the camera is around it (degrees
    from its nose, toward its left) and above it, and `scale` is pixels per meter."""
    out = np.zeros((height, width, 4), np.float32)
    turn, tilt = math.radians(look[0]), math.radians(look[1])
    back = (math.cos(turn) * math.cos(tilt), math.sin(tilt), -math.sin(turn) * math.cos(tilt))
    right = (-math.sin(turn), 0., -math.cos(turn))
    up = (right[1] * -back[2] - right[2] * -back[1], right[2] * -back[0] - right[0] * -back[2], right[0] * -back[1] - right[1] * -back[0])
    away = 11.

    def_light = (1., .72, .42)
    for row in prange(height):
        for column in range(width):
            a, b = (column + .5 - center[0] * width) / scale, (center[1] * height - row - .5) / scale
            ox, oy, oz = back[0] * away, back[1] * away, back[2] * away
            tx, ty, tz = right[0] * a + up[0] * b, right[1] * a + up[1] * b, right[2] * a + up[2] * b
            dx, dy, dz = tx - ox, ty - oy, tz - oz
            n = math.sqrt(dx * dx + dy * dy + dz * dz)
            dx, dy, dz = dx / n, dy / n, dz / n
            t, hit, material = 7., False, 0
            for _ in range(190):
                d, material = quibble(ox + dx * t, oy + dy * t, oz + dz * t, kind)
                if d < .0016:
                    hit = True
                    break
                t += d * .8
                if t > 16:
                    break

            r = g = bl = alpha = 0.
            if hit:
                x, y, z = ox + dx * t, oy + dy * t, oz + dz * t
                e = .004
                nx = quibble(x + e, y, z, kind)[0] - quibble(x - e, y, z, kind)[0]
                ny = quibble(x, y + e, z, kind)[0] - quibble(x, y - e, z, kind)[0]
                nz = quibble(x, y, z + e, kind)[0] - quibble(x, y, z - e, kind)[0]
                n = math.sqrt(nx * nx + ny * ny + nz * nz) + 1e-9
                nx, ny, nz = nx / n, ny / n, nz / n
                # In the picture's directions: right, up, and toward the camera.
                sx = nx * right[0] + ny * right[1] + nz * right[2]
                sy = nx * up[0] + ny * up[1] + nz * up[2]
                sz = nx * back[0] + ny * back[1] + nz * back[2]
                c = (colors[material, 0], colors[material, 1], colors[material, 2])
                if material == PAINT:
                    c = painted(x, y, z, kind, c, (.07, .07, .09))
                glow = HEADLIGHT <= material <= TAILLIGHT or material == RED or material == BLUE
                if glow:
                    k = .72 + .35 * max(sz, 0)
                    r, g, bl = c[0] * k, c[1] * k, c[2] * k
                else:
                    # Warm from behind and to the side, where the sun is, and cool from above.
                    rim = (1 - max(sz, 0))**2.4
                    sun = max(0., .62 * sx * -1 + .55 * sy + .38 * sz)
                    cool = .5 + .5 * sy
                    below = max(0., -sy)
                    ao = min(max(quibble(x + nx * .16, y + ny * .16, z + nz * .16, kind)[0] / .16, .25), 1.)
                    lr = .30 + sun * 1.0 + cool * .16 + below * .55
                    lg = .34 + sun * .74 + cool * .30 + below * .16
                    lb = .46 + sun * .46 + cool * .46 + below * .52
                    r, g, bl = c[0] * lr * ao, c[1] * lg * ao, c[2] * lb * ao
                    r, g, bl = r + rim * .62 * def_light[0] * (.4 + .6 * cool), g + rim * .62 * def_light[1] * (.4 + .6 * cool), bl + rim * .62 * def_light[2] * (.4 + .6 * cool)
                    if material == PAINT or material == TRIM or material == WINDOW:
                        k = 2 * sz
                        env = around(sx * k, sy * k, -(sz * k - 1))
                        shine = (.10 if material != WINDOW else .55) + .5 * (1 - max(sz, 0))**3
                        r, g, bl = r + (env[0] - r) * shine, g + (env[1] - g) * shine, bl + (env[2] - bl) * shine
                alpha = 1.

            # Rotors are see-through, so they go over what's behind them, farthest first.
            blurs = [spin(ox, oy, oz, dx, dy, dz, kind, side, which) for side in (-1, 1) for which in range(2 if kind == VAN or kind == POLICE else 1)]
            blurs.sort()
            for far, bright, solid in blurs[::-1]:
                if far > 1e8 or (hit and far > t):
                    continue
                k = bright * solid
                r, g, bl = k + r * (1 - solid), k * .95 + g * (1 - solid), k * .92 + bl * (1 - solid)
                alpha = solid + alpha * (1 - solid)

            put(out, row, column, r, g, bl, alpha)
    return out


def quibble_colors(paint, trim):
    table = np.zeros((8, 3))
    for material, color in {
        PAINT: paint, TRIM: trim, DARK: "#14121c", HEADLIGHT: "#fff2c8", TAILLIGHT: "#ff2a2c",
        RED: "#ff2436", BLUE: "#38b8ff", WINDOW: "#141c30",
    }.items():
        table[material] = rgb(color)
    return table
