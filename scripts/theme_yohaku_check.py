#!/usr/bin/env python3
# /// script
# dependencies = ["playwright"]
# ///
"""Checks the Yohaku theme in a browser. It needs Google Chrome, and a development
server:

    PORT=5077 go run . loop

    uv run scripts/theme_yohaku_check.py shots yohaku articles  # pictures, in tmp/yohaku/
    uv run scripts/theme_yohaku_check.py sweep     # every kind of page at four widths, for overflow
    uv run scripts/theme_yohaku_check.py flow      # turning it on and off
    uv run scripts/theme_yohaku_check.py contrast  # the two inks, against the paper and each other

SITE is where the server is (default http://localhost:5077). Look at the pictures:
most of what's gone wrong with this theme isn't anything that a script can see.
"""

import os
import re
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parent.parent
SITE = os.environ.get("SITE", "http://localhost:5077")
OUT = ROOT / "tmp/yohaku"

WIDTHS = (390, 800, 1024, 1440)
PAGES = """yohaku articles idempotency-keys go-worker-pool fragments fragments/rails-world-2024
    fragments/2nd-golden-age atoms atoms/archive atoms/hgve6hs sequences sequences/114 newsletter
    nanoglyphs nanoglyphs/018-ractors passages passages/003-koya stats now uses about search talks
    photos reading runs twitter john-muir-trail""".split()

failures = 0


def check(what, passed, detail=""):
    global failures
    failures += not passed
    print("ok  " if passed else "FAIL", what, detail)


def visit(browser, path, width=1440, mode="light"):
    page = browser.new_page(viewport={"width": width, "height": 900}, color_scheme=mode,
                            device_scale_factor=2 if width < 600 else 1.5)
    response = page.goto(f"{SITE}/{path}?yohaku", wait_until="load")
    page.wait_for_timeout(400)
    return page, response


def has_theme(page):
    return page.evaluate("document.documentElement.classList.contains('theme_yohaku')")


def shots(browser, pages):
    OUT.mkdir(parents=True, exist_ok=True)
    for path in pages or PAGES:
        for name, width, mode in (("light", 1440, "light"), ("dark", 1440, "dark"), ("phone", 390, "light")):
            page, _ = visit(browser, path, width, mode)
            file = OUT / f"{path.replace('/', '-')}-{name}.png"
            page.screenshot(path=file)
            page.close()
            print(file.relative_to(ROOT))


def sweep(browser, _):
    for width in WIDTHS:
        for path in PAGES:
            page, response = visit(browser, path, width)
            actual = page.evaluate("document.documentElement.scrollWidth")
            font = page.evaluate("document.fonts.check('16px \"Shippori Mincho\"')")
            check(f"{width} /{path}", response.status == 200 and actual <= width and font and has_theme(page),
                  f"{response.status}, {actual}px wide")
            page.close()


def flow(browser, _):
    page = browser.new_page()

    def go(path):
        page.goto(f"{SITE}/{path}", wait_until="load")
        page.wait_for_timeout(400)

    go("articles")
    check("off to begin with", not has_theme(page))
    go("yohaku")
    go("articles")
    check("/yohaku turns it on for other pages", has_theme(page))
    go("")
    check("/ goes to /yohaku while it's on", page.url.rstrip("/").endswith("/yohaku"), page.url)
    go("articles")
    page.click("[data-yohaku-exit]")
    check("the × turns it off without leaving the page", not has_theme(page) and "/articles" in page.url)
    go("articles?yohaku")
    check("?yohaku turns it on, and is taken out of the address", has_theme(page) and "yohaku" not in page.url)
    go("articles?shutter")
    check("another theme turns it off", not has_theme(page))


def contrast(_browser, _):
    def light(color):
        parts = [int(color[i:i + 2], 16) / 255 for i in (0, 2, 4)]
        parts = [p / 12.92 if p <= 0.04045 else ((p + 0.055) / 1.055) ** 2.4 for p in parts]
        return 0.2126 * parts[0] + 0.7152 * parts[1] + 0.0722 * parts[2]

    def ratio(a, b):
        low, high = sorted((light(a), light(b)))
        return (high + 0.05) / (low + 0.05)

    css = (ROOT / "content/stylesheets/theme_yohaku.css").read_text()
    for mode, selector in (("light", ".theme_yohaku {"), ("dark", ".theme_yohaku.dark {")):
        block = css[css.index("\n" + selector):]
        colors = dict(re.findall(r"--yohaku-([\w-]+): #(\w{6});", block[:block.index("}")]))
        pale, off = ratio(colors["ink-pale"], colors["paper"]), ratio(colors["ink-off"], colors["paper"])
        between = ratio(colors["ink"], colors["ink-pale"])
        check(f"{mode}: paler ink on paper is at least 6", pale >= 6, f"{pale:.2f}")
        check(f"{mode}: between the inks is about 2.5", between >= 2.4, f"{between:.2f}")
        check(f"{mode}: what isn't chosen is at least 3", off >= 3, f"{off:.2f}")


COMMANDS = {"shots": shots, "sweep": sweep, "flow": flow, "contrast": contrast}

if len(sys.argv) < 2 or sys.argv[1] not in COMMANDS:
    sys.exit(__doc__)

with sync_playwright() as playwright:
    chrome = playwright.chromium.launch(channel="chrome")
    COMMANDS[sys.argv[1]](chrome, sys.argv[2:])
    chrome.close()

sys.exit(1 if failures else 0)
