# /// script
# requires-python = ">=3.11"
# dependencies = ["fonttools[woff]"]
# ///
"""
Makes the Yohaku theme's font, content/fonts/shippori_mincho/latin.woff2, from
Shippori Mincho's Latin letters, and the Japanese characters that the theme uses:

    uv run scripts/theme_yohaku_font.py

It downloads the whole font (8 MB, because it's Japanese) from Google Fonts'
repository. It's the medium weight, because the regular one's thin strokes look
much paler than their color on a screen. Two things are changed for text in English:

  - Ellipses are in the middle of a line in Japanese, so they're replaced with one
    made of three periods.
  - Letters with macrons, for romanized Japanese like "jinzō", are added.
"""

import io
import urllib.request

from fontTools import subset
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

SOURCE = "https://raw.githubusercontent.com/google/fonts/main/ofl/shipporimincho/ShipporiMincho-Medium.ttf"
TARGET = "content/fonts/shippori_mincho/latin.woff2"

UNICODES = "0020-007E,00A0-017F,2010-2015,2018-201E,2020-2022,2026,2032,2033,2039,203A,20AC,2122,2190-2193,2212"

# What the theme says in Japanese. Anything else would be in a different font.
JAPANESE = "余白文章原子連作断片写真今読書呟き自己紹介講演道具通信検索統計走る奥付・★"

font = TTFont(io.BytesIO(urllib.request.urlopen(SOURCE).read()))
for table in ("vhea", "vmtx", "VORG"):  # for vertical text
    if table in font:
        del font[table]
glyphs, metrics, cmap = font["glyf"], font["hmtx"], font.getBestCmap()


def bounds(name):
    glyph = glyphs[name]
    glyph.recalcBounds(glyphs)
    return glyph


def add(char, width, parts):
    """Adds a glyph made of others, each given as (name, x, y)."""
    pen = TTGlyphPen(font.getGlyphSet())
    for name, x, y in parts:
        pen.addComponent(name, (1, 0, 0, 1, round(x), round(y)))
    name = f"yohaku{ord(char):04X}"
    font.setGlyphOrder([*font.getGlyphOrder(), name])
    glyphs[name] = pen.glyph()
    glyphs[name].recalcBounds(glyphs)
    metrics[name] = (width, glyphs[name].xMin)
    for table in font["cmap"].tables:
        if table.isUnicode():
            table.cmap[ord(char)] = name


period = cmap[ord(".")]
period_width = metrics[period][0]
add("…", period_width * 3, [(period, period_width * i, 0) for i in range(3)])

# A macron goes where the dots of a dieresis do.
macron = cmap[0xAF]
mark = bounds(macron)
for base, accented, dieresis in ["aāä", "eēë", "iīï", "oōö", "uūü", "AĀÄ", "EĒË", "IĪÏ", "OŌÖ", "UŪÜ"]:
    if ord(accented) in cmap:
        continue
    letter = cmap[ord("ı") if base == "i" and ord("ı") in cmap else ord(base)]
    outline = bounds(letter)
    x = (outline.xMin + outline.xMax) / 2 - (mark.xMin + mark.xMax) / 2
    dots = bounds(cmap[ord(dieresis)])
    y = dots.yMax - mark.yMax - (mark.yMax - mark.yMin)
    add(accented, metrics[letter][0], [(letter, 0, 0), (macron, x, y)])

options = subset.Options()
options.flavor = "woff2"
options.layout_features = ["kern", "liga", "locl", "ccmp", "mark", "mkmk"]
subsetter = subset.Subsetter(options)
subsetter.populate(unicodes=subset.parse_unicodes(UNICODES) + [ord(c) for c in JAPANESE])
subsetter.subset(font)
subset.save_font(font, TARGET, options)
print(TARGET, len(font.getBestCmap()), "characters")
