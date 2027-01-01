#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = ["brotli", "fonttools"]
# ///
"""
Makes the fonts for Soundings (content/fonts) from Google Fonts' originals, which are
all under the Open Font License:

    uv run scripts/theme_soundings_fonts.py

The originals have every weight and far more characters than the page uses. Playfair is
only for the names of pages and a line at the foot of some, so it only has letters and an
apostrophe.
"""

import io
import urllib.request
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

FONTS_DIR = Path(__file__).resolve().parent.parent / "content/fonts"
SOURCE = "https://raw.githubusercontent.com/google/fonts/main/ofl/"

LATIN = "".join(map(chr, [*range(0x20, 0x7F), *range(0xA0, 0x180)])) + "–—‘’“”…•→↑"

FONTS = [
    ("playfair/Playfair-Italic%5Bopsz,wdth,wght%5D.ttf", "playfair/masthead.woff2",
     {"opsz": 30, "wdth": 100, "wght": 900}, "".join(map(chr, [*range(0x41, 0x5B), *range(0x61, 0x7B)])) + " &’"),
    ("newsreader/Newsreader%5Bopsz,wght%5D.ttf", "newsreader/latin.woff2",
     {"opsz": 48, "wght": 500}, LATIN),
    ("newsreader/Newsreader-Italic%5Bopsz,wght%5D.ttf", "newsreader/latin-italic.woff2",
     {"opsz": 48, "wght": 500}, LATIN),  # like the upright, or it's smaller and thinner beside it
    ("ibmplexmono/IBMPlexMono-Medium.ttf", "plex_mono/latin.woff2",
     None, "".join(map(chr, range(0x20, 0x7F)))),
]


def main():
    for source, target, axes, characters in FONTS:
        with urllib.request.urlopen(SOURCE + source) as response:
            font = TTFont(io.BytesIO(response.read()))
        if axes:
            font = instancer.instantiateVariableFont(font, axes)

        options = subset.Options()
        options.flavor = "woff2"
        options.layout_features = ["kern", "liga", "mark", "ccmp", "locl", "calt", "onum", "lnum"]
        subsetter = subset.Subsetter(options)
        subsetter.populate(text=characters)
        subsetter.subset(font)

        path = FONTS_DIR / target
        path.parent.mkdir(parents=True, exist_ok=True)
        subset.save_font(font, path, options)
        with urllib.request.urlopen(SOURCE + source.split("/")[0] + "/OFL.txt") as response:
            (path.parent / "OFL.txt").write_bytes(response.read())
        print(f"{path} ({path.stat().st_size // 1024} KB)")


if __name__ == "__main__":
    main()
