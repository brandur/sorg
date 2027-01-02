#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = ["numpy", "pillow", "scipy"]
# ///
"""
Paints the art for the Dead Letters theme (content/images/themes/dead) from the
drawings in originals/themes/dead. See "Dead Letters" in docs/themes.md, and
docs/dead_letters_art.md for how to change it, like to give her a new outfit.

    uv run scripts/theme_dead_art.py                  # all of it
    uv run scripts/theme_dead_art.py cyber cyber-fog  # just some
    uv run scripts/theme_dead_art.py --out /tmp/art   # elsewhere, to compare
    uv run scripts/theme_dead_art.py --measure new.png  # a grid, to find her eyes

The drawing is far more detailed than anything else on the page, so it's
repainted as an ink wash, in black, bone, and one red, but for her eyes:

  1. Brush: a Kuwahara filter swaps detail for flat dabs of paint with firm
     edges. Its brush is small on the face, and large on everything else.
  2. Wash: tones are reduced to a few layers of diluted ink. As in a real wash,
     pigment is carried to the edge of each layer and dries there as a darker
     line, and settles into the grain of the paper.
  3. Pen: the drawing's own dark lines (eyes, brows, seams) go back on top as
     ink, broken up where the pen skips.
  4. Color: the lips and the lining of the skirt are red, and the eyes are blue.
  5. Water: the outline wobbles, bleeds, and runs down the page in drips.

Behind the figure is a wash of pale paint, which is what makes someone dressed
in black visible on a black page.

It makes:

    girl.webp           the figure, on transparency
    girl-fine.webp      the same from a much larger drawing, with finer brushes
    girl-full.webp      that drawing, with none of this done to it
    girl-fog.webp       the wash behind the figure
    girl-fog-wide.webp  a wider one, for /astrid
    girl-face.webp      her portrait, cut from girl-fine.webp
    girl-eyes.webp      only her eyes, photocopied and torn out, from the same
    (and each at a smaller size, for phones, as -small)
    cyber*.webp         all of the same for cybergoth mode, in neon
    victorian*.webp, plaid*.webp, lolita*.webp, rose*.webp, ballet*.webp, cyan*.webp, glacier*.webp,
    cobalt*.webp, ultraviolet*.webp, hazard*.webp,
    blacklight*.webp, nocturne*.webp, hiker*.webp,
    editor*.webp, attendant*.webp, operator*.webp, atomic*.webp, keeper*.webp, waitress*.webp, herald*.webp, aurelia*.webp, photographer*.webp, light*.webp  and for her other outfits

For the rest of the site, each as -goth and -cyber:

    hand-press-*.webp and so on    what's at the top of a section, in its own
                                   wash, from drawings of this theme's own
    splash-1-*.webp to -3          paint behind a piece's headline and down its margins
    blot-*.webp                    a blot, for behind one letter

And:

    film-*.webp  what's worn on film: all over, and along its top and bottom
    stroke.webp  a dry brushstroke, to use as a mask on rules
    stroke-down.webp  the same from top to bottom
    wear.webp   scratches and dropouts, to use as a mask on large type
    grain.webp  a photocopier's noise, which tiles

Each also has an AVIF next to it, but for film-wear and the last four. It's what
nearly every browser gets.

Everything random is seeded, so it paints the same picture every time.
"""

import argparse
from dataclasses import dataclass, replace
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter
from scipy import ndimage
from scipy.signal import fftconvolve

ROOT = Path(__file__).resolve().parent.parent
ORIGINALS = ROOT / "originals/themes/dead"
OUT_DIR = ROOT / "content/images/themes/dead"

# In pixels, which are half a CSS pixel at the art's full size. The proportions
# of CANVAS are also in theme_dead.css, as --dead-art-ratio.
CANVAS = (1900, 3300)
FIGURE_HEIGHT = 2900
FIGURE_AT = (400, 170)  # its top left corner
SMALL = .5              # size of the art for phones
FRAME = 400  # the width of a photo booth's, at twice the size it's shown

# The wash behind /astrid reaches further to each side: this many pixels to the
# left and right of CANVAS. Also in theme_dead.css, at .dead_poster .dead_fog.
WIDE = (1000, 200)


@dataclass
class Inks:
    """The colors for an edition. Each is a list of tones from 0 to 1, and what
    they're painted as."""
    paper: list    # everything that isn't one of the others, from black to bare paper
    lips: list     # and the lining of the skirt
    eyes: list     # from the dark ring around the iris to the light in it
    stain: list    # the colored wash and its drips
    wash: list = None  # the pale wash, if it isn't like the paper
    smoke: list = None # the wash behind headlines and beside stories, which is dark enough to read next to
    acid: list = None  # what's lime in the drawing, and a second colored wash
    neon: str = "lime"  # which color in the drawing that is, "lime", "yellow", "cyan", "mint", "cobalt", or "violet"
    glow: float = 0    # how much the colored washes and her eyes light up what's around them
    flecks: float = 1  # how many there are around headlines and stories, relative to the usual
    veins: float = 1   # and how strong the veins and rings in that paint are
    bare: float = 0    # how much of the thin paint there is left off, for more black


# Black, bone, and one red. Shadows are a cold violet-black, and highlights are
# warm, like old paper. The only other color anywhere is the blue of her eyes.
GOTH = Inks(
    paper=[(0, (13, 11, 14)), (.2, (38, 34, 42)), (.42, (92, 86, 95)), (.68, (171, 163, 159)), (1, (240, 232, 217))],
    lips=[(0, (46, 4, 10)), (.35, (134, 10, 22)), (.7, (190, 22, 30)), (1, (236, 120, 104))],
    eyes=[(0, (4, 18, 58)), (.3, (12, 84, 190)), (.65, (54, 170, 255)), (1, (206, 242, 255))],
    stain=[(0, (58, 3, 9)), (.5, (118, 6, 16)), (1, (178, 14, 22))],
    smoke=[(0, (24, 21, 27)), (.45, (47, 43, 51)), (.8, (74, 69, 76)), (1, (98, 91, 95))],
)
# Around headlines and stories, it's a little smoke and dried blood. Pale clouds,
# wispy veins, and lots of flecks on black look like outer space.
GOTH_SPLASH = replace(
    GOTH,
    smoke=[(0, (15, 14, 16)), (.45, (29, 27, 30)), (.8, (44, 41, 44)), (1, (60, 56, 58))],
    stain=[(0, (30, 4, 7)), (.5, (82, 7, 14)), (1, (140, 14, 21))],
    flecks=.2, veins=.12, bare=.22,
)
# The same under a blacklight: white glows violet, and the rest is neon.
CYBERGOTH = Inks(
    paper=[(0, (7, 5, 13)), (.2, (23, 16, 42)), (.42, (64, 45, 120)), (.68, (168, 154, 232)), (1, (242, 242, 255))],
    lips=[(0, (62, 0, 38)), (.35, (208, 0, 122)), (.7, (255, 40, 158)), (1, (255, 172, 220))],
    eyes=[(0, (0, 26, 82)), (.3, (0, 104, 232)), (.65, (28, 206, 255)), (1, (222, 255, 255))],
    stain=[(0, (74, 0, 58)), (.5, (178, 0, 116)), (1, (255, 22, 146))],
    wash=[(0, (52, 22, 140)), (.6, (112, 74, 226)), (1, (196, 180, 255))],
    acid=[(0, (12, 20, 4)), (.35, (74, 116, 0)), (.7, (176, 238, 0)), (1, (240, 255, 146))],
    glow=1,
)
# And around headlines and stories, with a little dull color in it.
CYBERGOTH_SPLASH = replace(
    CYBERGOTH,
    smoke=[(0, (13, 11, 17)), (.45, (29, 25, 36)), (.8, (46, 40, 55)), (1, (64, 57, 75))],
    stain=[(0, (26, 5, 19)), (.5, (78, 11, 50)), (1, (142, 24, 86))],
    acid=[(0, (12, 16, 6)), (.35, (44, 62, 10)), (.7, (98, 128, 22)), (1, (150, 178, 62))],
    glow=.12, flecks=.2, veins=.25, bare=.2,
)
# And at the top of a section, it's in between.
CYBERGOTH_THING = replace(
    CYBERGOTH, wash=[(0, (30, 20, 66)), (.6, (88, 68, 156)), (1, (176, 162, 226))],
    acid=[(0, (12, 18, 5)), (.35, (58, 88, 4)), (.7, (134, 180, 12)), (1, (196, 226, 96))],
    glow=.5,
)
# For the outfit that has cyan where the other one has lime.
CYBERGOTH_CYAN = replace(
    CYBERGOTH, neon="cyan",
    acid=[(0, (2, 20, 30)), (.35, (0, 92, 132)), (.7, (0, 206, 246)), (1, (176, 250, 255))],
)
# Pale mint, for the one with silver dreads, over a wash that's as cold.
CYBERGOTH_GLACIER = replace(
    CYBERGOTH, neon="mint",
    acid=[(0, (0, 24, 30)), (.35, (10, 112, 116)), (.7, (74, 234, 206)), (1, (184, 255, 234))],
    wash=[(0, (22, 30, 112)), (.6, (66, 104, 206)), (1, (178, 212, 255))],
)
# And cobalt, over a pinker wash, because it'd be lost on violet.
CYBERGOTH_COBALT = replace(
    CYBERGOTH, neon="cobalt",
    acid=[(0, (4, 8, 48)), (.35, (6, 34, 176)), (.7, (22, 88, 255)), (1, (158, 202, 255))],
    wash=[(0, (62, 16, 104)), (.6, (134, 62, 188)), (1, (220, 176, 250))],
)
# Ultraviolet is what everything else already is, so for this one, everything else
# is colder and grayer, like steel.
CYBERGOTH_ULTRAVIOLET = replace(
    CYBERGOTH, neon="violet",
    paper=[(0, (6, 6, 12)), (.2, (19, 20, 37)), (.42, (56, 61, 96)), (.68, (158, 167, 206)), (1, (240, 245, 255))],
    acid=[(0, (26, 0, 58)), (.35, (96, 0, 196)), (.7, (164, 34, 255)), (1, (226, 164, 255))],
    wash=[(0, (22, 26, 66)), (.6, (80, 92, 150)), (1, (190, 204, 238))],
)
# Hazard yellow, which has to be warmer than the lime all over the page.
CYBERGOTH_HAZARD = replace(
    CYBERGOTH, neon="yellow",
    acid=[(0, (28, 14, 2)), (.35, (136, 82, 0)), (.7, (255, 206, 0)), (1, (255, 246, 150))],
)
# A pinker violet than ultraviolet's, with electric indigo behind her and no pink
# but her lips.
CYBERGOTH_BLACKLIGHT = replace(
    CYBERGOTH, neon="violet",
    paper=CYBERGOTH_ULTRAVIOLET.paper,
    acid=[(0, (34, 0, 48)), (.35, (132, 0, 168)), (.7, (222, 30, 246)), (1, (255, 184, 255))],
    stain=[(0, (14, 6, 92)), (.5, (42, 20, 212)), (1, (86, 62, 255))],
    wash=CYBERGOTH_ULTRAVIOLET.wash,
)

# Light itself, for the outfit that's in neither mode, and is meant to look like
# nothing else on the page: cold white, with no red, violet, or warmth in it.
LIGHT = Inks(
    paper=[(0, (3, 6, 10)), (.2, (16, 28, 40)), (.42, (62, 88, 108)), (.68, (160, 190, 208)), (1, (244, 251, 255))],
    lips=[(0, (16, 4, 18)), (.35, (52, 12, 42)), (.7, (98, 28, 74)), (1, (226, 190, 220))],
    eyes=[(0, (0, 30, 62)), (.3, (0, 122, 214)), (.65, (60, 214, 255)), (1, (226, 255, 255))],
    stain=[(0, (0, 46, 74)), (.5, (0, 158, 214)), (1, (150, 240, 255))],
    glow=1,
)


@dataclass
class Painting:
    """A drawing, and how to paint it. Everything else in this file that's in
    pixels is for the cover, and is multiplied by `scale`.

    Places are fractions of the drawing's width and height."""
    source: str
    inks: Inks
    face: tuple        # its center
    lips: tuple        # their center
    eyes: list         # center of each iris, and its radius as a fraction of the width
    scale: float = 1   # size of the canvas, relative to CANVAS
    brush: float = 1   # size of the brushes, relative to the canvas
    solid: float = .9  # the colors of pixels with less alpha than this are garbage
    fringe: float = 0  # how many pixels at its edge have garbage colors too
    chest: tuple = None  # its center and radii, to paint it as one flat wash
    lip_red: float = .2  # how red lips are, at least; more for a drawing with rosier skin
    plum: bool = False  # her lips are too dark for that, and are found by being dark, with no less blue than green
    lining: bool = False  # she's in the dress with a red lining
    satin: float = None  # below this, anything wine-colored is painted red, for a gown lined with it
    scarlet: bool = False  # that satin is a brighter red, with as much green as blue, so look for that too
    green: bool = False  # anything green, like a silk lining, is painted red
    lamp: tuple = None  # center and radii of a lantern's glass, whose light is painted red
    lids: bool = False  # her eyelids show above her lashes, so keep the blue off of them
    folds: float = 0   # how much more light to put on the folds of plain black clothes
    velvet: float = None  # she's all in black, whose sheen is brought out of its shadows this much
    fair: float = None  # above this, her hair is lightened, for a drawing where it's a darker blonde
    plaid: tuple = None  # top and bottom of a plaid skirt, whose colored threads are painted red
    tights: tuple = None  # left and top of large, plain, dark ones (and right, if there's a hand there), which are painted smoothly
    plain: tuple = None  # top and bottom of plain black clothes that are one flat, dark wash, without any light on their folds (and how light it is, if it isn't .09)
    chrome: float = None  # below this, anything silver is dark, polished metal, so that it isn't mistaken for skin
    emblem: tuple = None  # center and radii of a black one on it, which is painted red
    armor: tuple = None  # she's in it all over, and it's painted as dark, polished metal, but for these outlines of skin and hair, and then those of what's metal on them
    lit: bool = False  # the lines on it are lights: they're kept sharp, and glow past her edges
    canvas: tuple = CANVAS
    height: int = FIGURE_HEIGHT  # of the figure
    at: tuple = FIGURE_AT
    crop: bool = False  # the drawing has different margins than its other version's, so ignore them
    drips: tuple = ()  # ink running from her clothes: x and y on the figure, length, and width
    aside: float = .46  # the middle of the strip with her eyes, from the one on the left (0) to the one on the right (1), or past it if her face ends just left of them
    sight: tuple = None  # center and width of what's cut out for her portrait and strip, when her eyes can't both be seen to measure it by: 4.1 of these across the strip, and 5.6 across the portrait
    down: int = 0      # how far to move her down the canvas, to line up with her other version


DRESS_DRIPS = ((300, 1530, 520, 12), (470, 1545, 300, 8), (660, 1545, 690, 13), (835, 1540, 400, 9),
               (960, 1520, 560, 10), (1010, 1500, 260, 7), (212, 1470, 330, 7), (1090, 1000, 380, 7))
SKIRT_DRIPS = ((345, 1375, 540, 11), (560, 1392, 300, 8), (775, 1392, 640, 12), (905, 1372, 380, 8), (1060, 500, 300, 7))

DRESS = {"chest": (.53, .245, .2, .04), "lining": True}

FACE_RADIUS = 207
LIPS_RADII = (62, 35)

# Outfits after the first in each edition. Their faces are where hers is in the
# first, except for the one that's seated, whose canvas is also shorter.
VICTORIAN = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (180, 150), "face": (.692, .135),
             "drips": ((505, 1300, 420, 9), (1440, 1160, 520, 10), (1485, 1160, 260, 7), (330, 2180, 420, 8), (235, 2540, 330, 8), (90, 2790, 190, 8), (1480, 2380, 480, 10))}
NOCTURNE = {"inks": GOTH, "crop": True, "lip_red": .33, "height": 2760, "at": (150, 290), "face": (.548, .09), "satin": .42, "folds": 2, "lids": True,
            "drips": ((170, 1440, 420, 7), (365, 2160, 380, 8), (1290, 2440, 380, 9), (1505, 1920, 520, 9), (1130, 1500, 460, 8), (400, 2740, 110, 7), (930, 2745, 140, 8), (1400, 2740, 100, 6))}
# Everything oxblood on her is red: the cord on her hat, ribbons, and laces.
HIKER = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (190, 160), "face": (.537, .112), "satin": .01, "lids": True, "lamp": (.058, .413, .046, .032),
         "drips": ((95, 1330, 420, 9), (330, 1390, 300, 8), (560, 1530, 420, 8), (880, 1480, 380, 9), (1010, 1370, 260, 7), (1420, 2020, 420, 8), (240, 2760, 160, 7), (1010, 2880, 120, 7))}
# Her tie is green, which goth mode doesn't have. Her lips are black in the drawing, and stay that way.
EDITOR = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (500, 230), "face": (.505, .101), "chest": (.43, .25, .28, .1), "tights": (0, .49), "green": True, "lids": True,
          "drips": ((136, 1340, 420, 9), (320, 1378, 300, 7), (560, 1409, 520, 11), (845, 1409, 380, 8), (890, 1332, 260, 7), (82, 1601, 360, 7), (890, 800, 420, 8), (330, 2880, 160, 7), (1000, 2880, 160, 7))}
# Their scarf, tie, piping, and stool are already red.
ATTENDANT = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (630, 215), "face": (.585, .104), "tights": (0, .54), "satin": .01, "lids": True,
             "drips": ((190, 1540, 420, 9), (330, 1550, 300, 7), (480, 1550, 560, 11), (610, 1530, 380, 8), (120, 1170, 330, 7), (640, 1160, 420, 8))}
OPERATOR = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (450, 130), "face": (.495, .143), "tights": (.2, .43), "satin": .01, "lids": True,
            "drips": ((60, 1660, 420, 9), (170, 1690, 300, 7), (300, 1800, 520, 11), (520, 1800, 380, 8), (1050, 1390, 420, 8), (1180, 2550, 260, 7))}
