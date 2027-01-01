#!/usr/bin/env python3
# /// script
# dependencies = ["playwright"]
# ///
"""Checks the Night Service theme in a browser. It needs Google Chrome, and a
development server:

    PORT=5081 go run . loop

    uv run scripts/theme_sleeper_check.py shots articles job-drain   # pictures, in tmp/night_service/
    uv run scripts/theme_sleeper_check.py sweep   # every kind of page at three widths, for overflow and errors
    uv run scripts/theme_sleeper_check.py flow    # turning it on and off, switching themes, and the ticket
    uv run scripts/theme_sleeper_check.py secrets # what's hidden on the cover

SITE is where the server is (default http://localhost:5081). Look at the pictures:
most of what's gone wrong with this theme isn't anything that a script can see.
"""

import os
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

SITE = os.environ.get("SITE", "http://localhost:5081")
OUT = Path(__file__).resolve().parent.parent / "tmp/night_service"

SIZES = {"desktop": (1440, 900, 1), "tablet": (820, 1100, 1), "phone": (390, 844, 2)}
PAGES = """articles postgres-queues river second-wave-api-first fragments fragments/2nd-golden-age atoms
    atoms/hgsz7nc sequences sequences/114 newsletter nanoglyphs nanoglyphs/018-ractors passages
    passages/003-koya now now/2024-07-08 uses about stats search reading twitter photos talks human runs
    john-muir-trail""".split()

LADY, PRINT = "[data-sleeper-lady]", "[data-sleeper-print]"
failures = 0


def check(what, passed, detail=""):
    global failures
    failures += not passed
    print("ok  " if passed else "FAIL", what, detail)


def visit(browser, size="desktop", mode="dark", **options):
    width, height, ratio = SIZES[size]
    phone = size == "phone"
    context = browser.new_context(viewport={"width": width, "height": height}, device_scale_factor=ratio,
                                  color_scheme=mode, is_mobile=phone, has_touch=phone, **options)
    page = context.new_page()
    page.on("pageerror", lambda error: check(f"script on {page.url}", False, error))
    return page


def cover(page, query=""):
    page.goto(f"{SITE}/sleeper{query}")
    page.wait_for_selector(".sleeper_ready")
    page.wait_for_timeout(600)


def shots(browser, pages):
    OUT.mkdir(parents=True, exist_ok=True)
    for name in pages or ["sleeper", *PAGES]:
        for size in SIZES:
            for mode in ("dark", "light"):
                page = visit(browser, size, mode)
                page.goto(f"{SITE}/{name}?sleeper")
                page.wait_for_timeout(1500)
                file = OUT / f"{name.replace('/', '_')}-{size}-{mode}.png"
                page.screenshot(path=file)
                # The bottom is the easiest to forget.
                page.evaluate("scrollTo(0, 1e6)")
                page.wait_for_timeout(1500)
                page.screenshot(path=file.with_stem(file.stem + "-end"))
                page.context.close()
                print(file)


def sweep(browser, _):
    for size in SIZES:
        page = visit(browser, size)
        page.goto(f"{SITE}/about?sleeper")
        for name in PAGES:
            page.goto(f"{SITE}/{name}", wait_until="domcontentloaded")
            page.wait_for_timeout(350)
            over, on, foot = page.evaluate("""[
                document.documentElement.scrollWidth - innerWidth,
                document.documentElement.classList.contains('theme_sleeper'),
                !!document.querySelector('.sleeper_foot'),
            ]""")
            check(f"{size} /{name}", over <= 0 and on and foot, f"over={over} on={on} foot={foot}")

    page = visit(browser)
    page.goto(f"{SITE}/stats?sleeper")
    page.wait_for_timeout(1200)
    frames = page.evaluate("""new Promise(done => {
        let n = 0, start = performance.now();
        (function next(now) { n++; now - start < 4000 ? requestAnimationFrame(next) : done(n); })(start);
    })""")
    check("about 60 frames a second", frames > 200, frames / 4)

    page = visit(browser, reduced_motion="reduce")
    page.goto(f"{SITE}/fragments?sleeper")
    page.wait_for_timeout(1200)
    picture = "document.querySelector('.sleeper_view canvas').toDataURL()"
    before = page.evaluate(picture)
    page.wait_for_timeout(600)
    check("still for reduced motion", before == page.evaluate(picture) and page.is_hidden(".sleeper_pause"))


