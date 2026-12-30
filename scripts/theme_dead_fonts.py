#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = ["brotli", "fonttools"]
# ///
"""
Makes the fonts for the Dead Letters theme (content/fonts) from the ones in
originals/themes/dead/fonts, which are Google Fonts' Latin subsets.

    uv run scripts/theme_dead_fonts.py

Distressed type is big, because every nick in every letter is drawn. So each font
is in two files: `latin` has the characters that most pages use, and
`latin-extra` has accents and everything else, which a browser only downloads for
a page that has any of them (`unicode-range` in theme_dead.css).

The outlines are also on a coarser grid, which moves them by at most a thousandth
of the type's size. The hints that it breaks are only for old Windows screens.
"""

from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont, scaleUpem

ROOT = Path(__file__).parent.parent

# The grid of each font, in units per em, or None to leave it as it is.
FONTS = {
    "im_fell-latin": 512,
    "im_fell-latin-italic": 512,
    "league_gothic-latin": 1000,
    "special_elite-latin": 512,
    "unifraktur-latin": None,  # its license reserves its name for the original's outlines
}

COMMON = {*range(0x20, 0x7F), *map(ord, "\u00a0·×–—‘’“”•…")}


def write(source, characters, grid, path):
    options = subset.Options(flavor="woff2", hinting=grid is None, layout_features=["*"])
    font = subset.load_font(source, options)
    if grid:
        for table in ("cvt ", "fpgm", "prep"):
            if table in font:
                del font[table]
        scaleUpem.scale_upem(font, grid)
    subsetter = subset.Subsetter(options)
    subsetter.populate(unicodes=characters)
    subsetter.subset(font)
    subset.save_font(font, path, options)
    print(f"{path.relative_to(ROOT)}: {path.stat().st_size / 1024:.0f} KB")


def ranges(characters):
    """What to put in `unicode-range`."""
    spans = []
    for character in sorted(characters):
        if spans and spans[-1][1] == character - 1:
            spans[-1][1] = character
        else:
            spans.append([character, character])
    return ", ".join(f"U+{a:X}" if a == b else f"U+{a:X}-{b:X}" for a, b in spans)


def main():
    extra = set()
    for name, grid in FONTS.items():
        source = ROOT / f"originals/themes/dead/fonts/{name}.woff2"
        family, _, file = name.partition("-")
        characters = set(TTFont(source).getBestCmap())
        extra |= characters - COMMON
        for suffix, some in (("", characters & COMMON), ("-extra", characters - COMMON)):
            write(source, some, grid, ROOT / f"content/fonts/{family}/{file}{suffix}.woff2")

    print("\nlatin:", ranges(COMMON))
    print("latin-extra:", ranges(extra))


if __name__ == "__main__":
    main()