ATOMIC = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (500, 150), "face": (.505, .118), "chrome": .19, "emblem": (.326, .466, .163, .073), "lids": True,
          "drips": ((40, 1720, 420, 9), (75, 1690, 260, 7), (800, 1170, 420, 8), (1010, 960, 300, 7), (480, 2880, 160, 7), (900, 2890, 120, 7))}
KEEPER = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (90, 150), "face": (.79, .125), "tights": (.455, .36, .84), "satin": .01, "lids": True,
          "drips": ((790, 1900, 420, 9), (850, 1900, 260, 7), (960, 1900, 360, 8), (730, 1090, 300, 7), (330, 1840, 380, 8), (560, 1840, 300, 7), (1190, 1090, 520, 9), (1230, 1180, 260, 7))}
WAITRESS = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (450, 150), "face": (.385, .143), "chest": (.4, .235, .13, .04), "tights": (0, .53), "satin": .01, "scarlet": True, "lids": True,
            "drips": ((300, 1570, 420, 9), (480, 1540, 260, 7), (640, 1560, 520, 11), (760, 1560, 360, 8), (110, 960, 300, 7), (110, 1570, 380, 8), (780, 990, 300, 7))}
HERALD = {"inks": GOTH, "crop": True, "lip_red": .33, "height": 2420, "at": (134, 380), "chest": (.51, .232, .11, .025), "velvet": .85, "fair": .085, "lids": True,
          "drips": ((70, 1520, 620, 9), (130, 1800, 420, 7), (230, 2070, 760, 11), (360, 2290, 520, 9), (460, 2420, 300, 7), (620, 2510, 420, 9), (680, 2500, 240, 7),
                    (1210, 2420, 360, 8), (1320, 2290, 620, 11), (1450, 2090, 460, 8), (1560, 1830, 780, 10), (1640, 1520, 520, 8))}
# She's in gold armor all over, which is painted as black steel. What isn't armor is
# her hair and skin (above her waist, under her arm, and her midriff).
AURELIA_SKIN = (
    ((0.362, 0), (0.812, 0), (1, 0.169), (1, 0.467), (0.931, 0.467), (0.906, 0.43), (0.872, 0.384), (0.841, 0.353), (0.831, 0.338), (0.816, 0.294), (0.828, 0.287), (0.834, 0.257), (0.819, 0.235), (0.775, 0.217), (0.738, 0.207), (0.7, 0.213), (0.719, 0.228), (0.75, 0.243), (0.772, 0.254), (0.75, 0.257), (0.703, 0.276), (0.681, 0.27), (0.644, 0.248), (0.594, 0.243), (0.575, 0.239), (0.553, 0.206), (0.541, 0.195), (0.519, 0.176), (0.481, 0.168), (0.438, 0.173), (0.406, 0.184), (0.372, 0.21), (0.362, 0.206)),
    ((0.537, 0.217), (0.553, 0.228), (0.55, 0.25), (0.525, 0.274), (0.494, 0.272), (0.531, 0.254)),
    ((0.406, 0.274), (0.45, 0.259), (0.487, 0.27), (0.519, 0.298), (0.553, 0.338), (0.512, 0.347), (0.431, 0.342), (0.406, 0.294)),
    ((0.556, 0.336), (0.625, 0.32), (0.7, 0.317), (0.738, 0.331), (0.706, 0.368), (0.706, 0.397), (0.625, 0.417), (0.6, 0.397), (0.562, 0.375), (0.487, 0.368)),
)
AURELIA_TRIM = (  # the band in her hair, and her collar
    ((0.564, 0.048), (0.578, 0.04), (0.65, 0.034), (0.67, 0.055), (0.578, 0.08)),
    ((0.553, 0.178), (0.566, 0.172), (0.625, 0.191), (0.662, 0.187), (0.661, 0.212), (0.631, 0.214), (0.556, 0.195)),
)
AURELIA = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (100, 150), "face": (.672, .142), "chest": (.655, .236, .1, .03), "armor": (AURELIA_SKIN, AURELIA_TRIM), "satin": .01, "scarlet": True, "lids": True,
           "drips": ((110, 1010, 420, 8), (560, 1010, 300, 7), (270, 2500, 300, 7), (640, 1480, 380, 8), (1240, 1500, 460, 9), (1560, 1720, 420, 8), (1660, 1720, 260, 7), (690, 2860, 160, 7), (1600, 2850, 160, 7))}
# Her shell is as black as clothes, so it needs nothing special, and what's between its plates is red.
ANDROID = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (480, 140), "face": (.48, .143), "chest": (.54, .211, .13, .02), "satin": .01, "scarlet": True, "lids": True,
           "drips": ((40, 1640, 420, 9), (105, 1690, 300, 7), (850, 1710, 460, 9), (910, 1640, 260, 7), (960, 1240, 380, 8), (1040, 740, 420, 8), (300, 2880, 160, 7), (1080, 2850, 160, 7))}
# Her back is to us, with one eye at the viewfinder. Her clothes are plain and all
# black, so they need more light on their folds.
PHOTOGRAPHER = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (360, 170), "face": (.70, .14), "sight": (.725, .137, .098), "folds": 2, "tights": (0, .46), "plain": (.462, .905),
                "drips": ((60, 2540, 420, 9), (330, 1290, 300, 7), (800, 1330, 520, 10), (560, 2620, 380, 8), (1010, 980, 420, 8), (1060, 960, 260, 7), (150, 2200, 360, 7))}
# She's black all over but for her face, hair and lips included, so her clothes need more light on their folds.
LOLITA = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (455, 140), "face": (.5, .142), "folds": 1.5, "tights": (0, .565), "lids": True,
          "drips": ((196, 1551, 420, 9), (406, 1586, 300, 7), (669, 1586, 560, 11), (880, 1586, 380, 8), (1020, 1524, 260, 7), (47, 1612, 380, 7), (1134, 1524, 460, 8), (441, 2880, 160, 7), (880, 2880, 160, 7))}
# Her tights are as black as they come, so they're nearly plain ink, and only the paint behind her shows their shape.
ROSE = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (600, 240), "face": (.455, .097), "folds": 1.5, "tights": (0, .5), "plain": (.505, .83, .005), "lids": True,
        "drips": ((20, 1397, 420, 9), (239, 1424, 300, 7), (485, 1424, 560, 11), (819, 1450, 380, 8), (63, 1582, 360, 7), (960, 1353, 460, 8), (204, 2885, 140, 7), (555, 2885, 140, 7))}
PLAID = {"inks": GOTH, "crop": True, "lip_red": .33, "at": (455, 150), "face": (.527, .142), "chest": (.535, .243, .2, .035), "plaid": (.345, .535),
         "drips": ((110, 1530, 420, 9), (300, 1540, 260, 7), (560, 1555, 520, 10), (820, 1530, 640, 11), (930, 1470, 330, 7), (40, 1600, 300, 6))}
BALLET = {"inks": GOTH, "crop": True, "lip_red": .33, "canvas": (1900, 2400), "height": 1353, "at": (330, 300), "face": (.294, .285),
          "chest": (.3, .475, .1, .075), "tights": (.165, .5),
          "drips": ((60, 1300, 330, 8), (330, 1310, 560, 12), (450, 1325, 300, 7), (590, 1310, 720, 11), (760, 1290, 380, 8), (985, 1335, 460, 9), (1330, 1345, 300, 7))}
# Nothing runs from her, because she isn't wet.
LIGHT_SUIT = {"inks": LIGHT, "crop": True, "lip_red": .9, "at": (700, 130), "face": (.38, .115), "lids": True, "lit": True, "aside": 1.5}
CYAN = {"inks": CYBERGOTH_CYAN, "crop": True, "lip_red": .33, "at": (410, 160), "face": (.65, .1395), "chest": (.51, .243, .2, .03),
        "drips": ((230, 1420, 640, 11), (420, 1440, 330, 8), (640, 1480, 560, 12), (770, 1500, 380, 8), (40, 960, 420, 7), (880, 1360, 300, 7))}
GLACIER = {"inks": CYBERGOTH_GLACIER, "crop": True, "lip_red": .19, "at": (400, 160), "face": (.515, .127), "chest": (.47, .245, .12, .022),
           "drips": ((320, 990, 420, 9), (375, 1000, 240, 7), (690, 985, 520, 10), (850, 1010, 330, 8), (45, 1680, 420, 8), (905, 1330, 300, 7), (560, 1470, 560, 10))}
COBALT = {"inks": CYBERGOTH_COBALT, "crop": True, "lip_red": .33, "at": (230, 160), "face": (.6434, .1173), "chest": (.5, .205, .13, .025),
          "drips": ((350, 1400, 420, 9), (520, 1440, 300, 7), (690, 1450, 620, 12), (860, 1440, 360, 8), (1040, 1430, 520, 10), (1440, 1530, 420, 7))}
ULTRAVIOLET = {"inks": CYBERGOTH_ULTRAVIOLET, "crop": True, "lip_red": .33, "at": (330, 160), "face": (.547, .123),
               "drips": ((85, 740, 380, 8), (330, 1400, 420, 9), (430, 1410, 300, 7), (720, 1410, 620, 12), (880, 1390, 360, 8), (975, 1380, 520, 10), (1060, 1330, 420, 7))}
HAZARD = {"inks": CYBERGOTH_HAZARD, "crop": True, "lip_red": .33, "plum": True, "at": (570, 210), "face": (.475, .1), "chest": (.64, .2, .12, .025), "lids": True,
          "drips": ((200, 1400, 380, 8), (246, 1740, 420, 8), (326, 1870, 520, 11), (417, 1680, 300, 7), (820, 1440, 360, 8), (945, 1540, 420, 7), (282, 2430, 260, 8))}
BLACKLIGHT = {"inks": CYBERGOTH_BLACKLIGHT, "crop": True, "lip_red": .33, "plum": True, "at": (540, 210), "face": (.465, .098), "chest": (.47, .19, .1, .025), "lids": True,
              "drips": ((113, 1045, 420, 8), (200, 1050, 260, 7), (300, 1370, 520, 10), (430, 1380, 300, 7), (610, 1380, 620, 12), (760, 1360, 360, 8), (880, 1410, 420, 7))}

# Each outfit has a drawing for the cover, and a much larger one for /astrid.
# The two are in the same pose in the same place, so that one can be swapped for
# the other, except for small differences in her face.
LARGE = {"scale": 1.3, "brush": .5, "solid": .04}
PAINTINGS = {
    "girl": Painting("goth-girl-v1.png", GOTH, face=(.592, .134), drips=DRESS_DRIPS, lips=(.575, .163),
                     eyes=[(.5565, .1306, .0098), (.6262, .1408, .0088)], **DRESS),
    "girl-fine": Painting("goth-girl-v1-showcase-4096.webp", GOTH, face=(.592, .134), drips=DRESS_DRIPS, lips=(.575, .163),
                          eyes=[(.5583, .1312, .0088), (.6264, .1414, .0084)], **DRESS, **LARGE),
    "cyber": Painting("astrid-cybergoth-v3.2.png", CYBERGOTH, face=(.578, .112), drips=SKIRT_DRIPS, lips=(.5706, .1314),
                      eyes=[(.5549, .1034, .0086), (.6164, .1123, .0080)], down=10),
    "cyber-fine": Painting("astrid-cybergoth-v3.2-showcase-4096.webp", CYBERGOTH, face=(.578, .1165), drips=SKIRT_DRIPS, lips=(.5706, .1366),
                           eyes=[(.5584, .1081, .0080), (.6164, .1169, .0077)], **LARGE),
    "victorian": Painting("astrid-victorian-platforms-v2.png", lips=(.7030, .1554),
                          eyes=[(.6891, .1241, .0068), (.7404, .1333, .0060)], fringe=3, **VICTORIAN),
    "victorian-fine": Painting("astrid-victorian-platforms-showcase-4096.webp", lips=(.7035, .1557),
                               eyes=[(.6891, .1241, .0066), (.7402, .1334, .0059)], **VICTORIAN, **LARGE),
    "nocturne": Painting("astrid-nocturne.png", lips=(.5443, .1060),
                         eyes=[(.5255, .0712, .0083), (.5765, .0825, .0062)], **NOCTURNE),
    "nocturne-fine": Painting("astrid-nocturne-showcase-4096.webp", lips=(.5415, .1056),
                              eyes=[(.5264, .0711, .0078), (.5770, .0819, .0062)], **NOCTURNE, **LARGE),
    "hiker": Painting("astrid-hiker.png", lips=(.5265, .1320),
                      eyes=[(.5122, .0983, .0064), (.5642, .1087, .0062)], **HIKER),
    "hiker-fine": Painting("astrid-hiker-showcase-4096.webp", lips=(.5265, .1320),
                           eyes=[(.5087, .0986, .0070), (.5630, .1093, .0064)], **HIKER, **LARGE),
    "editor": Painting("astrid-editor.png", lips=(.5030, .1213),
                       eyes=[(.4832, .0867, .0076), (.5522, .0940, .0071)], **EDITOR),
    # Her hair is higher in this one, so she's a little taller, for the rest of her to line up with the other.
    "editor-fine": Painting("astrid-editor-showcase-4096.webp", lips=(.5000, .1312),
                            eyes=[(.4786, .0977, .0085), (.5510, .1040, .0078)], **EDITOR | LARGE | {"height": 2935, "at": (500, 195), "face": (.5, .1115)}),
    "attendant": Painting("astrid-attendant.png", lips=(.5730, .1222),
                          eyes=[(.5394, .0877, .0124), (.6549, .0967, .0108)], **ATTENDANT),
    "attendant-fine": Painting("astrid-attendant-showcase-4096.webp", lips=(.5730, .1229),
                               eyes=[(.5360, .0881, .0120), (.6504, .0969, .0112)], **ATTENDANT, **LARGE),
    "operator": Painting("astrid-operator.png", lips=(.4825, .1649),
                         eyes=[(.4583, .1264, .0088), (.5338, .1372, .0082)], **OPERATOR),
    "operator-fine": Painting("astrid-operator-showcase-4096.webp", lips=(.4825, .1651),
                              eyes=[(.4590, .1267, .0092), (.5320, .1374, .0080)], **OPERATOR, **LARGE),
    "atomic": Painting("astrid-atomic.png", lips=(.5008, .1386),
                       eyes=[(.4683, .1003, .0108), (.5630, .1100, .0098)], **ATOMIC),
    "atomic-fine": Painting("astrid-atomic-showcase-4096.webp", lips=(.5008, .1375),
                            eyes=[(.4688, .0988, .0108), (.5598, .1085, .0104)], **ATOMIC, **LARGE),
    "keeper": Painting("astrid-keeper.png", lips=(.8120, .1452),
                       eyes=[(.7810, .1100, .0082), (.8396, .1109, .0064)], **KEEPER),
    "keeper-fine": Painting("astrid-keeper-showcase-4096.webp", lips=(.8090, .1438),
                            eyes=[(.7774, .1093, .0082), (.8380, .1096, .0068)], **KEEPER, **LARGE),
    "waitress": Painting("astrid-waitress.png", lips=(.3756, .1589),
                         eyes=[(.3636, .1233, .0094), (.4276, .1319, .0076)], **WAITRESS),
    "waitress-fine": Painting("astrid-waitress-showcase-4096.webp", lips=(.3760, .1591),
                              eyes=[(.3630, .1234, .0088), (.4266, .1318, .0076)], **WAITRESS, **LARGE),
    "herald": Painting("astrid-herald.png", face=(.541, .1275), lips=(.5384, .1541),
                       eyes=[(.5299, .1164, .0046), (.5766, .1279, .0040)], **HERALD),
    "herald-fine": Painting("astrid-herald-showcase-4096.webp", face=(.541, .132), lips=(.5390, .1596),
                            eyes=[(.5308, .1218, .0054), (.5760, .1328, .0046)], **HERALD, **LARGE),
    "aurelia": Painting("astrid-aurelia.png", lips=(.6705, .1600),
                        eyes=[(.6628, .1221, .0072), (.7098, .1326, .0068)], **AURELIA),
    "aurelia-fine": Painting("astrid-aurelia-showcase-4096.webp", lips=(.6715, .1612),
                             eyes=[(.6656, .1234, .0074), (.7118, .1333, .0068)], **AURELIA, **LARGE),
    "android": Painting("astrid-android.png", lips=(.4969, .1599),
                        eyes=[(.4369, .1333, .0081), (.5100, .1208, .0083)], brush=.62, **ANDROID),
    "android-fine": Painting("astrid-android-showcase-4096.webp", lips=(.4856, .1625),
                             eyes=[(.4269, .1348, .0095), (.4991, .1224, .0100)], **ANDROID, **LARGE),
    # Both are from the larger drawing, because the smaller one has no eye behind the camera.
    "photographer": Painting("astrid-photographer-showcase-4096.webp", lips=(.7320, .1722),
                             eyes=[(.7385, .1347, .0034)], solid=.04, **PHOTOGRAPHER),
    "photographer-fine": Painting("astrid-photographer-showcase-4096.webp", lips=(.7320, .1722),
                                  eyes=[(.7385, .1347, .0034)], **PHOTOGRAPHER, **LARGE),
    "plaid": Painting("astrid-plaid-mary-janes-v2.png", lips=(.509, .1573),
                      eyes=[(.4880, .1281, .0087), (.5665, .1377, .0082)], **PLAID),
    "plaid-fine": Painting("astrid-plaid-mary-janes-v2-showcase-4096.webp", lips=(.504, .1584),
                           eyes=[(.4880, .1300, .0083), (.5610, .1395, .0080)], **PLAID, **LARGE),
    "lolita": Painting("astrid-lolita.png", lips=(.4797, .1652),
                       eyes=[(.4686, .1263, .0090), (.5415, .1354, .0082)], brush=.7, **LOLITA),
    "lolita-fine": Painting("astrid-lolita-showcase-4096.webp", lips=(.4859, .1642),
                            eyes=[(.4735, .1261, .0088), (.5459, .1347, .0083)], **LOLITA | LARGE | {"at": (449, 140)}),
    "rose": Painting("astrid-rose.png", lips=(.4383, .1200),
                     eyes=[(.4214, .0832, .0093), (.5098, .0908, .0089)], brush=.7, **ROSE),
    "rose-fine": Painting("astrid-rose-showcase-4096.webp", lips=(.4365, .1202),
                          eyes=[(.4198, .0835, .0096), (.5063, .0908, .0089)], **ROSE, **LARGE),
    "light": Painting("astrid-light.png", lips=(.3530, .1490),
                      eyes=[(.2808, .1178, .0115), (.3755, .1090, .0120)], brush=.5, **LIGHT_SUIT),
    "light-fine": Painting("astrid-light-showcase-4096.webp", lips=(.3557, .1494),
                           eyes=[(.2857, .1179, .0107), (.3767, .1097, .0123)], **LIGHT_SUIT, **LARGE),
    "ballet": Painting("astrid-ballet-seated.png", lips=(.2784, .3101),
                       eyes=[(.2668, .2498, .0061), (.3132, .2699, .0056)], **BALLET),
    "ballet-fine": Painting("astrid-ballet-seated-showcase-4096.webp", lips=(.2796, .3109),
                            eyes=[(.2686, .2527, .0059), (.3132, .2727, .0055)], **BALLET, **LARGE),
    "cyan": Painting("astrid-cybergoth-cyan.png", lips=(.6246, .1618),
                     eyes=[(.6140, .1279, .0096), (.7023, .1373, .0090)], **CYAN),
    "cyan-fine": Painting("astrid-cybergoth-cyan-showcase-4096.webp", lips=(.6180, .1630),
                          eyes=[(.6080, .1295, .0091), (.6948, .1388, .0088)], **CYAN, **LARGE),
    "glacier": Painting("astrid-cybergoth-glacier.png", lips=(.5040, .1530),
                        eyes=[(.4826, .1190, .0082), (.5562, .1288, .0074)], **GLACIER),
    "glacier-fine": Painting("astrid-cybergoth-glacier-showcase-4096.webp", lips=(.5050, .1543),
                             eyes=[(.4838, .1203, .0084), (.5563, .1304, .0078)], **GLACIER, **LARGE),
    "cobalt": Painting("astrid-cybergoth-cobalt.png", lips=(.6390, .1385),
                       eyes=[(.6320, .1049, .0059), (.6779, .1171, .0055)], **COBALT),
    "cobalt-fine": Painting("astrid-cybergoth-cobalt-showcase-4096.webp", lips=(.6390, .1407),
                            eyes=[(.6313, .1066, .0059), (.6786, .1196, .0055)], **COBALT, **LARGE),
    "ultraviolet": Painting("astrid-cybergoth-ultraviolet.png", lips=(.5390, .1455),
                            eyes=[(.5248, .1104, .0075), (.5888, .1197, .0070)], **ULTRAVIOLET),
    "ultraviolet-fine": Painting("astrid-cybergoth-ultraviolet-showcase-4096.webp", lips=(.5400, .1480),
                                 eyes=[(.5262, .1133, .0083), (.5900, .1222, .0080)], **ULTRAVIOLET, **LARGE),
    "hazard": Painting("astrid-cybergoth-hazard.png", lips=(.4757, .1229),
                       eyes=[(.4081, .0917, .0102), (.4912, .0822, .0102)], **HAZARD),
    "hazard-fine": Painting("astrid-cybergoth-hazard-showcase-4096.webp", lips=(.4721, .1253),
                            eyes=[(.4044, .0944, .0099), (.4870, .0852, .0103)], **HAZARD, **LARGE),
    "blacklight": Painting("astrid-cybergoth-blacklight.png", lips=(.4732, .1224),
                           eyes=[(.4106, .0916, .0070), (.4847, .0818, .0084)], **BLACKLIGHT),
    "blacklight-fine": Painting("astrid-cybergoth-blacklight-showcase-4096.webp", lips=(.4700, .1223),
                                eyes=[(.4085, .0911, .0088), (.4834, .0811, .0096)], **BLACKLIGHT, **LARGE),
}


