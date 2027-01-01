"""Makes the fonts for the Night Service theme's title, whose C is a crescent moon,
and for its headings, which have an ordinary one.

Takes Federo, and where to write each. scripts/theme_sleeper_fonts.sh runs it. It's
called "Night Service" because Federo's license reserves its name.
"""

import math
import sys

from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

# The moon's edge is a circle, and its shadow is another, this large next to it
# and this far to its right. Then it's tilted.
SHADOW, SHIFT, TILT = .84, .25, math.radians(15)


def arc(x, radius, start, end, steps=64):
    angles = [start + (end - start) * i / steps for i in range(steps + 1)]
    return [(x + radius * math.cos(a), radius * math.sin(a)) for a in angles]


def save(font, name, path):
    for record in font["name"].names:
        if record.nameID in (1, 3, 4, 6, 16):
            record.string = name.replace(" ", "") if record.nameID == 6 else name
    font.save(path)


def add_macrons(font):
    """It has no vowels with a macron, like the one in "hār"."""
    for table in ("hdmx", "LTSH", "VDMX"):  # for old screens, and only right for the glyphs it came with
        if table in font:
            del font[table]
    shapes, widths = font.getGlyphSet(), font["hmtx"]
    for vowel, long in zip("aeou", "āēōū"):
        base = font.getBestCmap()[ord(vowel)]
        bounds = BoundsPen(shapes)
        shapes[base].draw(bounds)
        left, _, right, top = bounds.bounds
        middle, half, line = (left + right) / 2, (right - left) * .36, round((top - bounds.bounds[1]) * .1)
        bottom = top + line * 2
        pen = TTGlyphPen(shapes)
        pen.addComponent(base, (1, 0, 0, 1, 0, 0))
        bar = TTGlyphPen(None)
        bar.moveTo((round(middle - half), round(bottom)))
        for point in ((middle - half, bottom + line), (middle + half, bottom + line), (middle + half, bottom)):
            bar.lineTo(tuple(round(n) for n in point))
        bar.closePath()
        name = f"{base}macronbar"
        font.setGlyphOrder(font.getGlyphOrder() + [name, f"{base}macron"])
        font["glyf"][name] = bar.glyph()
        widths[name] = (widths[base][0], round(middle - half))
        pen.addComponent(name, (1, 0, 0, 1, 0, 0))
        font["glyf"][f"{base}macron"] = pen.glyph()
        widths[f"{base}macron"] = widths[base]
        for table in font["cmap"].tables:
            if table.isUnicode():
                table.cmap[ord(long)] = f"{base}macron"


def main():
    headings = TTFont(sys.argv[1])
    add_macrons(headings)
    save(headings, "Night Service Headings", sys.argv[3])
    font = TTFont(sys.argv[1])
    letters = font.getBestCmap()
    bounds = BoundsPen(font.getGlyphSet())
    font.getGlyphSet()[letters[ord("S")]].draw(bounds)
    _, bottom, _, top = bounds.bounds
    radius, middle = (top - bottom) / 2, (top + bottom) / 2

    # Where the circles cross is where its points are.
    cross = (1 - SHADOW ** 2 + SHIFT ** 2) / (2 * SHIFT)
    outer, inner = math.acos(cross), math.acos((cross - SHIFT) / SHADOW)
    edge = arc(0, 1, outer, 2 * math.pi - outer) + arc(SHIFT, SHADOW, 2 * math.pi - inner, inner)[1:-1]
    edge = [(x * math.cos(TILT) - y * math.sin(TILT), x * math.sin(TILT) + y * math.cos(TILT)) for x, y in edge]

    left, right = min(x for x, _ in edge), max(x for x, _ in edge)
    side = round(radius * .14)
    points = [(round((x - left) * radius + side), round(y * radius + middle)) for x, y in reversed(edge)]
    pen = TTGlyphPen(None)
    pen.moveTo(points[0])
    for point in points[1:]:
        pen.lineTo(point)
    pen.closePath()

    moon = letters[ord("C")]
    font["glyf"][moon] = pen.glyph()
    font["hmtx"][moon] = (round((right - left) * radius + side * 2.2), side)
    save(font, "Night Service", sys.argv[2])


if __name__ == "__main__":
    main()