def flow(browser, _):
    page = visit(browser)
    requests = []
    page.on("request", lambda request: requests.append(request.url))
    theme = lambda: page.evaluate("document.documentElement.className")
    stored = lambda key: page.evaluate(f"localStorage.getItem('{key}')")

    page.goto(f"{SITE}/postgres-queues")
    page.wait_for_timeout(500)
    check("nothing's loaded while it's off", not any("sleeper" in url for url in requests))

    cover(page)
    page.goto(f"{SITE}/postgres-queues")
    page.wait_for_timeout(600)
    check("stays on", "theme_sleeper" in theme())
    page.evaluate("document.querySelectorAll('.article-content h2')[3].scrollIntoView()")
    page.wait_for_timeout(600)
    page.goto(f"{SITE}/")
    page.wait_for_url("**/sleeper")
    page.wait_for_selector(".sleeper_ready")
    check("/ goes to the cover, with a ticket", stored("sleeper_ticket") is not None)
    page.click("[data-sleeper-ticket] a")
    page.wait_for_timeout(800)
    check("the ticket goes back to its heading", "#" in page.url and page.evaluate("scrollY") > 500, page.url)
    page.evaluate("document.querySelector('.sleeper_end').scrollIntoView({block: 'center'})")
    page.wait_for_timeout(1500)
    check("the end uses up the ticket", stored("sleeper_ticket") is None)

    page.evaluate("scrollTo(0, 0)")
    page.click("[data-sleeper-exit]")
    page.wait_for_timeout(300)
    left = page.evaluate("document.querySelectorAll('[data-sleeper-only]').length")
    check("the × leaves nothing behind", "sleeper" not in theme() and left == 0)
    for name in ("sleeper", "dead", "shutter", "sleeper"):
        page.goto(f"{SITE}/about?{name}")
        on = [other for other in ("sleeper", "dead", "shutter") if f"theme_{other}" in theme().split()]
        check(f"?{name} is the only theme on", on == [name], on)


def secrets(browser, _):
    for size in SIZES:
        for mode in ("dark", "light"):
            page = visit(browser, size, mode)
            cover(page)
            page.wait_for_timeout(4000)
            page.locator(LADY).click()
            check(f"{size} {mode}: a photo", page.is_visible(PRINT))
            page.keyboard.press("Escape")
            check("  is put away", page.is_hidden(PRINT))
            page.keyboard.press("Enter")
            page.wait_for_timeout(200)
            page.keyboard.press("Enter")
            page.wait_for_url("**/shutter")
            check("  links to /shutter", True)
            page.context.close()
    page = visit(browser)
    cover(page, "?distance=3300")
    check("nobody's on the roof in a tunnel", page.is_hidden(LADY))
    page = visit(browser, reduced_motion="reduce")
    cover(page)
    page.evaluate("document.querySelector('[data-sleeper-blind]').click()")
    page.wait_for_timeout(600)
    page.locator("[data-sleeper-astrid]").click()
    page.wait_for_url("**/dead")
    check("the blind finds /dead", True)


COMMANDS = {"shots": shots, "sweep": sweep, "flow": flow, "secrets": secrets}
if len(sys.argv) < 2 or sys.argv[1] not in COMMANDS:
    sys.exit(__doc__)
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(channel="chrome")
    COMMANDS[sys.argv[1]](browser, sys.argv[2:])
    browser.close()
sys.exit(1 if failures else 0)