def smoothstep(a, b, x):
    t = np.clip((x - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


def blur(a, sigma):
    return ndimage.gaussian_filter(a, sigma)


def noise(shape, scale, seed, octaves=4):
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


def warp(layers, amount, scale, seed):
    """Pushes a list of layers around by up to `amount` pixels."""
    shape = layers[0].shape
    y, x = np.mgrid[0:shape[0], 0:shape[1]].astype(float)
    y += (noise(shape, scale, seed) - .5) * 2 * amount
    x += (noise(shape, scale, seed + 1) - .5) * 2 * amount
    return [ndimage.map_coordinates(layer, [y, x], order=1) for layer in layers]


def ramp(tone, stops):
    at = [stop[0] for stop in stops]
    return np.stack([np.interp(tone, at, [stop[1][i] for stop in stops]) for i in range(3)], axis=-1)


def kuwahara(channels, guide, radius):
    """A generalized Kuwahara filter: each pixel becomes the mean of whichever
    of eight wedges around it is the most even, by the guide, so that color
    never crosses an edge.
    """
    size = int(radius * 1.5)
    y, x = np.mgrid[-size:size + 1, -size:size + 1].astype(float)
    distance = np.exp(-(x**2 + y**2) / (2 * (radius / 1.6)**2))
    angle = np.arctan2(y, x)

    totals, weights = [0] * len(channels), 0
    for wedge in range(8):
        turn = (angle - wedge * np.pi / 4 + np.pi) % (2 * np.pi) - np.pi
        kernel = distance * np.exp(-(turn / .42)**2)
        kernel /= kernel.sum()
        mean = fftconvolve(guide, kernel, mode="same")
        spread = np.maximum(fftconvolve(guide**2, kernel, mode="same") - mean**2, 0)
        weight = 1 / (1 + (spread * 9000))**4 + 1e-9
        for i, channel in enumerate(channels):
            totals[i] = totals[i] + fftconvolve(channel, kernel, mode="same") * weight
        weights = weights + weight
    return [total / weights for total in totals]


def wash(tone, levels, seed, softness, f):
    """Splits a tone into layers of diluted ink, with pigment at their edges.
    f is the size of its marks."""
    wobble = (noise(tone.shape, 130 * f, seed) - .5) * .5 + (noise(tone.shape, 18 * f, seed + 1) - .5) * .14
    stepped = np.clip(tone, 0, 1) * levels + wobble * softness * smoothstep(.05, .3, tone)
    whole = np.floor(stepped)
    # Mostly flat, with a quick change from one layer to the next.
    layered = (whole + smoothstep(.36, .64, stepped - whole)) / levels
    # Dark just inside each edge, and a little light just outside of it.
    pooled = np.clip(blur(layered, 7 * f) - layered, -.2, .2)
    return np.clip(layered - np.clip(pooled, 0, 1) * 1.15 + np.clip(-pooled, 0, 1) * .25, 0, 1)


def pen(light, sigma, sharpness, threshold):
    """Lines of ink, 0 to 1, wherever the drawing has a dark line or edge."""
    difference = blur(light, sigma) - .97 * blur(light, sigma * 1.9)
    return 1 - np.where(difference > threshold, 1, 1 + np.tanh(sharpness * (difference - threshold)))


def crop_margins(image):
    solid = np.asarray(image)[..., 3] > 127
    rows, columns = np.flatnonzero(solid.sum(1) > 3), np.flatnonzero(solid.sum(0) > 3)
    return image.crop((int(columns[0]), int(rows[0]), int(columns[-1]) + 1, int(rows[-1]) + 1))


def open_drawing(painting):
    """The drawing, without its margins if they're to be ignored."""
    image = Image.open(ORIGINALS / painting.source).convert("RGBA")
    return crop_margins(image) if painting.crop else image


def measure(path, around):
    """The drawing under a grid that's labeled with the fractions that PAINTINGS
    is in, for one with `crop`. `around` is what to zoom in on: its left, top, and
    width, as fractions too."""
    drawing = crop_margins(Image.open(path).convert("RGBA"))
    left, top, across = around
    scale = 1600 / (across * drawing.width)
    size = (1600, min(1600, round((1 - top) * drawing.height * scale)))
    box = (left * drawing.width, top * drawing.height)
    box += (box[0] + size[0] / scale, box[1] + size[1] / scale)
    image = Image.new("RGBA", size, "#667")
    image.alpha_composite(drawing.crop([round(side) for side in box]).resize(size, Image.LANCZOS))
    draw = ImageDraw.Draw(image)
    for i in range(1, 20):
        at, color = i * 80, "#fff" if i % 2 == 0 else "#5f5"
        draw.line([at, 0, at, size[1]], fill=color)
        draw.line([0, at, size[0], at], fill=color)
        draw.text((at + 3, 2), f"{left + across * i / 20:.4f}", fill="#ff0")
        draw.text((3, at + 2), f"{top + at / scale / drawing.height:.4f}", fill="#ff0")
    return image


def load(painting):
    """The drawing's red, green, blue, and alpha, 0 to 1, at its size here."""
    image = open_drawing(painting)
    height = round(painting.height * painting.scale)
    size = (round(height * image.width / image.height), height)
    if image.height > height:
        image = image.resize(size, Image.LANCZOS)
    pixels = np.asarray(image, float) / 255

    # Transparent pixels have garbage colors, so take the color of the closest
    # solid one instead.
    alpha = pixels[..., 3]
    garbage = alpha < painting.solid
    if painting.fringe:
        garbage |= ndimage.distance_transform_edt(alpha > .1) <= painting.fringe
    nearest = ndimage.distance_transform_edt(garbage, return_distances=False, return_indices=True)
    rgb = pixels[..., :3][tuple(nearest)]

    def resize(a):
        return np.clip(np.asarray(Image.fromarray(a.astype("float32")).resize(size, Image.LANCZOS), float), 0, 1)

    return [resize(rgb[..., i]) for i in range(3)] + [resize(alpha)]


def place(layer, painting, mode="constant"):
    """Puts a layer of the figure on the whole canvas."""
    width, height = [round(side * painting.scale) for side in painting.canvas]
    left, top = [round(side * painting.scale) for side in painting.at]
    top += painting.down
    return np.pad(layer, ((top, height), (left, width)), mode=mode)[:height, :width]


def paint_eyes(color, light, warmth, painting):
    """Paints the irises a piercing blue, and with glow, lit up, straight from
    the drawing: they're only a few pixels across, so any brush at all would
    lose them.
    """
    shape = light.shape
    y, x = np.mgrid[0:shape[0], 0:shape[1]].astype(float)
    for center_x, center_y, radius in painting.eyes:
        radius *= shape[1]
        dx, dy = x - center_x * shape[1], y - center_y * shape[0]
        distance = np.hypot(dx, dy) / radius

        # The whole eye is clean, with bright whites and black lashes.
        near = 1 - smoothstep(.75, 1, np.hypot(dx / (radius * 3.1), dy / (radius * 1.75)))
        clean = ramp(np.interp(light, [.08, .24, .5, .72], [0, .22, .84, 1]), painting.inks.paper)
        color = color * (1 - near[..., None]) + clean * near[..., None]

        # Lit from below, with a dark ring around it. What's dark in the drawing
        # is the pupil or lashes, and what's white is a glint, so leave those.
        iris = (1 - smoothstep(.9, 1.08, distance)) * smoothstep(.07, .19, light)
        if painting.lids:
            iris = iris * (1 - smoothstep(.0, .06, warmth) * (dy < 0))
        glow = .5 + .3 * np.clip(dy / radius, -1, 1) + .55 * (light - .4)
        glow = glow * (1 - .6 * smoothstep(.7, 1, distance)) + .16 * np.exp(-((distance - .55) / .2)**2)
        glint = smoothstep(.74, .9, light)
        iris = (iris * (1 - glint * (distance < .6)))[..., None]
        color = color * (1 - iris) + ramp(np.clip(glow, 0, 1), painting.inks.eyes) * iris

        if painting.inks.glow:  # added like light, so it doesn't gray out the lashes
            halo = .3 * np.exp(-(distance / 1.45)**2) * painting.inks.glow
            color = np.minimum(255, color + np.array(painting.inks.eyes[1][1]) * halo[..., None] * (1 - iris * .4))
    return color


def paint_figure(painting):
    """The figure in color, and its alpha, on the whole canvas."""
    r, g, b, alpha = load(painting)
    shape = alpha.shape
    k = painting.scale               # for sizes on the canvas
    f = painting.scale * painting.brush  # for sizes of brushes and their marks
    light = .3 * r + .59 * g + .11 * b

    if painting.velvet:  # large and black all over, unlike the shadows between feathers
        velvet = blur(light + (alpha < .9), 9 * k) < .085
        pieces, count = ndimage.label(velvet)
        sizes = ndimage.sum_labels(velvet, pieces, range(count + 1))
        velvet = ndimage.binary_dilation((velvet & (sizes > .04 * sizes.sum())[pieces]), iterations=round(9 * k))
        velvet = blur(velvet.astype(float), 3 * k) * (1 - smoothstep(.06, .12, r - b))
        sheen = np.interp(blur(light, 3 * k), [.015, .03, .045, .08, .14, .3], [.01, .045, .1, .2, .3, .4]) * painting.velvet
        light = light * (1 - velvet) + sheen * velvet
    if painting.fair:
        hair = smoothstep(.08, .2, blur(r - b, 4 * k)) * (1 - smoothstep(-.01, .01, np.mgrid[:shape[0], :shape[1]][0] / shape[0] - painting.fair))
        light = light * (1 - hair) + (.22 + .78 * np.clip(light, 0, 1)**.8) * hair * smoothstep(.12, .3, light) + light * hair * (1 - smoothstep(.12, .3, light))
    if painting.folds:
        creases = np.clip(blur(light, 3 * k) - blur(light, 45 * k), 0, .2)
        light = light + painting.folds * creases * (1 - smoothstep(.2, .34, blur(light, 6 * k)))

    y, x = np.mgrid[0:shape[0], 0:shape[1]].astype(float)
    face_x, face_y, face_r = painting.face[0] * shape[1], painting.face[1] * shape[0], FACE_RADIUS * k
    face = 1 - smoothstep(.7, 1.35, np.hypot(x - face_x, (y - face_y) * .86) / face_r)

    # Gold is too close to the color of blonde hair to tell them apart by it.
    armor = np.zeros(shape)
    if painting.armor:
        outlines = Image.new("L", (shape[1], shape[0]), 255)
        for polygons, fill in zip(painting.armor, (0, 255)):
            for polygon in polygons:
                ImageDraw.Draw(outlines).polygon([(px * shape[1], py * shape[0]) for px, py in polygon], fill=fill)
        armor = blur(np.asarray(outlines, float) / 255, 3 * k)

    # What's red: the lips and the skirt's lining, but not skin, which is a
    # yellower and grayer red.
    redness = np.clip(r - 1.02 * np.maximum(g, b) - .07, 0, 1)
    skin = smoothstep(.02, .1, g - b)
    lips = 1 - smoothstep(.8, 1, np.hypot((x - painting.lips[0] * shape[1]) / (LIPS_RADII[0] * k),
                                             (y - painting.lips[1] * shape[0]) / (LIPS_RADII[1] * k)))
    lining = smoothstep(.47, .48, y / shape[0]) * (1 - smoothstep(.555, .56, y / shape[0]))
    lining = lining * (1 - smoothstep(.34, .42, light)) * painting.lining  # not her hand
    lip_red = smoothstep(painting.lip_red, painting.lip_red + .12, redness)
    if painting.plum:
        lip_red = np.maximum(lip_red, smoothstep(0, .05, redness) * smoothstep(-.05, -.01, b - g) * (1 - smoothstep(.34, .44, blur(light, 1.5 * k))))
    red = lip_red * lips + smoothstep(.0, .05, redness * (1 - skin)) * lining
    if painting.satin:  # which has no less blue than green, unlike skin
        red = np.maximum(red, smoothstep(.07, .15, redness) * smoothstep(-.005, .02, b - g) * smoothstep(-.01, .01, y / shape[0] - painting.satin))
    if painting.scarlet:  # skin this red has much less blue than green
        red = np.maximum(red, smoothstep(.1, .22, redness) * smoothstep(-.09, -.05, b - g) * (1 - face * (1 - armor)))
    if painting.green:
        red = np.maximum(red, smoothstep(.006, .022, g - np.maximum(r, b)))
    if painting.lamp:  # whatever's warm in it, but not its frame
        glass = 1 - smoothstep(.8, 1.05, np.hypot((x / shape[1] - painting.lamp[0]) / painting.lamp[2],
                                                  (y / shape[0] - painting.lamp[1]) / painting.lamp[3]))
        red = np.maximum(red, smoothstep(.12, .3, r - b) * smoothstep(.2, .4, light) * glass)
    if painting.plaid:  # its threads are plum, which has more blue than green, unlike skin
        skirt = smoothstep(-.004, .004, y / shape[0] - painting.plaid[0]) * (1 - smoothstep(-.004, .004, y / shape[0] - painting.plaid[1]))
        red = np.maximum(red, smoothstep(.03, .12, np.minimum(r, b * 1.25) - g) * skirt * .9)
    emblem = np.zeros(shape)
    if painting.emblem:
        emblem = 1 - smoothstep(.98, 1.01, (((x / shape[1] - painting.emblem[0]) / painting.emblem[2])**4
                                            + ((y / shape[0] - painting.emblem[1]) / painting.emblem[3])**4)**.25)
        emblem = emblem * (1 - smoothstep(.12, .3, light)) * (alpha > .9)
        pieces, count = ndimage.label(emblem > .1)  # specks of shadow are dark too
        sizes = ndimage.sum_labels(emblem > .1, pieces, range(count + 1))
        emblem = emblem * (sizes > .01 * sizes.sum())[pieces]
        red = np.maximum(red, emblem)
    red = smoothstep(.25, .75, blur(red, 2.2 * f))

    # And what's lime, which is far greener than skin or hair.
    if painting.inks.neon == "cyan":  # or cyan, which nothing else is
        lime = smoothstep(.08, .26, np.minimum(g, b) - r)
    elif painting.inks.neon == "mint":  # hardly a color at all, but everything else is gray, or warmer
        lime = smoothstep(.015, .05, blur(np.minimum(g, b) - r, 2 * f)) * smoothstep(.12, .24, light) * (1 - face)
    elif painting.inks.neon == "cobalt":
        lime = smoothstep(.1, .28, b - np.maximum(r, g))
    elif painting.inks.neon == "yellow":  # with a little more red than lime, but nowhere near as much as skin
        lime = smoothstep(.1, .28, np.minimum(r, g) - b) * smoothstep(-.17, -.1, g - r)
    elif painting.inks.neon == "violet":  # her lips have no blue, and her eyes have no red
        lime = smoothstep(.1, .3, np.minimum(r * 1.3, b) - g)
    else:
        lime = smoothstep(.1, .3, np.minimum(r, g) - b) * smoothstep(-.09, -.02, g - r)
    lime = smoothstep(.2, .7, blur(lime, 1.2 * f)) * (painting.inks.acid is not None)

    # Three brushes, and the face is only touched by the smallest.
    large = kuwahara([light, red, lime], light, 21 * f)
    medium = kuwahara([light, red, lime], light, 11 * f)
    small = kuwahara([light, red, lime], light, 4.5 * f)
    detail = np.clip(smoothstep(.02, .09, blur(np.hypot(ndimage.sobel(light, 0), ndimage.sobel(light, 1)) / 8 * f, 9 * f)), 0, 1)
    body = [m * detail + l * (1 - detail) for m, l in zip(medium, large)]
    tone, painted_red, painted_lime = [s * face + p * (1 - face) for s, p in zip(small, body)]

    # Her clothes are nearly black. Open up the shadows so that they have folds,
    # and push the skin and hair toward bare paper.
    tone = np.clip(tone, 0, 1)
    tone = np.interp(tone, [0, .05, .11, .2, .34, .5, .66, .82, 1], [0, .04, .13, .27, .42, .63, .82, .94, 1])

    tights = np.zeros(shape)
    if painting.tights:
        tights = smoothstep(0, .02, x / shape[1] - painting.tights[0]) * smoothstep(0, .03, y / shape[0] - painting.tights[1])
        tights = tights * (1 - smoothstep(.5, .6, blur(light, 6 * f)))  # not her hand
        if len(painting.tights) > 2:
            tights = tights * (1 - smoothstep(0, .02, x / shape[1] - painting.tights[2]))
        tone = tone * (1 - .4 * tights)

    if painting.plain:
        plain = smoothstep(-.006, .006, y / shape[0] - painting.plain[0]) * (1 - smoothstep(-.006, .006, y / shape[0] - painting.plain[1]))
        plain = plain * (1 - smoothstep(.1, .2, blur(r - b, 3 * f)))  # not skin
        flat = painting.plain[2] if len(painting.plain) > 2 else .09
        tone = tone * (1 - .9 * plain) + flat * plain

    # Only the brightest of it shines. Skin and hair are much warmer.
    if painting.chrome:
        chrome = (1 - smoothstep(.05, .11, blur(r - b, 5 * f))) * smoothstep(-.004, .004, y / shape[0] - painting.chrome)
        polished = np.interp(blur(light, 3 * f), [.1, .4, .58, .7, .8, .9], [.03, .1, .24, .42, .72, .97])
        tone = tone * (1 - chrome) + polished * chrome
        tights = np.maximum(tights, chrome)

    # The same for gold.
    if painting.armor:
        polished = np.interp(blur(light, 2 * f), [.06, .3, .5, .64, .76, .86, .96], [.02, .07, .16, .27, .46, .78, 1])
        # Her midriff is one flat wash too, with only a little of its shading.
        shading = np.clip(blur(light, 6 * k) - blur(light, 70 * k), -.2, .06)
        bare = smoothstep(.31, .33, y / shape[0]) * (1 - smoothstep(.73, .75, x / shape[1])) * smoothstep(.5, .7, tone)
        tone = tone * (1 - .75 * bare) + (.68 + shading) * .75 * bare
        tone = tone * (1 - armor) + polished * armor
        tights = np.maximum(tights, armor)

    # The chest is one flat wash, so that the face stays the brightest thing.
    if painting.chest:
        chest_x, chest_y, radius_x, radius_y = painting.chest
        chest = np.exp(-(((x / shape[1] - chest_x) / radius_x)**2 + ((y / shape[0] - chest_y) / radius_y)**2)**2)
        chest = chest * smoothstep(.3, .5, tone)
        tone = tone * (1 - .75 * chest) + .66 * .75 * chest

    # Paint doesn't quite keep to the lines, and where the paper was still wet
    # it has no edges at all.
    loose, = warp([tone], 11 * f, 120 * k, 15)
    washed = wash(loose, 5 if painting.brush == 1 else 8, 11, 1, f)
    wet = smoothstep(.42, .7, noise(shape, 330 * k, 17, 3))
    washed = washed * (1 - .7 * wet) + blur(loose, 9 * f) * .7 * wet
    fine = .3 * wash(tone, 7, 13, .4, f) + .7 * tone
    tone = fine * face + washed * (1 - face)

    # Pigment settles into the paper, most of all in the middle tones.
    paper = noise(shape, 5 * k, 21, 2) * .6 + noise(shape, 60 * k, 22) * .4
    middling = 4 * tone * (1 - tone)
    tone = tone + (paper - .5) * .2 * middling * (1 - .75 * face)

    # Blooms, where water pushed the pigment away.
    blooms = noise(shape, 210 * k, 31, 5)
    rings = np.exp(-((blooms - .62) / .012)**2) + .6 * np.exp(-((blooms - .4) / .009)**2)
    tone = tone - rings * (.1 if painting.armor is None else .025) * smoothstep(.12, .4, tone) * (1 - face) * (1 - tights)

    skips = smoothstep(.2, .5, noise(shape, 26 * k, 41))
    lines = np.maximum(pen(light, 1.7 * f, 75, .002) * face, pen(light, 2.6 * f, 60, .002) * (1 - face) * .8 * skips)
    # Only over what's truly dark in the drawing: creases in skin and strands of
    # hair are left to the wash, or they age her.
    lines = np.clip(lines, 0, 1) * (1 - smoothstep(.3, .52, blur(light, 1.2)))
    tone = np.clip(tone * (1 - .93 * lines), 0, 1)

    # Glints: chalk on the eyes, lace, and metal.
    glints = smoothstep(.05, .14, light - blur(light, 9 * f)) * smoothstep(.42, .7, light)
    tone = np.clip(tone + glints * .3 * (.35 + .65 * face), 0, 1)

    color = ramp(tone, painting.inks.paper)
    red_tone = np.clip(np.interp(light * (1.9 if painting.plum else 1), [.05, .2, .36, .6, .85], [.02, .34, .58, .82, 1]) - .3 * lines, 0, 1)
    painted_red = np.maximum(painted_red, emblem)  # the brushes lose its thin lines
    red_tone = np.maximum(red_tone, .72 * smoothstep(0, .3, emblem))
    painted_red = np.clip(painted_red, 0, 1)[..., None]
    color = color * (1 - painted_red) + ramp(red_tone, painting.inks.lips) * painted_red
    if painting.inks.acid:
        # Its folds are washes like everything else's, but starting from neon.
        lime_tone = np.interp(light, [.04, .16, .4, .62, .85], [0, .2, .55, .8, 1])
        lime_tone = .5 * wash(lime_tone, 6, 19, .8, f) + .5 * lime_tone - .5 * lines + (paper - .5) * .14
        # The brushes lose thin lines of it, like the piping on her boots.
        painted_lime = np.clip(np.maximum(painted_lime, lime), 0, 1)[..., None]
        color = color * (1 - painted_lime) + ramp(np.clip(lime_tone, 0, 1), painting.inks.acid) * painted_lime

    color = paint_eyes(color, light, r - b, painting)

    # Onto the canvas.
    nearest = ndimage.distance_transform_edt(alpha < min(.5, painting.solid), return_distances=False, return_indices=True)
    color = np.dstack([place(color[..., i][tuple(nearest)], painting, "edge") for i in range(3)])
    canvas_alpha = place(alpha, painting)

    # A wet edge: wobbly everywhere but the face, and in places fraying.
    canvas_face = place(face, painting)
    frayed, = warp([canvas_alpha], 20 * f, 70 * f, 51)
    wobbly, = warp([canvas_alpha], 7 * f, 40 * f, 53)
    where = smoothstep(.5, .72, noise(canvas_alpha.shape, 260 * k, 55)) * (1 - canvas_face)
    edge = wobbly * (1 - where) + np.minimum(1, .6 * frayed + .4 * blur(canvas_alpha, 16 * f)) * where
    canvas_alpha = edge * (1 - canvas_face) + canvas_alpha * canvas_face

    return color, canvas_alpha


def drips(source, starts, seed, reach=420):
    """Runs of paint from the edge of what's in `source`, 0 to 1. Each start is
    about where, as x and y, and a length and width. Whichever edge is closest
    below there is where it really starts, up to `reach` away."""
    height, width = source.shape
    painted = np.zeros(source.shape)

    def edge_below(x, y):
        """Where the paint around (x, y) ends, if there is any."""
        if not 0 <= x < width:
            return None
        column = blur(source[:, int(x)], 3) > .1
        if column[y]:
            gaps = np.flatnonzero(~column[y:y + reach])
            return y + gaps[0] if len(gaps) else None
        above = np.flatnonzero(column[max(y - reach, 0):y])
        return max(y - reach, 0) + above[-1] if len(above) else None

    def run(rng, x, y, length, thick):
        # From the closest place where there's enough paint above for it to have
        # come from, and not the side of a puddle, or nothing at all.
        y = int(np.clip(y, 0, height - 1))
        for offset in sorted(range(-180, 181, 12), key=abs):
            edge = edge_below(x + offset, y)
            if edge is None or edge < thick * 4:
                continue
            across = np.linspace(x + offset - thick * 2, x + offset + thick * 2, 9).astype(int)
            if across[0] >= 0 and across[-1] < width and source[int(edge - thick * 3), across].min() > .1:
                x += offset
                break
        else:
            return
        edge = int(edge - thick * rng.uniform(.8, 2))  # it's still wide where it leaves

        # It starts as a swelling in the paint, well before there's a line.
        lead = int(thick * rng.uniform(5, 9))
        first, last = max(edge - lead, 0), min(int(edge + length + thick * 3), height)
        if last - first < 8:
            return
        rows = np.arange(first, last)
        along = (rows - edge) / length  # 0 at the edge, 1 at the end

        # It wanders, and goes around things in the paper.
        knots = np.arange(-lead - 60, length + 140, 60)
        path = np.cumsum(rng.normal(0, 1, len(knots)) * rng.uniform(1, 2.6))
        path = path - np.interp(0, knots, path)
        center = x + ndimage.gaussian_filter1d(np.interp(rows - edge, knots, path), 14)

        # Wide where it gathers, then a thread that's thicker where it slowed down.
        slowed = ndimage.gaussian_filter1d(np.interp(rows - edge, knots, rng.uniform(.55, 1.3, len(knots))), 9)
        gather = np.exp(-np.maximum(rows - edge, 0) / (thick * rng.uniform(1.4, 3.2)))
        half = thick * (.38 * slowed * (1 - .45 * np.clip(along, 0, 1)) + rng.uniform(.4, 1) * gather)
        dry = rng.random() < .42
        if dry:  # nothing left by the end
            half = half * np.sqrt(smoothstep(1.02, .45, along))
            strength = .3 + .7 * smoothstep(1, .3, along)
        else:  # the last of it hangs in a drop, with a point at the top
            tail = (rows - edge - length) / thick
            half = np.where(tail < 0, half + thick * rng.uniform(.22, .42) * np.exp(tail / 1.7),
                            (half + thick * .3) * np.sqrt(np.clip(1 - (tail / .95)**2, 0, 1)))
            strength = .62 + .3 * smoothstep(.5, 1, along)
        strength = strength * smoothstep(edge - lead * .4, edge + thick * 6, rows)**.8

        # Thin in the middle, with pigment at its sides like any other puddle.
        margin = int(half.max() + np.abs(center - x).max() + 4)
        left, right = max(int(x) - margin, 0), min(int(x) + margin, width)
        if right <= left:
            return
        off = np.abs(np.arange(left, right)[None] - center[:, None])
        inside = np.clip(half[:, None] - off + .5, 0, 1)
        rim = np.exp(-((half[:, None] - off - 1) / 1.6)**2)
        paint = inside * np.clip(.84 + .16 * rim, 0, 1) * strength[:, None]
        painted[first:last, left:right] = np.maximum(painted[first:last, left:right], paint)

    for number, (x, y, length, thick) in enumerate(starts):
        rng = np.random.default_rng([seed, number])
        x += rng.normal(0, thick * 2.5)
        run(rng, x, y, length * rng.uniform(.7, 1.2), thick * rng.uniform(.8, 1.15))
        for _ in range(rng.choice([0, 1, 2], p=[.45, .38, .17])):  # little ones beside it
            run(rng, x + rng.choice([-1, 1]) * thick * rng.uniform(2, 6), y, length * rng.uniform(.08, .38), thick * rng.uniform(.4, .7))
    return painted


def spatter(shape, center, spread, count, sizes, seed):
    """Flecks of paint thrown from a loaded brush."""
    rng = np.random.default_rng(seed)
    image = Image.new("L", (shape[1], shape[0]), 0)
    draw = ImageDraw.Draw(image)
    for _ in range(count):
        angle, distance = rng.uniform(0, 2 * np.pi), abs(rng.normal(0, 1))
        x, y = center[0] + np.cos(angle) * distance * spread[0], center[1] + np.sin(angle) * distance * spread[1]
        r = sizes[0] + (sizes[1] - sizes[0]) * rng.random()**5
        draw.ellipse([x - r, y - r * rng.uniform(.8, 1.2), x + r, y + r], fill=int(rng.uniform(120, 255)))
    # Nothing that lands on paper is round.
    flecks, = warp([np.asarray(image, float) / 255], 4, 26, seed + 1)
    return blur(flecks, 1)


def stain(field, threshold, seed):
    """A dried puddle where field is over threshold: thin and cloudy in the
    middle, with paint gathered at a crisp, crinkled edge.
    """
    shape = field.shape
    field = field + (noise(shape, 300, seed, 6) - .5) * .62 + (noise(shape, 34, seed + 1, 3) - .5) * .07
    over = field - threshold
    inside = smoothstep(0, .012, over)
    rim = np.exp(-(over / .022)**2) * inside
    body = .34 + .66 * smoothstep(0, .42, over)
    return inside * body * (.62 + .38 * noise(shape, 170, seed + 2, 5)) + rim * .16


# Where the paint behind her goes, for each pose. Pools are a center, radii, and
# strength, runs are like drips, and flecks are a center, spread, count, and size.
# What's _wide is only in the wide version for /astrid.
STANDING = {
    "seed": 0,
    "height": CANVAS[1],
    # Thick behind the head and shoulders, narrowing down to the boots, and in the
    # wide one, across the page, thinning out toward the text at the top left.
    "pale": [(960, 760, 760, 760, 1), (980, 1650, 560, 900, .9), (980, 2850, 640, 330, .72)],
    "pale_wide": [(500, 2050, 1150, 780, .8), (-250, 2700, 800, 520, .74), (1500, 2300, 700, 1100, .78), (1000, 900, 1150, 900, .85)],
    "halo": [(1010, 640, 520, 470, 1), (1000, 1720, 330, 520, .8)],
    "halo_wide": [(330, 2280, 520, 300, .74)],
    "pale_runs": [(520, 1500, 620, 9), (640, 1900, 760, 7), (1405, 1720, 900, 10), (1500, 1350, 520, 6),
                  (330, 1080, 700, 8), (1560, 1010, 480, 7), (1290, 2400, 560, 7)],
    "pale_runs_wide": [(-120, 2200, 640, 9), (60, 2420, 520, 7), (-420, 2500, 430, 8), (1830, 1500, 900, 9), (1760, 2100, 620, 6)],
    "pale_flecks": [((960, 900), (640, 640), 420, 13)],
    "pale_flecks_wide": [((200, 2100), (800, 600), 380, 15)],
    "stain": [(560, 560, 330, 300, 1), (470, 900, 180, 260, .8)],
    "stain_wide": [(1590, 1900, 250, 330, .9)],  # one more, low on the other side of her
    "stain_runs": [(400, 900, 760, 11), (505, 1000, 1130, 14), (585, 960, 500, 8), (330, 800, 420, 7)],
    "stain_runs_wide": [(1540, 2050, 760, 12), (1650, 2000, 980, 9), (1455, 1980, 470, 7)],
    "stain_flecks": [((520, 640), (330, 330), 190, 15)],
    "stain_flecks_wide": [((1600, 1900), (260, 330), 130, 14)],
    "acid": [(1560, 1130, 230, 260, 1), (330, 1560, 200, 170, .8)],
    "acid_wide": [(-130, 2250, 330, 250, .92)],
    "acid_runs": [(1500, 1180, 640, 9), (1610, 1200, 1010, 12), (1690, 1130, 420, 7), (300, 1600, 560, 9)],
    "acid_runs_wide": [(-190, 2300, 560, 10), (-60, 2330, 760, 8), (-300, 2280, 300, 7)],
    "acid_flecks": [((1500, 1000), (300, 420), 170, 14), ((450, 1300), (330, 500), 130, 11)],
}
# Her head's further right, and there's paint behind all of her skirt and its train,
# which would be lost on black.
STANDING_VICTORIAN = STANDING | {
    "seed": 1200,
    "pale": [(1100, 760, 720, 740, 1), (930, 1900, 800, 900, .92), (820, 2850, 860, 330, .8)],
    "halo": [(1170, 620, 500, 460, 1), (420, 2080, 360, 420, .84), (1640, 1500, 260, 420, .8)],
    "stain": [(600, 600, 320, 300, 1), (510, 950, 180, 250, .8)],
    "stain_wide": [(1880, 2150, 240, 320, .9)],
    "stain_runs": [(420, 900, 620, 9), (510, 1020, 1040, 14), (600, 960, 460, 8), (360, 800, 420, 7)],
    "stain_runs_wide": [(1830, 2300, 700, 12), (1930, 2250, 900, 9), (1760, 2220, 420, 7)],
    "stain_flecks": [((560, 680), (320, 330), 190, 15)],
    "stain_flecks_wide": [((1880, 2150), (240, 320), 130, 14)],
}
# There's paint behind her sleeves and train, and red over her lowered hand.
STANDING_NOCTURNE = STANDING | {
    "seed": 1500,
    "pale": [(1020, 760, 740, 720, 1), (960, 1900, 860, 940, .92), (940, 2850, 900, 330, .82)],
    "halo": [(1030, 640, 520, 460, 1), (420, 2150, 330, 480, .8), (1480, 1900, 300, 520, .8)],
    "stain": [(470, 700, 300, 310, 1), (360, 1060, 180, 240, .8)],
    "stain_wide": [(1900, 2250, 240, 320, .9)],
    "stain_runs": [(300, 980, 620, 9), (380, 1120, 1040, 14), (470, 1020, 460, 8), (240, 900, 420, 7)],
    "stain_runs_wide": [(1850, 2400, 600, 12), (1950, 2350, 800, 9), (1780, 2320, 420, 7)],
    "stain_flecks": [((430, 760), (310, 340), 190, 15)],
    "stain_flecks_wide": [((1900, 2250), (240, 320), 130, 14)],
}
# There's paint behind her rucksack and parasol, and the red's over her lantern, as
# if it's what is lighting it.
STANDING_HIKER = STANDING | {
    "seed": 1600,
    "pale": [(1060, 760, 740, 720, 1), (960, 1800, 820, 900, .92), (1000, 2850, 800, 330, .8)],
    "halo": [(1090, 640, 520, 460, 1), (880, 2150, 380, 480, .8), (1600, 1900, 230, 520, .8)],
    "stain": [(380, 1330, 290, 320, 1), (300, 1000, 190, 220, .8)],
    "stain_wide": [(1880, 2250, 240, 320, .9)],
    "stain_runs": [(250, 1580, 520, 9), (350, 1640, 940, 14), (450, 1600, 460, 8), (180, 1500, 420, 7)],
    "stain_runs_wide": [(1830, 2400, 600, 12), (1930, 2350, 800, 9), (1760, 2320, 420, 7)],
    "stain_flecks": [((370, 1260), (310, 340), 190, 15)],
    "stain_flecks_wide": [((1880, 2250), (240, 320), 130, 14)],
}
STANDING_ATTENDANT = STANDING | {
    "seed": 1800,
    "pale": [(1040, 760, 720, 740, 1), (1000, 1650, 600, 900, .92), (1000, 2850, 640, 330, .8)],
    "halo": [(1060, 640, 500, 470, 1), (1000, 1500, 520, 420, .8), (1000, 2900, 360, 260, .8)],
    "stain": [(520, 880, 290, 310, 1), (430, 1220, 180, 230, .8)],
    "stain_runs": [(340, 1130, 620, 9), (430, 1300, 1040, 14), (540, 1190, 460, 8), (290, 1050, 420, 7)],
    "stain_flecks": [((480, 940), (310, 340), 190, 15)],
}
# And behind the cord and both of her shoes.
STANDING_OPERATOR = STANDING | {
    "seed": 1900,
    "pale": [(1060, 760, 780, 740, 1), (1080, 1700, 840, 900, .92), (1080, 2750, 780, 420, .85)],
    "halo": [(1060, 640, 520, 460, 1), (1500, 1150, 330, 430, .9), (1400, 2450, 420, 420, .85), (620, 1550, 330, 300, .8)],
    "stain": [(480, 700, 290, 310, 1), (390, 1040, 180, 230, .8)],
    "stain_runs": [(300, 960, 620, 9), (390, 1120, 1040, 14), (490, 1010, 460, 8), (250, 880, 420, 7)],
    "stain_flecks": [((440, 760), (310, 340), 190, 15)],
}
STANDING_ATOMIC = STANDING | {
    "seed": 2000,
    "pale": [(1060, 760, 760, 740, 1), (1040, 1650, 720, 900, .92), (1060, 2850, 700, 340, .85)],
    "halo": [(1080, 640, 520, 460, 1), (1300, 1500, 420, 420, .85), (760, 2150, 300, 320, .6), (1100, 2900, 420, 260, .85)],
    "stain": [(480, 780, 290, 310, 1), (390, 1120, 180, 230, .8)],
    "stain_runs": [(300, 1030, 620, 9), (390, 1200, 1040, 14), (490, 1090, 460, 8), (250, 950, 420, 7)],
    "stain_flecks": [((400, 900), (280, 340), 190, 15)],
}
# And behind the filing cabinet.
STANDING_KEEPER = STANDING | {
    "seed": 2100,
    "pale": [(1080, 760, 760, 740, 1), (960, 1750, 880, 900, .92), (900, 2800, 860, 380, .85)],
    "halo": [(1120, 640, 520, 460, 1), (1250, 1750, 420, 520, .85), (380, 1950, 340, 520, .85), (900, 2850, 620, 280, .85)],
    "stain": [(470, 700, 290, 310, 1), (380, 1040, 180, 230, .8)],
    "stain_runs": [(300, 960, 620, 9), (390, 1120, 1040, 14), (490, 1010, 460, 8), (250, 880, 420, 7)],
    "stain_flecks": [((400, 800), (290, 340), 190, 15)],
}
# It's darker behind her tray, so that the glass on it shows.
STANDING_WAITRESS = STANDING | {
    "seed": 2200,
    "pale": [(960, 800, 640, 740, 1), (1000, 1700, 740, 900, .92), (960, 2800, 740, 380, .85)],
    "halo": [(930, 760, 440, 480, 1), (1250, 1350, 360, 420, .85), (1300, 2350, 380, 420, .8), (820, 2850, 520, 260, .85)],
    "stain": [(400, 900, 290, 310, 1), (340, 1240, 180, 230, .8)],
    "stain_runs": [(230, 1160, 620, 9), (320, 1320, 1040, 14), (420, 1210, 460, 8), (180, 1080, 420, 7)],
    "stain_flecks": [((360, 980), (290, 340), 190, 15)],
}
# She's nearly a silhouette, so this is what shows her: it's brightest along the
# edges of her wings, all the way around, with a bigger stain than usual.
STANDING_HERALD = STANDING | {
    "seed": 2340,
    "narrow": True,
    "pale": [(950, 1000, 900, 900, 1), (950, 1800, 900, 1000, 1), (950, 2650, 820, 560, 1)],
    "halo": [(960, 640, 520, 440, 1.2), (330, 900, 330, 520, 1.1), (1600, 900, 330, 520, 1.15), (230, 1600, 300, 620, 1.1), (1690, 1600, 300, 620, 1.15),
             (950, 2100, 460, 620, 1.2), (420, 2380, 420, 460, 1.15), (1480, 2380, 420, 460, 1.15), (900, 2750, 560, 320, 1.1)],
    "stain": [(330, 760, 400, 420, 1.1), (250, 1250, 260, 420, .95)],
    "stain_runs": [(90, 1300, 820, 9), (180, 1500, 1240, 15), (290, 1400, 700, 9), (60, 1100, 520, 7), (380, 1200, 420, 7)],
    "stain_flecks": [((290, 760), (330, 420), 230, 16)],
}
# There's paint behind her sword too.
STANDING_AURELIA = STANDING | {
    "seed": 2400,
    "pale": [(1100, 760, 760, 740, 1), (960, 1700, 900, 950, .95), (950, 2800, 860, 380, .85)],
    "halo": [(1200, 620, 540, 460, 1), (430, 1250, 420, 420, .9), (420, 2150, 360, 520, .85), (1600, 1600, 260, 460, .85), (1150, 2750, 620, 330, .85)],
    "stain": [(420, 620, 290, 310, 1), (300, 960, 180, 230, .8)],
    "stain_runs": [(210, 880, 620, 9), (300, 1040, 1040, 14), (400, 930, 460, 8), (160, 800, 420, 7)],
    "stain_flecks": [((360, 720), (290, 340), 190, 15)],
}
# And behind her arms, which are apart from the rest of her.
STANDING_ANDROID = STANDING | {
    "seed": 2500,
    "pale": [(1080, 760, 780, 740, 1), (1040, 1650, 760, 950, .95), (1080, 2800, 780, 380, .85)],
    "halo": [(1040, 640, 540, 460, 1), (640, 1500, 330, 440, .9), (1420, 1450, 330, 480, .9), (1040, 2150, 420, 480, .85), (1200, 2850, 560, 280, .85)],
    "stain": [(440, 740, 290, 310, 1), (350, 1080, 180, 230, .8)],
    "stain_runs": [(260, 1000, 620, 9), (350, 1160, 1040, 14), (450, 1050, 460, 8), (210, 920, 420, 7)],
    "stain_flecks": [((400, 800), (290, 340), 190, 15)],
}
# She's all in black with her back to us, so there's paint behind all of her, and the
# red is behind her, away from where she's pointing the camera.
STANDING_PHOTOGRAPHER = STANDING | {
    "seed": 2600,
    "pale": [(1020, 760, 780, 740, 1), (900, 1700, 740, 950, .95), (880, 2800, 760, 380, .85)],
    "halo": [(1080, 620, 540, 460, 1), (1200, 1150, 420, 420, .85), (900, 1750, 460, 520, .9), (760, 2450, 480, 460, .85)],
    "stain": [(420, 760, 290, 310, 1), (330, 1100, 180, 230, .8)],
    "stain_runs": [(240, 1020, 620, 9), (330, 1180, 1040, 14), (430, 1070, 460, 8), (190, 940, 420, 7)],
    "stain_flecks": [((380, 820), (290, 340), 190, 15)],
}
# Her skirt, tights, and shoes are what would be lost on black.
STANDING_EDITOR = STANDING | {
    "seed": 2700,
    "pale": [(1060, 760, 740, 720, 1), (1010, 1650, 680, 900, .95), (1050, 2850, 760, 340, .85)],
    "halo": [(1060, 560, 520, 440, 1), (1010, 1600, 520, 400, .9), (1060, 2200, 420, 460, .8), (1060, 2850, 740, 330, .95)],
    "stain": [(470, 760, 300, 310, 1), (360, 1120, 180, 240, .8)],
    "stain_wide": [(1900, 2250, 240, 320, .9)],
    "stain_runs": [(300, 1040, 620, 9), (380, 1180, 1040, 14), (470, 1080, 460, 8), (240, 960, 420, 7)],
    "stain_runs_wide": [(1850, 2400, 600, 12), (1950, 2350, 800, 9), (1780, 2320, 420, 7)],
    "stain_flecks": [((430, 820), (310, 340), 190, 15)],
    "stain_flecks_wide": [((1900, 2250), (240, 320), 130, 14)],
}
# Her hair's black too, so it's brightest behind her head, and there's paint behind all of her.
STANDING_LOLITA = STANDING | {
    "seed": 2800,
    "pale": [(1050, 720, 780, 740, 1), (1050, 1500, 800, 800, 1), (1030, 2300, 640, 700, .95), (1030, 2850, 760, 340, .9)],
    "halo": [(1040, 520, 540, 460, 1), (720, 1020, 320, 420, .9), (1380, 1050, 320, 420, .9), (1050, 1620, 720, 420, .9), (1010, 2250, 460, 480, .9), (1020, 2850, 700, 320, .95)],
    "stain": [(400, 700, 290, 310, 1), (310, 1040, 180, 230, .8)],
    "stain_runs": [(220, 960, 620, 9), (310, 1120, 1040, 14), (410, 1010, 460, 8), (170, 880, 420, 7)],
    "stain_flecks": [((360, 760), (290, 340), 190, 15)],
}
# The same, and it's brightest behind her tights, which are blacker than the page.
STANDING_ROSE = STANDING | {
    "seed": 2900,
    "pale": [(1060, 760, 740, 720, 1), (1060, 1500, 760, 760, 1), (980, 2300, 640, 720, 1), (960, 2850, 720, 340, .9)],
    "halo": [(1040, 560, 540, 460, 1), (1080, 1450, 680, 460, .9), (980, 2050, 500, 520, 1), (960, 2500, 500, 420, 1), (950, 2850, 640, 320, .95)],
    "stain": [(420, 760, 290, 310, 1), (330, 1100, 180, 230, .8)],
    "stain_runs": [(240, 1020, 620, 9), (330, 1180, 1040, 14), (430, 1070, 460, 8), (190, 940, 420, 7)],
    "stain_flecks": [((380, 820), (290, 340), 190, 15)],
}
# The red starts on her other side, by her raised hand.
STANDING_PLAID = STANDING | {
    "seed": 700,
    "stain": [(1420, 620, 270, 300, 1), (1530, 960, 170, 230, .8), (430, 1500, 190, 210, .8)],
    "stain_wide": [(-60, 2150, 290, 260, .9)],
    "stain_runs": [(1330, 850, 560, 9), (1450, 1000, 1130, 14), (1560, 1060, 720, 10), (1625, 950, 420, 7), (380, 1600, 620, 10), (480, 1620, 900, 8)],
    "stain_runs_wide": [(-130, 2280, 560, 11), (10, 2260, 760, 8)],
    "stain_flecks": [((1450, 700), (300, 330), 190, 15), ((440, 1500), (220, 240), 90, 11)],
    "stain_flecks_wide": [((-60, 2150), (300, 260), 120, 14)],
}
STANDING_CYAN = STANDING | {
    "seed": 800,
    "acid": [(1500, 820, 250, 260, 1), (360, 1700, 230, 190, .85)],
    "acid_runs": [(1430, 900, 560, 9), (1545, 960, 1080, 12), (1640, 880, 460, 7), (300, 1760, 480, 8), (410, 1780, 760, 10)],
    "acid_flecks": [((1480, 800), (300, 380), 170, 14), ((380, 1650), (300, 360), 130, 11)],
}
# Her feet are apart, and her dreads are held out to one side.
STANDING_GLACIER = STANDING | {
    "seed": 1300,
    "pale": [(960, 760, 780, 760, 1), (980, 1700, 640, 900, .9), (980, 2850, 740, 330, .74)],
    "halo": [(1010, 640, 540, 470, 1), (960, 1950, 400, 480, .82)],
    "stain": [(480, 620, 300, 290, 1), (400, 940, 180, 240, .8)],
    "stain_runs": [(320, 900, 620, 9), (420, 1020, 1080, 14), (505, 980, 460, 8), (260, 820, 420, 7)],
    "stain_flecks": [((450, 680), (310, 330), 190, 15)],
    "acid": [(1610, 1240, 220, 260, 1), (960, 2200, 220, 180, .85)],
    "acid_runs": [(1550, 1310, 640, 9), (1660, 1340, 980, 12), (1740, 1250, 420, 7), (890, 2260, 420, 8), (985, 2290, 600, 10)],
    "acid_flecks": [((1580, 1150), (280, 420), 170, 14), ((950, 2150), (330, 300), 130, 11)],
}
# Her stance is wide and her head's further right, with a puddle between her boots.
STANDING_COBALT = STANDING | {
    "seed": 1100,
    "pale": [(1120, 720, 700, 720, 1), (1040, 1650, 620, 900, .9), (980, 2850, 760, 330, .74)],
    "halo": [(1240, 600, 480, 440, 1), (980, 1880, 400, 430, .84)],
    "stain": [(500, 560, 320, 300, 1), (420, 900, 180, 250, .8)],
    "stain_runs": [(330, 880, 620, 9), (430, 1000, 1080, 14), (520, 940, 460, 8), (270, 780, 420, 7)],
    "stain_flecks": [((470, 640), (320, 330), 190, 15)],
    "acid": [(1640, 1180, 210, 270, 1), (930, 2080, 230, 190, .92)],
    "acid_runs": [(1590, 1260, 640, 9), (1690, 1280, 980, 12), (1770, 1180, 420, 7), (850, 2150, 420, 8), (950, 2170, 640, 11), (1030, 2140, 330, 7)],
    "acid_flecks": [((1620, 1100), (260, 420), 170, 14), ((930, 2050), (330, 300), 130, 11)],
}
# One hand's in the air and one knee's bent, so the pink is under her elbow, and
# there's a puddle between her boots.
STANDING_ULTRAVIOLET = STANDING | {
    "seed": 1400,
    "pale": [(1060, 740, 760, 740, 1), (1000, 1700, 640, 900, .9), (960, 2850, 760, 330, .76)],
    "halo": [(1080, 620, 540, 470, 1), (950, 1960, 420, 480, .84)],
    "stain": [(420, 1240, 230, 260, 1), (330, 1560, 170, 190, .8)],
    "stain_runs": [(300, 1450, 620, 9), (390, 1520, 980, 14), (480, 1400, 460, 8), (250, 1600, 420, 7)],
    "stain_flecks": [((410, 1280), (260, 360), 170, 15)],
    "acid": [(1700, 1330, 190, 270, 1), (980, 2260, 220, 190, .92)],
    "acid_runs": [(1640, 1420, 640, 9), (1730, 1440, 980, 12), (1800, 1340, 420, 7), (900, 2330, 420, 8), (1000, 2350, 560, 11), (1080, 2320, 330, 7)],
    "acid_flecks": [((1680, 1250), (230, 420), 170, 14), ((980, 2230), (320, 300), 130, 11)],
}
# One elbow's out and one foot's up behind her, with a puddle under it.
STANDING_HAZARD = STANDING | {
    "seed": 3000,
    "pale": [(1060, 760, 760, 740, 1), (1040, 1700, 640, 900, .9), (980, 2850, 740, 330, .76)],
    "halo": [(1060, 620, 540, 470, 1), (1080, 1960, 420, 480, .84)],
    "stain": [(470, 640, 300, 290, 1), (370, 980, 180, 240, .8)],
    "stain_runs": [(310, 920, 620, 9), (410, 1060, 1080, 14), (500, 980, 460, 8), (250, 840, 420, 7)],
    "stain_flecks": [((450, 700), (310, 330), 190, 15)],
    "acid": [(1630, 1180, 220, 270, 1), (640, 2140, 210, 190, .88)],
    "acid_runs": [(1570, 1260, 640, 9), (1680, 1290, 980, 12), (1760, 1190, 420, 7), (560, 2200, 420, 8), (670, 2230, 560, 11)],
    "acid_flecks": [((1610, 1100), (260, 420), 170, 14), ((640, 2110), (300, 300), 130, 11)],
}
# Her sleeves are wide and glow, so the brightest violet is away from them.
STANDING_BLACKLIGHT = STANDING | {
    "seed": 3100,
    "pale": [(1060, 760, 780, 740, 1), (1060, 1700, 660, 900, .9), (1000, 2850, 760, 330, .78)],
    "halo": [(1060, 620, 560, 470, 1), (1040, 2000, 460, 500, .86)],
    "stain": [(440, 620, 310, 300, 1), (350, 980, 190, 250, .85), (1660, 1560, 180, 220, .8)],
    "stain_runs": [(290, 920, 620, 9), (390, 1060, 1080, 14), (480, 980, 460, 8), (230, 840, 420, 7), (1640, 1680, 720, 10)],
    "stain_flecks": [((430, 690), (310, 330), 190, 15)],
    "acid": [(1660, 660, 200, 230, .95), (620, 2200, 220, 190, .9)],
    "acid_runs": [(1620, 760, 460, 8), (1700, 800, 760, 11), (1770, 720, 380, 7), (550, 2270, 420, 8), (650, 2290, 560, 11)],
    "acid_flecks": [((1640, 620), (230, 320), 170, 14), ((620, 2170), (300, 300), 130, 11)],
}
# Behind her head, and along the floor under her.
SEATED = {
    "seed": 900,
    "height": 2400,
    "pale": [(850, 640, 620, 560, 1), (1080, 1250, 800, 480, .92), (980, 1800, 620, 260, .6)],
    "pale_wide": [(-150, 1500, 850, 520, .78), (1550, 900, 700, 800, .74), (600, 1750, 1300, 380, .78)],
    "halo": [(830, 600, 430, 380, 1), (1250, 1130, 520, 300, .84)],
    "halo_wide": [(-50, 1600, 480, 240, .74)],
    "pale_runs": [(420, 1300, 520, 8), (700, 1720, 420, 7), (1180, 1700, 520, 10), (1560, 1500, 560, 8), (1700, 1420, 380, 6)],
    "pale_runs_wide": [(-300, 1700, 420, 9), (-90, 1750, 360, 7), (180, 1680, 480, 8), (1880, 1250, 620, 8)],
    "pale_flecks": [((950, 950), (680, 520), 420, 13)],
    "pale_flecks_wide": [((-100, 1500), (700, 420), 300, 15)],
    "stain": [(1330, 560, 330, 270, 1), (1540, 820, 200, 200, .85)],
    "stain_wide": [(-120, 1430, 270, 230, .9)],
    "stain_runs": [(1240, 740, 420, 8), (1370, 780, 1050, 13), (1500, 960, 760, 11), (1610, 940, 480, 8), (1150, 660, 300, 6)],
    "stain_runs_wide": [(-190, 1540, 480, 10), (-70, 1560, 620, 8)],
    "stain_flecks": [((1380, 640), (330, 290), 200, 15)],
    "stain_flecks_wide": [((-120, 1430), (290, 240), 120, 14)],
}


def paint_fog(inks, plan, wide=False):
    """The pale wash behind the figure, and colored ones, with their alpha."""
    seed = plan["seed"]
    before, after = WIDE if wide else (0, 0)
    width, height = CANVAS[0] + before + after, plan["height"]
    shape = (height, width)
    y, x = np.mgrid[0:height, 0:width].astype(float)
    x -= before  # so that everything's in the same place on both

    def pool(cx, cy, rx, ry):
        return np.exp(-(((x - cx) / rx)**2 + ((y - cy) / ry)**2))

    def run(source, starts, seed):
        return drips(source, [(start[0] + before, *start[1:]) for start in starts], seed)

    def fleck(cx, *args):
        return spatter(shape, (cx[0] + before, cx[1]), *args)

    def pools(places):
        field = np.maximum.reduce([pool(cx, cy, rx, ry) * strength for cx, cy, rx, ry, strength in places])
        if plan.get("narrow") and not wide:  # so that it ends in edges of its own, not at the canvas's
            out = (np.abs(x / CANVAS[0] * 2 - 1)**3.2 + np.abs(y / height * 2 - 1.02)**3.2)**(1 / 3.2)
            wander = np.clip((noise(shape, 420, seed + 201, 5) - .5) * .7, -.11, .12)
            field = field * (1 - smoothstep(.78, .98, out - wander))
        return field

    def more(name):  # what's in both sizes, and only in the wide one
        return plan[name] + (plan.get(f"{name}_wide", []) if wide else [])

    field = pools(more("pale"))
    outer = stain(field, .3, seed + 101)
    inner = stain(field, .56, seed + 111)
    halo = stain(pools(more("halo")), .5, seed + 116)
    pale = np.clip(outer * .22 + inner * .36 + halo * .55, 0, 1)
    pale = np.maximum(pale, run(pale, more("pale_runs"), seed + 7) * .4)
    for i, (at, spread, count, size) in enumerate(more("pale_flecks")):
        pale = np.maximum(pale, fleck(at, spread, count, (1, size), seed + 9 + 14 * i) * (.5 if i == 0 else .45))

    blood_field = pools(more("stain"))
    blood = np.maximum(stain(blood_field, .42, seed + 141) * .72, stain(blood_field, .62, seed + 146))
    blood = np.maximum(blood, run(blood, more("stain_runs"), seed + 17) * .85)
    for i, (at, spread, count, size) in enumerate(more("stain_flecks")):
        blood = np.maximum(blood, fleck(at, spread, count, (1, size), seed + 19 + 10 * i) * .9)
    blood = np.clip(blood * 1.15, 0, 1)

    # A neon edition gets another color, mostly on the other side of her.
    acid = np.zeros(shape)
    if inks.acid:
        acid_field = pools(more("acid"))
        acid = np.maximum(stain(acid_field, .46, seed + 151) * .72, stain(acid_field, .64, seed + 156))
        acid = np.maximum(acid, run(acid, more("acid_runs"), seed + 27) * .85)
        for i, (at, spread, count, size) in enumerate(more("acid_flecks")):
            acid = np.maximum(acid, fleck(at, spread, count, (1, size), seed + 33 + 4 * i) * .9)

    # Fade out at the edges of the canvas, where the picture would be cut off.
    edge = smoothstep(-before, 150 - before, x) * smoothstep(0, 110, CANVAS[0] + after - x)
    edge = edge * smoothstep(0, 90, y) * smoothstep(0, 260, height - y)

    pale, blood, acid = pale * edge, blood * edge, acid * edge
    color = ramp(pale, inks.wash) if inks.wash else ramp(.45 + .5 * pale, inks.paper)
    alpha = pale
    for paint, tones in ((blood, inks.stain), (acid, inks.acid)):
        if not paint.any():
            continue
        if inks.glow:  # light spilling from it onto the wall
            spill = np.clip(blur(paint, 60) * .32 * inks.glow, 0, 1) * edge
            alpha, color = over(spill, ramp(.75 + 0 * spill, tones), alpha, color)
        alpha, color = over(paint, ramp(paint, tones), alpha, color)
    return color, np.clip(alpha, 0, 1)


def over(top, top_color, bottom, bottom_color):
    """Paints one wash over another, as alpha and color."""
    alpha = np.clip(top + bottom * (1 - top), 0, 1)
    mix = np.clip(top / np.maximum(alpha, 1e-6), 0, 1)[..., None]
    return alpha, bottom_color * (1 - mix) + top_color * mix


def finish(color, alpha):
    rgba = np.dstack([color, alpha * 255])
    return Image.fromarray(np.clip(rgba, 0, 255).astype("uint8"), "RGBA")


def paint(painting):
    """The finished figure."""
    color, alpha = paint_figure(painting)
    left, top = painting.at

    # Ink running from her hem, hand, and sleeves, in the black of her clothes.
    ink = drips(alpha, [[side * painting.scale for side in (left + x, top + y, length, width)]
                              for x, y, length, width in painting.drips], 3, reach=round(140 * painting.scale))
    alpha, color = over(alpha, color, ink, np.array(painting.inks.paper[0][1]) * np.ones_like(color))
    if painting.lit:
        color, alpha = light_up(color, alpha, painting)
    return finish(color, alpha)


SILVER = [(0, (5, 8, 12)), (.3, (54, 64, 75)), (.6, (138, 151, 163)), (1, (240, 247, 252))]


def light_up(color, alpha, painting):
    """Her suit as silver, with clean edges and light brushwork, and then its lines
    turned on. It's darker than in the drawing, or the lines would be lost on it. Her
    skin keeps some of its own warmth, or the suit would be taken for it."""
    r, g, b, clean = load(painting)
    k = painting.scale
    light = .3 * r + .59 * g + .11 * b
    y = np.mgrid[:light.shape[0], :light.shape[1]][0] / light.shape[0]

    # Skin and hair are much warmer, and stop at her collar.
    suit = (1 - smoothstep(.03, .09, blur(r - b, 4 * k))) * smoothstep(.148, .156, y)
    metal = np.interp(blur(light, 1.2 * k), [.15, .4, .5, .6, .7, .78, .86, .95], [.03, .15, .23, .34, .53, .65, .73, .79])
    creases = np.clip(light - blur(light, 14 * k), -.12, .06)
    # Dabs of paint. The drawing's too smooth for a brush to leave any by itself, so it's
    # made a little uneven first. There are fewer where there's detail, like her fingers.
    uneven = np.clip(metal + (noise(metal.shape, 46 * k, 811, 3) - .5) * .13 * smoothstep(0, .3, metal), 0, 1)
    dabs = kuwahara([uneven], uneven, (8 if painting.scale == 1 else 6) * k)[0]
    busy = smoothstep(.02, .06, blur(np.abs(metal - blur(metal, 5 * k)), 9 * k))
    metal = dabs * (1 - .75 * busy) + metal * .75 * busy
    metal = np.clip(metal + creases * .7, 0, 1)

    # The lines are the only things that are both nearly white and that cold.
    smooth = blur(light, 1.5 * k)
    lines = smoothstep(.87, .93, smooth) * smoothstep(-.012, .01, blur(np.minimum(g, b) - r, 1.5 * k))
    lines = lines * smoothstep(.05, .13, smooth - blur(light, 30 * k)) * suit * smoothstep(.4, .9, clean)
    pieces, count = ndimage.label(lines > .3)
    sizes = ndimage.sum_labels(lines > .3, pieces, range(count + 1))
    bright = ndimage.mean(lines, pieces, range(count + 1))  # unlike a highlight
    lines = lines * ndimage.binary_dilation(((sizes > 250 * k * k) & (bright > .6))[pieces] & (pieces > 0), iterations=round(3 * k))

    # Her disc is the only thing that's black, and has the only wide ones. It's polished,
    # so it keeps the highlights around its rim, and hardly any of its light shows on it.
    filled = ndimage.grey_closing(lines, size=round(9 * k))
    wide = ndimage.binary_opening(filled > .5, iterations=round(8 * k))
    # Without specks, but as uneven as the others.
    lines = np.where(wide, filled * (.7 + .3 * smoothstep(.25, .6, noise(lines.shape, 26 * k, 821, 3))), lines)
    black = ndimage.binary_closing((blur(light, 1.5 * k) < .2) & (y > .156) | wide, iterations=round(18 * k))
    black = blur(black.astype(float), 1.5 * k)
    metal = ramp(metal * (1 - black) + np.clip(light, 0, .8) * black, SILVER)

    suit, lines = place(suit, painting)[..., None], place(lines, painting)
    metal = np.dstack([place(metal[..., i], painting, "edge") for i in range(3)])
    alpha, black = place(clean, painting), place(black, painting)
    own = np.dstack([place(channel, painting, "edge") for channel in (r, g, b)]) * 255
    warm = smoothstep(.02, .1, place(blur(r - b, 3 * k), painting, "edge"))[..., None]
    color = color * (1 - .5 * warm) + own * .5 * warm
    color = color * (1 - suit) + metal * suit

    halo = np.clip(blur(lines, 8 * k) * .9 + blur(lines, 26 * k) * 1.2 + blur(lines, 80 * k) * 1.5, 0, 1)
    cyan = np.array((70, 214, 255))
    # On her, it's light falling on the suit. Past her edges, it's in the air.
    color = 255 - (255 - color) * (1 - cyan / 255 * (halo * .75 * (1 - .8 * black))[..., None])
    color = color * (1 - lines[..., None]) + np.array((246, 255, 255)) * lines[..., None]
    alpha, color = over(alpha, color, halo * .85, cyan * np.ones_like(color))
    return color, alpha


# Trails of light, each a list of corners on the canvas, its width, and how bright it
# is. They only turn at right angles, unlike anything else in the theme.
TRAILS = (
    (((1120, 2960), (560, 2960), (560, 2240), (330, 2240), (330, 1180), (620, 1180), (620, 520)), 9, 1),
    (((1120, 3010), (430, 3010), (430, 2420), (190, 2420), (190, 1620)), 5, .7),
    (((1120, 2960), (1640, 2960), (1640, 1960), (1760, 1960), (1760, 900), (1560, 900), (1560, 430)), 9, 1),
    (((1120, 3010), (1540, 3010), (1540, 2300), (1690, 2300), (1690, 1500)), 5, .6),
)
TRAILS_WIDE = (
    (((560, 2960), (-240, 2960), (-240, 2500), (-620, 2500), (-620, 2120)), 7, .7),
    (((330, 1700), (-60, 1700), (-60, 1330)), 5, .45),
    (((430, 3010), (60, 3010), (60, 2640), (-420, 2640)), 5, .5),
)


def paint_trails(inks, wide=False):
    """What's behind her in the suit of light, where the others have paint."""
    before, after = WIDE if wide else (0, 0)
    width, height = CANVAS[0] + before + after, CANVAS[1]
    y, x = np.mgrid[0:height, 0:width].astype(float)
    x -= before

    lit = np.zeros((height, width))
    for corners, thick, bright in TRAILS + (TRAILS_WIDE if wide else ()):
        total = sum(abs(x2 - x1) + abs(y2 - y1) for (x1, y1), (x2, y2) in zip(corners, corners[1:]))
        gone = 0
        for (x1, y1), (x2, y2) in zip(corners, corners[1:]):
            length = abs(x2 - x1) + abs(y2 - y1)
            along = np.clip(((x - x1) * (x2 - x1) + (y - y1) * (y2 - y1)) / length**2, 0, 1)
            away = np.hypot(x - x1 - along * (x2 - x1), y - y1 - along * (y2 - y1))
            # Brightest at her feet, and gone by the other end.
            left = 1 - (gone + along * length) / total
            lit = np.maximum(lit, (1 - smoothstep(thick / 2 - 1, thick / 2 + 1, away)) * bright * left**.8)
            gone += length

    air = np.clip(blur(lit, 10) * .8 + blur(lit, 36) * 1.2, 0, 1)
    # A cold glow around her, and a pool of it on the floor.
    body = np.exp(-(((x - 1080) / 620)**2 + ((y - 1500) / 1250)**2)**1.4) * .34
    floor = np.exp(-(((x - 1100) / 640)**2 + ((y - 2985) / 95)**2)) * .6
    air = np.maximum(air, body + floor * (1 - body))

    edge = smoothstep(-before, 150 - before, x) * smoothstep(0, 110, CANVAS[0] + after - x)
    edge = edge * smoothstep(0, 260, y) * smoothstep(0, 200, height - y)
    alpha = np.clip(air + lit * (1 - air), 0, 1) * edge
    return ramp(np.maximum(lit, .28 + .5 * air), inks.stain), alpha


def leave_alone(painting):
    """The drawing as it came, in the same place as the painting of it."""
    *rgb, alpha = load(painting)
    pixels = np.array(finish(np.dstack([place(channel, painting) for channel in rgb]) * 255, place(alpha, painting)))
    # What's completely transparent is never seen, but an AVIF spends as much on its
    # color as on the rest.
    pixels[pixels[..., 3] == 0] = 0
    return Image.fromarray(pixels, "RGBA")


def cut_out(name, size, across, middle, level=False):
    """Part of a finished painting around her eyes, which are `middle` of the way
    down it. `across` is its width, in distances between them, and `level` tilts
    it so that they are too. It's cut from the file, so paint that first."""
    painting = PAINTINGS[f"{name}-fine"]
    drawing = open_drawing(painting)
    height = painting.height * painting.scale
    width = height * drawing.width / drawing.height
    left, top = [side * painting.scale for side in painting.at]
    if painting.sight:
        x, y = left + painting.sight[0] * width, top + painting.sight[1] * height
        step, angle = painting.sight[2] * width * across / size[0], 0
    else:
        (x1, y1), (x2, y2) = [(left + x * width, top + painting.down + y * height) for x, y, _ in painting.eyes]
        # Her far eye is closer to her nose, so this is a little toward the near one.
        aside = painting.aside if level else .46
        x, y = x1 + aside * (x2 - x1), y1 + aside * (y2 - y1)
        step = np.hypot(x2 - x1, y2 - y1) * across / size[0]
        angle = np.arctan2(y2 - y1, x2 - x1) if level else 0
    across_x, across_y = step * np.cos(angle), step * np.sin(angle)
    image = Image.open(OUT_DIR / f"{name}-fine.webp").convert("RGBa")  # so that clear pixels' colors don't bleed in
    return image.transform(size, Image.AFFINE, (
        across_x, -across_y, x - across_x * size[0] / 2 + across_y * size[1] * middle,
        across_y, across_x, y - across_y * size[0] / 2 - across_x * size[1] * middle,
    ), Image.BICUBIC).convert("RGBA")


def cut_face(name):
    """Her portrait, for a cameo or a photo booth."""
    return cut_out(name, (560, 700), 5.6, .47)


def tear_eyes(name):
    """Only her eyes, on a strip torn from a flyer that's been photocopied: dots
    of black on paper, except for the blue."""
    width, height = 1200, 290
    inks = PAINTINGS[name].inks
    pixels = np.asarray(cut_out(name, (width, height), 4.1, .55, level=True), float) / 255
    alpha = pixels[..., 3]
    rgb = pixels[..., :3] * alpha[..., None] + .1 * (1 - alpha[..., None])
    light = .3 * rgb[..., 0] + .59 * rgb[..., 1] + .11 * rgb[..., 2]
    blue = smoothstep(.16, .34, rgb[..., 2] - rgb[..., 0])

    y, x = np.mgrid[0:height, 0:width].astype(float)
    dot = 7.5
    u, v = (x + y) * np.pi / dot / np.sqrt(2), (x - y) * np.pi / dot / np.sqrt(2)
    screen = .5 + .25 * (np.cos(2 * u) + np.cos(2 * v))
    tone = np.clip((light - .12) / .74, 0, 1)
    dots = smoothstep(-.09, .09, tone * 1.08 - .04 - screen)
    # What's darkest and lightest is solid, so that her lashes stay sharp.
    printed = np.where(tone < .24, smoothstep(.1, .34, tone) * dots, dots)
    printed = np.clip(printed - .5 * (noise((height, width), 5, 902, 2) > .93), 0, 1)

    paper, ink = np.array(inks.paper[-1][1]) * .94, np.array(inks.paper[0][1])
    color = ink + (paper - ink) * printed[..., None]
    if inks.acid:
        # Everything's violet there, but her irises are the most saturated.
        blue = smoothstep(.5, .75, rgb[..., 2] - rgb[..., 0])
    near = np.zeros((height, width))
    sides = [(-PAINTINGS[name].aside, 0), (1 - PAINTINGS[name].aside, 0)]
    if PAINTINGS[name].sight:
        drawing, (at_x, at_y, unit) = open_drawing(PAINTINGS[name]), PAINTINGS[name].sight
        sides = [((eye_x - at_x) / unit, (eye_y - at_y) / unit * drawing.height / drawing.width) for eye_x, eye_y, _ in PAINTINGS[name].eyes]
    for side, down in sides:
        spot = np.hypot(x - width / 2 - side * width / 4.1, y - height * .55 - down * width / 4.1)
        near = np.maximum(near, smoothstep(62, 50, spot))
    blue = (blue * near)[..., None]
    color = color * (1 - blue) + rgb * 255 * blue

    # Torn along every side, with bare paper showing where the front came away.
    def edge(distance, seed):
        rough = noise((height, width), 90, seed, 5) * 20 + noise((height, width), 9, seed + 1, 2) * 4
        return distance - rough
    inside = np.minimum.reduce([edge(y, 910), edge(height - 1 - y, 920), edge(x, 930), edge(width - 1 - x, 940)])
    bare = smoothstep(9, 6, inside - 7 * noise((height, width), 40, 950, 3))[..., None]
    color = color * (1 - bare) + (paper * (.84 + .16 * noise((height, width), 6, 960, 2)[..., None])) * bare
    return finish(color, smoothstep(0, 1.5, inside))


# What's at the top of a section. Each has a drawing of its own in
# originals/themes/dead, on transparency, in black, bone, and red.
THING_CANVAS = 1900
# How loosely they're painted. At 0, they're close to the drawings, which is how
# they were first made, and at 1, they're all brushstrokes, and hard to make out.
# --loose tries another. See "Going back to the sharper version" in
# docs/dead_letters_art.md.
LOOSE = .85


@dataclass
class Thing:
    """An object at the top of a section, and the paint behind it. Places are
    fractions of the canvas's width."""
    size: float      # its longest side
    colored: tuple   # center and radii of the red puddle behind it
    acid: tuple      # and the neon one, in cybergoth mode
    pale: tuple = ((.55, .44, .4, .36), (.4, .62, .3, .26))  # and of the pale ones, which show its outline
    at: tuple = (.54, .46)  # its center
    focus: tuple = ()  # center and radius of what has to stay clear, wherever else the paint is wet or missing
    light: float = 1  # how much to open up its shadows, where 1 is as it was drawn


THINGS = {
    "cathedral-mainframe": Thing(.84, colored=(.22, .3, .12, .13), acid=(.85, .6, .09, .1), focus=((.5, .35, .15),), light=1.2),
    "hand-press": Thing(.84, colored=(.24, .62, .13, .12), acid=(.85, .3, .09, .1), focus=((.5, .13, .13), (.6, .58, .12))),
    "hunters-case": Thing(.84, colored=(.2, .36, .13, .12), acid=(.86, .6, .09, .1), focus=((.42, .5, .13), (.78, .5, .1)), light=1.15),
    "night-flight": Thing(.8, colored=(.24, .66, .13, .12), acid=(.85, .26, .09, .1), focus=((.37, .36, .17),)),
    "night-trail": Thing(.8, at=(.56, .41), colored=(.4, .28, .11, .1), acid=(.84, .22, .09, .1), focus=((.72, .53, .1), (.6, .24, .12))),
    "raven": Thing(.86, colored=(.24, .34, .13, .14), acid=(.84, .64, .09, .1), focus=((.4, .33, .13),), light=1.1),
    "spike": Thing(.84, colored=(.26, .58, .12, .13), acid=(.82, .34, .09, .1), focus=((.56, .43, .14), (.55, .12, .08))),
    "typewriter": Thing(.73, at=(.56, .39), colored=(.27, .33, .12, .13), acid=(.86, .5, .08, .09), focus=((.5, .55, .15), (.68, .15, .14))),
    "view-camera": Thing(.82, at=(.57, .45), colored=(.24, .3, .12, .13), acid=(.84, .6, .09, .1), focus=((.27, .27, .15), (.6, .28, .1))),
}


def paint_thing(name, inks, loose=LOOSE):
    """A drawing in the same ink as Astrid, with paint behind it so that something
    black shows on a black page. The drawings are already ink, and far more
    detailed than she is, so they get wide brushes everywhere but at one or two
    places that say what it is (`focus`), and come apart at the edges."""
    thing = THINGS[name]
    seed = 1000 + 50 * list(THINGS).index(name)
    side = THING_CANVAS
    shape = (side, side)

    image = crop_margins(Image.open(ORIGINALS / f"{name}.webp").convert("RGBA"))
    scale = thing.size * side / max(image.size)
    image = image.resize((round(image.width * scale), round(image.height * scale)), Image.LANCZOS)
    left, top = round(side * thing.at[0] - image.width / 2), round(side * thing.at[1] - image.height / 2)
    pixels = np.asarray(image, float) / 255
    nearest = ndimage.distance_transform_edt(pixels[..., 3] < .9, return_distances=False, return_indices=True)
    solid = pixels[..., :3][tuple(nearest)]
    padding = ((top, side - top - image.height), (left, side - left - image.width))
    r, g, b = [np.pad(solid[..., i], padding, mode="edge") for i in range(3)]
    alpha = np.pad(pixels[..., 3], padding)
    light = .3 * r + .59 * g + .11 * b
    red = smoothstep(.07, .2, r - np.maximum(g, b)) * smoothstep(.3, .5, (r - np.maximum(g, b)) / np.maximum(r, .05))

    # A brush for what's plain, and a finer one for what isn't. First, lines and
    # glints that are thinner than the brush are painted over.
    k = loose
    y, x = np.mgrid[0:side, 0:side].astype(float) / side
    clear = np.maximum.reduce([np.exp(-(((x - cx)**2 + (y - cy)**2) / radius**2)**2) for cx, cy, radius in thing.focus])
    thin = round(3 + 8 * k)
    covered = ndimage.grey_opening(ndimage.grey_closing(light, (thin, thin)), (thin, thin))
    light = light + (blur(covered, 1) - light) * .85 * k * (1 - .6 * clear)
    large, medium, small = [kuwahara([light, red], light, radius) for radius in (7 + 17 * k, 3 + 9 * k, 3 + 3 * k)]
    small = [s * clear + m * (1 - clear) for s, m in zip(small, medium)]
    detail = smoothstep(.015, .07, blur(np.hypot(ndimage.sobel(light, 0), ndimage.sobel(light, 1)) / 8, 6))
    tone, red = [s * detail + l * (1 - detail) for s, l in zip(small, large)]
    tone = np.interp(tone, [0, .05, .12, .25, .45, .7, 1], [0, .05, .15, .32, .55, .8, 1])
    tone = np.clip(tone, 0, 1)**(1 / thing.light)

    # Diluted ink, which ran together where the paper was wet, and settled into it.
    tone, red, body = warp([tone, red, alpha], 3 + 7 * k, 60 + 40 * k, seed)
    wet = smoothstep(.55 - .05 * k, .8, noise(shape, 330, seed + 4, 3)) * (1 - k * clear)
    mix = .55 + .35 * k
    washed = mix * wash(tone, round(7 - 2 * k), seed + 3, .7 + .5 * k, .6 + .6 * k) + (1 - mix) * tone
    soft = .5 + .2 * k
    tone = washed * (1 - soft * wet) + blur(tone, 6 + 4 * k) * soft * wet
    if k:  # and not at 0, so that it's exactly the first version
        red = red * (1 - soft * wet) + blur(red, 1 + 7 * k) * soft * wet
        body = body * (1 - soft * wet) + blur(body, 1 + 7 * k) * soft * wet
    paper = noise(shape, 5, seed + 6, 2) * .6 + noise(shape, 60, seed + 7) * .4
    tone = np.clip(tone + (paper - .5) * .16 * 4 * tone * (1 - tone), 0, 1)

    # Its far side and its foot are where the brush ran out.
    frayed, = warp([body], 22, 70, seed + 8)
    lost = np.clip(smoothstep(.74, 1, x) + smoothstep(.66, .92, y), 0, 1)
    where = smoothstep(.5, .75, noise(shape, 240, seed + 10) + .3 * lost)
    body = body * (1 - where) + np.minimum(body, .6 * frayed + .4 * blur(body, 14)) * where
    faded = .85 * smoothstep(.42, .78, lost * (.55 + .75 * noise(shape, 300, seed + 12, 5)))
    body = body * (1 - faded)
    # And some of it was hardly painted, so it's lost in what's behind it.
    body = body * (1 - .5 * k * smoothstep(.58, .7, noise(shape, 300, seed + 14, 6)) * (1 - clear))
    tone = tone * (1 - .55 * faded)  # or what's white fades to gray, which neither mode has

    color = ramp(tone, inks.paper)
    red_light = light
    if k:
        red_light, = warp([kuwahara([light], light, 3 + 6 * k)[0]], 3 + 7 * k, 60 + 40 * k, seed)
    red_tone = np.interp(red_light, [.02, .12, .25, .45, .8], [.05, .32, .6, .85, 1])
    red = np.clip(red, 0, 1)[..., None]
    color = color * (1 - red) + ramp(np.clip(red_tone + (paper - .5) * .12, 0, 1), inks.lips) * red

    behind, behind_alpha = paint_puddles(inks, shape, seed + 20, pale=thing.pale, colored=thing.colored, acid=thing.acid)
    if inks.glow:  # what's red in it is lit
        spill = np.clip(blur(red[..., 0] * body, 30) * .5 * inks.glow, 0, 1)
        behind_alpha, behind = over(spill, ramp(.75 + 0 * spill, inks.stain), behind_alpha, behind)
    alpha, color = over(body, color, behind_alpha, behind)
    return finish(color, alpha)


def paint_puddles(inks, shape, seed, pale, colored, acid):
    """A pale wash, with a colored puddle on it that runs, and in an edition with
    another color, one of that. Places are the center and radii of each, as
    fractions of the width."""
    height, width = shape
    y, x = np.mgrid[0:height, 0:width].astype(float) / width

    def pool(place):
        cx, cy, rx, ry = place
        return np.exp(-(((x - cx) / rx)**2 + ((y - cy) / ry)**2))

    field = np.maximum.reduce([pool(place) for place in pale])
    wash_alpha = np.clip(stain(field, .34, seed) * .24 + stain(field, .58, seed + 3) * .42 + stain(field, .78, seed + 6) * .4, 0, 1)
    center = (pale[0][0] * width, pale[0][1] * width)
    wash_alpha = np.maximum(wash_alpha, spatter(shape, center, (.34 * width, .26 * width), 260, (1, 11), seed + 9) * .5)

    # Fade out where the picture would be cut off.
    edge = smoothstep(0, .07, x) * smoothstep(0, .07, 1 - x) * smoothstep(0, .05, y) * smoothstep(0, .13, height / width - y)
    wash_alpha = wash_alpha * edge
    color = ramp(wash_alpha, inks.wash) if inks.wash else ramp(.45 + .5 * wash_alpha, inks.paper)
    alpha = wash_alpha

    rng = np.random.default_rng(seed + 12)
    for place, tones, at in ((colored, inks.stain, 15), (acid, inks.acid, 25)):
        if not tones or not place:
            continue
        cx, cy, rx, ry = place
        field = pool(place)
        paint = np.maximum(stain(field, .44, seed + at) * .72, stain(field, .64, seed + at + 3))
        # Mostly from where the puddle's deepest, and one or two much longer than the rest.
        starts = [((cx + rx * np.clip(rng.normal(-.05, .42), -.85, .85)) * width, cy * width,
                   (.04 + .3 * rng.random()**2.2) * width, rng.uniform(5, 13)) for _ in range(6)]
        paint = np.maximum(paint, drips(paint, starts, seed + at + 6) * .85)
        paint = np.maximum(paint, spatter(shape, (cx * width, cy * width), (rx * 1.25 * width, ry * 1.25 * width), 150, (1, 13), seed + at + 7) * .9)
        paint = np.clip(paint * 1.12, 0, 1) * edge
        if inks.glow:
            spill = np.clip(blur(paint, 50) * .32 * inks.glow, 0, 1) * edge
            alpha, color = over(spill, ramp(.75 + 0 * spill, tones), alpha, color)
        alpha, color = over(paint, ramp(paint, tones), alpha, color)
    return color, np.clip(alpha, 0, 1)


# The paint around a single piece: across the whole top of the page, behind the
# headline, and then down both margins, with a story between them. It has no
# drawing to look at, so it's painted with much more care than the other washes.
# Places are the center and radii of each pool, as fractions of the width.
SPLASH_SHAPE = (2400, 1600)
SPLASHES = [
    {   # from the top right, down the right side, and back in at the left
        "pale": [(.72, .13, .42, .2), (.3, .12, .42, .21), (.95, .42, .19, .36), (.04, .62, .17, .3), (.98, .98, .17, .3), (.03, 1.12, .14, .22)],
        "blooms": [(.56, .16, .1), (.88, .27, .085), (.27, .07, .07), (.95, .66, .07), (.05, .74, .07)],
        "stain": [(.83, .15, .1, .085), (.93, .3, .05, .075), (.02, .68, .055, .07)],
        "acid": [(.63, .08, .036, .032), (.965, .56, .034, .04)],
    },
    {   # a band across the top, which falls down the left first
        "pale": [(.5, .13, .52, .21), (.88, .2, .26, .2), (.05, .4, .19, .34), (.97, .72, .17, .32), (.03, 1.0, .15, .27), (.96, 1.2, .14, .18)],
        "blooms": [(.7, .12, .095), (.4, .2, .075), (.94, .3, .07), (.06, .5, .075), (.95, .82, .065)],
        "stain": [(.66, .13, .085, .075), (.74, .06, .05, .04), (.985, .78, .055, .08)],
        "acid": [(.91, .17, .042, .042), (.03, .47, .03, .035)],
    },
    {   # two clouds that meet over the end of the headline
        "pale": [(.86, .1, .3, .24), (.42, .19, .4, .18), (.12, .1, .3, .18), (.97, .52, .17, .27), (.03, .7, .17, .34), (.97, 1.08, .15, .26)],
        "blooms": [(.79, .22, .09), (.5, .11, .08), (.96, .1, .08), (.03, .82, .075), (.95, .6, .06)],
        "stain": [(.92, .17, .075, .085), (.8, .07, .045, .04), (.965, .6, .045, .06)],
        "acid": [(.72, .13, .036, .036), (.035, .6, .032, .04)],
    },
]


def glaze(field, threshold, seed, wet):
    """One thin layer of paint, 0 to 1, over where field is above threshold. Where
    `wet` is 1 it was laid on wet paper and bleeds away to nothing, and where it's
    0 it dried with pigment gathered in a crisp, crinkled line."""
    shape = field.shape
    field = field + (noise(shape, 420, seed, 5) - .5) * .5 + (noise(shape, 70, seed + 1, 4) - .5) * .15
    over = field - threshold
    inside = smoothstep(0, .008 + .3 * wet, over)
    rim = np.exp(-((over - .008) / .011)**2) * (1 - wet)**2
    return np.clip(inside * (.5 + .5 * noise(shape, 240, seed + 2, 5)) + rim * .75 * inside, 0, 1)


def paint_splash(number, inks):
    plan, seed = SPLASHES[number - 1], 3000 + 100 * number
    height, width = shape = SPLASH_SHAPE
    rng = np.random.default_rng(seed)
    y, x = np.mgrid[0:height, 0:width].astype(float) / width

    # The paper was tilted while everything was wet, so that nothing's round.
    lean_x = x + (noise(shape, 520, seed + 1, 4) - .5) * .16 + (noise(shape, 120, seed + 2, 3) - .5) * .035
    lean_y = y + (noise(shape, 520, seed + 3, 4) - .5) * .16 + (noise(shape, 120, seed + 4, 3) - .5) * .035

    def pool(cx, cy, rx, ry):
        return np.exp(-(((lean_x - cx) / rx)**2 + ((lean_y - cy) / ry)**2))

    wet = smoothstep(.36, .7, noise(shape, 380, seed + 5, 3))  # where the paper still was
    tooth = noise(shape, 11, seed + 6, 2)  # its texture
    flow = noise(shape, 330, seed + 7, 5)  # where there was more water, and less ink

    # Ink spreading through water leaves fine, branching veins.
    drift = warp([noise(shape, 190, seed + 8, 5)], 110, 260, seed + 9)[0]
    veins = np.clip(1 - np.abs(drift * 2 - 1) * 5.5, 0, 1)**2.2

    # Many thin glazes, each a little smaller than the last and off to one side.
    field = np.maximum.reduce([pool(*place) for place in plan["pale"]])
    pale = glaze(field, .2, seed + 10, np.ones(shape)) * .4
    for layer in range(7):
        shifted = np.maximum.reduce([
            pool(cx + rng.normal(0, .3) * rx, cy + rng.normal(0, .25) * ry, rx * rng.uniform(.45, .95), ry * rng.uniform(.45, .95))
            for cx, cy, rx, ry in plan["pale"]])
        pale += glaze(shifted, .34 + .045 * layer, seed + 20 + 3 * layer, np.clip(wet * 1.1 + rng.uniform(-.45, .1), 0, 1)) * .19 * (1 - pale)

    pale *= .5 + .72 * flow
    pale += veins * inks.veins * .22 * smoothstep(.04, .4, pale) * (.35 + .65 * wet)

    # Blooms: a drop of clean water pushes the pigment out into a ragged ring,
    # which is only here and there as crisp as it was when it dried.
    for i, (cx, cy, size) in enumerate(plan["blooms"]):
        distance = np.hypot(lean_x - cx, lean_y - cy) / size
        distance += (noise(shape, 95, seed + 50 + 3 * i, 5) - .5) * .8
        crisp = noise(shape, 130, seed + 51 + 3 * i, 3)
        pale *= 1 - .42 * smoothstep(1, .35, distance)
        ring = np.exp(-(np.maximum(distance - 1, 0) / .16)**2 - (np.minimum(distance - 1, 0) / (.03 + .14 * (1 - crisp)))**2)
        pale += ring * inks.veins * .17 * smoothstep(.15, .75, crisp) * smoothstep(.03, .3, pale)

    # Runs down the page, from wherever it was thick.
    starts = []
    for cx, cy, rx, ry in plan["pale"]:
        starts += [((cx + rng.uniform(-.6, .6) * rx) * width, (cy + rng.uniform(.3, .75) * ry) * width,
                    rng.uniform(.08, .34) * width, rng.uniform(2.5, 7)) for _ in range(4)]
    pale = np.maximum(pale, drips(pale, starts, seed + 70) * .34)
    for i, (cx, cy, rx, ry) in enumerate(plan["pale"]):
        pale = np.maximum(pale, spatter(shape, (cx * width, cy * width), (rx * width, ry * width), int(130 * inks.flecks), (.8, 8), seed + 71 + i) * .42)

    # Pigment settles into the hollows of the paper.
    pale = np.clip(pale * (.93 + .14 * tooth), 0, 1)

    if inks.bare:
        pale = np.clip((pale - inks.bare) / (1 - inks.bare), 0, 1)

    # Nothing at the bottom, where the picture ends.
    edge = smoothstep(height / width, height / width - .4, y)
    pale = pale * edge
    alpha, color = np.clip(pale * 1.25, 0, .96), ramp(pale, inks.smoke)

    for tones, places, at in ((inks.stain, plan["stain"], 200), (inks.acid, plan["acid"], 300)):
        if not tones:
            continue
        bled = glaze(np.maximum.reduce([pool(cx, cy, rx * 1.9, ry * 1.8) for cx, cy, rx, ry in places]), .3, seed + at, np.ones(shape)) * .42
        paint = bled
        for layer in range(6):
            shifted = np.maximum.reduce([
                pool(cx + rng.normal(0, .28) * rx, cy + rng.normal(0, .28) * ry, rx * rng.uniform(.6, 1.15), ry * rng.uniform(.6, 1.15))
                for cx, cy, rx, ry in places])
            paint = paint + glaze(shifted, .26 + .06 * layer, seed + at + 3 + 3 * layer, np.clip(wet + rng.uniform(-.3, .3), 0, 1)) * .27 * (1 - paint)
        paint = paint * (.62 + .55 * flow) + veins * inks.veins * .16 * smoothstep(.1, .5, paint)
        starts = []
        for cx, cy, rx, ry in places:
            starts += [((cx + rx * rng.normal(0, .42)) * width, (cy + ry * rng.uniform(.1, .5)) * width,
                        ry * rng.uniform(.8, 2.2)**2 * width, rng.uniform(3, 9)) for _ in range(5)]
        paint = np.maximum(paint, drips(paint, starts, seed + at + 30) * .7)
        for i, (cx, cy, rx, ry) in enumerate(places):
            paint = np.maximum(paint, spatter(shape, (cx * width, cy * width), (rx * 1.5 * width, ry * 1.5 * width), int(110 * inks.flecks), (.8, 9), seed + at + 31 + i) * .8)
        paint = np.clip(paint * (.94 + .12 * tooth), 0, 1) * edge
        if inks.bare:
            paint = np.clip((paint - inks.bare) / (1 - inks.bare), 0, 1)
        if inks.glow:
            spill = np.clip(blur(paint, 45) * .3 * inks.glow, 0, 1)
            alpha, color = over(spill, ramp(.75 + 0 * spill, tones), alpha, color)
        alpha, color = over(paint, ramp(paint, tones), alpha, color)
    return finish(color, alpha)


def paint_blot(inks):
    """Small, so that it's sharp behind a single letter."""
    shape = (480, 480)
    y, x = np.mgrid[0:480, 0:480].astype(float)
    field = np.exp(-(((x - 240) / 175)**2 + ((y - 225) / 165)**2))
    field = field + (noise(shape, 150, 4001, 5) - .5) * .4 + (noise(shape, 26, 4002, 3) - .5) * .08
    inside = smoothstep(0, .025, field - .45)
    body = inside * (.55 + .45 * noise(shape, 120, 4003, 4)) + np.exp(-((field - .45) / .03)**2) * inside * .25
    flecks = spatter(shape, (240, 230), (130, 120), 46, (1, 10), 4004) * .9
    runs = drips(body, [(170, 260, 110, 10), (290, 260, 75, 8)], 4005) * .85
    alpha = np.clip(np.maximum.reduce([body, flecks, runs]), 0, 1)
    return finish(ramp(alpha * .8, inks.stain), alpha)


def make_stroke():
    """One pull of a dry brush, to use as a mask: bristles that run out of ink."""
    shape = (44, 1600)
    y, x = np.mgrid[0:44, 0:1600].astype(float)
    rng = np.random.default_rng(5001)
    bristles = np.interp(y + 3 * np.sin(x / 260) + (noise(shape, 90, 5002, 2) - .5) * 5, np.arange(44), blur(rng.random(44), .7))
    bristles = (bristles - bristles.min()) / np.ptp(bristles)
    thick = 1 - smoothstep(.6, 1, np.abs(y - 22 - 2.5 * np.sin(x / 310)) / (15 + 5 * noise(shape, 220, 5003, 2)))
    loaded = np.interp(x, [0, 60, 700, 1300, 1600], [1.1, 1.2, .95, .62, .3])
    dry = smoothstep(.0, .16, loaded - bristles * .85 - noise(shape, 40, 5004, 3) * .28)
    ends = smoothstep(0, 26, x - 8 * rng.random(44)[:, None] * 4) * smoothstep(0, 90, 1600 - x - 160 * rng.random(44)[:, None])
    return finish(np.zeros(shape + (3,)), np.clip(thick * dry * ends, 0, 1))


def make_wear():
    """A mask for large type: opaque, with scratches and flakes missing."""
    shape = (500, 1000)
    flakes = noise(shape, 26, 201, 5) * .6 + noise(shape, 240, 202, 3) * .4
    worn = smoothstep(.2, .245, flakes)
    # Dust gathers in patches.
    dust = smoothstep(0, .07, noise(shape, 3.4, 203, 2) - .26 * smoothstep(.35, .85, noise(shape, 150, 205, 3)))
    rng = np.random.default_rng(204)
    image = Image.new("L", (shape[1], shape[0]), 255)
    draw = ImageDraw.Draw(image)
    for _ in range(45):
        x, y, length, slope = rng.uniform(0, shape[1]), rng.uniform(0, shape[0]), rng.uniform(40, 420), rng.normal(0, .12)
        draw.line([x, y, x + length * slope, y + length], fill=int(rng.uniform(0, 130)), width=int(rng.integers(1, 3)))
    scratches = np.asarray(image, float) / 255
    alpha = np.round(worn * dust * scratches * 2) / 2  # three levels look the same as 256, in half the size
    rgba = np.dstack([np.zeros(shape + (3,)), alpha * 255])
    return Image.fromarray(rgba.astype("uint8"), "RGBA")


def make_grain():
    """Photocopier noise: specks of toner, light and dark. Tiles."""
    rng = np.random.default_rng(301)
    speck = ndimage.gaussian_filter(rng.normal(0, 1, (320, 320)), .7, mode="wrap")
    speck /= speck.std()
    alpha = np.round(np.clip(np.abs(speck) - .6, 0, 2.4) / 2.4 * 3) / 3 * 58  # it's too faint for more levels to show
    value = np.where((speck > 0) & (alpha > 0), 255, 0)
    return Image.fromarray(np.dstack([value] * 3 + [alpha]).astype("uint8"), "RGBA")


def light_on_black(image):
    """Something pale on black, as only what's pale, on transparency."""
    color = np.asarray(image.convert("RGB"), float)
    light = color.max(axis=2)
    alpha = smoothstep(16, 200, light) * light
    color = color / np.maximum(light, 1)[..., None] * 255
    return Image.fromarray(np.dstack([color, alpha]).astype("uint8"), "RGBA")


def make_film_wear():
    """Scratches, dust, and a fingerprint, to go over film. Tiles."""
    scan = np.asarray(Image.open(ORIGINALS / "film-wear.webp").convert("L"), float)
    for _ in range(2):  # fade each edge into the one that it meets
        lap = 120
        mix = smoothstep(0, 1, np.linspace(0, 1, lap))[:, None]
        scan = np.vstack([np.maximum(scan[:lap] * mix, scan[-lap:] * (1 - mix)), scan[lap:-lap]]).T
    return light_on_black(Image.fromarray(scan.astype("uint8")))


def make_film_rim(top, bottom):
    """The edge of a strip of film, outside of its holes, where its silver has worn."""
    strip = Image.open(ORIGINALS / "film-strip.webp")
    strip.paste(strip.crop((1380, 590, 1510, 640)), (1730, 590))  # most of a fingerprint there is cut off
    return light_on_black(strip.crop((0, top, 2172, bottom)))


# Outfits whose files are smaller, with settings chosen by comparing them to lossless
# ones at full size. Add new outfits here. Older ones aren't, so that painting them again
# makes the same files.
LEANER = ("light", "hazard", "blacklight")


def is_leaner(name):
    return name.partition("-")[0] in LEANER


def avif_quality(name):
    """Of the AVIF that nearly every browser gets, which looks the same as the WebP
    in a third of its size. The softer the paint, the less it needs."""
    if name.startswith("splash"):
        return 30
    if name.endswith("-eyes") or name.startswith("film") or name.rpartition("-")[0] in THINGS:
        return 45
    if "-fog" in name:
        return 45 if is_leaner(name) else 50
    # Armor and machinery are so busy that they hide more, and are larger than the
    # others. By 50, skin loses its texture.
    if is_leaner(name) or name in ("aurelia", "aurelia-fine", "android", "android-fine"):
        return 55
    return 50 if name in ("aurelia-full", "android-full") else 60


def main():
    parser = argparse.ArgumentParser(description="Paints the Dead Letters theme's art.")
    parser.add_argument("names", nargs="*", help="like girl-fine or cyber-fog, or all of them")
    parser.add_argument("--out", type=Path, default=OUT_DIR)
    parser.add_argument("--measure", type=Path, metavar="DRAWING", help="only draw a grid over a drawing, as tmp/<its name>-grid.png")
    parser.add_argument("--around", type=float, nargs=3, default=(0, 0, 1), metavar=("LEFT", "TOP", "WIDTH"),
                        help="the part of it to measure, as fractions of its size")
    parser.add_argument("--loose", type=float, default=LOOSE, help="how loosely to paint objects, from 0 to 1")
    args = parser.parse_args()
    if args.measure:
        grid = ROOT / "tmp" / f"{args.measure.stem}-grid.png"
        grid.parent.mkdir(exist_ok=True)
        measure(args.measure, args.around).save(grid)
        print(grid)
        return
    args.out.mkdir(parents=True, exist_ok=True)

    def fog(inks, plan, wide=False):
        image = finish(*(paint_fog(inks, plan, wide) if plan else paint_trails(inks, wide)))
        return image.resize((image.width // 2, image.height // 2), Image.LANCZOS)  # it's soft anyway

    outfits = [name for name in PAINTINGS if not name.endswith("-fine")]
    art = {name: (lambda painting=painting: paint(painting), 86) for name, painting in PAINTINGS.items()}
    for name, inks, plan in (("girl", GOTH, STANDING), ("victorian", GOTH, STANDING_VICTORIAN), ("nocturne", GOTH, STANDING_NOCTURNE),
                             ("hiker", GOTH, STANDING_HIKER), ("editor", GOTH, STANDING_EDITOR),
                             ("attendant", GOTH, STANDING_ATTENDANT), ("operator", GOTH, STANDING_OPERATOR),
                             ("atomic", GOTH, STANDING_ATOMIC), ("keeper", GOTH, STANDING_KEEPER),
                             ("waitress", GOTH, STANDING_WAITRESS),
                             ("herald", GOTH, STANDING_HERALD), ("aurelia", GOTH, STANDING_AURELIA),
                             ("android", GOTH, STANDING_ANDROID), ("photographer", GOTH, STANDING_PHOTOGRAPHER),
                             ("plaid", GOTH, STANDING_PLAID), ("lolita", GOTH, STANDING_LOLITA), ("rose", GOTH, STANDING_ROSE), ("ballet", GOTH, SEATED), ("light", LIGHT, None),
                             ("cyber", CYBERGOTH, STANDING), ("cyan", CYBERGOTH_CYAN, STANDING_CYAN),
                             ("glacier", CYBERGOTH_GLACIER, STANDING_GLACIER),
                             ("cobalt", CYBERGOTH_COBALT, STANDING_COBALT),
                             ("ultraviolet", CYBERGOTH_ULTRAVIOLET, STANDING_ULTRAVIOLET),
                             ("hazard", CYBERGOTH_HAZARD, STANDING_HAZARD),
                             ("blacklight", CYBERGOTH_BLACKLIGHT, STANDING_BLACKLIGHT)):
        art |= {
            f"{name}-full": (lambda name=name: leave_alone(PAINTINGS[f"{name}-fine"]), 88),
            f"{name}-fog": (lambda inks=inks, plan=plan: fog(inks, plan), 74),
            f"{name}-face": (lambda name=name: cut_face(name), 84),
            f"{name}-eyes": (lambda name=name: tear_eyes(name), 62),
            f"{name}-fog-wide": (lambda inks=inks, plan=plan: fog(inks, plan, wide=True), 74),
        }

    def soft(image, width):
        return image.resize((width, round(image.height * width / image.width)), Image.LANCZOS)

    for mode, inks in (("goth", GOTH), ("cyber", CYBERGOTH)):
        for name in THINGS:
            thing_inks = CYBERGOTH_THING if mode == "cyber" else inks
            art[f"{name}-{mode}"] = (lambda name=name, inks=thing_inks: soft(paint_thing(name, inks, args.loose), 1500), 80)
        for number in range(1, len(SPLASHES) + 1):
            splash_inks = CYBERGOTH_SPLASH if mode == "cyber" else GOTH_SPLASH
            art[f"splash-{number}-{mode}"] = (lambda number=number, inks=splash_inks: paint_splash(number, inks), 50)

    art |= {
        "film-wear": (make_film_wear, 70),
        "film-top": (lambda: make_film_rim(109, 135), 80),
        "film-bottom": (lambda: make_film_rim(602, 628), 80),
    }

    for name in args.names or art:
        make, quality = art[name]
        image = make()
        # Paint is as soft in its transparency as in its color, and is much smaller for it.
        # Fog isn't: it falls apart at 60, but 80 looks the same as 100.
        clear = 45 if name.startswith("splash") else 80 if is_leaner(name) else 100
        small = image.resize((round(image.width * SMALL), round(image.height * SMALL)), Image.LANCZOS)
        versions = {"": image} if name.startswith("film") else {"": image, "-small": small}
        if name in outfits:  # for the photo booth, where she's tiny
            versions["-frame"] = image.resize((FRAME, round(image.height * FRAME / image.width)), Image.LANCZOS)
        for suffix, version in versions.items():
            version.save(args.out / f"{name}{suffix}.webp", quality=quality, alpha_quality=clear, method=6)
            if name != "film-wear":  # dust is smaller as a WebP
                version.save(args.out / f"{name}{suffix}.avif", quality=avif_quality(name), speed=3)
    if args.names:
        return
    make_wear().save(args.out / "wear.webp", lossless=True, quality=100, method=6)
    make_grain().save(args.out / "grain.webp", lossless=True, quality=100, method=6)
    make_stroke().save(args.out / "stroke.webp", quality=50, alpha_quality=60, method=6)
    make_stroke().transpose(Image.ROTATE_270).save(args.out / "stroke-down.webp", quality=50, alpha_quality=60, method=6)
    for mode, inks in (("goth", GOTH), ("cyber", CYBERGOTH)):
        blot = paint_blot(inks)
        blot.save(args.out / f"blot-{mode}.webp", quality=60, alpha_quality=80, method=6)
        blot.save(args.out / f"blot-{mode}.avif", quality=50, speed=3)

    for path in sorted([*args.out.glob("*.webp"), *args.out.glob("*.avif")]):
        print(f"{path.name}: {path.stat().st_size // 1024} KB")


if __name__ == "__main__":
    main()
